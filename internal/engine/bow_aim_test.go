package engine

import (
	"math"
	"testing"

	"joanofarc/internal/input"
	"joanofarc/internal/rules"
)

// bowSession boots mission 1 with the FPS scheme and three arrows.
func bowSession(t *testing.T) *playSession {
	t.Helper()
	ps := bootPlayTest(t, BootOptions{FixedTick: true})
	settle(ps)
	ps.scheme, ps.sampler.Scheme = input.SchemeFPS, input.SchemeFPS
	ps.sampler.Sens = 0
	h := ps.heroCU()
	h.ranged = 10
	ps.mp.script.Side().Set(ammoKey(ps.recno), 3)
	return ps
}

func pressRange(ps *playSession) {
	var f input.Frame
	f.Pressed[input.ActRangeToggle] = true
	ps.heroBow(&f, false)
}

// step is one aim-mode frame: controls, movement, camera, sim clock.
func bowStep(ps *playSession, f *input.Frame, light bool, dt int) {
	ps.heroBow(f, light)
	ps.locomote(input.MoveIntent(f, ps.scheme), dt)
	ps.bowCamera()
	ps.cb.clock += uint32(dt)
}

// Entering: first person at the hero (slot 1, 0x42CB20), level, the hero
// hidden; leaving: the follow camera behind the aim heading (0x42B6E0 eases
// slot 0 to the hero heading at once), the hero shown.
func TestBowEnterLeaveCamera(t *testing.T) {
	t.Parallel()
	ps := bowSession(t)
	pressRange(ps)
	if ps.bow.phase != bowLoad || ps.cam.Mode != input.CameraAim || !ps.hero.hidden {
		t.Fatalf("enter: phase %d mode %v hidden %v", ps.bow.phase, ps.cam.Mode, ps.hero.hidden)
	}
	p := ps.cam.Pose
	e := ps.aimEye()
	if p.Dist != 0 || p.VDir != 0 || p.Z != ps.pos[2]+aimEyeHeight || p.X != e[0] || p.Y != e[1] {
		t.Fatalf("aim pose %+v eye %v pos %v", p, e, ps.pos)
	}
	if d := math.Hypot(float64(p.X-ps.pos[0]), float64(p.Y-ps.pos[1])); math.Abs(d-10) > 1e-3 {
		t.Fatalf("side offset %v", d)
	}
	if w := wrap180(p.HDir - ps.heading); math.Abs(float64(w)) > 1e-3 {
		t.Fatalf("aim yaw %v heading %v", p.HDir, ps.heading)
	}
	f := input.Frame{MouseDX: -500}
	bowStep(ps, &f, false, 33)
	pressRange(ps)
	if ps.bow.phase != bowOff || ps.cam.Mode != input.CameraFollow || ps.hero.hidden {
		t.Fatal("leave")
	}
	ps.cam.Update(&input.Frame{}, ps.pos, ps.heading, 33)
	if math.Abs(float64(wrap180(ps.cam.Pose.HDir-ps.heading))) > 1e-3 {
		t.Fatalf("yaw %v want the hero heading %v", ps.cam.Pose.HDir, ps.heading)
	}
}

// The mouse aims continuously (k = 0.072 deg per count at sens 0, no
// truncation): the hero turns with the aim, the same at 2 ms and 33 ms
// frames; the pitch is limited to AIM_HA (60 deg).
func TestBowMouseLookFrameLength(t *testing.T) {
	t.Parallel()
	run := func(dt int) (h, v float32) {
		ps := bowSession(t)
		pressRange(ps)
		h0 := ps.bow.aimH
		n := 330 / dt
		for i := 0; i < n; i++ {
			f := input.Frame{MouseDX: 330.0 / float32(n), MouseDY: 110.0 / float32(n)}
			bowStep(ps, &f, false, dt)
		}
		if math.Abs(float64(wrap180(ps.heading-ps.bow.aimH))) > 1e-3 {
			t.Fatalf("dt %d: hero %v aim %v", dt, ps.heading, ps.bow.aimH)
		}
		return wrap180(ps.bow.aimH - h0), ps.bow.aimV
	}
	h2, v2 := run(2)
	h33, v33 := run(33)
	if math.Abs(float64(h2+330*0.072)) > 1e-2 || math.Abs(float64(v2-110*0.072)) > 1e-2 {
		t.Fatalf("2 ms: dh %v dv %v", h2, v2)
	}
	if math.Abs(float64(h2-h33)) > 1e-2 || math.Abs(float64(v2-v33)) > 1e-2 {
		t.Fatalf("2 ms %v/%v vs 33 ms %v/%v", h2, v2, h33, v33)
	}
	ps := bowSession(t)
	pressRange(ps)
	for i := 0; i < 50; i++ {
		f := input.Frame{MouseDY: 200}
		bowStep(ps, &f, false, 33)
	}
	if ps.bow.aimV >= ps.cb.aim.HalfAngle {
		t.Fatalf("pitch %v not limited", ps.bow.aimV)
	}
}

// In range mode the strafe and run keys move the hero without turning him
// (0x5124B0 tasks); the camera stays first person on him.
func TestBowModeMoves(t *testing.T) {
	t.Parallel()
	ps := bowSession(t)
	pressRange(ps)
	start, h := ps.pos, ps.heading
	var f input.Frame
	f.Down[input.ActStrafeRight] = true
	for i := 0; i < 30; i++ {
		bowStep(ps, &f, false, 33)
	}
	moved := math.Hypot(float64(ps.pos[0]-start[0]), float64(ps.pos[1]-start[1]))
	if moved < 20 || ps.heading != h || ps.bow.phase == bowOff {
		t.Fatalf("strafe: moved %v heading %v -> %v phase %d", moved, h, ps.heading, ps.bow.phase)
	}
	if !ps.bow.manual || ps.bow.lock != 0 {
		t.Fatal("movement keys must switch to manual aim")
	}
	e := ps.aimEye()
	if ps.cam.Pose.X != e[0] || ps.cam.Pose.Y != e[1] {
		t.Fatal("aim camera did not follow")
	}
	f = input.Frame{}
	f.Down[input.ActMoveForward] = true
	p1 := ps.pos
	for i := 0; i < 30; i++ {
		bowStep(ps, &f, false, 33)
	}
	hr := float64(h) * math.Pi / 180
	along := float64(ps.pos[0]-p1[0])*math.Cos(hr) + float64(ps.pos[1]-p1[1])*math.Sin(hr)
	if along < 20 || ps.heading != h {
		t.Fatalf("forward: %v heading %v", along, ps.heading)
	}
}

// Draw -> ready after the draw time on the sim clock (same at 2 and 33 ms),
// the shot leaves along the camera ray, one arrow is spent, and the next draw
// starts after the release.
func TestBowDrawFireAmmo(t *testing.T) {
	t.Parallel()
	ready := func(dt int) (*playSession, int) {
		ps := bowSession(t)
		pressRange(ps)
		var f input.Frame
		for ms := 0; ms < 5000; ms += dt {
			if ps.bow.phase == bowReady {
				return ps, ms
			}
			bowStep(ps, &f, false, dt)
		}
		t.Fatalf("dt %d: never ready", dt)
		return nil, 0
	}
	ps, r2 := ready(2)
	_, r33 := ready(33)
	need := int(ps.drawMs(ps.heroCU()))
	if r2 < need || r33 < need || r2-need > 4 || r33-need > 66 { // seen one frame after the switch
		t.Fatalf("ready at %d / %d ms, draw %d", r2, r33, need)
	}
	ps.bow.aimH, ps.bow.aimV, ps.bow.lock, ps.bow.manual = 30, -5, 0, true
	before := ps.cb.Shots
	var f input.Frame
	bowStep(ps, &f, true, 33)
	if ps.bow.phase != bowShoot {
		t.Fatalf("fire: phase %d", ps.bow.phase)
	}
	// The arrow leaves once <= 650 ms of the release remain (0x7C7AB0).
	for i := 0; i < 100 && ps.cb.Shots == before; i++ {
		if left := int32(ps.bow.shootEnd - ps.cb.clock); left > int32(bowReleaseLeftMs)+33 {
			bowStep(ps, &f, false, 33)
			if ps.cb.Shots != before {
				t.Fatalf("arrow left with %d ms of the release to go", left)
			}
			continue
		}
		bowStep(ps, &f, false, 33)
	}
	if ps.cb.Shots != before+1 {
		t.Fatalf("shots %d", ps.cb.Shots)
	}
	if got := ps.mp.script.Side().Get(ammoKey(ps.recno)); got != 2 {
		t.Fatalf("ammo %d", got)
	}
	v := ps.cb.shots[len(ps.cb.shots)-1].pr.Velocity
	want := rules.AimRay(30, -5)
	l := float32(math.Sqrt(float64(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])))
	for k := range want {
		if math.Abs(float64(v[k]/l-want[k])) > 1e-3 {
			t.Fatalf("arrow dir %v want %v", v, want)
		}
	}
	// Fire needs 0x36: a second press during the release does nothing.
	if ps.bow.phase == bowShoot {
		bowStep(ps, &f, true, 33)
		if ps.cb.Shots != before+1 {
			t.Fatal("fired outside 0x36")
		}
	}
	for i := 0; i < 200 && ps.bow.phase != bowLoad; i++ {
		bowStep(ps, &f, false, 33)
	}
	if ps.bow.phase != bowLoad {
		t.Fatal("no redraw after the release")
	}
}

// The crosshair frame advances every ~100 ms the same at 2 and 33 ms; the
// model shows the lock and the ammo state.
func TestBowCrosshairFrames(t *testing.T) {
	t.Parallel()
	run := func(dt int) int {
		ps := bowSession(t)
		pressRange(ps)
		var f input.Frame
		for ms := 0; ms < 1155; ms += dt { // 11 steps of 101 ms at both lengths
			bowStep(ps, &f, false, dt)
		}
		m := ps.crosshair()
		if !m.Show || m.NoAmmo {
			t.Fatalf("model %+v", m)
		}
		return ps.bow.frame
	}
	if a, b := run(2), run(33); a != b || a != 12 {
		t.Fatalf("frame %d (2 ms) vs %d (33 ms)", a, b)
	}
	ps := bowSession(t)
	ps.mp.script.Side().Set(ammoKey(ps.recno), 0)
	pressRange(ps)
	if m := ps.crosshair(); !m.NoAmmo || ps.bow.phase != bowIdle {
		t.Fatalf("no ammo: %+v phase %d", m, ps.bow.phase)
	}
}
