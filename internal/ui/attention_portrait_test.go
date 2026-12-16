package ui

import "testing"

func TestAttentionPortrait(t *testing.T) {
	armour := func(code string, found bool) HeroArmour {
		return func(string) (string, bool) { return code, found }
	}
	var asked string
	spy := func(hero string) (string, bool) { asked = hero; return "lahire_armor_lv2", true }
	for _, c := range []struct {
		speaker string
		a       HeroArmour
		want    string
	}{
		{"", nil, "M0000"},
		{"tmess", nil, "TMESS"},
		{"Duke of Alencon", armour("", false), "CITI1"},
		{"DUKE OF ALENCON", armour("ALENCON_ARMOR_LV3", true), "ALENCON3"},
		{"Duke of Alencon", armour("OTHER", true), ""},
		{"La Hire", spy, "LAHIRE2"},
		{"Jean de Metz", armour("JEAN_ARMOR_LV1", true), "METZ1"},
		{"The Bastard of Orléans", nil, "BASTARD"},
		{"The Bastard of Orl\xe9ans", nil, "BASTARD"},
		{"Regent Bedford", nil, "Bedford"},
		{"renier balancier", nil, "flinfcap"},
		{"Tower Guard", nil, "F_ARCCAP"},
		{"HUDLEG", nil, "WANDOMME"},
		{"Charles VII", nil, "CHARLES"},
		{"Somebody Else", nil, "CITI1"},
	} {
		if got := AttentionPortrait(c.speaker, c.a); got != c.want {
			t.Errorf("AttentionPortrait(%q) = %q, want %q", c.speaker, got, c.want)
		}
	}
	if asked != "LaHire" {
		t.Errorf("La Hire looked up hero type %q, want LaHire", asked)
	}
	if got := AttentionText("Charles VII", "Go."); got != "_Charles VII:_ Go." {
		t.Errorf("prefixed text: %q", got)
	}
	if AttentionText("", "x") != "x" || AttentionText("TMESS", "x") != "x" {
		t.Error("no prefix without a speaker or for TMESS")
	}
}
