package ui

import (
	"image/color"
	"strings"
	"testing"
)

func TestXPPercentAndThousands(t *testing.T) {
	// ftol(float(xp-prev)/float(next-prev)*100), truncating.
	for _, c := range []struct{ xp, prev, next, want int }{
		{1300, 1000, 1600, 50}, {1000, 1000, 1600, 0}, {1599, 1000, 1600, 99}, {500, 0, 1000, 50}, {10, 0, 0, 0},
	} {
		if got := XPPercent(c.xp, c.prev, c.next); got != c.want {
			t.Errorf("XPPercent(%d,%d,%d) = %d, want %d", c.xp, c.prev, c.next, got, c.want)
		}
	}
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567", -4321: "-4,321"} {
		if got := Thousands(n); got != want {
			t.Errorf("Thousands(%d) = %q, want %q", n, got, want)
		}
	}
}

// The typewriter reveals 40 chars/s of real time and depends only on the total
// elapsed ms, not on the frame size (2 ms vs 33 ms frames agree).
func TestTypewriterFrameIndependent(t *testing.T) {
	run := func(frame, total int64) int {
		var tw Typewriter
		for el := int64(0); el < total; el += frame {
			tw.Advance(frame)
		}
		return tw.Shown()
	}
	if got := run(2, 990); got != 39 { // 990 ms * 40 / 1000 = 39.6 -> 39
		t.Fatalf("2 ms frames: %d", got)
	}
	if a, b := run(2, 990), run(33, 990); a != b {
		t.Fatalf("2 ms frames show %d chars, 33 ms frames show %d", a, b)
	}
	if a, b := run(2, 4950), run(33, 4950); a != b || a != 198 {
		t.Fatalf("4950 ms: %d vs %d, want 198", a, b)
	}
	var tw Typewriter
	tw.Advance(1000)
	if tw.Shown() != DialogCharsPerSec || tw.Shown() != 40 || !tw.Done(40) || tw.Done(41) {
		t.Fatalf("1 s = %d chars", tw.Shown())
	}
	tw.Reset()
	if tw.Shown() != 0 {
		t.Fatal("reset")
	}
	tw.Advance(-5) // a negative step never rewinds
	if tw.Shown() != 0 {
		t.Fatal("negative dt")
	}
}

func TestDialogRevealPrefix(t *testing.T) {
	a := newFake()
	text := "aaa bbb ccc"
	for shown, want := range map[int]string{0: "", 2: "aa", 3: "aaa", 5: "aaa\nb", -1: text} {
		l := BuildDialog(a, Default, &DialogModel{BarState: 2, BarAlpha: 255, Text: text, Shown: shown})
		got := ""
		for _, c := range l.Cmds {
			if c.Kind == CmdText {
				got = c.Text
			}
		}
		if shown == -1 {
			if got != text {
				t.Errorf("full: %q", got)
			}
			continue
		}
		if shown == 5 {
			// 848 px fits the whole text on one line with the fake font.
			want = "aaa b"
		}
		if got != want {
			t.Errorf("shown=%d: %q, want %q", shown, got, want)
		}
	}
}

func TestWipeDrawList(t *testing.T) {
	if len(BuildWipe(Default, WipeModel{}).Cmds) != 0 {
		t.Fatal("invisible wipe draws nothing")
	}
	// State 7: full-screen black quad.
	l := BuildWipe(Default, WipeModel{Visible: true, Alpha: 1})
	if len(l.Cmds) != 1 || l.Cmds[0].Kind != CmdRect || l.Cmds[0].W != 1024 || l.Cmds[0].H != 768 || l.Cmds[0].Color.A != 255 {
		t.Fatalf("state 7: %s", l)
	}
	// State 4: plain fade, alpha 0.5.
	if c := BuildWipe(Default, WipeModel{Visible: true, Alpha: 0.5}).Cmds[0]; c.Color.A != 128 {
		t.Fatalf("fade alpha %d", c.Color.A)
	}
	// Sweep at x=300: the 512x1024 texture stretched to the canvas height,
	// solid black from 812 to the right edge.
	l = BuildWipe(Default, WipeModel{Visible: true, Sweep: true, Offset: 300, TexW: WipeTexW})
	want := "image L10 cut_scene_texture src 0,0 512x1024 @300,0 512x768\nrect L10 @812,0 212x768 rgba=0,0,0,255\n"
	if l.String() != want {
		t.Fatalf("sweep:\n%s\nwant\n%s", l, want)
	}
	// Edge past the left border: only the right part of the texture shows.
	l = BuildWipe(Default, WipeModel{Visible: true, Sweep: true, Offset: -200, TexW: WipeTexW})
	if !strings.Contains(l.String(), "image L10 cut_scene_texture src 200,0 312x1024 @0,0 312x768") ||
		!strings.Contains(l.String(), "rect L10 @312,0 712x768") {
		t.Fatalf("left clip:\n%s", l)
	}
	// Fully off to the left: all black; fully off to the right: nothing covered.
	if l = BuildWipe(Default, WipeModel{Visible: true, Sweep: true, Offset: -512, TexW: WipeTexW}); l.String() != "rect L10 @0,0 1024x768 rgba=0,0,0,255\n" {
		t.Fatalf("covered:\n%s", l)
	}
	if l = BuildWipe(Default, WipeModel{Visible: true, Sweep: true, Offset: 1024, TexW: WipeTexW}); len(l.Cmds) != 0 {
		t.Fatalf("not started:\n%s", l)
	}
}

func TestPortraitFor(t *testing.T) {
	for in, want := range map[string]string{
		"ALENCON": "ALENCON1", "lahire": "LAHIRE1", "JEAN_DE_METZ_2": "METZ1", "ORLEAN": "BASTARD",
		"FRENCH_LIGHT_INFANTRY": "FLINF", "WEAPON_SHOPKEEPER_2": "BLACKSM", "JOAN_OF_ARC": "FLINF",
		"SOMETHING_ELSE": "FLINF", "": "", "citizen_03_2": "CITI3A",
	} {
		if got := PortraitFor(in, nil); got != want { // no hero unit: <NAME>1
			t.Errorf("PortraitFor(%q) = %q, want %q", in, got, want)
		}
	}
	armour := func(code string) HeroArmour {
		return func(hero string) (string, bool) {
			if hero != "LAHIRE" && hero != "JEAN_DE_METZ" && hero != "ALENCON" {
				t.Fatalf("hero lookup %q", hero)
			}
			return code, true
		}
	}
	if PortraitFor("LAHIRE", armour("lahire_armor_lv3")) != "LAHIRE3" || PortraitFor("JEAN_DE_METZ_2", armour("JEAN_ARMOR_LV2")) != "METZ2" {
		t.Fatal("armour level")
	}
	if got := PortraitFor("ALENCON", armour("LAHIRE_ARMOR_LV2")); got != "" {
		t.Fatalf("foreign armour keeps the empty buffer, got %q", got)
	}
}

// BOX centres both ways (y = y1 + ((y2-y1+1) - h)/2), NUM right-aligns at x,
// and LINEH spacing separates wrapped lines.
func TestTextBoxPrimitives(t *testing.T) {
	a := newFake() // line height 10, advance 7
	l := &DrawList{}
	l.BoxText(1, "f", "a", 100, 200, 119, 219, White) // 20x20 box
	q, _ := l.Expand(a)
	if q[0].X != 100+(20-7)/2 || q[0].Y != 200+(20-10)/2+2 {
		t.Fatalf("BOX placement %+v", q[0])
	}
	n := &DrawList{}
	n.Num(1, "f", "ab", 242, 50, White) // starts at 242 - 14 + 1
	if q, _ := n.Expand(a); q[0].X != 243-14 {
		t.Fatalf("NUM start %d", q[0].X)
	}
	g := &DrawList{}
	g.TextBoxEx(1, "f", "a\nb", 0, 0, 100, AlignLeft, White, 4, 0)
	if q, _ := g.Expand(a); q[1].Y-q[0].Y != 10+4 {
		t.Fatalf("line step %d", q[1].Y-q[0].Y)
	}
}

func TestHUDXPLabelAndFonts(t *testing.T) {
	a := newFake().add(TableMainGame, "PLVLBAR", 100, 8, 0, 0)
	m := &HUDModel{Show: true, Player: PlayerStats{Level: 4, XP: 1300, XPPrev: 1000, XPNext: 1600, HP: 1500, MaxHP: 2500, Ammo: 3}}
	s := BuildHUD(a, Default, m).String()
	for _, want := range []string{
		`text L9 "1,500/2,500" font=verdana_12_regular_black_outline @0,707 box=243 align=2`,
		`text L9 "50%" font=verdana_12_regular_black_outline @0,745 box=243 align=2`,
		`text L9 "3" font=verdana_12_regular_black_outline @104,744 box=20 align=1 vbox=12`,
		`text L9 "4" font=verdana_12_gold_black_outline @105,712 box=19 align=1 vbox=12`,
		"PLVLBAR @141,748 crop 50x0",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
	m.Player.Level = 30
	if s := BuildHUD(a, Default, m).String(); strings.Contains(s, "%") || strings.Contains(s, "PLVLBAR") {
		t.Fatalf("level 30 draws no XP label or bar:\n%s", s)
	}
}

func TestMinimapExtentIntegerDivision(t *testing.T) {
	a := newFake().add("S1L1W", "z0r01c01", 200, 200, 0, 0).add("S1L1W", "z0r01c02", 200, 200, 0, 0).
		add("S1L1W", "z0r02c01", 200, 200, 0, 0).add("S1L1W", "z0r02c02", 200, 200, 0, 0).add("S1L1W", "z0r03c01", 200, 200, 0, 0)
	// 3 rows x 2 cols over 16384 x 16384: ex = 8192, ey = 16384/3 = 5461 (truncated).
	m := &MinimapModel{Stage: "S1L1", WorldW: 16384, WorldH: 16384, HeroX: 8192, HeroY: 8192}
	l := BuildMinimap(a, Default, m)
	// The hero (8192, 8192) is in tile r02c01 (x 0..8192, y 5461..10922): cx = 200, cy = 99,
	// window u4 = 100, u5 = -1, u6 = 299; the right neighbour r02c02 supplies the rest and
	// the row above (u5 < 0) the first pixel row (i10 Q7).
	for _, want := range []string{"S1L1W/z0r02c01 @813,11 crop 100x199 from 100,0", "S1L1W/z0r02c02 @913,11", "S1L1W/z0r01c01 @813,10 crop 100x1"} {
		if !strings.Contains(l.String(), want) {
			t.Fatalf("missing %q:\n%s", want, l)
		}
	}
}

func TestDialogRedTint(t *testing.T) {
	a := newFake()
	tintOf := func(red bool) color.NRGBA {
		l := BuildDialog(a, Default, &DialogModel{BarState: 2, BarAlpha: 255, Text: "aaa", Shown: -1, Red: red})
		for _, c := range l.Cmds {
			if c.Kind == CmdText {
				return c.Color
			}
		}
		t.Fatal("no text command")
		return color.NRGBA{}
	}
	if tintOf(false) != White || tintOf(true) != (color.NRGBA{255, 0, 0, 255}) {
		t.Errorf("tints %v %v", tintOf(false), tintOf(true))
	}
}
