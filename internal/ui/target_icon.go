package ui

import "strings"

// targetIcons is the unit-type code -> TUI sprite table of 0x703880 (the
// target panel icon of 0x6F9B60), in the original's compare order (_stricmp,
// first match wins), transcribed from the decompile [C]. The later
// MER_POLEMAN / MER_LIGHT_INFANTRY rows of the original are unreachable
// shadows of the earlier ones and are not repeated. GOLD_CART and GOLD_CART5
// share "CART". A code that matches nothing returns "" (the icon is skipped).
var targetIcons = map[string]string{
	// unit.res also ships the full names for the MER polemen.
	"MERCENARY_POLEMAN": "MPOLE", "MERCENARY_POLEMAN_CAPTAIN": "MPOLECAP",
	"ALEXANDER": "ALEXDLP", "BATTERRAM": "Batter", "BOMBARD": "bombard", "CANNON": "canon",
	"CROSSBOW": "CROSSBOW", "AUTOBOW": "CROSSBOW", "BEGLEY": "BEGLEY", "AUTOBOW2": "CROSSBOW",
	"TREBUCHET": "TRE", "FAUCONNEAU": "FAU", "SIEGE_TOWER": "SIEGE",
	"GOLD_CART": "CART", "GOLD_CART5": "CART",
	"MER_POLEMAN": "MPOLE", "MER_POLEMAN_CAPTAIN": "MPOLECAP",
	"MER_ARCHER": "M_ARC", "MER_EX_ARCHER": "M_ARC",
	"MER_ARCHER_CAPTAIN": "M_ARCC", "MER_EX_ARCHER_CAPTAIN": "M_ARCC",
	"MER_LIGHT_INFANTRY": "mltinf", "MER_LIGHT_INFANTRY_CAPTAIN": "mltinfc",
	"LORD_TALBOT": "TALBOT",
	"BUR_ARCHER":  "BURA", "BUR_ARCHER_CAPTAIN": "BURAC",
	"BUR_HEAVYINFANTRY": "BURHI", "BUR_HEAVYINFANTRY_CAPTAIN": "BURHIC",
	"BUR_LIGHTINFANTRY": "BURLI", "BUR_LIGHTINFANTRY_CAPTAIN": "BURLIC",
	"JOHN_DE_LA_POLE": "JOHNDLP", "WILLIAM_DE_LA_POLE": "WILLDLP", "LUXEMBOURG": "LUX",
	"MATTHEWGOUGH": "GOUGH", "MARTINGOUGH": "GOUGH", "PERRINET": "GRESSART",
	"BEDFORD": "BEDFORD", "PHILIP_THE_GOOD": "PHILIP", "WANDOMME": "WANDOMME", "HUDLEG": "WANDOMME",
	"ENGLISH_ARCHER": "ENGA", "ENGLISH_ARCHER_CAPTAIN": "ENGAC",
	"ENGLISH_EX_ARCHER": "ENGA", "ENGLISH_EX_ARCHER_CAPTAIN": "ENGAC",
	"ENGLISH_HEAVY_INFANTRY": "ENGHI", "ENGLISH_HEAVY_INFANTRY_CAPTAIN": "ENGHIC",
	"ENGLISH_LIGHT_INFANTRY": "ENGLI", "ENGLISH_LIGHT_INFANTRY_CAPTAIN": "ENGLIC",
	"ENGLISH_POLEMAN": "ENGP", "ENGLISH_POLEMAN_CAPTAIN": "ENGPC",
	"ENGLISH_MACEMAN": "ENGM", "ENGLISH_MACEMAN_CAPTAIN": "ENGMC",
	"ENGLISH_CROSSBOW_MAN": "ENGC", "ENGLISH_CROSSBOW_MAN_CAPTAIN": "ENGCC",
	"WILLIAM_GLASDALE": "GLASDALE", "LORD_SCALES": "SCALES", "JOHN_FASTOLF": "FASTOLF",
}

// TargetIcon is 0x703880: the TUI sprite of the target panel for a unit type
// code (case-insensitive), "" when the table has no row for it.
func TargetIcon(code string) string {
	return targetIcons[strings.ToUpper(code)]
}
