package animation

import (
	"math"
	"testing"
)

// TestReachBoundsEveryPose: in both evaluation modes, no bone of any sampled
// pose (including cross-fades and pinned-root clips) lies farther from the
// model origin than Animator.Reach.
func TestReachBoundsEveryPose(t *testing.T) {
	for _, parent := range []bool{false, true} {
		lib := testLibrary("lib", []string{"Bip01", "Bip01 Spine", "Bip01 R Hand"})
		if parent {
			lib.EnableParentSpace()
		} else {
			lib.computeReach()
		}
		if _, ok := lib.Reach(); !ok {
			t.Fatal("no reach")
		}
		rig := NewRig(lib.Skeleton, 3)
		an := NewAnimator(rig)
		idle, _ := lib.Clip("f_idle")
		swing, _ := lib.Clip("f_swing")
		check := func(when string) {
			r, s, ok := an.Reach()
			if !ok {
				t.Fatalf("%s: no reach", when)
			}
			for b, m := range an.Pose() {
				d := math.Sqrt(float64(m[0][3]*m[0][3] + m[1][3]*m[1][3] + m[2][3]*m[2][3]))
				if float32(d) > r {
					t.Fatalf("parent=%v %s: bone %d at %v > reach %v", parent, when, b, d, r)
				}
			}
			if s < 1 {
				t.Fatalf("%s: scale %v", when, s)
			}
		}
		check("rest")
		an.Play(lib, swing, PlayOptions{Loop: true, PinRoot: true})
		for i := 0; i < 40; i++ {
			an.Advance(33)
			check("swing")
		}
		an.Play(lib, idle, PlayOptions{Loop: true, BlendMs: 200})
		for i := 0; i < 10; i++ {
			check("blend")
			an.Advance(33)
		}
	}
}

// TestBoneLookupNoAlloc: the per-frame attachment lookups do not allocate.
func TestBoneLookupNoAlloc(t *testing.T) {
	sk := NewSkeletonFromNames([]string{"Bip01", "Bip01 R Hand"}, []int{-1, 0})
	if n := testing.AllocsPerRun(100, func() {
		if i, ok := sk.BoneIndex(" bip01 R Hand "); !ok || i != 1 {
			t.Fatal("lookup")
		}
	}); n != 0 {
		t.Fatalf("%v allocs", n)
	}
}
