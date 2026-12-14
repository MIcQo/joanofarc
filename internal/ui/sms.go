package ui

import "image/color"

// SMS ticker (i_sms.cpp, queue 0x6E5700, state machine 0x6E5280) [C: i10 Q1c,
// i22 addendum B3]. It carries pickups, "entering/leaving" notices and "Loading
// map...". Nothing in it is logged. The text and its bar slide in from the left
// edge (2700 px/s, accel -1000), hold for the show time, then the text eases out
// (accel +1600) and the bar follows once the text has moved 20 % of its width.

// Rows of the SMS text table (0x9D6300, 15 rows, 1-based).
const (
	SMSEntering      = 1  // "You are now entering %1s."
	SMSLeaving       = 2  // "You are now leaving %1s."
	SMSPickedUp      = 3  // "You have picked up %1s."
	SMSGiven         = 4  // "You have been given %1s!"
	SMSBarrel        = 11 // "You have collected %1d barrel of gold"
	SMSBarrels       = 12 // "You have collected %1d barrels of gold"
	SMSLoading       = 13 // "Loading map..."
	SMSLoaded        = 14 // "Map loaded."
	SMSDestroyed     = 15 // "The %1s has been destroyed."
	smsDefaultShow   = 3000
	smsKindInterrupt = 2 // kinds 1 and 2 interrupt the current head
)

// SMSNode is one queued line (0x14-byte node {text, kind, flag}).
type SMSNode struct {
	Text string
	Kind int
	Flag int
}

// SMS geometry and motion [C i22 addendum B3].
const (
	smsTextY     = 518 // W1 text widget
	smsBarY      = 516 // W2 sprite QLC_BAR
	smsInSpeed   = 2700.0
	smsInAccel   = -1000.0
	smsOutAccel  = 1600.0
	smsFadeRate  = 1.5
	smsBarLeaves = -0.2 // the bar leaves when the text passed 20 % of its width
	// FontSMS is the text font; the vertex tint (0,0,0,255) is black.
	FontSMS = "Goudy14(22) white"
	// TableSMS / SpriteSMSBar: the bar sprite lives in table QSAVE [C: i32 sec 2];
	// the size is read from it, never hard coded.
	TableSMS     = "QSAVE"
	SpriteSMSBar = "QLC_BAR"
)

// SMS states of obj+0x176.
const (
	smsStart   = 0 // widgets start sliding in
	smsSliding = 2 // waiting for both to arrive
	smsHold    = 3 // text held for ShowMs
	smsOutText = 4 // the text slides out
	smsOutBar  = 5 // the bar slides out; pop at the end
)

// SMSTicker is the queue. Head is the line being shown; W1 is the text widget
// and W2 the bar sprite (the animator of 0x61E020 / 0x61F1B0).
type SMSTicker struct {
	Nodes []SMSNode
	// ShowMs is how long the head is held once it has arrived (+0x17C, 3000 ms
	// by default).
	ShowMs int
	// HeldMs accumulates real ms of the hold (+0x178).
	HeldMs int
	// W1/W2 are the text and bar widgets; Measure gives the text pixel width
	// (0x624F00); without it the width is taken as 0 and the slides are instant.
	W1, W2  Tween
	Measure func(text string) int

	state   int
	started bool
	width   int
}

// Push is 0x6E5700: with flag 1 every queued node with flag 1 is dropped first;
// kinds 1 and 2 interrupt (dismiss the head, insert at the head and restart the
// slide from off screen), others are appended at the tail.
func (t *SMSTicker) Push(text string, kind, flag int) {
	if t.ShowMs == 0 {
		t.ShowMs = smsDefaultShow
	}
	if flag == 1 {
		kept := t.Nodes[:0]
		for _, n := range t.Nodes {
			if n.Flag != 1 {
				kept = append(kept, n)
			}
		}
		t.Nodes = kept
	}
	n := SMSNode{Text: text, Kind: kind, Flag: flag}
	if kind == 1 || kind == smsKindInterrupt {
		if len(t.Nodes) > 0 {
			t.Nodes = t.Nodes[1:] // 0x6E5D00 dismisses the current head
		}
		t.Nodes = append([]SMSNode{n}, t.Nodes...)
		t.HeldMs, t.started = 0, false
		return
	}
	t.Nodes = append(t.Nodes, n)
}

// Clear is 0x6E5E00: every queued node is dismissed and the state returns
// to 0 (the quick-load strip empties the ticker before it slides in).
func (t *SMSTicker) Clear() {
	t.Nodes, t.started, t.state, t.HeldMs = nil, false, smsStart, 0
}

// begin readies the head: both widgets invisible and off screen at -width.
func (t *SMSTicker) begin() {
	t.width = 0
	if t.Measure != nil {
		t.width = t.Measure(t.Nodes[0].Text)
	}
	t.W1 = Tween{X: -t.width, Y: smsTextY, W: t.width}
	t.W2 = Tween{X: -t.width, Y: smsBarY, W: t.width}
	t.state, t.HeldMs, t.started = smsStart, 0, true
}

// Advance runs the slide state machine by a frame's real dt.
func (t *SMSTicker) Advance(dtMs int) {
	if len(t.Nodes) == 0 {
		return
	}
	if !t.started {
		t.begin()
	}
	t.W1.Advance(int64(dtMs))
	t.W2.Advance(int64(dtMs))
	for guard := 0; guard < 8; guard++ {
		switch t.state {
		case smsStart:
			for _, w := range []*Tween{&t.W2, &t.W1} {
				w.Fade(1, smsFadeRate, false, 0)
				w.Move(0, w.Y, smsInSpeed, smsInAccel, false, 0)
			}
			t.state = smsSliding
			continue
		case smsSliding:
			if t.W1.X == 0 && t.W1.Alpha == 1 && t.W2.X == 0 && t.W2.Alpha == 1 {
				t.state, t.HeldMs = smsHold, 0
				continue
			}
		case smsHold:
			t.HeldMs += dtMs
			dtMs = 0 // counted once
			if t.HeldMs >= t.ShowMs {
				t.W1.Fade(0, smsFadeRate, false, 0)
				t.W1.Move(-t.width, smsTextY, 0, smsOutAccel, false, 0)
				t.state = smsOutText
				continue
			}
		case smsOutText:
			if float64(t.W1.X) <= float64(t.width)*smsBarLeaves {
				t.W2.Fade(0, smsFadeRate, false, 0)
				t.W2.Move(-t.width, smsBarY, 0, smsOutAccel, false, 0)
				t.state = smsOutBar
				continue
			}
		case smsOutBar:
			if t.W1.X == -t.width && t.W2.X == -t.width {
				t.Nodes = t.Nodes[1:] // 0x6E5D00
				t.started = false
				if len(t.Nodes) > 0 {
					t.begin()
				}
			}
		}
		return
	}
}

// HeadKind is 0x6E6010: the kind of the line being shown, 0 when the queue
// is empty.
func (t *SMSTicker) HeadKind() int {
	if len(t.Nodes) == 0 {
		return 0
	}
	return t.Nodes[0].Kind
}

// Holding reports the state +0x176 == 3 (DAT_00A48C5E for the mission
// ticker 0xA48AE8): the shown line has slid in and is held.
func (t *SMSTicker) Holding() bool {
	return len(t.Nodes) > 0 && t.started && t.state == smsHold
}

// SetHeadText is 0x6298C0 on the text widget W1: the shown line takes text;
// the measured width (+0x180) and the state are kept. Nothing happens on an
// empty queue.
func (t *SMSTicker) SetHeadText(text string) {
	if len(t.Nodes) > 0 {
		t.Nodes[0].Text = text
	}
}

// Head is the line currently shown, "" when empty.
func (t *SMSTicker) Head() string {
	if len(t.Nodes) == 0 {
		return ""
	}
	return t.Nodes[0].Text
}

// SMSSuppressed reports the modal gate: the ticker is not drawn while the
// cut-scene object is active (DAT_00A5D384) or another modal flag is set.
func SMSSuppressed(cutActive bool) bool { return cutActive }

// BuildSMS draws the ticker at the bottom of the 1024 x 768 canvas (absolute
// constants: bar y 516, text y 518): the bar sprite, then the text in the black
// vertex tint, both at their widget alpha.
func BuildSMS(a Assets, l Layout, t *SMSTicker) *DrawList {
	out := &DrawList{}
	if len(t.Nodes) == 0 || !t.started || (t.W1.Alpha <= 0 && t.W2.Alpha <= 0) {
		return out
	}
	if t.W2.Alpha > 0 {
		out.SpriteTint(9, TableSMS, SpriteSMSBar, t.W2.X, smsBarY, color.NRGBA{255, 255, 255, alphaByte(t.W2.Alpha)})
	}
	if t.W1.Alpha > 0 {
		out.Text(9, FontSMS, t.Nodes[0].Text, t.W1.X, smsTextY, color.NRGBA{0, 0, 0, alphaByte(t.W1.Alpha)})
	}
	return out
}
