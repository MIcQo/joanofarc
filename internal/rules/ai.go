package rules

import "strings"

// AI id mapping, think-interval keys and attack-chance helpers recovered in
// docs/ghidra/h3-ai.md (sections 0, 1, 4 and 8). Pure functions.

// FleeHasNativeCode is false: task 5 (FLEE) has no native code in any AI type
// handler (h3 section 2); fleeing exists only in scripts.
const FleeHasNativeCode = false

var aiIDByName = map[string]int{
	"human_light_infantry": 1, "human_light_general": 2, "special_general": 3,
	"human_heavy_infantry": 4, "human_heavy_general": 5,
	"human_archer": 6, "human_archer_ex": 6,
	"archer_gen": 7, "archer_ex_gen": 7,
	"human_cannon": 8, "autobow": 9, "batterram": 10, "camp_horse": 11,
	"cart": 12, "citizen": 13, "human_trebuchet": 14, "pig": 15,
}

// AIIDByName maps a unitAI.res entry name (case-insensitive, 0x546520) to the
// native handler id 1..15; anything else (HUMAN_HORSE...) is 0 [C h3 §0].
// This is NOT the unitAI.res row number.
func AIIDByName(name string) int { return aiIDByName[strings.ToLower(name)] }

// AIRow returns the 1-based unitAI.res row whose name equals the ScriptFile
// value with its ".ext" stripped (case-insensitive); 0 for "NONE", a name
// without '.', or no match [C h3 §1, type +0x125].
func AIRow(unitAINames []string, scriptFile string) int {
	if strings.EqualFold(scriptFile, "NONE") {
		return 0
	}
	i := strings.LastIndexByte(scriptFile, '.')
	if i < 0 {
		return 0
	}
	base := scriptFile[:i]
	for n, nm := range unitAINames {
		if strings.EqualFold(nm, base) {
			return n + 1
		}
	}
	return 0
}

// AIDispatchID is the dispatcher id for a 1-based row (0 when row is 0 or out
// of range).
func AIDispatchID(unitAINames []string, row int) int {
	if row < 1 || row > len(unitAINames) {
		return 0
	}
	return AIIDByName(unitAINames[row-1])
}

// ParseScriptDuration mirrors C atoi on the ScriptDuration value (type
// +0x121, ms): optional whitespace and sign, then leading digits.
func ParseScriptDuration(s string) int {
	s = strings.TrimLeft(s, " \t")
	neg := false
	if s != "" && (s[0] == '-' || s[0] == '+') {
		neg = s[0] == '-'
		s = s[1:]
	}
	n := 0
	for i := 0; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
		n = n*10 + int(s[i]-'0')
	}
	if neg {
		return -n
	}
	return n
}

// Ranking tiers (type +0x149) and unit classes (type +2) used by the reseed.
const (
	RankInfantry = 0
	RankArcher   = 1
	RankCavalry  = 2
	RankCaptain  = 3
	RankGeneral  = 4
	RankKing     = 5

	ClassCitizen  = 0
	ClassArcher   = 5
	ClassCrossbow = 6
	ClassSiege    = 8
)

// AttackReseed is 0x511E70: the value written to unit +0x2DF after an attack
// decision: 90 for ranking GENERAL/KING, 30 for class ARCHER/CROSSBOW_MAN,
// else 50.
func AttackReseed(ranking, class int) int {
	switch {
	case ranking == RankGeneral || ranking == RankKing:
		return 90
	case class == ClassArcher || class == ClassCrossbow:
		return 30
	}
	return 50
}

// AtkChance is 0x511F80: ftol(+0x2DF * difficultyMul).
func AtkChance(seed int, difficultyMul float32) int { return int(float32(seed) * difficultyMul) }

// KnockdownAtkSeed doubles the AI attack chance when knock-down starts.
func KnockdownAtkSeed(seed int) int { return seed << 1 }

// ForcedAtkSeed is the value the generals' "enemy winding up" branch writes.
const ForcedAtkSeed = 200

// HeroActionCost is the EP charged by the player controllers for heavy "B"
// attacks and RUSH: ENERGY_PT scaled by epConsume/100 (integer) when the unit
// has an equipment object [C h3 §4]. AI units hostile to the hero pay nothing.
func HeroActionCost(energyPt, epConsume int, hasEquip bool) int {
	return RushCost(energyPt, epConsume, hasEquip)
}

// HeroCanPay is the non-strict affordability check (cost <= EP).
func HeroCanPay(cost, ep int) bool { return cost <= ep }
