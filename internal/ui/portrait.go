package ui

import "strings"

// Speaker portrait rule of the dialog manager (0x639B40) [C: i9 Q5]: the
// MESSAGE-table sprite is picked from the speaker's unit-type name (the unit
// resource name, compared case-insensitively).

// portraitExact maps unit-type names with a fixed portrait.
var portraitExact = map[string]string{
	// Port additions for the shipped MESSAGE sprites omitted by the speaker chain.
	"ENGLISH_POLEMAN": "EPOLE", "MERCENARY_POLEMAN": "MPOLE", "MERCENARY_POLEMAN_CAPTAIN": "MPOLECAP",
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

// Attention pop-up portraits (record ctor 0x4AA3C0, called by 0x4AD710 with
// the text and the speaker). The speaker is a DISPLAY name here, compared
// case-insensitively (0x7C07B0), not a unit-type name as in 0x639B40.

// AttentionTMess is the speaker name of the plain "TMESS" pop-up.
const AttentionTMess = "TMESS"

// attentionExact are the fixed display-name pairs of 0x4AA3C0, in lower case.
var attentionExact = map[string]string{
	"pierre ossier": "CITI3A", "renaud encrier": "CITI3A", "renier chanevacier": "CITI3A", "eudes masuier": "CITI3A",
	"capellarius": "CITI1", "the bastard of orléans": "BASTARD", "the bastard of orl\xe9ans": "BASTARD", "guillaume de flavy": "FLAVY",
	"french archer captain": "F_ARCCAP", "french crossbowman captain": "FCROSSC",
	"french heavy infantry captain": "FHINFCAP", "french poleman captain": "FPOLECAP",
	"sir william glasdale": "GLASDALE", "d'illiers": "FHINFCAP", "dunois": "FHINFCAP",
	"arthur de richemont": "RICHEMON", "regent bedford": "Bedford", "lord talbot": "TALBOT",
	"william de la pole": "WILLIAM", "alexander de la pole": "ALEXDLP", "john de la pole": "JOHNDLP",
	"marcel parcheminier": "F_ARCCAP", "radulfus bradcroft": "EHINFCAP", "jacobus sprode": "EHINFCAP",
	"nicholas weston": "ELINFCAP", "triston walsoken": "EMACECAP", "tower guard": "F_ARCCAP",
	"female citizen": "CITI4", "renier balancier": "flinfcap", "charles vii": "CHARLES",
	"reiner mille": "EARCCAP", "luxembourg": "LUX", "wandomme": "WANDOMME", "hudleg": "WANDOMME",
	"matthewgough": "GOUGH", "perrinet": "GRESSART",
}

// attentionHeroes are the speakers whose portrait follows the hero unit's
// armour: the unit type looked up (0x5270B0), the sprite base and the armour
// item prefix (<armour>_ARMOR_LV1..3).
var attentionHeroes = map[string]struct{ hero, base, armour string }{
	"duke of alencon": {"ALENCON", "ALENCON", "ALENCON"},
	"la hire":         {"LaHire", "LAHIRE", "LAHIRE"},
	"jean de metz":    {"JEAN_DE_METZ", "METZ", "JEAN"},
}

// AttentionPortrait is the MESSAGE sprite 0x4AA3C0 stores at +0x2E for a
// speaker: "M0000" without one, "TMESS" for TMESS; the three heroes give
// CITI1 when no unit of their type exists (0x51FD50), else <base>1..3 by
// the armour item code, and "" (the zeroed record) when the code is none of
// the three; the fixed pairs; any other name CITI1.
func AttentionPortrait(speaker string, armour HeroArmour) string {
	if speaker == "" {
		return "M0000"
	}
	name := asciiLower(speaker) // 0x7C07B0 folds A..Z only
	if name == "tmess" {
		return AttentionTMess
	}
	if h, ok := attentionHeroes[name]; ok {
		code, found := "", false
		if armour != nil {
			code, found = armour(h.hero)
		}
		if !found {
			return "CITI1"
		}
		for lv := 1; lv <= 3; lv++ {
			if strings.EqualFold(code, h.armour+"_ARMOR_LV"+string(rune('0'+lv))) {
				return h.base + string(rune('0'+lv))
			}
		}
		return ""
	}
	if p, ok := attentionExact[name]; ok {
		return p
	}
	return "CITI1"
}

// AttentionText is the pop-up text of 0x4AA3C0: the text alone without a
// speaker or for TMESS, else "_" + speaker + ":_ " + text (0x9CF774 "_",
// 0x9D4718 ":_ ").
func AttentionText(speaker, text string) string {
	if speaker == "" || strings.EqualFold(speaker, AttentionTMess) {
		return text
	}
	return "_" + speaker + ":_ " + text
}

// asciiLower lowers A..Z and leaves every other byte alone.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// attentionUnitExact are the fixed unit-type pairs of the record ctor
// 0x4AB330 (the attention pop-up raised for a unit, 0x4AD9A0) [C: dq
// 0x4AB330 l.67-644, read in full]. The chain is not the dialog chain of
// 0x639B40: it has LUXEMBOURG, spells MER_POLEMAN_CAPTIAN (so the unit type
// MER_POLEMAN_CAPTAIN falls to the default) and has no MARTINGOUGH, HUDLEG,
// FRENCH_MACEMAN or FRENCH_MACEMAN_CAPTAIN.
var attentionUnitExact = map[string]string{
	"ORLEAN": "BASTARD", "FLAVY": "FLAVY", "BEGLEY": "FLAVY", "BEDFORD": "BEDFORD",
	"ENGLISH_POLEMAN_CAPTAIN": "EPOLECAP", "ENGLISH_LIGHT_INFANTRY_CAPTAIN": "ELINFCAP",
	"ENGLISH_HEAVY_INFANTRY_CAPTAIN": "EHINFCAP", "ENGLISH_MACEMAN_CAPTAIN": "EMACECAP",
	"ENGLISH_LIGHT_INFANTRY": "ELINF", "ENGLISH_SPY": "ELINF", "BUR_LIGHTINFANTRY": "BLINF",
	"BUR_LIGHTINFANTRY_CAPTAIN": "BLINFC", "BUR_ARCHER_CAPTAIN": "BLINFC", "FRENCH_ARCHER_CAPTAIN": "F_ARCCAP",
	"FRENCH_CROSSBOW_MAN_CAPTAIN": "FCROSSC", "FRENCH_HEAVY_INFANTRY_CAPTAIN": "FHINFCAP", "DUNOIS": "FHINFCAP",
	"DLLLIER": "FHINFCAP", "FRENCH_LIGHT_INFANTRY_CAPTAIN": "FLINFCAP", "FRENCH_POLEMAN_CAPTAIN": "FPOLECAP",
	"FRENCH_ARCHER": "F_ARCH", "FRENCH_CROSSBOW_MAN": "FCROSS", "FRENCH_HEAVY_INFANTRY": "FHINF",
	"FRENCH_LIGHT_INFANTRY": "FLINF", "FRENCH_POLEMAN": "FPOLE", "WILLIAM_GLASDALE": "GLASDALE",
	"ARTHUR_DE_RICHEMONT": "RICHEMON", "LORD_SCALES": "SCALES", "JOHN_FASTOLF": "FASTOLF", "ENGLISH_MACEMAN": "EMACE",
	"LORD_TALBOT": "TALBOT", "PRIEST_01": "C_PRIEST", "POTION_SHOPKEEPER": "SHOPPE", "POTION_SHOPKEEPER_2": "SHOPPE",
	"WEAPON_SHOPKEEPER": "BLACKSM", "WEAPON_SHOPKEEPER_2": "BLACKSM", "WILLIAM_DE_LA_POLE": "WILLIAM",
	"ALEXANDER": "ALEXDLP", "JOHN_DE_LA_POLE": "JOHNDLP", "LUXEMBOURG": "LUX", "MATTHEWGOUGH": "GOUGH",
	"PERRINET": "GRESSART", "PHILIP_THE_GOOD": "phillp", "WANDOMME": "WANDOMME", "CITIZEN_01": "CITI1",
	"CITIZEN_01_2": "CITI1", "CITIZEN_02B": "CITI1A", "CITIZEN_02B_2": "CITI1A", "CITIZEN_02A": "CITI2B",
	"CITIZEN_02A_2": "CITI2B", "CITIZEN_03": "CITI3A", "CITIZEN_03_2": "CITI3A", "CITIZEN_04A": "CITI4",
	"CITIZEN_04A_2": "CITI4", "CITIZEN_04B": "CITI4B", "CITIZEN_04B_2": "CITI4B", "CHARLIE7": "CHARLES",
	"PRISONER_01": "CITI1", "COUNCIL_01": "CITI1", "ENGLISH_ARCHER_CAPTAIN": "EARCCAP",
	"ENGLISH_EX_ARCHER_CAPTAIN": "EARCCAP", "MER_POLEMAN": "MPOLE", "MER_POLEMAN_CAPTIAN": "MPOLECAP",
	"MER_LIGHT_INFANTRY_CAPTAIN": "MLTINFC", "MER_LIGHT_INFANTRY": "MLTINF",
}

// AttentionUnitPortrait is the MESSAGE sprite 0x4AB330 stores at +0x2E for
// the unit argument of attention_call_message_2 (0x65CF40 -> 0x4AD9A0):
// "M0000" for an invalid unit (0x428B70 != 0); else by the unit-type name
// (type +4, compared case-insensitively): the armoured heroes as in
// PortraitFor (<NAME>1 when no unit of the hero type exists, 1..3 by its
// armour item code, "" for none of the three), the fixed pairs, and FLINF
// for every other type.
func AttentionUnitPortrait(unitType string, valid bool, armour HeroArmour) string {
	if !valid {
		return "M0000"
	}
	name := strings.ToUpper(unitType)
	if h, ok := portraitArmoured[name]; ok {
		code, found := "", false
		if armour != nil {
			code, found = armour(h.hero)
		}
		if !found {
			return h.base + "1"
		}
		for lv := 1; lv <= 3; lv++ {
			if strings.EqualFold(code, h.armour+"_ARMOR_LV"+string(rune('0'+lv))) {
				return h.base + string(rune('0'+lv))
			}
		}
		return ""
	}
	if p, ok := attentionUnitExact[name]; ok {
		return p
	}
	return "FLINF"
}

// AttentionUnitText is the pop-up text of 0x4AB330: "_" + the unit's name
// (+0x3D) + ":_ " + text for a valid unit, the text alone otherwise.
func AttentionUnitText(unitName, text string, valid bool) string {
	if !valid {
		return text
	}
	return "_" + unitName + ":_ " + text
}
