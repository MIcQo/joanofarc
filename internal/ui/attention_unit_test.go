package ui

import "testing"

// TestAttentionUnitPortrait: the record ctor 0x4AB330 (unit form of
// attention_call_message_2).
func TestAttentionUnitPortrait(t *testing.T) {
	arm := func(code string, found bool) HeroArmour {
		return func(string) (string, bool) { return code, found }
	}
	for _, tc := range []struct {
		typ    string
		valid  bool
		armour HeroArmour
		want   string
	}{
		{"ORLEAN", false, nil, "M0000"},
		{"orlean", true, nil, "BASTARD"},
		{"Luxembourg", true, nil, "LUX"},
		{"MER_POLEMAN_CAPTAIN", true, nil, "FLINF"}, // the chain spells CAPTIAN
		{"MER_POLEMAN_CAPTIAN", true, nil, "MPOLECAP"},
		{"HUDLEG", true, nil, "FLINF"},
		{"JOAN_OF_ARC", true, nil, "FLINF"},
		{"ALENCON", true, arm("", false), "ALENCON1"},
		{"LAHIRE", true, arm("LAHIRE_ARMOR_LV2", true), "LAHIRE2"},
		{"JEAN_DE_METZ_2", true, arm("JEAN_ARMOR_LV3", true), "METZ3"},
		{"JEAN_DE_METZ", true, arm("OTHER", true), ""},
	} {
		if got := AttentionUnitPortrait(tc.typ, tc.valid, tc.armour); got != tc.want {
			t.Errorf("%s valid %v: %q, want %q", tc.typ, tc.valid, got, tc.want)
		}
	}
	if got := AttentionUnitText("La Hire", "hello", true); got != "_La Hire:_ hello" {
		t.Errorf("text %q", got)
	}
	if got := AttentionUnitText("La Hire", "hello", false); got != "hello" {
		t.Errorf("invalid unit text %q", got)
	}
}
