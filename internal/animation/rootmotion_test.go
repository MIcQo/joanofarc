package animation

import (
	"math"
	"testing"
)

// The root travels 100 units along x over the clip; RootDelta pieces add up
// at any step length and PinRoot removes the travel from every bone.
func TestRootMotionPinAndDelta(t *testing.T) {
	names := []string{"Bip01", "Bip01 Spine", "Bip01 R Hand"}
	lib := &Library{Name: "rm", Skeleton: NewSkeletonFromNames(names, []int{-1, 0, 1})}
	for b := range names {
		x1 := float32(0)
		if b < 2 { // root and spine travel together (model-space keys)
			x1 = 100
		}
		lib.Tracks = append(lib.Tracks, Track{Times: []float32{0, 1000}, Keys: []Affine{translate(0, 0, float32(b)), translate(x1, 10, float32(b))}})
	}
	lib.Clips = []Clip{{Name: "f_move", StartMs: 0, EndMs: 1000}}
	lib.indexClips()
	clip, _ := lib.Clip("f_move")
	rig := NewRig(lib.Skeleton, 3)

	total := func(dt int) (x, y float32) {
		a := NewAnimator(rig)
		a.Play(lib, clip, PlayOptions{PinRoot: true})
		for a.ElapsedMs() < 1000 {
			prev := a.ElapsedMs()
			a.Advance(dt)
			dx, dy := a.RootDelta(prev, a.ElapsedMs())
			x, y = x+dx, y+dy
		}
		return
	}
	x33, y33 := total(33)
	x2, y2 := total(2)
	if math.Abs(float64(x33-100)) > 1e-2 || math.Abs(float64(y33-10)) > 1e-3 || math.Abs(float64(x2-x33)) > 1e-2 || math.Abs(float64(y2-y33)) > 1e-3 {
		t.Fatalf("33 ms (%v,%v) vs 2 ms (%v,%v), want (100,10)", x33, y33, x2, y2)
	}

	a := NewAnimator(rig)
	a.Play(lib, clip, PlayOptions{PinRoot: true})
	a.Advance(1000)
	p := a.Pose()
	if p[0][0][3] != 0 || p[1][0][3] != 0 || p[0][1][3] != 0 || p[2][0][3] != -100 {
		t.Fatalf("pinned pose x/y: root %v spine %v hand %v", p[0], p[1], p[2])
	}
	if p[0][2][3] != 0 || p[1][2][3] != 1 { // z is kept
		t.Fatalf("z changed: %v %v", p[0], p[1])
	}
	b := NewAnimator(rig)
	b.Play(lib, clip, PlayOptions{})
	b.Advance(1000)
	if b.Pose()[0][0][3] != 100 || b.Pinned() {
		t.Fatal("unpinned clip must keep its root travel")
	}
}
