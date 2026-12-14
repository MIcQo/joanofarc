package ui

import (
	"image/color"
	"strings"
)

// Attention pop-up renderer 0x4D8C10 (one record, called for every live
// record by the list walk 0x4AE390 from the highest record down; dq and dis
// 0x4D8C10-0x4D93C5). All sprites are MESSAGE rows on layer 9 drawn white
// with a per-sprite alpha ftol(float) (truncation); the frame stands at fixed
// 1024x768 coordinates, the text box follows the screen size.
const (
	AttnLayer             = 9
	attnPanelX, attnPanel = 0xC, 0x224     // PANEL (12,548)
	attnCornL, attnCornR  = 4, 0x3D5       // CORN_TL / CORN_BL x, CORN_TR / CORN_BR x
	attnCornT, attnCornB  = 0x21C, 0x26D   // top / bottom corner y (540, 621)
	attnIconX, attnIconY  = 0x1C, 0x234    // ICON_1, ICON_2 and the portrait (28,564)
	attnTextX1            = 0x68           // text box (104, H-204)-(W-28, H-132)
	attnTextTop           = 0xCC           // H - y1
	attnTextRight         = 0x1C           // W - x2
	attnTextBottom        = 0x84           // H - y2
	attnTextGap           = 2              // WRAP / measure spacing argument
	attnSkipGlyphs        = 0x5E           // glyph limit = typed - (first-1)*94
	attnTextFont          = FontScreenBody // 0xA51608 Goudy14(22) white
)

// AttentionPopup is the part of a pop-up record 0x4D8C10 reads.
type AttentionPopup struct {
	State    int     // +4: 3 fade in, 4 / 5 shown; any other state draws nothing
	Portrait string  // +0x2E MESSAGE sprite
	X, Y     float32 // +9 / +0xD: position of an M000* portrait
	Text     string  // +0x21
	Typed    float32 // +0x3B: typewriter progress in characters
	// Fade is the state 3 alphas +0x4F (icons, portrait), +0x53 (PANEL),
	// +0x47 (top corners), +0x4B (bottom corners).
	Fade  [4]float32
	Alpha float32 // +0x57: every sprite and the text in states 4 / 5
}

// attnAlpha is 0x42A260(255,255,255,ftol(v)).
func attnAlpha(v float32) color.NRGBA { return color.NRGBA{255, 255, 255, uint8(int32(v))} }

// BuildAttention draws the pop-ups in the order given (the walk order of
// 0x4AE390). Both record constructors (0x4AA3C0, 0x4AB330) set +8, so the
// +8 == 0 branches of 0x4D8C10 (a portrait drawn in the other states) never
// run and are not ported.
func BuildAttention(a Assets, l Layout, pops []AttentionPopup) *DrawList {
	out := &DrawList{}
	for i := range pops {
		buildAttentionPopup(out, a, l, &pops[i])
	}
	return out
}

func buildAttentionPopup(out *DrawList, a Assets, l Layout, p *AttentionPopup) {
	sprite := func(name string, x, y int, v float32) {
		out.SpriteTint(AttnLayer, TableMessage, name, x, y, attnAlpha(v))
	}
	// An M000* portrait (the animated attention icon) stands at (+9, +0xD)
	// with the whole pop-up alpha; any other at (28,564).
	portrait := func(v float32) {
		if strings.HasPrefix(p.Portrait, "M000") { // _strncmp: case-sensitive
			sprite(p.Portrait, int(int32(p.X)), int(int32(p.Y)), p.Alpha)
			return
		}
		sprite(p.Portrait, attnIconX, attnIconY, v)
	}
	switch p.State {
	case 3:
		f := p.Fade
		sprite("PANEL", attnPanelX, attnPanel, f[1])
		sprite("CORN_TL", attnCornL, attnCornT, f[2])
		sprite("CORN_TR", attnCornR, attnCornT, f[2])
		sprite("CORN_BL", attnCornL, attnCornB, f[3])
		sprite("CORN_BR", attnCornR, attnCornB, f[3])
		sprite("ICON_1", attnIconX, attnIconY, f[0])
		sprite("ICON_2", attnIconX, attnIconY, f[0])
		portrait(f[0])
	case 4, 5:
		v := p.Alpha
		sprite("PANEL", attnPanelX, attnPanel, v)
		sprite("CORN_TL", attnCornL, attnCornT, v)
		sprite("CORN_TR", attnCornR, attnCornT, v)
		sprite("CORN_BL", attnCornL, attnCornB, v)
		sprite("CORN_BR", attnCornR, attnCornB, v)
		sprite("ICON_1", attnIconX, attnIconY, v)
		portrait(v)
		sprite("ICON_2", attnIconX, attnIconY, v)
		attentionText(out, a, l, p)
	}
}

// attentionText is the text part of 0x4D8C10: the line count comes from the
// measure 0x627D80 of the text cut at ftol(+0x3B) characters; the first line
// is 1 under 5 lines, else count - 3; the full text is then drawn by WRAP
// 0x626320 (spacing 2, highlight on) from that line with the glyph limit
// ftol(+0x3B) - (first-1)*94.
func attentionText(out *DrawList, a Assets, l Layout, p *AttentionPopup) {
	f, err := a.Font(attnTextFont)
	if err != nil || f == nil {
		return
	}
	x2, y1, y2 := l.W-attnTextRight, l.H-attnTextTop, l.H-attnTextBottom
	typed := int(int32(p.Typed))
	r := []rune(p.Text)
	cut := string(r[:min(max(typed, 0), len(r))])
	lines := len(WrapText(f, cut, x2-attnTextX1+1))
	first := 1
	if lines >= 5 {
		first = lines - 3
	}
	out.Cmds = append(out.Cmds, Cmd{Kind: CmdText, Layer: AttnLayer, Font: attnTextFont, Text: p.Text,
		X: attnTextX1, Y: y1, BoxW: x2 - attnTextX1 + 1, Align: AlignLeft, Color: attnAlpha(p.Alpha),
		LineGap: attnTextGap, Highlight: true, FirstLine: first, BoxY2: y2,
		Glyphs: typed - (first-1)*attnSkipGlyphs, GlyphCap: true})
}
