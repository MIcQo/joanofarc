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

// An exact DL of 0 removes the arrow on the first sweep after it moved; a
// hand-built DL of 0 without ExactDL stays unlimited.
func TestArrowExactDLZeroSwept(t *testing.T) {
	prm := resources.ProjectileParams{TL: 7000, DL: 0, M: 1, GL: 0}
	from := [3]float32{0, 0, 20}
	mk := func(exact bool) *physics.Projectile {
		pr := physics.NewProjectile("ARW", prm, from, physics.Launch{Velocity: [3]float32{20, 0, 0}})
		pr.ExactDL = exact
		return pr
	}
	ground := func(x, y float32) (float32, bool) { return -1000, true }
	a, b := mk(true), mk(false)
	if a.Swept() {
		t.Fatal("swept before it moved")
	}
	a.Step(33, ground)
	a.Step(33, ground)
	b.Step(33, ground)
	b.Step(33, ground)
	if !a.Removed {
		t.Fatal("exact DL 0 arrow survived the sweep")
	}
	if b.Removed {
		t.Fatal("unlimited arrow removed")
	}
}

// A DL-0 arrow flies one sweep period whatever the tick length.
func TestArrowExactDLFrameIndependent(t *testing.T) {
	prm := resources.ProjectileParams{TL: 7000, DL: 0, M: 1, GL: 0}
	ground := func(x, y float32) (float32, bool) { return -1000, true }
	run := func(dt int32) float32 {
		pr := physics.NewProjectile("ARW", prm, [3]float32{0, 0, 20}, physics.Launch{Velocity: [3]float32{20, 0, 0}})
		pr.ExactDL = true
		var flown float32
		for i := 0; i < 10 && !pr.Removed; i++ {
			from, to := pr.Step(dt, ground)
			flown += to[0] - from[0]
		}
		return flown
	}
	a, b := run(2), run(33)
	if a <= 0 || a != b {
		t.Fatalf("2 ms flew %v, 33 ms flew %v", a, b)
	}
}

// Live path: a spawned AI unit (empty equipment header) keeps the plain DL
// [H port gap]; a hero with populated equipment and no range effect gets the
// exact DL 0.
func TestArrowDLLive(t *testing.T) {
	eng, _ := uiEngine(t)
	ps := eng.preview.play
	cb := ps.cb
	var ai *cunit
	for _, r := range cb.order {
		if cu := cb.units[r]; cu != nil && !cu.hero {
			ai = cu
			break
		}
	}
	if ai == nil {
		t.Skip("no AI unit")
	}
	cb.launchArrow(ai, [3]float32{0, 0, 0})
	if sh := cb.shots[len(cb.shots)-1]; sh.pr.ExactDL || sh.pr.Params.DL != cb.arw.DL {
		t.Fatalf("AI arrow DL %d exact %v", sh.pr.Params.DL, sh.pr.ExactDL)
	}
	hero := cb.get(int(ps.recno))
	eq := cb.equipment(hero)
	if eq == nil {
		t.Skip("hero has no equipment")
	}
	eq.Raw[0], eq.Raw[1] = 1, 0 // weapon-set kind 1, no range effect
	cb.launchArrow(hero, [3]float32{0, 0, 0})
	if sh := cb.shots[len(cb.shots)-1]; !sh.pr.ExactDL || sh.pr.Params.DL != 0 {
		t.Fatalf("hero arrow DL %d exact %v", sh.pr.Params.DL, sh.pr.ExactDL)
	}
}
