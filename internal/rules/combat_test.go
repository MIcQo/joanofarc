package rules

import "testing"

var cc = CombatConsts{EgAtkMP: 40, EgAtkHP: 20, TFallF: 6000, VFallF: 3000, FFallR: 250,
	ArrFall: 25, FellDur: 2500, InvcDur: 6000, ChainPro: 200, MaxCom: 2000, DefFall: 0.2}

func TestEnergyAttackCostPercent(t *testing.T) {
	ep, hp := EnergyAttackCost(cc, 30, 60, 100)
	if ep != 12 || hp != 12 {
		t.Fatalf("got %d,%d want 12,12", ep, hp)
	}
	ep, _ = EnergyAttackCost(cc, 30, 60, 30)
	if ep != 3 { // 30*0.3 = 3.6 -> 3
		t.Fatalf("EP_CONSUME scaling: %d", ep)
	}
	if CanEnergyAttack(12, 12, 12, 12) || !CanEnergyAttack(12, 13, 12, 12) {
		t.Error("HP strictly greater")
	}
	if !ScriptCanEnergyAttack(true, 0, 0, 12, 12) || ScriptCanEnergyAttack(false, 12, 36, 12, 12) {
		t.Error("script gate")
	}
}

func TestRushCost(t *testing.T) {
	if RushCost(20, 50, true) != 10 || RushCost(20, 50, false) != 20 {
		t.Error("rush cost")
	}
}

func TestStability(t *testing.T) {
	if got := StabilityAfterMelee(cc, 100, 3000, 500); got != 100-3500/250 {
		t.Errorf("melee %d", got)
	}
	if StabilityAfterMelee(cc, 100, 5500, 500) != 0 || StabilityAfterMelee(cc, 100, 100, 3000) != 0 {
		t.Error("heavy hit -> 0")
	}
	if StabilityAfterArrow(cc, 20) != 0 || StabilityAfterArrow(cc, 60) != 35 {
		t.Error("arrow")
	}
	if StabilityRegen(cc, 10, true, 10) != 40 { // 10 + (2+1)*10
		t.Errorf("down regen %d", StabilityRegen(cc, 10, true, 10))
	}
	if StabilityRegen(cc, 10, false, 10) != 13 {
		t.Errorf("idle regen %d", StabilityRegen(cc, 10, false, 10))
	}
	if StabilityRegen(cc, 99, false, 0) != 100 {
		t.Error("clamp")
	}
}

func TestFellAndInvc(t *testing.T) {
	if FellLock(cc, func(n int) int { return 0 }) != 500 {
		t.Error("FELL_DUR/5 + rng")
	}
	if InvincibilityOnKnockdown(cc, 3, 0) != 0 || InvincibilityOnKnockdown(cc, 4, 0) != 6000 ||
		InvincibilityOnKnockdown(cc, 4, 9000) != 9000 {
		t.Error("INVC_DUR gate tier>=4")
	}
	if TickInvincibility(100, 500) != 0 {
		t.Error("tick")
	}
}

func TestChain(t *testing.T) {
	if !ChainAllowed(cc, 100, 1000, 1) || ChainAllowed(cc, 201, 1000, 1) || ChainAllowed(cc, 101, 1000, 2) {
		t.Error("chain window")
	}
	if NextCombo(127) != -128 {
		t.Error("no cap")
	}
}

func TestCommandPoints(t *testing.T) {
	p := CommandPoints{Max: 2000}
	p.AddXP(500, true, 0)
	p.AddXP(500, false, 0)
	p.AddXP(500, true, 4)
	if p.Cur != 500 {
		t.Fatalf("cur %d", p.Cur)
	}
	p.AddXP(5000, true, 0)
	if p.Cur != 2000 {
		t.Error("cap")
	}
	p.Cur = 0
	p.Refill()
	if p.Cur != 2000 {
		t.Error("refill")
	}
}

func TestShiftAndRange(t *testing.T) {
	for code, want := range map[int]int{1: 0x0E, 2: 0x0F, 3: 0x10, 4: 0x15} {
		if a, ok := ShiftAction(code); !ok || a != want {
			t.Errorf("shift %d", code)
		}
	}
	if _, ok := ShiftAction(5); ok {
		t.Error("5 invalid")
	}
	if UnitRange(8, 4) != 3200 || UnitRange(1, 2) != 1600 || UnitRange(7, 1) != 0 || UnitRange(5, 1) != 250 {
		t.Error("range table")
	}
}

func TestHitReactionAndThink(t *testing.T) {
	cases := map[float32]int{0: 0x23, 45: 0x23, -90: 0x27, 90: 0x28, 170: 0x26, -170: 0x26, -135: 0x27}
	for a, w := range cases {
		if HitReactionAction(a) != w {
			t.Errorf("angle %v", a)
		}
	}
	if ThinkDue(1, 0, 0, 100) || !ThinkDue(0, 10, 50, 100) || ThinkDue(0, 50, 50, 100) {
		t.Error("think cadence")
	}
	if !NativeAIType(15) || NativeAIType(16) || NativeAIType(0) {
		t.Error("native types")
	}
}
