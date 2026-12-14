package engine

import (
	"math"
	"testing"
	"time"

	"joanofarc/internal/platform"

	"joanofarc/internal/input"
	"joanofarc/internal/savecompat"
)

// rideKJWorld is a mounted synthetic hero with ctl+0xC4 set in scheme s.
func rideKJWorld(t *testing.T, s input.Scheme) *playSession {
	t.Helper()
	cb, a, v, _ := pathWorld(t)
	ps := cb.ps
	a.act.pos = [3]float32{0, 900, 0}
	v.act.pos = ps.pos
	mountHero(t, cb, v.rec)
	ps.cam = input.NewCamera()
	ps.scheme = s
	ps.sampler = input.NewSampler(&input.Bindings{}, s)
	ps.inputCfg = savecompat.DefaultConfig(0)
	ps.setCtlMounted(true)
	ps.heading, ps.rideCtl.c9 = 100, 100
	return ps
}

// kjCall is the mounted part of one K / J tick: the controller and the ride.
func kjCall(ps *playSession, f *input.Frame, dt int) {
	in := ps.mountedKJ(f)
	ps.rideLocomote(in, dt)
	ps.rideCtl.call = nil
}

func kjKeys(as ...input.Action) *input.Frame {
	f := &input.Frame{}
	for _, a := range as {
		f.Down[a] = true
	}
	return f
}

func camYaw(ps *playSession) float32 { return ps.heading + ps.cam.YawOffset }

// K scheme on a horse (0x4343E0 -> 0x43C5C0 -> 0x43DAB0 / 0x43D7A0): the
// first frame only issues the run (a standing horse is not turned); then
// each call puts the desired heading min(|gap|, TURN_ANG) from the body
// toward the camera-relative target and the camera drifts by dt * 3.4906585e-5
// * 90 rad, clamped to TURN_ANG degrees.
func TestRideKSteering(t *testing.T) {
	ps := rideKJWorld(t, input.SchemeK)
	left := kjKeys(input.ActTurnLeft)
	kjCall(ps, left, 33)
	if ps.heading != 100 || !ps.ride.moving || ps.ride.back || ps.cam.YawOffset != 0 {
		t.Fatalf("first frame: heading %v moving %v back %v cam %v", ps.heading, ps.ride.moving, ps.ride.back, ps.cam.YawOffset)
	}
	kjCall(ps, left, 33) // target camera + 90 = 190: 90 away, clamp 6
	drift := float32(33 * input.FollowStrafeYawPerMs * 90 * 180 / math.Pi)
	if !near(ps.heading, 106, 1e-3) || !near(ps.rideCtl.want, 106, 1e-3) || !near(ps.rideCtl.c9, 106, 1e-3) {
		t.Fatalf("turn: heading %v want %v c9 %v", ps.heading, ps.rideCtl.want, ps.rideCtl.c9)
	}
	if !near(camYaw(ps), 100+drift, 1e-3) || drift >= 6 {
		t.Fatalf("camera %v, want %v", camYaw(ps), 100+drift)
	}
	if !near(ps.rideCtl.c5, 106*degToRad32, 1e-6) {
		t.Fatalf("ctl+0xC5 %v", ps.rideCtl.c5)
	}

	// A 50 ms frame: the camera term is clamped to TURN_ANG, the body covers
	// the 6 degrees of the desired heading.
	cam0, h0 := camYaw(ps), ps.heading
	kjCall(ps, left, 50)
	if !near(wrap180(camYaw(ps)-cam0), 6, 1e-3) || !near(wrap180(ps.heading-h0), 6, 1e-3) {
		t.Fatalf("clamp: camera %v heading %v", wrap180(camYaw(ps)-cam0), wrap180(ps.heading-h0))
	}

	// The gap is below TURN_ANG: the step is the gap itself (integer target
	// of 0x42FE30).
	ps.cam.YawOffset = 0
	ps.heading = 100
	ps.rideCtl.want = 100
	ps.cam.YawOffset = -87 // camera 13: target 13 + 90 = 103
	kjCall(ps, left, 33)
	if !near(ps.heading, 103, 1e-3) {
		t.Fatalf("min(|gap|, TURN_ANG): heading %v", ps.heading)
	}
}

// The K back key (code 0x14, angle 270) rides forward and turns the horse
// towards the camera; the camera term is 0. With the centre key held
// 0x43DAB0 is skipped: no turn, forward codes walk and the back code backs.
func TestRideKBackAndCentreKey(t *testing.T) {
	ps := rideKJWorld(t, input.SchemeK)
	back := kjKeys(input.ActMoveBack)
	kjCall(ps, back, 33)
	kjCall(ps, back, 33)
	if ps.ride.back || !ps.ride.moving || !near(wrap180(ps.heading-100), 6, 1e-3) && !near(wrap180(ps.heading-100), -6, 1e-3) {
		t.Fatalf("back key: back %v heading %v", ps.ride.back, ps.heading)
	}
	if !near(camYaw(ps), 100, 1e-3) {
		t.Fatalf("a = 270: no camera term, camera %v", camYaw(ps))
	}

	ps = rideKJWorld(t, input.SchemeK)
	hold := kjKeys(input.ActTurnLeft, input.ActCenterCamera)
	for i := 0; i < 5; i++ {
		kjCall(ps, hold, 33)
	}
	if ps.heading != 100 || ps.cam.YawOffset != 0 || !ps.ride.moving || ps.ride.back || ps.ride.gallop {
		t.Fatalf("centre + left: heading %v cam %v moving %v back %v", ps.heading, ps.cam.YawOffset, ps.ride.moving, ps.ride.back)
	}
	in := ps.mountedKJ(hold)
	ps.rideCtl.call = nil
	if in.Forward != 1 || !in.Walk || in.Strafe != 0 || in.FaceCamera || in.Drift {
		t.Fatalf("centre + left issue: %+v", in)
	}
	holdBack := kjKeys(input.ActMoveBack, input.ActCenterCamera)
	for i := 0; i < 3; i++ {
		kjCall(ps, holdBack, 33)
	}
	if ps.heading != 100 || !ps.ride.back {
		t.Fatalf("centre + back: heading %v back %v", ps.heading, ps.ride.back)
	}
	// A strafe intent has no mounted meaning: 0x43DAB0 is reached only
	// through the mounted step.
	h := ps.heading
	for i := 0; i < 3; i++ {
		ps.rideLocomote(input.Intent{Strafe: 1}, 33)
	}
	if ps.heading != h {
		t.Fatalf("strafe turned the horse: %v", ps.heading)
	}
}

// The camera term of the K branch is scaled by the frame time, so while the
// body is still turning toward the target the drift of a held turn agrees
// between 2 ms and 33 ms frames up to the first frame (the standing horse is
// not steered). The desired heading itself moves TURN_ANG per call in the
// original, so the horse turns faster at short frames; the body turner
// bounds it at 20 degrees per 33 ms. (Once the body has reached the integer
// target of 0x42FE30 the desired heading, and with it the drift (0x43EF30),
// only changes when the camera crosses a whole degree.)
func TestRideKCameraDriftFrameLength(t *testing.T) {
	run := func(dt int) (cam, turn float64) {
		ps := rideKJWorld(t, input.SchemeK)
		left := kjKeys(input.ActTurnLeft)
		prevC, prevH := camYaw(ps), ps.heading
		for ms := 0; ms < 165; ms += dt {
			kjCall(ps, left, dt)
			cam += float64(wrap180(camYaw(ps) - prevC))
			turn += float64(wrap180(ps.heading - prevH))
			prevC, prevH = camYaw(ps), ps.heading
		}
		return cam, turn
	}
	c2, t2 := run(2)
	c33, t33 := run(33)
	rate := float64(input.FollowStrafeYawPerMs) * 90 * 180 / math.Pi // degrees per ms
	if math.Abs(c33-rate*132) > 0.05 {
		t.Fatalf("33 ms: camera %v, want %v", c33, rate*132)
	}
	if c2 > rate*166+0.05 || c2 < c33 || c2-c33 > rate*33+0.05 {
		t.Fatalf("camera drift 2 ms %v vs 33 ms %v", c2, c33)
	}
	if math.Abs(t33-4*6) > 0.01 {
		t.Fatalf("33 ms: 6 degrees per call, got %v", t33)
	}
	if lim := 166.0 / 33 * 20; t2 <= t33 || t2 > lim+0.01 {
		t.Fatalf("2 ms: turn %v, bounds (%v, %v]", t2, t33, lim)
	}
}

// J scheme: the stick angle steers like the K key angle; classes 1 and 2
// walk (H_WALK, the walk cap), class 3 runs.
func TestRideJStickSteering(t *testing.T) {
	ps := rideKJWorld(t, input.SchemeJ)
	f := &input.Frame{PadOn: true}
	f.PadX, f.PadY = input.PadRaw(-1), input.PadRaw(0)
	k, task := input.MountedKJKeys(f, input.SchemeJ)
	if !k.Moving || k.Angle < 0 || task != input.RideTaskRun || k.Code == 0 {
		t.Skipf("stick fixture does not give a full-left class 3 stick: %+v task %#x", k, task)
	}
	kjCall(ps, f, 33)
	kjCall(ps, f, 33)
	want := input.CamHeadingFor(100, k.Angle)
	d := wrap180(want - 100)
	step := float32(math.Copysign(math.Min(math.Abs(float64(d)), 6), float64(d)))
	if !near(ps.heading, 100+step, 1e-3) || !ps.ride.moving {
		t.Fatalf("stick turn: heading %v, want %v", ps.heading, 100+step)
	}
	if fwd, walk := input.RideMoveKJ(input.RideTaskWalk, 0x25, false); fwd != 1 || !walk {
		t.Fatal("class 1 / 2 walks")
	}
	if fwd, _ := input.RideMoveKJ(input.RideTaskIdle, 0x25, false); fwd != 0 {
		t.Fatal("class 0 issues nothing")
	}
	if fwd, _ := input.RideMoveKJ(input.RideTaskRun, 0x1C, true); fwd != 0 {
		t.Fatal("centre + pure side code issues nothing")
	}
	if fwd, _ := input.RideMoveKJ(input.RideTaskRun, 0x0C, true); fwd != -1 {
		t.Fatal("centre + back-left backs")
	}
}

// The K controller through the real frame (play.go selection): a live mission
// in scheme K, the hero mounts, and the bound turn key steers the horse
// through mountedKJ -> rideSteer. The jump key and the range toggle do
// nothing on a horse (0x437B60 / 0x42B3C0 sit on the ctl+0xC4 == 0 side), so
// range mode, which would take the frame from the mounted step, cannot start.
func TestRideKLiveTick(t *testing.T) {
	t.Parallel()
	eng, ps := bootPlay(t, 1, true)
	win := eng.Window.(*platform.HeadlessWindow)
	frames(eng, win, 10, 33*time.Millisecond)
	for n := 0; n < 2000 && (ps.cutActive() || ps.cam.Mode == input.CameraTrack); n++ {
		frames(eng, win, 1, 33*time.Millisecond) // the opening cut scene holds the controls
	}
	if ps.cutActive() {
		t.Fatal("the opening cut scene did not end")
	}
	if ps.scheme != input.SchemeK {
		t.Fatalf("scheme %v", ps.scheme)
	}
	h := liveHorse(t, ps)
	u, _ := ps.mp.ents.Units.Get(ps.recno)
	if !ps.mountInteract() || ps.mountOf(int(ps.recno)) == 0 {
		putU32(u.Raw[:], unitOffHorseSet, 1)
		if !ps.mountInteract() {
			t.Fatalf("mount refused (refused %d)", ps.mstats.Refused)
		}
	}
	if ps.mountOf(int(ps.recno)) != h.rec || !ps.ctlMounted {
		t.Fatal("not mounted")
	}
	key := func(a input.Action) platform.Key {
		for _, b := range ps.bindings.Get(ps.scheme, a) {
			if k, ok := input.KeyOf(input.Scancode(b.Code)); ok && b.Device == input.DeviceKeyboard {
				return k
			}
		}
		t.Fatalf("action %v has no key", a)
		return 0
	}
	hold := func(k platform.Key, n int, press bool) {
		for i := 0; i < n; i++ {
			snap := platform.InputSnapshot{Focused: true, KeysDown: map[platform.Key]bool{k: true}}
			if press && i == 0 {
				snap.KeysPressed = map[platform.Key]bool{k: true}
			}
			win.EnqueueInput(snap)
			eng.StepFrame(33 * time.Millisecond)
		}
	}
	frames(eng, win, 30, 33*time.Millisecond) // the mount animation ends
	h0 := ps.heading
	hold(key(input.ActTurnLeft), 20, false)
	turned := wrap180(ps.heading - h0)
	if turned < 20 || !ps.ride.moving {
		t.Fatalf("turn key on a horse: heading %v -> %v, moving %v", h0, ps.heading, ps.ride.moving)
	}
	frames(eng, win, 1, 33*time.Millisecond)
	hold(key(input.ActRangeToggle), 3, true)
	if ps.bow.phase != bowOff {
		t.Fatal("range mode must not start on a horse")
	}
	z := ps.pos[2]
	hold(key(input.ActJump), 3, false)
	frames(eng, win, 3, 33*time.Millisecond)
	if ps.jumpPhase || ps.pos[2] > z+1 {
		t.Fatalf("a mounted hero does not jump: phase %v z %v -> %v", ps.jumpPhase, z, ps.pos[2])
	}
	h1 := ps.heading
	hold(key(input.ActTurnLeft), 5, false)
	if wrap180(ps.heading-h1) <= 0 {
		t.Fatal("steering still runs after the refused keys")
	}
}

// The +0x213 == 1 branch of 0x43DAB0: no TURN_ANG steering in the air; once
// the body descends (ctl+0xA6 1 -> 2) the desired heading moves once by at
// most 30 degrees toward the camera-relative key heading.
func TestRideSteerAirborne(t *testing.T) {
	ps := rideKJWorld(t, input.SchemeK)
	left := kjKeys(input.ActTurnLeft)
	kjCall(ps, left, 33) // the horse starts moving
	ps.jumpPhase = true
	ps.body.VZ = 5
	kjCall(ps, left, 33)
	if ps.jump.steer != 1 || ps.rideCtl.want != 100 {
		t.Fatalf("rising: steer %d want %v", ps.jump.steer, ps.rideCtl.want)
	}
	ps.body.VZ = -5
	kjCall(ps, left, 33)
	if ps.jump.steer != 0 || !near(ps.rideCtl.want, 130, 1e-3) {
		t.Fatalf("descending: steer %d want %v", ps.jump.steer, ps.rideCtl.want)
	}
	kjCall(ps, left, 33)
	if !near(ps.rideCtl.want, 130, 1e-3) || !near(ps.rideCtl.c5, 130*degToRad32, 1e-5) {
		t.Fatalf("one steer per jump: want %v c5 %v", ps.rideCtl.want, ps.rideCtl.c5)
	}
}
