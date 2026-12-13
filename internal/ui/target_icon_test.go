package ui

import "testing"

func TestTargetIcon(t *testing.T) {
	for code, want := range map[string]string{
		"english_archer": "ENGA", "AUTOBOW2": "CROSSBOW", "Gold_Cart5": "CART", "fauconneau": "FAU",
		"MER_LIGHT_INFANTRY": "mltinf", "john_de_la_pole": "JOHNDLP", "nothing": "",
	} {
		if got := TargetIcon(code); got != want {
			t.Errorf("%s: %q want %q", code, got, want)
		}
	}
}
