package rules

import "testing"

var unitAINames = []string{"HUMAN_LIGHT_GENERAL", "PIG", "HUMAN_ARCHER", "HUMAN_LIGHT_INFANTRY", "HUMAN_HEAVY_GENERAL",
	"HUMAN_CANNON", "HUMAN_HORSE", "ARCHER_GEN", "HUMAN_HEAVY_INFANTRY", "CAMP_HORSE", "CITIZEN", "SPECIAL_GENERAL",
	"HUMAN_TREBUCHET", "ARCHER_EX_GEN", "AUTOBOW", "HUMAN_ARCHER_EX", "BATTERRAM", "CART"}

func TestAIIDByName(t *testing.T) {
	want := map[string]int{"HUMAN_LIGHT_INFANTRY": 1, "human_light_general": 2, "SPECIAL_GENERAL": 3,
		"HUMAN_HEAVY_INFANTRY": 4, "HUMAN_HEAVY_GENERAL": 5, "HUMAN_ARCHER": 6, "HUMAN_ARCHER_EX": 6,
		"ARCHER_GEN": 7, "ARCHER_EX_GEN": 7, "HUMAN_CANNON": 8, "AUTOBOW": 9, "BATTERRAM": 10, "CAMP_HORSE": 11,
		"CART": 12, "CITIZEN": 13, "HUMAN_TREBUCHET": 14, "PIG": 15, "HUMAN_HORSE": 0, "": 0}
	for n, id := range want {
		if AIIDByName(n) != id {
			t.Errorf("%s -> %d want %d", n, AIIDByName(n), id)
		}
	}
	// row number is NOT the id: row 12 is SPECIAL_GENERAL -> 3
	if AIDispatchID(unitAINames, 12) != 3 || AIDispatchID(unitAINames, 7) != 0 || AIDispatchID(unitAINames, 0) != 0 ||
		AIDispatchID(unitAINames, 19) != 0 || AIDispatchID(unitAINames, 16) != 6 || AIDispatchID(unitAINames, 14) != 7 {
		t.Error("dispatch by name, not row")
	}
}

func TestAIRowAndDuration(t *testing.T) {
	if AIRow(unitAINames, "special_general.scr") != 12 || AIRow(unitAINames, "NONE") != 0 ||
		AIRow(unitAINames, "citizen") != 0 || AIRow(unitAINames, "nothing.scr") != 0 {
		t.Error("AIRow")
	}
	for s, v := range map[string]int{"250": 250, " 1000": 1000, "8000abc": 8000, "x": 0, "-5": -5} {
		if ParseScriptDuration(s) != v {
			t.Errorf("%q", s)
		}
	}
}

func TestAttackSeed(t *testing.T) {
	cases := []struct{ rank, class, want int }{
		{RankGeneral, 1, 90}, {RankKing, 5, 90}, {RankInfantry, ClassArcher, 30},
		{RankArcher, ClassCrossbow, 30}, {RankInfantry, 1, 50}, {RankCaptain, 2, 50},
	}
	for _, c := range cases {
		if AttackReseed(c.rank, c.class) != c.want {
			t.Errorf("%+v", c)
		}
	}
	if AtkChance(30, 1.0) != 30 || AtkChance(90, 0.5) != 45 || KnockdownAtkSeed(50) != 100 || ForcedAtkSeed != 200 {
		t.Error("atk chance")
	}
	if FleeHasNativeCode {
		t.Error("FLEE has no native code")
	}
}

func TestHeroActionCost(t *testing.T) {
	// Joan's B/RUSH rows cost ENERGY_PT 5; epConsume scaling only with equipment
	if HeroActionCost(5, 50, true) != 2 || HeroActionCost(5, 50, false) != 5 {
		t.Error("cost")
	}
	if !HeroCanPay(5, 5) || HeroCanPay(6, 5) {
		t.Error("non-strict")
	}
	if CanRush(5, 5, 5) { // RUSH start also needs row ENERGY_PT < EP strictly
		t.Error("strict rush gate")
	}
	if !EnergyAttackFree(true) {
		t.Error("AI hostile to hero pays nothing")
	}
}
