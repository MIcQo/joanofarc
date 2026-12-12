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
	ps.stepLightning() // no lightning state, no session parts: no panic
	ps.lightning = newLightningRT(&resources.GameplayConfig{}, 1)
	ps.stepLightning()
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
