package engine

import (
	"math"
	"os"
	"testing"

	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

func TestLightningCameraAxes(t *testing.T) {
	c := lightningCamera(rendering.Pose{PivotX: 1, PivotY: 2, PivotZ: 3, HDirDeg: 0, VDirDeg: 0, Distance: 200})
	if c.Focus != ([3]float32{1, 2, 3}) || c.Dist != 200 {
		t.Fatalf("focus/dist %+v", c)
	}
	if math.Abs(float64(c.Fwd[0]-1)) > 1e-6 || math.Abs(float64(c.Right[1]+1)) > 1e-6 {
		t.Fatalf("heading 0: fwd %v right %v, want +X and -Y", c.Fwd, c.Right)
	}
}

func TestStepLightningNilSafe(t *testing.T) {
	ps := &playSession{}
	ps.stepLightning(33) // no lightning state, no session parts: no panic
	ps.lightning = newLightningRT(&resources.GameplayConfig{}, 0, 1, 1)
	ps.stepLightning(33)
}

// TestThunderSoundCodes: the three thunder samples resolve as SOUND codes in
// the shipped tables (0x492C40 plays them by name).
func TestThunderSoundCodes(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Skip(err)
	}
	std, err := resources.LoadSTDSet(fsys)
	if err != nil {
		t.Fatal(err)
	}
	for n := 1; n <= 3; n++ {
		if _, ok := std.SoundByCode(rendering.ThunderSound(n)); !ok {
			t.Errorf("%s not a sound code", rendering.ThunderSound(n))
		}
	}
}

// The video options apply live (0x74A700): a changed CONFIG brightness /
// contrast / gamma reaches the scene ramp on the next frame; an unchanged
// CONFIG gamma leaves a flash gamma in place.
func TestSceneRampFollowsConfig(t *testing.T) {
	lt := newLightningRT(&resources.GameplayConfig{}, 0, 1.44, 0.85)
	b, c, g := float32(0), float32(1.44), float32(0.85)
	lt.cfg = func() (float32, float32, float32) { return b, c, g }
	lt.flashGamma = true // the flash gamma reaches the ramp only with the video switch on [PORT]
	if r := lt.sceneRamp(); r.Contrast != 1.44 || r.Gamma != 0.85 || r.Off != [3]int32{20, 15, 7} {
		t.Fatalf("start ramp %+v", *r)
	}
	lt.l.Gamma = 2 // a flash swapped the gamma
	if r := lt.sceneRamp(); r.Gamma != 2 {
		t.Fatalf("flash gamma overridden: %v", r.Gamma)
	}
	b, c, g = -0.2, 1.1, 1.0 // the 0x45A010 defaults
	r := lt.sceneRamp()
	if r.Bright != -0.2 || r.Contrast != 1.1 || r.Gamma != 1 {
		t.Fatalf("options not applied: %+v", *r)
	}
	// The defaults give a near-identity table (within 10 of i at mid grey).
	if v := int(r.Entry(1, 128) >> 8); v < 118 || v > 138 {
		t.Fatalf("default ramp G(128) = %d", v)
	}
}

// 0x4E5FC0 l.67-80: 0x68A170 steps with the real frame time DAT_00A500B6,
// which is the game dt divided by the clock speed.
func TestWeatherRealFrameTime(t *testing.T) {
	var wo *worldObjects
	if wo.realMs(33) != 33 {
		t.Fatal("nil objects")
	}
	wo = &worldObjects{e: &Engine{Clock: &Clock{}}}
	wo.e.SetSpeed(1)
	if wo.realMs(33) != 33 {
		t.Fatal("speed 1")
	}
	wo.e.SetSpeed(2)
	if wo.realMs(34) != 17 {
		t.Fatalf("speed 2: %d", wo.realMs(34))
	}
}
