package engine

import (
	"testing"

	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
)

// i33 1.4, dis 0x50808B: arrows take DL = fold * DL / 100 (integer), with no
// fallback for a fold of 0.
func TestArrowDistanceLimit(t *testing.T) {
	for _, c := range []struct{ fold, want int }{{20, 600}, {125, 3750}, {0, 0}, {80, 2400}, {116, 3480}} {
		if got := ArrowDistanceLimit(3000, c.fold); got != c.want {
			t.Fatalf("fold %d: %d want %d", c.fold, got, c.want)
		}
	}
	// 0x497E10(0x10): start 0, c += (c+100)*v/100; LONGBOW (80) plus a
	// Bkstar ring (20) folds to 80 + 180*20/100 = 116 -> DL 3480.
	fold := rules.FoldEnhancer(rules.EnhRange, []int{80}, []rules.EnhRing{{ID: 1, Level: 1, Value: 20, Has: true}})
	if fold != 116 || ArrowDistanceLimit(3000, fold) != 3480 {
		t.Fatalf("longbow + gem fold %d", fold)
	}
	// A plain bow with the gem: 20 -> 600; a plain bow alone: 0 -> 0.
	if f := rules.FoldEnhancer(rules.EnhRange, nil, []rules.EnhRing{{ID: 1, Level: 1, Value: 20, Has: true}}); ArrowDistanceLimit(3000, f) != 600 {
		t.Fatalf("plain bow + gem fold %d", f)
	}
}

// i43 [S+]: the sweep 0x4913C0 measures from item obj+0x56, written once at
// launch and never updated in flight, so DL never removes an arrow. A DL 0
// arrow flies until TL, whatever the tick length.
func TestArrowDLNeverRemoves(t *testing.T) {
	prm := resources.ProjectileParams{TL: 7000, DL: 0, M: 1, GL: 0}
	run := func(dt int32) (float32, int32) {
		pr := physics.NewProjectile("ARW", prm, [3]float32{0, 0, 20}, physics.Launch{Velocity: [3]float32{20, 0, 0}})
		for !pr.Removed {
			pr.Step(dt, nil)
		}
		return pr.Pos[0], pr.AgeMs
	}
	xa, ta := run(2)
	xb, tb := run(33)
	if ta < 7000 || tb < 7000 || tb > 7000+33+1 || xa < 1000 {
		t.Fatalf("removed early: 2 ms at %d ms (x %v), 33 ms at %d ms (x %v)", ta, xa, tb, xb)
	}
}

// A hero with a plain BOW (no effect 0x10: fold 0, so DL 0) shoots an arrow
// that flies until a hit or TL; an AI unit keeps the plain DL [H port gap].
func TestArrowDLLive(t *testing.T) {
	t.Parallel()
	eng, _ := uiEngine(t)
	ps := eng.preview.play
	cb := ps.cb
	hero := cb.get(int(ps.recno))
	eq := cb.equipment(hero)
	if eq == nil {
		t.Skip("hero has no equipment")
	}
	eq.Raw[0], eq.Raw[1] = 1, 0 // weapon-set kind 1, no range effect (plain bow)
	cb.launchArrow(hero, [3]float32{0, 0, 0})
	pr := cb.shots[len(cb.shots)-1].pr
	if pr.Params.DL != 0 {
		t.Fatalf("hero arrow DL %d, want 0", pr.Params.DL)
	}
	for _, dt := range []int32{2, 33} {
		q := *pr
		for q.AgeMs < int32(q.Params.TL) {
			q.Step(dt, nil)
			if q.Removed {
				t.Fatalf("dt %d: DL 0 arrow removed at %d ms, before TL", dt, q.AgeMs)
			}
		}
		for i := 0; i < 40 && !q.Removed; i++ {
			q.Step(dt, nil)
		}
		if !q.Removed {
			t.Fatalf("dt %d: arrow not removed after TL", dt)
		}
	}
}
