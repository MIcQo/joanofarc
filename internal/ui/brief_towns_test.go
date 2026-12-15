package ui

import (
	"strings"
	"testing"
)

// TestTownships: the list of 0x738920 / 0x7370B0 and the scroll of 0x7380B0.
func TestTownships(t *testing.T) {
	m := &TownshipsModel{}
	for i := 0; i < 12; i++ {
		m.Towns = append(m.Towns, Township{Name: "T" + string(rune('a'+i)), Terrain: i % 6, Side: TownSide(i % 3), Pic: "pic" + string(rune('a'+i))})
	}
	a := newFake().add(TableCommon2, "aw_u_ot", 68, 20, 0, 0).add(TableCommon2, "aw_d_ot", 68, 20, 0, 0)
	s := BuildTownships(a, m).String()
	for _, want := range []string{
		"OBJMENU/f_camp @31,217", "OBJMENU/box_bg @31,217", // row 0: camp, French
		"OBJMENU/e_town @31,257",   // row 1: town, English / mercenary
		"OBJMENU/i_castle @31,297", // row 2: city, other owner
		"OBJMENU/f_castle @31,337", // row 3: castle
		"OBJMENU/i_other @31,377",  // row 4: church
		"OBJMENU/i_other @31,417",  // row 5: forest
		"OBJMENU/f_castle @31,577", // row 9
		"aw_d_ot @169,620",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "aw_u") || strings.Contains(s, "Tk") || strings.Contains(s, "fc_") || strings.Contains(s, "SCR_FH") {
		t.Fatalf("scroll 0, no hover: no up arrow, ten rows, no panel:\n%s", s)
	}

	// Hover: owner flag, panel, picture, frame (frame widget faded in).
	m.Hover, m.FrameAlpha = "town1", 1
	s = BuildTownships(a, m).String()
	for _, want := range []string{"OBJMENU/fc_eng @460,308", "OBJMENU/SCR_FHBG @390,482", "OBJMENU/picb @399,491", "OBJMENU/SCR_FH @390,482"} {
		if !strings.Contains(s, want) {
			t.Fatalf("hover: missing %q:\n%s", want, s)
		}
	}
	m.Towns[2].Pic = ""
	m.Hover = "town2"
	if s = BuildTownships(a, m).String(); !strings.Contains(s, "fc_neu @460,308") || strings.Contains(s, "@399,491") {
		t.Fatalf("hover without a picture:\n%s", s)
	}
	m.Hover = ""

	// Scroll: down twice at most (12 rows), then up.
	TownshipsClick(m, TownUp)
	if m.Scroll != 0 {
		t.Fatal("up at the top")
	}
	TownshipsClick(m, TownDown)
	TownshipsClick(m, TownDown)
	TownshipsClick(m, TownDown)
	if m.Scroll != 2 {
		t.Fatalf("scroll %d, want 2", m.Scroll)
	}
	s = BuildTownships(a, m).String()
	if !strings.Contains(s, "aw_u_ot @169,194") || strings.Contains(s, "aw_d") || !strings.Contains(s, "OBJMENU/i_castle @31,217") {
		t.Fatalf("scrolled list:\n%s", s)
	}
	ids := map[string]Rect{}
	for _, b := range TownshipsButtons(a, m) {
		ids[b.ID] = b.Rect
	}
	if _, ok := ids[TownDown]; ok {
		t.Fatal("no down arrow at the end")
	}
	if r := ids[TownUp]; r.X != 169 || r.Y != 194 || r.W != 68 || r.H != 20 {
		t.Fatalf("up arrow rect %+v", r)
	}
	if r := ids["town9"]; r.X != 23 || r.Y != 580 || r.W != 361 || r.H != 40 {
		t.Fatalf("row 9 rect %+v", r)
	}
	TownshipsClick(m, TownUp)
	if m.Scroll != 1 {
		t.Fatal("up")
	}
}

// TestTownFrameFade: the hover frame widget +0xD7 of 0x738340 fades in at
// 6.0/s while a row is hovered and out otherwise; the panel is drawn at its
// alpha while visible, without the picture once the hover is gone; 33
// frames of 2 ms and 2 frames of 33 ms give the same alpha.
func TestTownFrameFade(t *testing.T) {
	m := &TownshipsModel{Towns: []Township{{Name: "A", Terrain: 1, Side: TownFrench, Pic: "pa"}}}
	a := newFake()
	// The frame that sees the hover sets the target (time 0); each later
	// frame steps the widget first, then re-tests the target.
	run := func(step int64, n int, hover string) Tween {
		var w Tween
		m.Hover = hover
		TownFrameStep(&w, m)
		for i := 0; i < n; i++ {
			w.Advance(step) // 0x61F3B0 first, then the target
			TownFrameStep(&w, m)
		}
		return w
	}
	w1, w2 := run(2, 33, "town0"), run(33, 2, "town0")
	if w1.Alpha != w2.Alpha {
		t.Fatalf("2 ms: %v, 33 ms: %v", w1.Alpha, w2.Alpha)
	}
	// 66 ms of fade at 6.0/s.
	if w1.Alpha < 0.395 || w1.Alpha > 0.397 {
		t.Fatalf("alpha %v after 66 ms of fade", w1.Alpha)
	}
	if w := run(33, 10, "town0"); w.Alpha != 1 {
		t.Fatalf("fade in ends at %v", w.Alpha)
	}
	if w := run(33, 10, ""); w.Alpha != 0 || w.alp != nil {
		t.Fatalf("no hover: %+v", w)
	}

	m.Hover, m.FrameAlpha = "", 0.5
	l := BuildTownships(a, m)
	s := l.String()
	if !strings.Contains(s, "SCR_FHBG @390,482") || !strings.Contains(s, "SCR_FH @390,482") || strings.Contains(s, "@399,491") || strings.Contains(s, "fc_") {
		t.Fatalf("fading frame without hover:\n%s", s)
	}
	for _, c := range l.Cmds {
		if c.Sprite == "SCR_FHBG" && c.Color.A != 127 {
			t.Fatalf("SCR_FHBG alpha %d, want 127", c.Color.A)
		}
	}
	m.FrameAlpha = 0
	if s = BuildTownships(a, m).String(); strings.Contains(s, "SCR_FH") {
		t.Fatalf("invisible frame drawn:\n%s", s)
	}
	m.Hover, m.FrameAlpha = "town0", 1
	if s = BuildTownships(a, m).String(); !strings.Contains(s, "fc_fre @460,308") || !strings.Contains(s, "pa @399,491") {
		t.Fatalf("hovered panel:\n%s", s)
	}
	var w Tween
	w.Fade(1, facFadeRate, true, 0)
	TownFrameClose(&w)
	w.Advance(100)
	if w.Alpha > 0.41 || w.Alpha < 0.39 {
		t.Fatalf("close fade %v after 100 ms", w.Alpha)
	}
}
