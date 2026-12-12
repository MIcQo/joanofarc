package animation

import (
	"math"
	"testing"
)

func rbRotZ(deg float64, tx, ty, tz float32) Affine {
	c, s := float32(math.Cos(deg*math.Pi/180)), float32(math.Sin(deg*math.Pi/180))
	return Affine{{c, -s, 0, tx}, {s, c, 0, ty}, {0, 0, 1, tz}}
}

func affClose(a, b Affine, eps float64) bool {
	for i := 0; i < 3; i++ {
		for j := 0; j < 4; j++ {
			if math.Abs(float64(a[i][j]-b[i][j])) > eps {
				return false
			}
		}
	}
	return true
}

func TestQuatRoundTrip(t *testing.T) {
	for _, deg := range []float64{0, 30, 90, 179, 200, -120} {
		a := rbRotZ(deg, 1, 2, 3)
		m := d3dFromAffine(&a)
		k := keyFromMatrix(0, &m)
		km := keyMatrix(&k)
		if got := km.affine(); !affClose(got, a, 1e-5) {
			t.Fatalf("%v deg: %v != %v", deg, got, a)
		}
	}
	// A rotation about X with trace <= 0 (the max-diagonal branch).
	c, s := float32(math.Cos(3)), float32(math.Sin(3))
	a := Affine{{1, 0, 0, 0}, {0, c, -s, 0}, {0, s, c, 0}}
	m := d3dFromAffine(&a)
	k := keyFromMatrix(0, &m)
	km := keyMatrix(&k)
	if got := km.affine(); !affClose(got, a, 1e-5) {
		t.Fatalf("x rot: %v != %v", got, a)
	}
}

func testRebaseLib() *Library {
	// Bone 0 root, bone 1 child of 0. Model-space keys at 0 and 100 ms.
	lib := &Library{
		Skeleton: NewSkeletonFromNames([]string{"root", "child"}, []int{-1, 0}),
		Tracks: []Track{
			{Times: []float32{0, 100}, Keys: []Affine{rbRotZ(0, 0, 0, 0), rbRotZ(90, 10, 0, 0)}},
			{Times: []float32{0, 50, 100}, Keys: []Affine{rbRotZ(0, 5, 0, 0), rbRotZ(45, 7, 3, 0), rbRotZ(90, 10, 5, 0)}},
		},
	}
	return lib
}

// TestRebaseRoundTrip: composing the parent-space keys reproduces the file's
// model-space keys exactly at the parent key times (scale-free keys).
func TestRebaseRoundTrip(t *testing.T) {
	lib := testRebaseLib()
	lib.EnableParentSpace()
	out := make([]Affine, 2)
	for _, tm := range []float32{0, 100} {
		lib.SampleModel(tm, out)
		for b := range out {
			if want := lib.Tracks[b].Sample(tm); !affClose(out[b], want, 1e-4) {
				t.Fatalf("t=%v bone %d: %v != %v", tm, b, out[b], want)
			}
		}
	}
	// The child key at 50 ms is re-based against the slerped parent pose, so
	// it also round-trips.
	lib.SampleModel(50, out)
	if want := lib.Tracks[1].Keys[1]; !affClose(out[1], want, 1e-4) {
		t.Fatalf("t=50 child: %v != %v", out[1], want)
	}
	// Between keys the root is a slerp, not a component lerp: at 50 ms the
	// root is a pure 45 degree rotation (unit length rows).
	r := out[0]
	if l := math.Hypot(float64(r[0][0]), float64(r[1][0])); math.Abs(l-1) > 1e-5 {
		t.Fatalf("root row length %v", l)
	}
}

func TestRebaseParentCursorThresholds(t *testing.T) {
	parent := []QuatKey{{T: 0, Q: [4]float32{0, 0, 0, 1}}, {T: 1000, Q: [4]float32{0, 0, 0, 1}, P: [3]float32{100, 0, 0}}}
	// Child key at f = 0.0005 (<= 0.001): the lower parent key is used.
	child := []QuatKey{{T: 0.5, Q: [4]float32{0, 0, 0, 1}, P: [3]float32{50, 0, 0}}}
	rebaseBone(child, parent)
	if child[0].P[0] != 50 {
		t.Fatalf("lower: %v", child[0].P)
	}
	// f = 0.9995 (>= 0.999): the upper key.
	child = []QuatKey{{T: 999.5, Q: [4]float32{0, 0, 0, 1}, P: [3]float32{50, 0, 0}}}
	rebaseBone(child, parent)
	if child[0].P[0] != -50 {
		t.Fatalf("upper: %v", child[0].P)
	}
	// Same parent key times (NaN fraction): the lower key.
	same := []QuatKey{{T: 5, Q: [4]float32{0, 0, 0, 1}}, {T: 5, Q: [4]float32{0, 0, 0, 1}, P: [3]float32{100, 0, 0}}}
	child = []QuatKey{{T: 5, Q: [4]float32{0, 0, 0, 1}, P: [3]float32{50, 0, 0}}}
	rebaseBone(child, same)
	if child[0].P[0] != 50 {
		t.Fatalf("nan: %v", child[0].P)
	}
}

func TestRigUsesParentSpace(t *testing.T) {
	lib := testRebaseLib()
	lib.indexClips()
	lib.EnableParentSpace()
	rig := NewRig(lib.Skeleton, 2)
	pose := make([]Affine, 2)
	rig.SampleClip(lib, Clip{StartMs: 0, EndMs: 100}, 100, pose)
	if !affClose(pose[1], lib.Tracks[1].Keys[2], 1e-4) {
		t.Fatalf("rig pose %v", pose[1])
	}
}
