package ui

import "strconv"

// Kill / goal-counter panel (kill interface, object 0xA50518, draw 0x6DF180,
// sprite table KILL 0x9D2B70) [C: 0x6DF180 decompile and dis 0x6DF5DA-0x6DF617].
// Two slots: slot 1 at (428, 8); slot 2 at (428, 8) when slot 1 is closed,
// else at (428, 51). Each draws "panel", the icon of its counter type and
// the counter text centred in (500, y+4)-(592, y+28), layer 6. Nothing is
// drawn during a cut scene (DAT_00A5D384).

// TableKill is the sprite table of the panel.
const TableKill = "KILL"

// Kill counter types (+0x12 / +0x13, the start_kill_interface argument).
const (
	KillCitizens       = 0 // "icon", DAT_00A5918D (citizens killed)
	KillFemaleCitizens = 1 // "ficon", DAT_00A59199
	KillHouses         = 2 // "hicon", DAT_00A591A5 (houses burnt)
	KillTimer          = 3 // "ticon", target seconds - scenario count time
	KillSaved          = 4 // "icon", DAT_00A591C8 (citizens saved)
	KillGold           = 5 // "gold", DAT_00A591B6 (barrels of gold)
)

// Kill panel geometry.
const (
	killX        = 428
	killY1       = 8
	killY2       = 51
	killTextX1   = 500
	killTextX2   = 592
	killTextDY   = 4
	killTextH    = 24
	killLayer    = 6
	killTimerMod = 3600
)

// killIcons is the icon sprite of each type.
var killIcons = [...]string{"icon", "ficon", "hicon", "ticon", "icon", "gold"}

// KillTextColor is the tint the port draws the counter with. The original
// passes the colour object 0x42A260(0xFF, 0, 0, 0) (bytes r, g, b, a: 0x5E95B0
// swaps bytes 0 and 2 into the vertex diffuse, so red with alpha 0) together
// with the text flags (0, 0, 0, 0) [dis 0x6DF5D0-0x6DF5F0]. The glyph quad
// 0x632A70 turns flags 2 and 3 into texture stage states through the tables
// 0xA1977C / 0xA19790 (state setup 0x5FA360): index 0 of both selects
// COLOROP = SELECTARG1 (texture) and ALPHAOP = SELECTARG1 (texture), so the
// vertex colour is not used at all and the glyphs show the font sheet's own
// colour and alpha. (Other text passes flags (0, 1, 2, 0): colour = diffuse,
// alpha = texture * diffuse.) White with full alpha is that unmodified sheet.
var KillTextColor = White

// KillSlot is one slot of the panel.
type KillSlot struct {
	Open bool
	Type int
	// Cur is the live counter of the type; for KillTimer it is the scenario
	// count time in ms (DAT_00A59171). Target is the slot's limit (+0xA /
	// +0xE, set_kill_citizen_limit / _2), seconds for KillTimer.
	Cur, Target int
}

// KillPanel is the draw model.
type KillPanel struct {
	Slots [2]KillSlot
	// Cut hides the panel (a cut scene is running).
	Cut bool
}

// killNumber is 0x58FCA0(v, 4): plain decimal digits without separators; a
// negative value is written as its magnitude in parentheses.
func killNumber(v int) string {
	if v < 0 {
		return "(" + strconv.Itoa(-v) + ")"
	}
	return strconv.Itoa(v)
}

// KillText is the counter text of a slot: "cur/target", or for the timer
// "%d:%d" of the remaining seconds (target - ms/1000, C integer division):
// (t % 3600) / 60 and (t % 3600) % 60, not zero padded.
func KillText(s KillSlot) string {
	if s.Type == KillTimer {
		t := (s.Target - s.Cur/1000) % killTimerMod
		return strconv.Itoa(t/60) + ":" + strconv.Itoa(t%60)
	}
	return killNumber(s.Cur) + "/" + killNumber(s.Target)
}

// BuildKillPanel draws the open slots.
func BuildKillPanel(a Assets, l Layout, m *KillPanel) *DrawList {
	out := &DrawList{}
	if m == nil || m.Cut {
		return out
	}
	slot := func(s KillSlot, y int) {
		out.Sprite(killLayer, TableKill, "panel", killX, y)
		if s.Type < 0 || s.Type >= len(killIcons) {
			// The switch has no case for the type: no icon, and the original
			// text call reads a buffer nothing wrote. No text is drawn here.
			return
		}
		out.Sprite(killLayer, TableKill, killIcons[s.Type], killX, y)
		out.BoxText(killLayer, FontKillCounter, KillText(s), killTextX1, y+killTextDY, killTextX2, y+killTextDY+killTextH, KillTextColor)
	}
	if m.Slots[0].Open {
		slot(m.Slots[0], killY1)
	}
	if m.Slots[1].Open {
		y := killY1
		if m.Slots[0].Open {
			y = killY2
		}
		slot(m.Slots[1], y)
	}
	return out
}
