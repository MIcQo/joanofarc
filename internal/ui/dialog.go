package ui

import (
	"image/color"
	"strings"
)

// Authored dialogue box (dialog manager global 0xA51298, ctor 0x63C000, layout
// 0x63DA60, draw 0x63B830) [C: docs/ghidra/i9-ui-details.md Q5, i10 Q5]. The
// box has no fill of its own: it is drawn only while the cut-scene letterbox
// object is in state 2 with alpha 255, and its backdrop is the bottom black bar
// (BuildWipe, height LetterboxHeight, 88 px at W=1024). The dialog
// state (text, speaker, expiry) comes from the script's WorldState; the
// typewriter reveals the text on the real frame clock and the script's own
// dialog waits never depend on it (i8).
const (
	FontDialog = "Goudy14(22) white" // speech text (0xA51608), tinted white

	DialogX, DialogW, DialogH = 104, 892, 105 // panel (x, width, height); y = H - 105
	DialogTextX, DialogTextY  = 15, 30        // text origin inside the panel
	dialogTextRight           = 29            // text width = panelW - 15 - 29 = 848
	DialogLineGap             = 4             // LINEH spacing argument of the dialog
	dialogGrowStep            = 10            // widen / move up per grow-loop pass
	dialogGrowMargin          = 0x20          // grow while text height > panelH - 0x20
	dialogMinCanvasMargin     = 100           // widen only while panelW < W - 100

	// DialogCharsPerSec is the typewriter rate (float at +2 = 0x42200000).
	DialogCharsPerSec = 40
	// PortraitX/Y is the speaker sprite's absolute position, layer 5.
	DialogPortraitX, DialogPortraitY = 28, 689
	// DialogLayer is the draw layer of the box.
	DialogLayer = 5
)

// DialogModel is one dialog entry to draw.
type DialogModel struct {
	// BarState / BarAlpha are the letterbox object's +0xF / +0xB; the dialog
	// draws nothing unless DialogGateOpen(BarState, BarAlpha).
	BarState int
	BarAlpha float64
	Text     string
	// Shown is the number of characters revealed (Typewriter.Shown); negative
	// shows everything.
	Shown int
	// Portrait is the MESSAGE sprite of the speaker ("" = none, "!NONE" skipped).
	Portrait string
	// Red draws the text tinted (255,0,0,255): the original branch taken when
	// entry+0x335 == 0 (i28 Q4; the flag marks choice lines per i10). The
	// engine never sets it for ordinary lines, so the default stays white.
	// What +0x335 means is [U]; it is also the unit region reference elsewhere.
	Red bool
}

// DialogRed is the speech tint of the red branch (0x42A260(255,0,0,255)).
var dialogRed = color.NRGBA{255, 0, 0, 255}

// Typewriter reveals dialog text at DialogCharsPerSec on the real clock
// (DAT_A500B6, unscaled ms): shown = ftol(progress), progress += dt*40/1000.
// Progress is kept in whole milliseconds so the result only depends on the
// total elapsed time, not on the frame size (2 ms or 33 ms frames agree).
type Typewriter struct {
	ms int64
}

// Advance adds a frame's real dt in ms.
func (t *Typewriter) Advance(dtMs int64) {
	if dtMs > 0 {
		t.ms += dtMs
	}
}

// Shown is the number of characters revealed so far.
func (t *Typewriter) Shown() int { return int(t.ms * DialogCharsPerSec / 1000) }

// Done reports whether a text of n characters is fully shown (+0x334).
func (t *Typewriter) Done(n int) bool { return t.Shown() >= n }

// Reset restarts the reveal for a new entry.
func (t *Typewriter) Reset() { t.ms = 0 }

// Reveal shows a text of n characters at once (the click of 0x63C1C0 sets the
// progress to strlen).
func (t *Typewriter) Reveal(n int) {
	if ms := (int64(n)*1000 + DialogCharsPerSec - 1) / DialogCharsPerSec; ms > t.ms {
		t.ms = ms
	}
}

// DialogPanel lays the panel out for a canvas and text: the 892x105 box at
// (104, H-105), widened and raised by the grow loop of 0x63DA60 when the
// wrapped text does not fit. It returns the panel rectangle and the wrapped
// lines (width 848 at the default size).
func DialogPanel(a Assets, l Layout, text string) (panel Rect, lines []string) {
	panel = Rect{DialogX, l.H - DialogH, DialogW, DialogH}
	f, err := a.Font(FontDialog)
	if err != nil || f == nil {
		return panel, nil
	}
	for range 64 { // the loop converges long before; the cap guards a degenerate font
		lines = WrapText(f, text, panel.W-DialogTextX-dialogTextRight)
		h := len(lines)*f.LineHeight() + (len(lines)-1)*DialogLineGap
		if h <= panel.H-dialogGrowMargin {
			break
		}
		if panel.W < l.W-dialogMinCanvasMargin {
			panel.W += dialogGrowStep
		} else {
			panel.Y -= dialogGrowStep
			panel.H += dialogGrowStep
		}
	}
	return panel, lines
}

// BuildDialog draws the dialog box (no fill: the letterbox bar is the backdrop): speaker portrait with its ICON_1 /
// ICON_2 frames and the revealed part of the text.
func BuildDialog(a Assets, l Layout, m *DialogModel) *DrawList {
	out := &DrawList{}
	if m == nil || m.Text == "" || !DialogGateOpen(m.BarState, m.BarAlpha) {
		return out
	}
	panel, lines := DialogPanel(a, l, m.Text)
	if lines == nil {
		return out
	}
	out.Sprite(DialogLayer, TableMessage, "icon_1", DialogPortraitX, DialogPortraitY)
	if m.Portrait != "" && !strings.EqualFold(m.Portrait, "!NONE") {
		out.Sprite(DialogLayer, TableMessage, m.Portrait, DialogPortraitX, DialogPortraitY)
	}
	out.Sprite(DialogLayer, TableMessage, "icon_2", DialogPortraitX, DialogPortraitY)

	left := m.Shown
	if left < 0 {
		left = len(m.Text)
	}
	var shown []string
	for _, ln := range lines {
		n := len([]rune(ln))
		if left >= n {
			shown = append(shown, ln)
			left -= n + 1 // the break consumes the separating space / newline
			if left < 0 {
				break
			}
			continue
		}
		if left > 0 {
			shown = append(shown, string([]rune(ln)[:left]))
		}
		break
	}
	if len(shown) > 0 {
		// WRAP 0x626320 with spacing 4: the lines are already broken at the
		// full-text width, so a partly revealed line never re-flows. 0x63B830
		// sets the _highlight_ flag (arg 16 = 1) on normal white lines and 0
		// on red lines.
		tint := White
		if m.Red {
			tint = dialogRed
		}
		out.TextBoxEx(DialogLayer, FontDialog, strings.Join(shown, "\n"), panel.X+DialogTextX, panel.Y+DialogTextY,
			panel.W-DialogTextX-dialogTextRight, AlignLeft, tint, DialogLineGap, 0)
		out.Cmds[len(out.Cmds)-1].Highlight = !m.Red
	}
	return out
}
