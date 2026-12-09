package entities

import "testing"

func TestRequirementBelowOver(t *testing.T) {
	s := UnitStats{HP: 30, MaxHP: 60, EP: 10, MaxEP: 30, Strength: 20}
	below := Requirement{Type: ReqTypeHP, V: 50, Flag: ReqBelow} // HP <= 30
	over := Requirement{Type: ReqTypeStrength, V: 21, Flag: ReqOver}
	if !below.RequirementMet(s, 1, 1) {
		t.Error("BELOW at equality must be active")
	}
	if over.RequirementMet(s, 1, 1) {
		t.Error("OVER 21 with STR 20 must be inactive")
	}
	if RequirementsMet([]Requirement{below, over}, s, 1, 1) {
		t.Error("all entries must pass")
	}
	inc := Requirement{Type: ReqTypeStrength, V: 10, I: 5, Flag: ReqOver}
	if !inc.RequirementMet(s, 3, 1) { // thr 20
		t.Error("thr = V+(lvl-min)*I")
	}
}

func TestCarriedEnhancerSelection(t *testing.T) {
	s := UnitStats{}
	in := []CarriedEnhancer{
		{TypeID: 1, Level: 1, Index: 0},
		{TypeID: 1, Level: 2, Index: 1},
		{TypeID: 2, Level: 1, Index: 2},
		{TypeID: 2, Level: 1, Index: 3},
	}
	got := SelectCarriedEnhancers(in, s)
	if len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Fatalf("got %v", got)
	}
}

func TestSetMorale(t *testing.T) {
	if SetMorale(50, 30, true, 0, 0) != 50 {
		t.Error("drop==0 returns unchanged")
	}
	if SetMorale(50, 30, true, 1, 20) != 50 {
		t.Error("floor < morale: unchanged")
	}
	if SetMorale(50, 30, true, 1, 60) != 60 {
		t.Error("new < floor: morale = floor")
	}
	if SetMorale(50, 130, true, 0, 0) != 100 || SetMorale(50, -5, false, 0, 0) != 0 {
		t.Error("clamp 0..100")
	}
}

func TestPotionHandlers(t *testing.T) {
	if !PotionHasHandler(PotionRed) || !PotionHasHandler(PotionBlue) || !PotionHasHandler(PotionAll) ||
		PotionHasHandler(PotionGreen) || PotionHasHandler(PotionYellow) {
		t.Error("only 0x15/0x17/0x19 have handlers")
	}
}

func TestMoraleDropCombine(t *testing.T) {
	if CombineEnhancerBonuses(nil)[EffectMoraleDrop] != 100 {
		t.Error("starts at 100")
	}
	if CombineEnhancerBonuses([]EnhancerBonus{{Effect: EffectMoraleDrop, Value: 5}})[EffectMoraleDrop] != 0 {
		t.Error("non-zero value zeroes MORALE_DROP")
	}
}

func TestUnitOffsetCorrections(t *testing.T) {
	if UnitOffTier != 0x104 || UnitOffHPMirror != 0x139 || UnitOffStability != 0x1CB {
		t.Error("offsets")
	}
}

func TestGryphonRingInert(t *testing.T) {
	drop := CombineMoraleDrop([]int{0}) // RG_GRYPHON AdditionalEffectValue 0
	if drop != 100 {
		t.Fatalf("ring value 0 must leave 100, got %d", drop)
	}
	if got := SetMorale(50, 10, true, drop, 0); got == 50 && drop == 0 {
		t.Fatal("unexpected block")
	}
	if CombineMoraleDrop([]int{0, 5}) != 0 || CombineMoraleDrop(nil) != 100 {
		t.Error("non-zero source blocks")
	}
}

func TestCutSceneFlag(t *testing.T) {
	var u Unit
	if u.CanProcessInCutScene() {
		t.Fatal("default 0")
	}
	u.SetCanProcessInCutScene(true)
	if !u.CanProcessInCutScene() || u.Raw[0x2E] != 1 {
		t.Fatal("flag at +0x2E")
	}
}
