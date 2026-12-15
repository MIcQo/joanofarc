package ui

import (
	"strconv"
	"strings"
	"testing"
)

// 0x73E990: every option row label draws S_OT (MENU_B) at (-100, y) and
// its text at y + 8; the row under the cursor band also gets the two
// DIAMOND marks at (377, y + 14) and (345 - textW, y + 14).
func TestOptionLabelDiamonds(t *testing.T) {
	a := realAssets(t)
	if _, ok := a.Sprite(tblMenuBtn, "DIAMOND"); !ok {
		t.Fatal("MENU_B has no DIAMOND")
	}
	if _, ok := a.Sprite(tblMenuBtn, "S_OT"); !ok {
		t.Fatal("MENU_B has no S_OT")
	}
	store := memStore{"MusicVolume": 77}
	m := &OptionsModel{Page: OptAudio, Store: store}
	l := BuildOptions(a, Default, m)
	checkResolved(t, a, l)
	s := l.String()
	if !strings.Contains(s, "MENU_B/S_OT @-100,243") || strings.Contains(s, "DIAMOND") {
		t.Fatalf("no highlight:\n%s", s)
	}
	m.CursorY, m.HasCursor = float32(optRowY0+optCtlDY), true // first row band, top edge
	s = BuildOptions(a, Default, m).String()
	if strings.Count(s, "MENU_B/DIAMOND") != 2 || !strings.Contains(s, "MENU_B/DIAMOND @377,"+strconv.Itoa(optRowY0+14)) {
		t.Fatalf("first row lit:\n%s", s)
	}
	// The bands are 53 rows tall at a pitch of 52: the shared edge lights
	// both rows (0x593980 is inclusive on both ends).
	m.CursorY = float32(optRowY0 + optCtlDY + optCtlH)
	if s = BuildOptions(a, Default, m).String(); strings.Count(s, "MENU_B/DIAMOND") != 4 {
		t.Fatalf("shared edge:\n%s", s)
	}
}

// 0x722990: a hovered hub row gets two DIAMOND marks at y1 + 17 around its
// label; an idle row none.
func TestBriefHubDiamonds(t *testing.T) {
	a := realAssets(t)
	m := &BriefHubModel{}
	if s := BuildBriefHub(a, Default, m).String(); strings.Contains(s, "DIAMOND") {
		t.Fatalf("idle hub:\n%s", s)
	}
	m.Hover = "hub0"
	l := BuildBriefHub(a, Default, m)
	checkResolved(t, a, l)
	s := l.String()
	if strings.Count(s, "MENU_B/DIAMOND") != 2 || !strings.Contains(s, ","+strconv.Itoa(briefHubY0+17)) {
		t.Fatalf("hovered hub:\n%s", s)
	}
}
