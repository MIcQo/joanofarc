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
	if got := c.MeleeDamage(a, d, 1); got != 3 {
		t.Fatalf("dmg %d", got)
	}
	// Large action damage: (27+110)*100/100 = 137 -> A 164.4; D 1.2; core 82.2+81.6 = 163.8; *1.3 = 212
	a.ActionDamage = 100
	if got := c.MeleeDamage(a, d, 1); got != 212 {
		t.Fatalf("dmg %d", got)
	}
	// Main character combo 3 triples before side modifiers.
	a.IsMain, a.Combo, a.OnPlayerNation, a.ActionDamage = true, 3, false, 2
	if got := c.MeleeDamage(a, d, 1); got != 8 { // 2.688*3 = 8.06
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
	// power (4+100)*100/100 = 104; A = 124.8; D 0; core = 124.8 -> *0.75 = 93
	if got := c.RangedDamage(a, d, 1600, KindArrow, 1); got != 93 {
		t.Fatalf("ranged %d", got)
	}
	if !c.Blocked(0x2B, 70) || c.Blocked(0x2B, 71) || c.Blocked(0x1C, 0) {
		t.Fatal("block")
	}
	if !Invulnerable(10, 0x1C) || Invulnerable(10, 0x22) || Invulnerable(0, 0x1C) {
		t.Fatal("invuln")
	}
}
