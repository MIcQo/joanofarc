package ui

import (
	"image/color"
	"math"
)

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
	quitRate   = 6.0  // alpha per second
	quitHoldMS = 1000 // fade-out delay
)

// QuitFadeModel is the fade object: a six-state machine around an alpha tween
// (0x620810) fed with the real frame time [C i39 2.9]. States 1, 2, 4 and 5
// last one frame each.
type QuitFadeModel struct {
	Kind   int
	TimeMS int64
	state  int
	val    float64 // widget alpha 0..1
	acc    float64 // sub-step accumulator of the tween
	target float64
	delay  float64 // ms
	active bool
	// unloaded is set (once) in state 2: the engine unloads the scenario then
	// (0x41C780(0)).
	unloaded, reported bool
}

// NewQuitFade starts a fade: the alpha tween to 1 at 6 per second.
func NewQuitFade(kind int) *QuitFadeModel {
	return &QuitFadeModel{Kind: kind, target: 1, active: true}
}

// tick is 0x620810 with accel 0: delay first, then acc += rem / 1000 * speed
// and the clamped step; the value is exactly the target when it arrives.
func (q *QuitFadeModel) tick(dtMS int64) {
	if !q.active {
		return
	}
	if q.target == q.val {
		q.active = false
		return
	}
	dt := float64(dtMS)
	if q.delay > dt {
		q.delay -= dt
		return
	}
	rem := dt - q.delay
	q.delay = 0
	if rem == 0 {
		return
	}
	q.acc += rem / 1000 * quitRate
	dist := math.Abs(q.target - q.val)
	step := math.Max(0, math.Min(q.acc, dist))
	q.acc -= step
	if q.target > q.val {
		q.val += step
	} else {
		q.val -= step
	}
	if dist-step <= 0 {
		q.val = q.target
	}
}

// Advance runs one frame of dtMS real milliseconds.
func (q *QuitFadeModel) Advance(dtMS int64) {
	if q.state >= 6 {
		return
	}
	q.TimeMS += dtMS
	q.tick(dtMS)
	switch q.state {
	case 0:
		if q.val == 1 {
			q.state = 1
		}
	case 1:
		q.state = 2
	case 2:
		q.unloaded = true
		q.target, q.delay, q.acc, q.active = 0, quitHoldMS, 0, true
		q.state = 3
	case 3:
		if q.val == 0 {
			q.state = 4
		}
	case 4:
		q.state = 5
	case 5:
		q.state = 6
	}
}

// UnloadNow reports (once) that the screen is fully black: the scenario unloads.
func (q *QuitFadeModel) UnloadNow() bool {
	if q.reported || !q.unloaded {
		return false
	}
	q.reported = true
	return true
}

// Done is the end of state 5: the mode change runs.
func (q *QuitFadeModel) Done() bool { return q.state >= 6 }

// Alpha is the black overlay's opacity 0..255; states 4 and 5 redraw full
// black.
func (q *QuitFadeModel) Alpha() uint8 {
	if q.state >= 4 {
		return 255
	}
	return uint8(max(0, min(255, int(q.val*255))))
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
		out.Num(9, FontCardName, a.String("QUIT", str), 1000, 656, c) // 0x626080(1000, 656, ...)
	}
	return out
}
