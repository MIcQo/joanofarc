package rules

import "testing"

func TestFoldEnhancerBasesAndRules(t *testing.T) {
	// Empty: 100 for MORALE_DROP and EP_CONSUME, else 0.
	if FoldEnhancer(EnhMoraleDrop, nil, nil) != 100 || FoldEnhancer(EnhEPConsume, nil, nil) != 100 || FoldEnhancer(EnhStrength, nil, nil) != 0 {
		t.Fatal("bases")
	}
	// STR adds, WEAPON_DAMAGE compounds ((c+100)*v/100), DAMAGE_SUSTAINED diminishes.
	if got := FoldEnhancer(EnhStrength, []int{3}, []EnhRing{{ID: 1, Level: 1, Value: 4, Has: true}}); got != 7 {
		t.Errorf("add %d", got)
	}
	if got := FoldEnhancer(EnhWeaponDamage, []int{10, 10}, nil); got != 10+(10+100)*10/100 {
		t.Errorf("compound %d", got)
	}
	if got := FoldEnhancer(EnhDamageSustain, []int{50, 50}, nil); got != 75 {
		t.Errorf("diminishing %d", got)
	}
	// EP_CONSUME: integer c*v/100 in fold order.
	if got := FoldEnhancer(EnhEPConsume, []int{75, 75}, nil); got != 100*75/100*75/100 {
		t.Errorf("ep consume %d", got)
	}
	// MORALE_DROP: any non-zero value returns 0 at once; value 0 keeps 100.
	if FoldEnhancer(EnhMoraleDrop, []int{0}, nil) != 100 || FoldEnhancer(EnhMoraleDrop, []int{0, 5}, nil) != 0 {
		t.Error("morale drop")
	}
	// MORALE_BASE is a max.
	if FoldEnhancer(EnhMoraleBase, []int{20, 10}, nil) != 20 {
		t.Error("morale base")
	}
}

func TestFoldEnhancerRingDedupeAndGate(t *testing.T) {
	on := true
	gate := func() bool { return on }
	rings := []EnhRing{
		{ID: 5, Level: 1, Value: 10, Has: true},
		{ID: 5, Level: 3, Value: 30, Has: true}, // highest level of id 5 wins
		{ID: 6, Level: 2, Value: 4, Has: true, Gate: gate},
		{ID: 6, Level: 2, Value: 8, Has: true, Gate: gate}, // tie: the later index wins
		{ID: 7, Level: 1, Has: false},
	}
	if got := FoldEnhancer(EnhStrength, nil, rings); got != 30+8 {
		t.Fatalf("dedupe %d", got)
	}
	on = false // the requirement fails live: the ring switches off
	if got := FoldEnhancer(EnhStrength, nil, rings); got != 30 {
		t.Fatalf("gated off %d", got)
	}
}

func TestActionDamageFactorAndReduce(t *testing.T) {
	q := func(t int) int {
		return map[int]int{EnhAAttack: 40, EnhBAttack: 10, EnhRush: 20, EnhDown: 30, EnhJumpB: 50}[t]
	}
	cases := []struct {
		action int
		a      bool
		want   float32
	}{{0x1C, true, 1.4}, {0x1C, false, 1.1}, {0x49, true, 1.4}, {0x53, false, 1.2}, {0x22, false, 1.3}, {0x1D, false, 1.5}, {0x1E, false, 1}, {0x2B, false, 1}}
	for _, c := range cases {
		if got := ActionDamageFactor(c.action, c.a, q); got < c.want-0.001 || got > c.want+0.001 {
			t.Errorf("action %#x A=%v: %v want %v", c.action, c.a, got, c.want)
		}
	}
	if got := MeleeReduce(50, 20); got < 0.399 || got > 0.401 {
		t.Errorf("melee reduce %v", got)
	}
	if RangedReduce(25) != 0.75 {
		t.Error("ranged reduce")
	}
}

func TestTroopCapacity(t *testing.T) {
	if TroopCapacity(10, 0, false, 0) != 9 || TroopCapacity(60, 0, false, 0) != 17 {
		t.Error("plain")
	}
	if TroopCapacity(30, 50, true, 0) != 9+(45-20)/5 || TroopCapacity(10, 0, false, 15) != 15 || TroopCapacity(200, 0, false, 0) != 20 {
		t.Error("equipped / floor / cap")
	}
}
