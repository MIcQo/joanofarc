package ui

import "testing"

// The strip portrait chain of 0x6F9B60 [C i66 Q1], including Joan's 1/2 swap.
func TestStripPortrait(t *testing.T) {
	for _, c := range []struct{ cf, armour, want string }{
		{"JOAN", "JOAN_ARMOR_LV1", "JOANC2"},
		{"joan", "joan_armor_lv2", "JOANC1"},
		{"JOAN", "JOAN_ARMOR_LV3", "JOANC3"},
		{"JEAN", "JEAN_ARMOR_LV2", "JEANC2"},
		{"LAHIRE", "LAHIRE_ARMOR_LV3", "LAHIREC3"},
		{"ALENCON", "ALENCON_ARMOR_LV1", "ALENCOC1"},
		{"RICHEMON", "", "RICHEMON"},
		{"charles", "anything", "CHARLES"},
		{"FLAVY", "", "FLAVY"},
		{"BASTARD", "", "BASTARD"},
		{"JOAN", "", ""},                   // armour outside LV1..3: no portrait
		{"JOAN", "JEAN_ARMOR_LV1", ""},     // another hero's code
		{"ORLEAN", "ORLEAN_ARMOR_LV1", ""}, // no chain entry
		{"", "", ""},
	} {
		if got := StripPortrait(c.cf, c.armour); got != c.want {
			t.Errorf("StripPortrait(%q,%q) = %q, want %q", c.cf, c.armour, got, c.want)
		}
	}
}
