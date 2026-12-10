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

// portraitArmoured are the heroes whose portrait follows the armour level
// (1..3) of the main character's equipped ALENCON/LAHIRE/JEAN armour.
var portraitArmoured = map[string]string{
	"ALENCON": "ALENCON", "LAHIRE": "LAHIRE", "JEAN_DE_METZ": "METZ", "JEAN_DE_METZ_2": "METZ",
}

// PortraitFor returns the MESSAGE sprite for a unit-type name. armour is the
// armour level 1..3 of the speaking hero's set (anything else counts as 1).
// Joan of Arc has no entry: she gets no speaker sprite [S]. The tail default of
// the original is FLINF; unknown names return "" here instead so a speaker
// that is not a unit (narrator) draws nothing.
func PortraitFor(unitType string, armour int) string {
	name := strings.ToUpper(strings.TrimSpace(unitType))
	if base, ok := portraitArmoured[name]; ok {
		if armour < 1 || armour > 3 {
			armour = 1
		}
		return base + string(rune('0'+armour))
	}
	return portraitExact[name]
}
