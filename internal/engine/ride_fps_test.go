package engine

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"joanofarc/internal/input"
	"joanofarc/internal/savecompat"
)

// A fresh, absent or wrong-sized CONFIG.DAT holds +0x6B = 3 (0x45A010), so
// the session starts in keyboard + mouse; the retail file carries 3, riding
// mode 0 and riding camera angle 90.0. -scheme / joa.toml override it.
func TestResolveSchemeFromConfig(t *testing.T) {
	s, fromCfg, err := resolveScheme("", "", savecompat.DefaultConfig(0))
	if err != nil || !fromCfg || s != input.SchemeFPS {
		t.Fatalf("defaults: %v %v %v", s, fromCfg, err)
	}
	if c, first := savecompat.LoadConfig(make([]byte, 10), 0); !first || c.InputMethod() != 3 || c.RidingMode() != 0 || c.RidingCameraAngle() != 90 {
		t.Fatal("wrong-sized file: defaults")
	}
	e := &Engine{fe: &frontEnd{}}
	e.Config.SaveDir = t.TempDir() // no CONFIG.DAT there, no FS
	if s, _, _ := resolveScheme("", "", e.configDat()); s != input.SchemeFPS || e.configDat().InputMethod() != 3 {
		t.Fatalf("absent file: %v", s)
	}
	if s, fromCfg, _ := resolveScheme("k", "J", savecompat.DefaultConfig(0)); s != input.SchemeK || fromCfg {
		t.Fatal("the command line wins")
	}
	if s, fromCfg, _ := resolveScheme("", "J", savecompat.DefaultConfig(0)); s != input.SchemeJ || fromCfg {
		t.Fatal("joa.toml")
	}
	if _, _, err := resolveScheme("X", "", nil); err == nil {
		t.Fatal("unknown scheme")
	}
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	b, err := os.ReadFile(filepath.Join(root, "CONFIG.DAT"))
	if err != nil {
		t.Skip("no retail CONFIG.DAT")
	}
	c, first := savecompat.LoadConfig(b, 0)
	if first || c.InputMethod() != 3 || c.MouseSensitivity() != 0 || c.InvertMouse() || c.RidingMode() != 0 || c.RidingCameraAngle() != 90 {
		t.Fatalf("retail: first %v +0x6B %d +0x74 %d +0x76 %v", first, c.InputMethod(), c.RidingMode(), c.RidingCameraAngle())
	}
	if s, _, _ := resolveScheme("", "", c); s != input.SchemeFPS {
		t.Fatal("retail scheme")
	}
}

// 0x42E040 refuses the switch while the hero climbs; CONFIG keeps the value.
func TestApplyInputOptionsRefusedWhileClimbing(t *testing.T) {
	ps, st := inputTestSession(t, input.SchemeFPS)
	ps.schemeFromCfg = true
	ps.climb.active = true
	st.Set("InputMethod", 0)
	ps.applyInputOptions(ps.inputCfg)
	if ps.scheme != input.SchemeFPS || ps.inputCfg.InputMethod() != 0 {
		t.Fatalf("climbing: scheme %v, CONFIG %d", ps.scheme, ps.inputCfg.InputMethod())
	}
	ps.climb.active = false
	ps.applyInputOptions(ps.inputCfg)
	if ps.scheme != input.SchemeK {
		t.Fatal("after the climb the apply switches")
	}
}

// rideFPSWorld is a mounted synthetic hero in the FPS scheme with ctl+0xC4
// set and the riding mode byte given.
func rideFPSWorld(t *testing.T, mode byte) *playSession {
	t.Helper()
	cb, a, v, _ := pathWorld(t)
	ps := cb.ps
	a.act.pos = [3]float32{0, 900, 0}
	v.act.pos = ps.pos
	mountHero(t, cb, v.rec)
	ps.cam = input.NewCamera()
	ps.scheme = input.SchemeFPS
	ps.sampler = input.NewSampler(&input.Bindings{}, input.SchemeFPS)
	ps.inputCfg = savecompat.DefaultConfig(0)
	ps.inputCfg.Raw[savecompat.ConfigOffRidingMode] = mode
	ps.setCtlMounted(true)
	ps.heading, ps.rideCtl.c9 = 100, 100
	return ps
}

// rideCall is the mounted part of one FPS tick: the controller, the ride and
// the horse-locked camera of 0x4384E0.
func rideCall(ps *playSession, f *input.Frame, dt int) {
	in := ps.mountedFPS(f, dt)
	ps.rideLocomote(in, dt)
	ps.rideCtl.call = nil
	if eq1, _ := ps.ridingMode(); eq1 {
		ps.cam.LockToHero()
	}
}

// bodyStep is the rider's turner step per frame of dt ms (0x4F2190:
// dt/33*20, cap 25).
func bodyStep(dt int) float64 { return math.Min(float64(dt)/33*20, 25) }

// frameTurn is the moving free-camera turn of one frame: 0x43DAB0 puts the
// desired heading at most TURN_ANG (6) from the body and the turner covers
// min(6, bodyStep).
func frameTurn(dt int) float64 { return math.Min(6, bodyStep(dt)) }

func near(a, b float32, eps float64) bool { return math.Abs(float64(a-b)) <= eps }

// Free riding camera (+0x74 = 0): A runs the horse and, once it moves, each
// frame puts the desired heading TURN_ANG left of the body (0x43DAB0 targets
// H + 90) and the turner follows at 20 deg per 33 ms; ctl+0xC9 takes the
// desired heading at each issue; the camera term turns the camera 6 deg per
// frame with no dt (0x43EF30), so at 33 ms frames camera and body turn
// together and at 2 ms frames the camera leads the 1.2 deg body step. S
// (a = 270) backs without a new desired heading; the mouse turns only the
// camera.
func TestRideFPSFreeCamera(t *testing.T) {
	for _, dt := range []int{33, 2} {
		ps := rideFPSWorld(t, 0)
		left := &input.Frame{}
		left.Down[input.ActStrafeLeft] = true
		ps.cam.YawOffset = 20
		rideCall(ps, left, dt) // first frame: horse idle, no turn; the run is issued
		if ps.heading != 100 || !ps.ride.moving || ps.ride.back {
			t.Fatalf("dt %d first frame: heading %v moving %v", dt, ps.heading, ps.ride.moving)
		}
		for i := 0; i < 3; i++ {
			rideCall(ps, left, dt)
		}
		st := frameTurn(dt)
		if !near(ps.heading, float32(100+3*st), 1e-3) || !near(ps.rideCtl.c9, float32(100+2*st+6), 1e-3) ||
			!near(ps.cam.YawOffset, float32(20+3*(6-st)), 1e-3) {
			t.Fatalf("dt %d A: heading %v c9 %v camera offset %v", dt, ps.heading, ps.rideCtl.c9, ps.cam.YawOffset)
		}
		want := ps.rideCtl.want
		back := &input.Frame{}
		back.Down[input.ActMoveBack] = true
		rideCall(ps, back, dt)
		if ps.rideCtl.want != want || !ps.ride.back {
			t.Fatalf("dt %d S: H_BACK without a new desired heading", dt)
		}
		off := ps.cam.YawOffset
		rideCall(ps, &input.Frame{MouseDX: 300}, 33)
		if ps.rideCtl.want != want || near(ps.cam.YawOffset, off, 1) {
			t.Fatalf("dt %d mouse: desired %v, offset %v -> %v", dt, ps.rideCtl.want, off, ps.cam.YawOffset)
		}
	}
}

// Horse-locked camera (+0x74 = 1): on a standing horse the mouse x turns the
// horse toward the camera side, at most 15 degrees from ctl+0xC9, and the
// camera stays on the horse heading; W runs straight.
func TestRideFPSLockedCamera(t *testing.T) {
	ps := rideFPSWorld(t, 1)
	ps.cam.YawOffset = 25
	for i := 0; i < 20; i++ {
		rideCall(ps, &input.Frame{MouseDX: 50}, 2)
	}
	if ps.heading != 85 || ps.rideCtl.want != 85 || ps.cam.YawOffset != 0 || ps.ride.moving {
		t.Fatalf("locked turn: heading %v want %v offset %v moving %v", ps.heading, ps.rideCtl.want, ps.cam.YawOffset, ps.ride.moving)
	}
	fwd := &input.Frame{}
	fwd.Down[input.ActMoveForward] = true
	for i := 0; i < 5; i++ {
		rideCall(ps, fwd, 2)
	}
	if ps.heading != 85 || !ps.ride.moving || ps.rideCtl.c9 != 85 {
		t.Fatalf("W: heading %v moving %v c9 %v", ps.heading, ps.ride.moving, ps.rideCtl.c9)
	}
}

// The FPS mounted step runs once per original frame (one tick) whatever the
// body integration's substeps: the moving free-camera turn is TURN_ANG of
// desired heading and 6 deg of camera per frame (0x43DAB0 / 0x43EF30 carry
// no dt), so the A turn rate follows the frame rate as in the original; the
// servo (W) and the turner's dt-scaled chase (horse-locked mouse turn) give
// the same result at 2 ms and 33 ms frames.
func TestRideFPSFrameLength(t *testing.T) {
	type res struct {
		pos     [3]float32
		h, want float32
		off     float32
	}
	run := func(mode byte, f input.Frame, dt, ms int) res {
		ps := rideFPSWorld(t, mode)
		ps.cam.YawOffset = 10
		for el := 0; el < ms; el += dt {
			g := f
			rideCall(ps, &g, dt)
		}
		return res{ps.pos, ps.heading, ps.rideCtl.want, ps.cam.YawOffset}
	}
	var fwd, left input.Frame
	fwd.Down[input.ActMoveForward] = true
	left.Down[input.ActStrafeLeft] = true

	// W: the servo distance after 990 ms (the port's 2 ms integration steps
	// with the remainder carried, rideSubMs).
	r2, r33 := run(0, fwd, 2, 990), run(0, fwd, 33, 990)
	if math.Abs(float64(r2.pos[0]-r33.pos[0])) > 0.5 || math.Abs(float64(r2.pos[1]-r33.pos[1])) > 0.5 || r2.h != 100 || r33.h != 100 {
		t.Errorf("W: 2 ms %+v vs 33 ms %+v", r2, r33)
	}
	if r2.pos == (res{}).pos {
		t.Error("W: the horse did not move")
	}

	// A: frames-1 moving frames of the per-frame turn and camera term.
	for _, dt := range []int{2, 33} {
		frames := (990 + dt - 1) / dt
		r := run(0, left, dt, 990)
		st := frameTurn(dt)
		wantH := float32(math.Mod(100+float64(frames-1)*st, 360))
		wantOff := wrap180(float32(10 + float64(frames-1)*(6-st)))
		if math.Abs(float64(wrap180(r.h-wantH))) > 0.05 || math.Abs(float64(wrap180(r.off-wantOff))) > 0.05 {
			t.Errorf("A at %d ms: heading %v offset %v, want %v %v", dt, r.h, r.off, wantH, wantOff)
		}
	}

	// Horse-locked A: the same per-frame turn to the left (desired TURN_ANG
	// from the body, body min(6, dt/33*20)), and the camera stays pinned to
	// the horse (0x4384E0).
	for _, dt := range []int{2, 33} {
		frames := (990 + dt - 1) / dt
		r := run(1, left, dt, 990)
		wantH := float32(math.Mod(100+float64(frames-1)*frameTurn(dt), 360))
		if math.Abs(float64(wrap180(r.h-wantH))) > 0.05 || r.off != 0 {
			t.Errorf("lock A at %d ms: heading %v offset %v, want %v 0", dt, r.h, r.off, wantH)
		}
	}

	// Horse-locked mouse turn on a standing horse: 6 deg of desired heading
	// per frame up to 15 from ctl+0xC9, the body chases at dt/33*20.
	mouse := input.Frame{MouseDX: 50}
	l2, l33 := run(1, mouse, 2, 990), run(1, mouse, 33, 990)
	if l2.h != 85 || l33.h != 85 || l2.want != 85 || l33.want != 85 {
		t.Errorf("lock mouse: 2 ms %+v vs 33 ms %+v", l2, l33)
	}
}

// Live: the mount sets ctl+0xC4 and ctl+0xC9, the dismount clears ctl+0xC4;
// with +0x74 = 1 the FPS tick pins the camera to the hero (0x4384E0).
func TestCtlMountedLive(t *testing.T) {
	t.Parallel()
	ps := bootPlayTest(t, BootOptions{FixedTick: true, NoMissionScript: true})
	ps.tick(33)
	ps.setScheme(input.SchemeFPS)
	h := liveHorse(t, ps)
	u, _ := ps.mp.ents.Units.Get(ps.recno)
	putU32(u.Raw[:], unitOffHorseSet, 1)
	if !ps.mountInteract() || ps.mountOf(int(ps.recno)) != h.rec {
		t.Fatalf("mount refused (refused %d)", ps.mstats.Refused)
	}
	if !ps.ctlMounted || !ps.sampler.Scoped || ps.rideCtl.c9 != ps.heading {
		t.Fatalf("mount: ctl+0xC4 %v c9 %v heading %v", ps.ctlMounted, ps.rideCtl.c9, ps.heading)
	}
	ps.inputCfg.Raw[savecompat.ConfigOffRidingMode] = 1
	ps.cam.YawOffset = 40
	ps.tick(33)
	if ps.cam.YawOffset != 0 {
		t.Fatalf("locked camera offset %v (mode %v cut %v)", ps.cam.YawOffset, ps.cam.Mode, ps.cutActive())
	}
	ps.inputCfg.Raw[savecompat.ConfigOffRidingMode] = 0
	ps.cb.get(int(ps.recno)).action = 0
	for i := 0; i < 60; i++ {
		ps.rideLocomote(input.Intent{}, 33)
	}
	if !ps.mountInteract() || ps.ctlMounted || ps.sampler.Scoped {
		t.Fatalf("dismount: ctl+0xC4 %v (refused %d)", ps.ctlMounted, ps.mstats.Refused)
	}
}
