package ui

import "image/color"

// Dialog caption drawn with the original fonts. The authored-dialogue box of
// the original (message_array / short_message `QLC_BAR` at (0, 516) with a
// portrait from the MESSAGE table, subtitles 0x63C8A0) is only partly
// extracted; this is the bottom-centre text box used until its geometry is
// resolved [H]. The dialog state (text, expiry) comes from the script's
// WorldState; the engine owns the timing (the original rule is in i8, not yet
// documented).
const (
	FontDialog      = "Goudy_bold_18" // [H]
	dialogMaxWidth  = 720
	dialogInset     = 24
	dialogBottomGap = 48
)

var dialogBack = color.NRGBA{18, 23, 30, 235}

// BuildDialog lays text out in a centred box at the bottom of the canvas.
func BuildDialog(a Assets, l Layout, text string) *DrawList {
	out := &DrawList{}
	if text == "" {
		return out
	}
	f, err := a.Font(FontDialog)
	if err != nil || f == nil {
		return out
	}
	lines := WrapText(f, text, dialogMaxWidth-2*dialogInset)
	inner := 0
	for _, ln := range lines {
		inner = max(inner, MeasureText(f, ln))
	}
	step := f.LineHeight()
	h := len(lines)*step + 2*dialogInset/2
	w := inner + 2*dialogInset
	x, y := (l.W-w)/2, l.H-dialogBottomGap-h
	out.Rect(6, x, y, w, h, dialogBack)
	for i, ln := range lines {
		out.TextBox(6, FontDialog, ln, x+dialogInset, y+dialogInset/2+i*step, inner, AlignCenter, White)
	}
	return out
}
