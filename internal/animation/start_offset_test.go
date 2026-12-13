package animation

import "testing"

// A start offset holds the clip at its first frame until the start, then
// plays from 0; the result does not depend on the frame length (i65 8).
func TestAnimatorStartOffsetFrameIndependent(t *testing.T) {
	lib := testLibrary("lib", []string{"Bip01", "Bip01 Spine", "Bip01 R Hand"})
	rig := NewRig(lib.Skeleton, 3)
	idle, _ := lib.Clip("f_idle")
	run := func(dt, total int) *Animator {
		an := NewAnimator(rig)
		an.Play(lib, idle, PlayOptions{Loop: true, StartOffsetMs: 400, Action: 1})
		for t := 0; t < total; t += dt {
			an.Advance(min(dt, total-t))
		}
		return an
	}
	if a := run(2, 400); a.ElapsedMs() != 0 || a.Action() != 1 {
		t.Fatalf("during the offset elapsed = %d action = %d, want 0 / 1", a.ElapsedMs(), a.Action())
	}
	for _, total := range []int{401, 650, 1234} {
		a, b := run(2, total), run(33, total)
		if a.ElapsedMs() != total-400 || b.ElapsedMs() != total-400 {
			t.Fatalf("total %d: 2 ms %d, 33 ms %d, want %d", total, a.ElapsedMs(), b.ElapsedMs(), total-400)
		}
		if pa, pb := a.Pose()[2][0][3], b.Pose()[2][0][3]; !near(pa, pb, 1e-5) {
			t.Fatalf("total %d: pose 2 ms %v vs 33 ms %v", total, pa, pb)
		}
	}
	if NewAnimator(rig).Action() != -1 {
		t.Fatal("a fresh animator has no action")
	}
}
