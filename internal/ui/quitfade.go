package ui

import "image/color"

// Quit fade (0x6E4C00(arg), class 0x6E4650, update 0x6E4A20, draw 0x6E47B0)
// [C docs/ghidra/i15-frontend.md Q9]: a black fade-in at rate 6/s with the text
// "Quit to Main Menu..." / "Quit to Windows..." (QUIT|1 / |2) and the QUIT
// background, a 1000 ms hold while the scenario is unloaded, then a fade-out
// at 6/s before the mode change (setter(3) or the exit flag). No confirmation:
// only the in-game menu asks first.

// Quit kinds (the argument of 0x6E4C00).
const (
	QuitToMenu    = 0
	QuitToWindows = 1
)

const (
	quitFadeMS = 1000 / 6 // alpha 0 -> 1 at 6 per second
	quitHoldMS = 1000     // fade-out delay 1000
)

// QuitFadeModel is the fade object.
type QuitFadeModel struct {
	Kind   int
	TimeMS int64
	// Unloaded is set (once) when the hold starts: the engine unloads the
	// scenario then (0x41C780(0)).
	unloaded bool
}

// NewQuitFade starts a fade.
func NewQuitFade(kind int) *QuitFadeModel { return &QuitFadeModel{Kind: kind} }

// Advance adds dtMS.
func (q *QuitFadeModel) Advance(dtMS int64) { q.TimeMS += dtMS }

// UnloadNow reports (once) that the screen is fully black: the scenario unloads.
func (q *QuitFadeModel) UnloadNow() bool {
	if q.unloaded || q.TimeMS < quitFadeMS {
		return false
	}
	q.unloaded = true
	return true
}

// Done is the end of the fade-out: sub-state 5, the mode change runs.
func (q *QuitFadeModel) Done() bool { return q.TimeMS >= quitFadeMS+quitHoldMS+quitFadeMS }

// Alpha is the black overlay's opacity 0..255.
func (q *QuitFadeModel) Alpha() uint8 {
	var f float64
	switch t := q.TimeMS; {
	case t < quitFadeMS:
		f = float64(t) / quitFadeMS
	case t < quitFadeMS+quitHoldMS:
		f = 1
	default:
		f = 1 - float64(t-quitFadeMS-quitHoldMS)/quitFadeMS
	}
	return uint8(max(0, min(255, int(f*255))))
}

// BuildQuitFade draws the overlay (nothing before the first frame).
func BuildQuitFade(a Assets, l Layout, q *QuitFadeModel) *DrawList {
	out := &DrawList{}
	al := q.Alpha()
	if al == 0 {
		return out
	}
	out.Rect(9, 0, 0, l.W, l.H, color.NRGBA{0, 0, 0, al})
	{ // 0x6E47B0: art and text are drawn while +0xBB < 4, i.e. through the whole fade-out, at the fade alpha
		name, str := "bg_qm", 1
		if q.Kind == QuitToWindows {
			name, str = "bg_qw", 2
		}
		c := color.NRGBA{255, 255, 255, al}
		out.SpriteTint(9, TableQuit, name, 0, 128, c)
		out.Num(9, FontScreenTitle, a.String("QUIT", str), 1000, 656, c) // 0x626080(1000, 656, ...)
	}
	return out
}
