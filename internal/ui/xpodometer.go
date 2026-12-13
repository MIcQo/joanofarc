package ui

import (
	"image/color"
	"strconv"
)

// XP odometer: the "+XP" gain display of the main HUD, push 0x6FE520 and draw
// 0x6FE660 [C i58 Q1]. It is not a world-space float: a sliding EXP label
// (EXPTEXT/EXPTEXT2) and big MGEXP digit sprites E<d>_<k> in the bottom-right
// corner. Gains queue (up to 9; later pushes are dropped) and show one at a
// time through five states:
//
//	0 odometer roll (sprite _1): one digit step per original frame;
//	1 one frame of _2;
//	2 _3, held until 1500 ms after it started;
//	3 one frame of _2 (the label starts sliding out when this is the last entry);
//	4 _1 shrinking and flying to (1020, 530) while fading over 300 ms, then pop.
//
// The original runs the machine once per rendered frame (about 500 fps). The
// port runs it once per XPFrameMs of game time [H: the 500 fps assumption,
// i58 Q1 "Fidelity choice"] and carries the remainder, so the sequence is the
// same for any frame length; Build only samples it.
const (
	XPFrameMs     = 2
	xpQueueMax    = 9
	xpHoldMs      = 1499 // state 2 leaves when clock - timer > 0x5DB
	xpFadeMs      = 300  // 0x9D7280
	xpLabelMs     = 200  // 0x9CFCA0
	xpLabelSlide  = 125  // 0x7D
	xpLabelBottom = 260  // H - 0x104
	xpDigitBottom = 320  // H - 0x140
	xpDigitPitch  = 80   // 0x50
	xpFlyBottom   = 294  // H - 0x126
	xpFlyX        = 1020 // 0x3FC, absolute
	xpFlyY        = 530  // 0x212, absolute
	xpDigitW      = 80.0 // 0x9CFC38
	xpDigitH      = 52.0 // 0x9DE8E4
)

type xpEntry struct {
	target, shown int
	digits        int
	state         int
	timer         int64
	timerSet      bool // state 2 stamps the timer on its first frame (timer == 0 test)
}

// XPOdometer is the HUD object fields +0x3C..+0xC0 of 0xA4D618.
type XPOdometer struct {
	q      []xpEntry
	now    int64 // odometer clock (ms), advanced in XPFrameMs frames
	acc    int64 // game ms not yet run as a frame
	labelT int64 // +0xBA label timer
}

// Push is 0x6FE520: queue a gain (dropped when 9 are queued).
func (o *XPOdometer) Push(v int) {
	if len(o.q) >= xpQueueMax {
		return
	}
	if len(o.q) == 0 {
		o.labelT = o.now
	}
	v = max(v, 0) // [H] gains are positive; 0x58FCA0 mode 4 of a negative value is not handled
	o.q = append(o.q, xpEntry{target: v, digits: len(strconv.Itoa(v))})
}

// Len is the queue count (+0xBE).
func (o *XPOdometer) Len() int { return len(o.q) }

// Advance runs the state machine for dtMs of game time.
func (o *XPOdometer) Advance(dtMs int64) {
	if dtMs <= 0 {
		return
	}
	o.acc += dtMs
	for o.acc >= XPFrameMs {
		o.acc -= XPFrameMs
		o.now += XPFrameMs
		if len(o.q) > 0 {
			o.frame()
		}
	}
}

func digitOf(v, i int) int {
	for ; i > 0; i-- {
		v /= 10
	}
	return v % 10
}

func pow10(i int) int {
	p := 1
	for ; i > 0; i-- {
		p *= 10
	}
	return p
}

// firstMismatch is the first digit (0 = units) where shown and target differ,
// or digits when every digit matches.
func (e *xpEntry) firstMismatch() int {
	for i := 0; i < e.digits; i++ {
		if digitOf(e.shown, i) != digitOf(e.target, i) {
			return i
		}
	}
	return e.digits
}

// frame is one pass of 0x6FE660 over slot 0 (only slot 0 animates).
func (o *XPOdometer) frame() {
	e := &o.q[0]
	switch e.state {
	case 0:
		i := e.firstMismatch()
		if i == e.digits {
			e.state = 1
			return
		}
		// Signed difference: a negative one adds 10^i and carries.
		if digitOf(e.target, i)-digitOf(e.shown, i) < 2 {
			e.shown += pow10(i)
		} else {
			e.shown += 2 * pow10(i)
		}
	case 1:
		e.state = 2
	case 2:
		if !e.timerSet {
			e.timer, e.timerSet = o.now, true
		}
		if o.now-e.timer > xpHoldMs {
			e.state = 3
			// The test runs per digit: with more than one digit the last
			// digit of this same frame already runs state 3.
			if e.digits > 1 {
				o.leaveHold(e)
			}
		}
	case 3:
		o.leaveHold(e)
	case 4:
		if xpFadeAlpha(o.now-e.timer) == 0 {
			o.q = o.q[1:] // the next entry starts next frame in state 0, shown 0
		}
	}
}

func (o *XPOdometer) leaveHold(e *xpEntry) {
	if len(o.q) == 1 {
		o.labelT = o.now // the label slides out with the last entry
	}
	e.timer = o.now
	e.state = 4
}

// xpFadeAlpha is ftol(255 - min(t, 300)/300*255).
func xpFadeAlpha(t int64) int {
	return int(255 - float64(min(max(t, 0), xpFadeMs))/xpFadeMs*255)
}

// BuildXPOdometer draws the label and slot 0 (layer 9, atlas MGEXP, white).
// The caller skips it in RTS mode (DAT_00A5B9F8 == 4).
func BuildXPOdometer(a Assets, l Layout, o *XPOdometer) *DrawList {
	out := &DrawList{}
	if len(o.q) == 0 {
		return out
	}
	e := &o.q[0]
	put := func(name string, x, y, w, h int, al uint8) {
		if w == 0 && h == 0 {
			if sp, ok := a.Sprite(TableMGEXP, name); ok {
				w, h = sp.Width, sp.Height
			}
		}
		out.Cmds = append(out.Cmds, Cmd{Kind: CmdSprite, Layer: 9, Table: TableMGEXP, Sprite: name, X: x, Y: y,
			DstW: w, DstH: h, Color: color.NRGBA{255, 255, 255, al}})
	}
	// Label (dis 0x6FE6A4..0x6FE85A).
	if e.state == 0 || e.state == 4 {
		t := min(max(o.now-o.labelT, 0), xpLabelMs)
		f := float64(t) / xpLabelMs
		if len(o.q) == 1 && e.state == 4 {
			f = 1 - float64(t)/xpLabelMs
		}
		name := "EXPTEXT"
		if f == 1 {
			name = "EXPTEXT2"
		}
		put(name, int(float64(l.W)-xpLabelSlide*f), l.H-xpLabelBottom, 0, 0, 255)
	} else {
		put("EXPTEXT2", l.W-xpLabelSlide, l.H-xpLabelBottom, 0, 0, 255)
	}
	digit := func(i int, k string) string { return "E" + strconv.Itoa(digitOf(e.shown, i)) + "_" + k }
	switch e.state {
	case 0:
		// Digits up to the first one still rolling; higher digits wait.
		last := min(e.firstMismatch(), e.digits-1)
		for i := 0; i <= last; i++ {
			put(digit(i, "1"), l.W-xpDigitPitch-xpDigitPitch*i, l.H-xpDigitBottom, 0, 0, 255)
		}
	case 1, 2, 3:
		k := "2"
		if e.state == 2 {
			k = "3"
		}
		for i := 0; i < e.digits; i++ {
			put(digit(i, k), l.W-xpDigitPitch-xpDigitPitch*i, l.H-xpDigitBottom, 0, 0, 255)
		}
	case 4:
		al := xpFadeAlpha(o.now - e.timer)
		f := float64(al) / 255
		x0 := l.W - xpDigitPitch - xpDigitPitch*(e.digits-1)
		xc := 1024 - (1024-x0)/2
		ys := l.H - xpFlyBottom
		X := int(float64(xc) + float64(xpFlyX-xc)*(1-f))
		Y := int(float64(ys) + float64(xpFlyY-ys)*(1-f))
		w, h := int(f*xpDigitW), int(f*xpDigitH)
		for i := 0; i < e.digits; i++ {
			x := int(float64(X) - (float64(i+1)-float64(e.digits)/2)*float64(w))
			if w > 0 && h > 0 {
				put(digit(i, "1"), x, Y-h/2, w, h, uint8(al))
			}
		}
	}
	return out
}
