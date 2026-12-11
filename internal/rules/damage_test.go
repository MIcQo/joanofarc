package rules

import "testing"

func dc() DamageConsts {
	return DamageConsts{StrDam: 3, DexDam: 1, DefRat: 0, AmrDef: 1, MorNor: 50, FAttack: 130, FDefend: 70,
		FallS: 800, FallE: 2400, DistP: 0.5, AmrExDef: 0.5, SieUDam: 1.5, BlockAng: 70}
}

func TestMeleeHandComputed(t *testing.T) {
	c := dc()
	// Joan: str 9, sword 10, action A damage 2: (27+110)*2/100 = 2.74.
	a := Fighter{Strength: 9, WeaponValue: 10, ActionDamage: 2, Morale: 70, OnPlayerNation: true}
	if p := c.MeleePower(a); p < 2.739 || p > 2.741 {
		t.Fatalf("power %v", p)
	}
	d := Fighter{Morale: 70, Armour: 1}
	// A = 2.74*1.2 = 3.288; D = 1.2*1 = 1.2; core = 1.644 + 1.044 = 2.688; *1.3 = 3.49 -> 3
	if got := c.MeleeDamage(a, d, 1, 0); got != 3 {
		t.Fatalf("dmg %d", got)
	}
	// Large action damage: (27+110)*100/100 = 137 -> A 164.4; D 1.2; core 82.2+81.6 = 163.8; *1.3 = 212
	a.ActionDamage = 100
	if got := c.MeleeDamage(a, d, 1, 0); got != 212 {
		t.Fatalf("dmg %d", got)
	}
	// Main character combo 3 triples before side modifiers.
	a.IsMain, a.Combo, a.OnPlayerNation, a.ActionDamage = true, 3, false, 2
	if got := c.MeleeDamage(a, d, 1, 0); got != 8 { // 2.688*3 = 8.06
		t.Fatalf("combo dmg %d", got)
	}
}

func TestRangedFallOffAndBlock(t *testing.T) {
	c := dc()
	if c.FallOff(500) != 1 || c.FallOff(2400) != 0.5 || c.FallOff(1600) != 0.75 {
		t.Fatal("falloff")
	}
	a := Fighter{Dexterity: 4, RangedValue: 100, Morale: 70}
	d := Fighter{Morale: 70, Armour: 0}
	// power (4+100)*100/100 = 104; A = 124.8 * 10/11 (0x510E40) = 113.45; D 0; *0.75 = 85
	if got := c.RangedDamage(a, d, 1600, KindArrow, 1, 0); got != 85 {
		t.Fatalf("ranged %d", got)
	}
	if !c.Blocked(0x2B, 70) || c.Blocked(0x2B, 71) || c.Blocked(0x1C, 0) {
		t.Fatal("block")
	}
	if !Invulnerable(10, 0x1C) || Invulnerable(10, 0x22) || Invulnerable(0, 0x1C) {
		t.Fatal("invuln")
	}
}

func TestPierceK1Guard(t *testing.T) {
	for _, tc := range []struct {
		ang    float32
		act    int
		rolled int
		want   int
	}{
		{0, 0x1C, 0, 0}, {45.9, 0x1C, 0, 0}, {-46, 0x1C, 0, 20}, {135.5, 0x1C, 0, 20},
		{-136, 0x1C, 0, 40}, {180, 0x1C, 0, 40}, {0, 0x22, 77, 77},
	} {
		if got := PierceFor(tc.ang, tc.act, tc.rolled); got != tc.want {
			t.Errorf("PierceFor(%v,%#x)=%d want %d", tc.ang, tc.act, got, tc.want)
		}
	}
	if MeleeK1(0x1C) != 10.0/11.0 || MeleeK1(0x49) != 10.0/11.0 || MeleeK1(0x46) != 1 {
		t.Error("MeleeK1")
	}
	c := dc()
	c.DefRat = 1
	a := Fighter{Strength: 10, WeaponValue: 40, ActionDamage: 100, Morale: 50, K1: 10.0 / 11.0}
	d := Fighter{Defense: 50, Morale: 50}
	none := c.MeleeDamage(a, d, 1, 0)
	back := c.MeleeDamage(a, d, 1, 40)
	if back <= none {
		t.Errorf("pierce must raise damage: %d vs %d", back, none)
	}
	a1 := a
	a1.K1 = 0
	if c.MeleeDamage(a1, d, 1, 0) <= none {
		t.Error("k1 10/11 must lower damage versus none")
	}
	for _, g := range []struct {
		act int
		ok  bool
	}{{0x2A, false}, {0x2B, true}, {0x2C, false}, {0x2D, true}} {
		if IsGuarding(g.act) != g.ok {
			t.Errorf("IsGuarding(%#x)", g.act)
		}
	}
	if !c.Blocked(0x2D, -70) || !c.Blocked(0x2B, 70) || c.Blocked(0x2B, 71) || c.Blocked(0x2C, 0) {
		t.Error("Blocked")
	}
}

func TestComboWindowKnockScale(t *testing.T) {
	if ComboPressAccepted(299, 300, 666) || !ComboPressAccepted(300, 300, 666) ||
		!ComboPressAccepted(665, 300, 666) || ComboPressAccepted(666, 300, 666) {
		t.Error("combo window is START <= dt < END")
	}
	if KnockScale(0x4E) != 2 || KnockScale(0x29) != 0.7 || KnockScale(0x40) != 1 {
		t.Error("KnockScale")
	}
	if !UntouchableAction(0x53) || !UntouchableAction(0x50) || UntouchableAction(0x22) {
		t.Error("UntouchableAction")
	}
}
