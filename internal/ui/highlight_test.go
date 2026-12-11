package ui

import (
	"image/color"
	"testing"
)

// `_text_` is drawn red (255,51,51) with the caller's alpha, the markers are
// not drawn and advance only by the font spacing (0x626320, i41 1.3).
func TestTextHighlightMarkup(t *testing.T) {
	a := realAssets(t)
	f, err := a.Font(FontStrategyNormal)
	if err != nil || f == nil {
		t.Skip("font missing")
	}
	base := color.NRGBA{200, 200, 200, 128}
	quads := func(text string, hl bool) []Quad {
		q, ok := textQuads(a, Cmd{Kind: CmdText, Font: FontStrategyNormal, Text: text, X: 10, Y: 10, Color: base, Highlight: hl})
		if !ok {
			t.Fatal("no quads")
		}
		return q
	}
	plain := quads("ab TAB cd", false)
	hl := quads("ab _TAB_ cd", true)
	if len(hl) != len(plain) {
		t.Fatalf("markers are not drawn: %d vs %d quads", len(hl), len(plain))
	}
	red := color.NRGBA{255, 51, 51, 128}
	for i, q := range hl {
		want := base
		if i >= 2 && i < 5 { // T A B
			want = red
		}
		if q.Color != want {
			t.Errorf("quad %d colour %v, want %v", i, q.Color, want)
		}
	}
	// each marker advances by the spacing only: the text after the span sits 2*Spacing right of plain.
	if d := hl[5].X - plain[5].X; d != 2*f.Spacing {
		t.Errorf("marker advance %d, want %d", d, 2*f.Spacing)
	}
	// Without the flag the underscore is an ordinary glyph.
	if len(quads("ab _TAB_ cd", false)) != len(plain)+2 {
		t.Error("flag off must draw the underscores")
	}
	if w := measure(f, "_TAB_", true); w != MeasureText(f, "TAB")+2*f.Spacing {
		t.Errorf("highlight measure %d", w)
	}
}
