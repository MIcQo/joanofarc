package ui

import (
	"strings"
	"testing"
)

// 0x4D8C10 state 3: each part fades with its own float; an M000* portrait
// stands at (+9, +0xD) with the whole alpha +0x57, any other at (28,564).
func TestBuildAttentionFadeIn(t *testing.T) {
	a := newFake()
	p := AttentionPopup{State: 3, Portrait: "M0004", X: 38.9, Y: 574.5, Fade: [4]float32{10.9, 20, 30, 40}, Alpha: 255}
	got := map[string]Cmd{}
	for _, c := range BuildAttention(a, Default, []AttentionPopup{p}).Cmds {
		if c.Layer != AttnLayer || c.Table != TableMessage {
			t.Fatalf("cmd %+v", c)
		}
		got[c.Sprite] = c
	}
	want := map[string][3]int{"PANEL": {12, 548, 20}, "CORN_TL": {4, 540, 30}, "CORN_TR": {981, 540, 30},
		"CORN_BL": {4, 621, 40}, "CORN_BR": {981, 621, 40}, "ICON_1": {28, 564, 10}, "ICON_2": {28, 564, 10},
		"M0004": {38, 574, 255}}
	for name, w := range want {
		c, ok := got[name]
		if !ok || c.X != w[0] || c.Y != w[1] || int(c.Color.A) != w[2] {
			t.Fatalf("%s: %+v, want %v", name, c, w)
		}
	}
	p.Portrait = "FLINF"
	for _, c := range BuildAttention(a, Default, []AttentionPopup{p}).Cmds {
		if c.Sprite == "FLINF" && (c.X != 28 || c.Y != 564 || c.Color.A != 10) {
			t.Fatalf("portrait %+v", c)
		}
	}
	if len(BuildAttention(a, Default, []AttentionPopup{{State: 1}, {State: 6}}).Cmds) != 0 {
		t.Fatal("states other than 3..5 draw nothing")
	}
}

// States 4 / 5: the text box (104,H-204)-(W-28,H-132), the first line from
// the typed part's line count and the 94-per-line glyph limit.
func TestBuildAttentionText(t *testing.T) {
	a := newFake()
	text := strings.Repeat("word ", 200)
	p := AttentionPopup{State: 4, Portrait: "FLINF", Text: text, Typed: 999.7, Alpha: 128}
	var txt *Cmd
	dl := BuildAttention(a, Default, []AttentionPopup{p})
	for i, c := range dl.Cmds {
		if c.Kind == CmdText {
			txt = &dl.Cmds[i]
		} else if c.Color.A != 128 {
			t.Fatalf("sprite alpha %+v", c)
		}
	}
	if txt == nil {
		t.Fatal("no text")
	}
	lines := len(WrapText(a.font, text[:999], 1024-28-104+1))
	if lines < 5 || txt.FirstLine != lines-3 || txt.Glyphs != 999-(lines-4)*94 || !txt.GlyphCap || !txt.Highlight ||
		txt.X != 104 || txt.Y != 768-204 || txt.BoxY2 != 768-132 || txt.LineGap != 2 || txt.Color.A != 128 {
		t.Fatalf("text cmd %+v (lines %d)", *txt, lines)
	}
	// Short typed text: first line 1, limit = typed characters.
	p.Typed = 7
	for _, c := range BuildAttention(a, Default, []AttentionPopup{p}).Cmds {
		if c.Kind == CmdText && (c.FirstLine != 1 || c.Glyphs != 7) {
			t.Fatalf("short %+v", c)
		}
	}
}

// 0x626320 first line, bottom clip and glyph limit in textQuads.
func TestTextQuadsFirstLineAndCap(t *testing.T) {
	a := newFake()
	f, _ := a.Font("")
	c := Cmd{Kind: CmdText, Font: "x", Text: "ab\ncd\nef\ngh", X: 0, Y: 100, Color: White, FirstLine: 2, GlyphCap: true, Glyphs: 3}
	q, _ := textQuads(a, c)
	if len(q) != 3 || q[0].Y != 100+2 { // c, d, e from line 2 at the box top
		t.Fatalf("quads %+v", q)
	}
	c.GlyphCap = false
	c.BoxY2 = 100 + 2*lineStep(f, 0) - 2 + f.LineHeight()
	q, _ = textQuads(a, c)
	if len(q) != 4 { // lines 2 and 3 fit, line 4 does not
		t.Fatalf("clipped quads %d", len(q))
	}
}
