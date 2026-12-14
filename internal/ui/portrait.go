package ui

import "strings"

// Speaker portrait rule of the dialog manager (0x639B40) [C: i9 Q5]: the
// MESSAGE-table sprite is picked from the speaker's unit-type name (the unit
// resource name, compared case-insensitively).

// portraitExact maps unit-type names with a fixed portrait.
var portraitExact = map[string]string{
	"ORLEAN": "BASTARD", "FLAVY": "FLAVY", "BEGLEY": "FLAVY", "BEDFORD": "BEDFORD",
	"ARTHUR_DE_RICHEMONT": "RICHEMON", "CHARLIE7": "CHARLES", "DUNOIS": "FHINFCAP", "DLLLIER": "FHINFCAP",
	"LORD_SCALES": "SCALES", "JOHN_FASTOLF": "FASTOLF", "LORD_TALBOT": "TALBOT", "WILLIAM_GLASDALE": "GLASDALE",
	"PRIEST_01": "C_PRIEST", "POTION_SHOPKEEPER": "SHOPPE", "POTION_SHOPKEEPER_2": "SHOPPE",
	"WEAPON_SHOPKEEPER": "BLACKSM", "WEAPON_SHOPKEEPER_2": "BLACKSM", "WILLIAM_DE_LA_POLE": "WILLIAM",
	"ALEXANDER": "ALEXDLP", "JOHN_DE_LA_POLE": "JOHNDLP", "MATTHEWGOUGH": "GOUGH", "MARTINGOUGH": "GOUGH",
	"PERRINET": "GRESSART", "PHILIP_THE_GOOD": "phillp", "WANDOMME": "WANDOMME", "HUDLEG": "WANDOMME",
	"CITIZEN_01": "CITI1", "CITIZEN_01_2": "CITI1", "PRISONER_01": "CITI1", "COUNCIL_01": "CITI1",
	"CITIZEN_02B": "CITI1A", "CITIZEN_02A": "CITI2B", "CITIZEN_03": "CITI3A", "CITIZEN_04A": "CITI4", "CITIZEN_04B": "CITI4B",
	"CITIZEN_02B_2": "CITI1A", "CITIZEN_02A_2": "CITI2B", "CITIZEN_03_2": "CITI3A", "CITIZEN_04A_2": "CITI4", "CITIZEN_04B_2": "CITI4B",
	"ENGLISH_POLEMAN_CAPTAIN": "EPOLECAP", "ENGLISH_LIGHT_INFANTRY_CAPTAIN": "ELINFCAP",
	"ENGLISH_LIGHT_INFANTRY": "ELINF", "ENGLISH_SPY": "ELINF", "ENGLISH_HEAVY_INFANTRY_CAPTAIN": "EHINFCAP",
	"ENGLISH_MACEMAN_CAPTAIN": "EMACECAP", "ENGLISH_MACEMAN": "EMACE",
	"ENGLISH_ARCHER_CAPTAIN": "EARCCAP", "ENGLISH_EX_ARCHER_CAPTAIN": "EARCCAP",
	"BUR_LIGHTINFANTRY": "BLINF", "BUR_LIGHTINFANTRY_CAPTAIN": "BLINFC", "BUR_ARCHER_CAPTAIN": "BLINFC",
	"FRENCH_ARCHER_CAPTAIN": "F_ARCCAP", "FRENCH_CROSSBOW_MAN_CAPTAIN": "FCROSSC", "FRENCH_HEAVY_INFANTRY_CAPTAIN": "FHINFCAP",
	"FRENCH_LIGHT_INFANTRY_CAPTAIN": "FLINFCAP", "FRENCH_POLEMAN_CAPTAIN": "FPOLECAP", "FRENCH_ARCHER": "F_ARCH",
	"FRENCH_CROSSBOW_MAN": "FCROSS", "FRENCH_HEAVY_INFANTRY": "FHINF", "FRENCH_LIGHT_INFANTRY": "FLINF",
	"FRENCH_POLEMAN": "FPOLE", "FRENCH_MACEMAN_CAPTAIN": "FMACECAP", "FRENCH_MACEMAN": "FMACE",
	"MER_LIGHT_INFANTRY": "mltinf", "MER_LIGHT_INFANTRY_CAPTAIN": "mltinfc", "MER_POLEMAN": "mpole", "MER_POLEMAN_CAPTAIN": "mpolecap",
}

// portraitArmoured are the heroes whose portrait follows their own armour:
// 0x639B40 finds the hero unit (0x5270B0 type by name, 0x51FD50 highest
// recno of that type; JEAN_DE_METZ_2 looks up JEAN_DE_METZ) and compares its
// armour item code (+0x15F -> item +0x10) with <armour>_ARMOR_LV1..3.
var portraitArmoured = map[string]struct{ hero, base, armour string }{
	"ALENCON":        {"ALENCON", "ALENCON", "ALENCON"},
	"LAHIRE":         {"LAHIRE", "LAHIRE", "LAHIRE"},
	"JEAN_DE_METZ":   {"JEAN_DE_METZ", "METZ", "JEAN"},
	"JEAN_DE_METZ_2": {"JEAN_DE_METZ", "METZ", "JEAN"},
}

// HeroArmour returns the armour item code of the hero unit of a type
// (0x51FD50); found is false when no unit of that type exists.
type HeroArmour func(heroType string) (item string, found bool)

// PortraitFor returns the MESSAGE sprite for a speaker unit-type name
// (0x639B40, case-insensitive): "" for an empty code; the armoured heroes give
// <NAME>1 when the hero unit is missing, <NAME>1..3 by the armour item code,
// and "" (the zeroed record buffer) when the code is none of the three; the
// fixed pairs; every other code, JOAN_OF_ARC included, gives FLINF.
func PortraitFor(unitType string, armour HeroArmour) string {
	name := strings.ToUpper(strings.TrimSpace(unitType))
	if name == "" {
		return ""
	}
	if h, ok := portraitArmoured[name]; ok {
		code, found := "", false
		if armour != nil {
			code, found = armour(h.hero)
		}
		if !found {
			return h.base + "1"
		}
		for lv := 1; lv <= 3; lv++ {
			if strings.EqualFold(strings.TrimSpace(code), h.armour+"_ARMOR_LV"+string(rune('0'+lv))) {
				return h.base + string(rune('0'+lv))
			}
		}
		return ""
	}
	if p, ok := portraitExact[name]; ok {
		return p
	}
	return "FLINF"
}
