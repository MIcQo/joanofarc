package engine

import (
	"math"
	"testing"
	"time"

	"joanofarc/internal/input"
)

// The boom never leaves the eye below the terrain, never lengthens the
// distance, and the stage meshes stop it somewhere around the mission-1 start.
func TestCameraBoomRealStage(t *testing.T) {
	t.Parallel()
	ps := bootPlayTest(t, BootOptions{FixedTick: true, NoMissionScript: true})
	settle(ps)
	cw := &cameraWorld{ps: ps}
	t0 := time.Now()
	cw.build(ps.pv.objs.e)
	tris := 0
	for _, m := range cw.meshes {
		tris += len(m.tris)
	}
	t.Logf("meshes %d tris %d build %v", len(cw.meshes), tris, time.Since(t0))
	if len(cw.meshes) == 0 {
		t.Fatal("no stage meshes")
	}
	hits := 0
	for h := float32(0); h < 360; h += 15 {
		for _, v := range []float32{-20, 0, 11, 35} {
			want := input.Pose{X: ps.pos[0], Y: ps.pos[1], Z: ps.pos[2] + 50, HDir: h, VDir: v, Dist: 350}
			got := cw.resolve(want)
			if got.Dist > want.Dist+1e-3 {
				t.Fatalf("h %v v %v: boom grew %v", h, v, got.Dist)
			}
			if got != want {
				hits++
			}
			e := input.PoseEye(got)
			if g, ok := cw.ground(e[0], e[1]); ok && e[2] < g-1 {
				t.Fatalf("h %v v %v: eye %v below ground %v", h, v, e, g)
			}
		}
	}
	t.Logf("hits %d / %d", hits, 24*4)
	if hits == 0 {
		t.Fatal("the boom never hit anything at the mission start")
	}
}

// A wall right behind the pivot: the boom is cut at the wall, the pitch
// eases toward 25 deg and the pivot lifts by up to 30 (0x424010 world branch).
func TestBoomAdjustWorldWall(t *testing.T) {
	p := input.Pose{HDir: 0, VDir: 11, Dist: 187.5}
	vr := float64(11) * math.Pi / 180
	fwd := [3]float32{float32(math.Cos(vr)), 0, float32(-math.Sin(vr))}
	l := (p.Dist + boomPad) * 0.2 // hit at 20 % of the ray: horizontal ~37.8 < cos(0.4373)*100
	got := boomAdjust(p, fwd, l, [3]float32{1, 0, 0}, true)
	if math.Abs(float64(got.VDir)-boomWorldPitch*180/math.Pi) > 1e-3 || got.Z != boomWorldLift {
		t.Fatalf("close wall: pitch %v z %v", got.VDir, got.Z)
	}
	h := float64(l) * math.Cos(vr)
	m := math.Min(math.Abs(4/math.Cos(vr)), 187.5*0.5)
	want := h/math.Cos(boomWorldPitch) - m
	if math.Abs(float64(got.Dist)-want) > 1e-3 {
		t.Fatalf("dist %v want %v", got.Dist, want)
	}
	// A hit at the very end leaves pitch and pivot (t = 0).
	far := boomAdjust(p, fwd, p.Dist+boomPad-0.0001, [3]float32{1, 0, 0}, true)
	if math.Abs(float64(far.VDir-11)) > 0.05 || far.Z > 0.05 {
		t.Fatalf("far hit: pitch %v z %v", far.VDir, far.Z)
	}
}

// The FPS pitch floor: a mouse pitch-up whose eye would sink below the
// ground is reverted (0x431790), pitch-down always applies.
func TestCameraPitchFloor(t *testing.T) {
	c := input.NewCamera()
	c.ResetPose(true)
	c.Ground = func(x, y float32) (float32, bool) { return 0, true }
	hero := [3]float32{0, 0, 0}
	c.Update(&input.Frame{}, hero, 0, 33)
	for i := 0; i < 40; i++ {
		c.Update(&input.Frame{LookPitchDeg: -1}, hero, 0, 33)
	}
	e := input.PoseEye(c.Pose)
	if e[2] < 0 {
		t.Fatalf("eye %v below ground (pitch %v)", e, c.Pose.VDir)
	}
	if c.Pose.VDir > -15 { // 187.5*sin(15.5 deg) ~ 50: the floor is reached near -15
		t.Fatalf("pitch stopped early at %v", c.Pose.VDir)
	}
	before := c.Pose.VDir
	c.Update(&input.Frame{LookPitchDeg: 5}, hero, 0, 33)
	if c.Pose.VDir != before+5 {
		t.Fatalf("pitch down refused: %v -> %v", before, c.Pose.VDir)
	}
	// Without the hook the pitch reaches the -20 deg clamp.
	c2 := input.NewCamera()
	c2.ResetPose(true)
	for i := 0; i < 40; i++ {
		c2.Update(&input.Frame{LookPitchDeg: -1}, hero, 0, 33)
	}
	if c2.Pose.VDir != input.AimPitchMinDeg {
		t.Fatalf("clamp %v", c2.Pose.VDir)
	}
}

// Zoom snaps to 80..350 at any frame length.
func TestCameraZoomLimitsFrameLength(t *testing.T) {
	for _, dt := range []int{2, 33} {
		c := input.NewCamera()
		var f input.Frame
		f.Down[input.ActZoomOut] = true
		for ms := 0; ms < 2000; ms += dt {
			c.Update(&f, [3]float32{}, 0, dt)
		}
		if c.Pose.Dist != input.FollowMaxDist {
			t.Fatalf("dt %d: out %v", dt, c.Pose.Dist)
		}
		f = input.Frame{}
		f.Down[input.ActZoomIn] = true
		for ms := 0; ms < 2000; ms += dt {
			c.Update(&f, [3]float32{}, 0, dt)
		}
		if c.Pose.Dist != input.FollowMinDist {
			t.Fatalf("dt %d: in %v", dt, c.Pose.Dist)
		}
	}
}

// TestCameraBoomTranslucent: a CanTransparent object crossed by the boom ray
// does not stop it and is listed translucent; the next cast that misses it
// clears the mark (0x424010 / 0x4258F0).
func TestCameraBoomTranslucent(t *testing.T) {
	cw := &cameraWorld{ps: &playSession{}, built: true, translucent: make([]bool, 3)}
	wall := boomMesh{c: [3]float32{50, 0, 0}, r: 20, prop: 2, transp: true}
	a, b, c := [3]float32{50, -10, -10}, [3]float32{50, 10, -10}, [3]float32{50, 0, 10}
	e1, e2 := sub3f(b, a), sub3f(c, a)
	wall.tris = []boomTri{{a: a, e1: e1, e2: e2, n: [3]float32{-1, 0, 0}}}
	cw.meshes = []boomMesh{wall}
	if _, hit := cw.cast([3]float32{0, 0, 0}, [3]float32{100, 0, 0}); hit {
		t.Fatal("translucent object stopped the boom")
	}
	if !cw.translucent[2] {
		t.Fatal("crossed object not translucent")
	}
	cw.cast([3]float32{0, 50, 0}, [3]float32{100, 50, 0})
	if cw.translucent[2] {
		t.Fatal("mark not cleared")
	}
}
