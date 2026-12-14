package input

import (
	"math"
	"testing"
)

func keysFrame(fwd, back, left, right, walk bool) *Frame {
	f := &Frame{}
	f.Down[ActMoveForward], f.Down[ActMoveBack] = fwd, back
	f.Down[ActStrafeLeft], f.Down[ActStrafeRight] = left, right
	f.Down[ActWalk] = walk
	return f
}

// 0x430480 mounted branch: the free camera uses the 0x431570 / 0x431680
// tables; the horse-locked camera (+0x74 != 0) rebuilds the angle (D 0, A
// 180, mouse x sign, W 270, S 90) and swaps left and right in the code.
func TestMountedFPSKeysTable(t *testing.T) {
	for _, c := range []struct {
		fwd, back, left, right bool
		dx                     float32
		lock                   bool
		a                      float32
		g                      int
	}{
		{true, false, false, false, 0, false, 90, 0x25},
		{false, true, false, false, 0, false, 270, 0x14},
		{false, false, true, false, 0, false, 180, 0x1C},
		{false, false, false, true, 0, false, 360, 0x22},
		{true, false, true, false, 5, false, 135, 0x0A},
		{false, false, false, false, 5, false, -1, 0},
		{false, false, false, true, -3, true, 0, 0x1C},
		{false, false, true, false, 3, true, 180, 0x22},
		{true, false, false, false, 2, true, 0, 0x25},
		{true, false, false, false, -2, true, 180, 0x25},
		{true, false, false, false, 0, true, 270, 0x25},
		{false, true, false, false, 0, true, 90, 0x14},
		{true, false, true, false, 0, true, 180, 0x0B},
		{false, true, false, true, 0, true, 0, 0x0C},
		{false, false, false, false, 0, true, -1, 0},
	} {
		k := MountedFPSKeys(keysFrame(c.fwd, c.back, c.left, c.right, false), c.lock, c.dx)
		moving := c.fwd || c.back || c.left || c.right
		if k.Angle != c.a || k.Code != c.g || k.Moving != moving {
			t.Errorf("%+v: got a %v g %#x moving %v", c, k.Angle, k.Code, k.Moving)
		}
	}
}

// 0x43D7A0 in scheme 3: back codes give H_BACK, the rest runs; with the walk
// key the walk cap applies and pure strafe issues nothing.
func TestRideMoveCodes(t *testing.T) {
	for _, c := range []struct {
		g       int
		walk    bool
		fwd     int
		walkCap bool
	}{
		{0, false, 0, false}, {0x25, false, 1, false}, {0x1C, false, 1, false}, {0x22, false, 1, false},
		{0x14, false, -1, false}, {0x0C, false, -1, false}, {0x0D, true, -1, false},
		{0x25, true, 1, true}, {0x0A, true, 1, true}, {0x1C, true, 0, false}, {0x22, true, 0, false},
	} {
		if f, w := RideMove(c.g, c.walk); f != c.fwd || w != c.walkCap {
			t.Errorf("g %#x walk %v: %d %v", c.g, c.walk, f, w)
		}
	}
}

// 0x43DAB0 scheme 3 (i64 B1): the horse-locked turn on a standing horse
// moves toward 0x42FE30(camera, a) by TURN_ANG and stops 15 degrees from
// ctl+0xC9; on a moving horse the free camera targets H + a - 90 / 270 and a
// = 270 does not turn.
func TestSteerFPS(t *testing.T) {
	// Standing horse, lock on, mouse right (a = 0): T = cam - 90.
	h := float32(100)
	for i := 0; i < 10; i++ {
		n, ok, cam := SteerFPS(RideSteer{Heading: h, CamHDir: h, Angle: 0, HorseIdle: true, LockEq1: true, LockNZ: true, C9: 100})
		if !ok || cam != 0 {
			t.Fatal("lock turn wrote nothing")
		}
		h = n
	}
	if h != 85 {
		t.Fatalf("lock turn ends at %v, want C9 - 15 = 85", h)
	}
	// Left (a = 180) is limited at C9 + 15.
	h = 100
	for i := 0; i < 10; i++ {
		h, _, _ = SteerFPS(RideSteer{Heading: h, CamHDir: h, Angle: 180, HorseIdle: true, LockEq1: true, LockNZ: true, C9: 100})
	}
	if h != 115 {
		t.Fatalf("lock turn left ends at %v, want 115", h)
	}
	// Standing horse: a movement key, the free camera or no angle turn nothing.
	for _, s := range []RideSteer{
		{Heading: 100, CamHDir: 100, Angle: 0, HorseIdle: true, LockEq1: true, LockNZ: true, Moving: true},
		{Heading: 100, CamHDir: 100, Angle: 180, HorseIdle: true, Moving: true},
		{Heading: 100, CamHDir: 100, Angle: -1, HorseIdle: true, LockEq1: true, LockNZ: true},
	} {
		if n, ok, _ := SteerFPS(s); ok || n != 100 {
			t.Errorf("%+v turned to %v", s, n)
		}
	}
	// Moving horse, free camera: A (180) turns left 6, D (360 -> 0) right 6,
	// W (90) keeps the heading, S (270) returns; the camera term is +-6 deg.
	for _, c := range []struct {
		a, want, cam float32
		ok           bool
	}{{180, 106, 6, true}, {360, 94, -6, true}, {135, 106, 6, true}, {90, 100, 0, true}, {270, 100, 0, false}, {315, 106, 6, true}} {
		n, ok, cam := SteerFPS(RideSteer{Heading: 100, CamHDir: 40, Angle: c.a, Moving: true})
		if ok != c.ok || math.Abs(float64(n-c.want)) > 1e-4 || math.Abs(float64(cam-c.cam)) > 1e-4 {
			t.Errorf("a %v: heading %v ok %v cam %v, want %v %v %v", c.a, n, ok, cam, c.want, c.ok, c.cam)
		}
	}
	// Moving horse, lock: camera-relative target, W (270) returns.
	if n, ok, _ := SteerFPS(RideSteer{Heading: 100, CamHDir: 100, Angle: 0, Moving: true, LockEq1: true, LockNZ: true}); !ok || n != 94 {
		t.Fatalf("lock moving D: %v", n)
	}
	if _, ok, _ := SteerFPS(RideSteer{Heading: 100, CamHDir: 100, Angle: 270, Moving: true, LockEq1: true, LockNZ: true}); ok {
		t.Fatal("lock moving W turned")
	}
}

// 0x43F000: yaw = ftol(dx*k), pitch = ftol(dy*k/2), k = s'*0.005*dt.
func TestMountedLookDeg(t *testing.T) {
	yaw, pitch := MountedLookDeg(40, 40, 0, false, 33) // k = 0.1485
	if yaw != 5 || pitch != 2 {
		t.Fatalf("yaw %d pitch %d", yaw, pitch)
	}
	yaw, pitch = MountedLookDeg(-40, 40, 0, true, 33)
	if yaw != -5 || pitch != -2 {
		t.Fatalf("truncation toward zero / invert: %d %d", yaw, pitch)
	}
	if yaw, _ = MountedLookDeg(6, 0, 0, false, 2); yaw != 0 {
		t.Fatalf("slow motion is discarded: %d", yaw)
	}
}

// 0x43F000 camera: the lock pins the yaw to the horse; the free camera is
// re-pinned at +-(+0x76) from the horse once the mouse pushes past it, at
// any frame length; 0x4384E0 clears the offset and a returning centre.
func TestMountedLookCameraLimitAndLock(t *testing.T) {
	c := NewCamera()
	c.YawOffset = 30
	c.MountedLook(7, 0, 0, true, 90, [3]float32{}, 0)
	if c.YawOffset != 0 {
		t.Fatalf("lock: offset %v", c.YawOffset)
	}
	pin := func(dt int, dx float32) float32 {
		c := NewCamera()
		for ms := 0; ms < 990; ms += dt {
			yaw, _ := MountedLookDeg(dx, 0, 0, false, dt)
			c.MountedLook(yaw, 0, 0, false, 60, [3]float32{}, 0)
		}
		return c.YawOffset
	}
	if r2, r33 := pin(2, 900), pin(33, 900); r2 != -60 || r33 != -60 {
		t.Fatalf("right push pinned at %v (2 ms) / %v (33 ms), want -60", r2, r33)
	}
	if l2, l33 := pin(2, -900), pin(33, -900); l2 != 60 || l33 != 60 {
		t.Fatalf("left push pinned at %v / %v, want 60", l2, l33)
	}
	// Within the limit the offset follows the yaw.
	c = NewCamera()
	c.MountedLook(10, 0, 0, false, 60, [3]float32{}, 0)
	if c.YawOffset != -10 {
		t.Fatalf("free yaw: %v", c.YawOffset)
	}
	// Pitch within [-20, 35].
	c.MountedLook(0, 50, 1, false, 60, [3]float32{}, 0)
	if p := c.basePitch() + c.pitchAdj; p != AimPitchMaxDeg {
		t.Fatalf("pitch %v", p)
	}
	c.YawOffset, c.centre = 12, centreReturning
	c.LockToHero()
	if c.YawOffset != 0 || c.CentreState() != centreFree {
		t.Fatal("0x4384E0 lock")
	}
}
