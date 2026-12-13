package ui

import (
	"image/color"
	"strconv"
)

// Attack-combo page of the F1 card (ctor 0x6EF3D0, draw 0x6EF9E0, input
// 0x6F0A90, list build 0x6F0FE0) [C structure and geometry, S table
// attribution: docs/ghidra/i29-inventory-card.md sec 2.1]. Layer 2.

// TableAttCombo is the combo page's sprite table.
const TableAttCombo = "IATTCOMB"

// Combo page geometry [C ctor 0x6EF3D0].
const (
	ComboKnownRows = 10 // known list rows (y 105 + 28i)
	ComboLearnRows = 3  // learnable list rows (y 468 + 40i)
	comboLayer     = 2
	FontComboRow   = "Goudy12(18) black" // [S i9]
)

// comboRed is the bound-key colour of a known row (255,51,51).
var comboRed = color.NRGBA{255, 51, 51, 255}

// ComboRow is one known skill (slots == taken).
type ComboRow struct {
	Index int    // skill table entry index (0x50D640(8, 0, index))
	Name  string // UPITEM display name (def +0x25)
	Keys  []string
	Level int // learned (entry +6)
}

// LearnRow is one learnable skill (slots > 0, slots != taken, prerequisite known).
type LearnRow struct {
	Index int
	Name  string
	Cost  int // def +0x5B
}

// ComboModel is the page's state: both lists (sorted by name), the scroll
// offsets, the hovered known row and the unit's combo points.
type ComboModel struct {
	Known       []ComboRow
	Learnable   []LearnRow
	KnownScroll int // +0x427F
	LearnScroll int // +0x44E0
	ComboPoints int // unit +0x12A
	// MouseX/MouseY/MouseDown are the cursor in canvas pixels.
	MouseX, MouseY int
	MouseDown      bool
}

// ComboKnownRect is the backdrop of known row i (LIST_*, 392x24).
func ComboKnownRect(i int) Rect { return Rect{349, 105 + 28*i, 392, 24} }

// ComboAddRect is the ADD button on known row i.
func ComboAddRect(i int) Rect { return Rect{695, 108 + 28*i, 19, 19} }

// ComboLearnRect is the LEARN button of learnable row k.
func ComboLearnRect(k int) Rect { return Rect{726, 471 + 40*k, 56, 20} }

// Learnable-list scroll arrows (COMMELE SBUP / SBDW, 24x24).
var (
	ComboUpRect   = Rect{448, 420, 24, 24}
	ComboDownRect = Rect{648, 420, 24, 24}
)

// Known-list scroll widget [C: i52 row combo.go:70, i56 row 40]: 0x6EF3D0
// lays out the vertical widget 0x761AE0(x 744, y 105, page 10) with the style
// 0x761990: up arrow sbup_* (748,109), down arrow sbdw_* (748,356), the
// sbvb_top / sbvb_ce / sbvb_dw track (758,136)-(762,354) with 4 px end caps,
// and the 20x20 sb_bull thumb on the slider 0x62C750 whose band is
// (748,136)-(768,349). All of them are COMMELE sprites; SRBAR (744,105) is
// the page backdrop behind them.
//
// The slider (0x62C750) has min 0, max = known count - 1 (0x6F0FE0 l.81), a
// page of 10 and a thumb length +0x71 of 0, so [C: 0x62CFB0, 0x62D2F0]:
//
//	thumb top = clamp(136 + (value * 214) / count, 136, 349)
//	value     = clamp(((214 + (y - 136) * count * 2) / 214) / 2, 0, count - 10)
//
// (C integer division). A press anywhere in the band sets the value at the
// pointer, and a drag follows it (0x62C930).
const (
	comboSBX, comboSBY       = 748, 136 // slider band top-left
	comboSBW                 = 20
	comboSBBottom            = 349
	comboSBLen               = comboSBBottom - comboSBY + 1 // 214
	comboTrackX, comboTrackY = 758, 136                     // sbvb track
	comboTrackH              = 354 - 136
	comboCap                 = 4
)

// Known-list arrows (0x761AE0 vertical branch: 20x20 at (748,109), (748,356)).
var (
	ComboKnownUpRect   = Rect{748, 109, 20, 20}
	ComboKnownDownRect = Rect{748, 356, 20, 20}
)

// ComboKnownTrack is the hit rectangle of the known-list slider band.
func ComboKnownTrack(_ Assets) Rect {
	return Rect{comboSBX, comboSBY, comboSBW, comboSBLen}
}

// KnownScrollAt is 0x62D2F0: the known-list offset of a canvas y in the band.
func (m *ComboModel) KnownScrollAt(y int) int {
	n := len(m.Known)
	span := n - ComboKnownRows
	if span <= 0 {
		return 0
	}
	v := ((comboSBLen + (y-comboSBY)*n*2) / comboSBLen) / 2
	return min(max(v, 0), span)
}

// knownThumbY is 0x62CFB0: the thumb top for the current offset.
func (m *ComboModel) knownThumbY() int {
	n := len(m.Known)
	if n-1 < ComboKnownRows-1 || n < 1 { // 0x62CF70: no range, the thumb rests at the top
		return comboSBY
	}
	return min(max(comboSBY+m.KnownScroll*comboSBLen/n, comboSBY), comboSBBottom)
}

// HoverKnown is the visible known row under the cursor (+0x44DE), -1 none.
func (m *ComboModel) HoverKnown() int {
	for i := 0; i < ComboKnownRows && m.KnownScroll+i < len(m.Known); i++ {
		if ComboKnownRect(i).Contains(float32(m.MouseX), float32(m.MouseY)) {
			return i
		}
	}
	return -1
}

// CanAdd reports the ADD button on visible known row i: learned < 10 and
// combo points left.
func (m *ComboModel) CanAdd(i int) bool {
	k := m.KnownScroll + i
	return i >= 0 && k < len(m.Known) && m.Known[k].Level < 10 && m.ComboPoints != 0
}

func (m *ComboModel) art(prefix string, r Rect, ot, ov, dw string) string {
	if !r.Contains(float32(m.MouseX), float32(m.MouseY)) {
		return prefix + ot
	}
	if m.MouseDown {
		return prefix + dw
	}
	return prefix + ov
}

// BuildCombo draws the page.
func BuildCombo(a Assets, m *ComboModel) *DrawList {
	out := &DrawList{}
	out.Sprite(comboLayer, TableCard, "panel", 324, 8)
	out.Sprite(comboLayer, TableAttCombo, "srbar", 744, 105)
	if m == nil {
		m = &ComboModel{}
	}
	// Scroll widget 0x763530: arrows, the capped track, then the thumb. The
	// sprites are 24x24 in COMMELE while the widget rects are 20x20; they are
	// drawn 1:1 at the rect origin [S].
	out.Sprite(comboLayer, TableCommonEle, m.art("sbup_", ComboKnownUpRect, "out", "ov", "dw"), ComboKnownUpRect.X, ComboKnownUpRect.Y)
	out.Sprite(comboLayer, TableCommonEle, m.art("sbdw_", ComboKnownDownRect, "out", "ov", "dw"), ComboKnownDownRect.X, ComboKnownDownRect.Y)
	out.Sprite(comboLayer, TableCommonEle, "sbvb_top", comboTrackX, comboTrackY)
	out.SpriteCrop(comboLayer, TableCommonEle, "sbvb_ce", comboTrackX, comboTrackY+comboCap, 4, comboTrackH-2*comboCap)
	out.Sprite(comboLayer, TableCommonEle, "sbvb_dw", comboTrackX, comboTrackY+comboTrackH-comboCap)
	out.Sprite(comboLayer, TableCommonEle, "sb_bull", comboSBX, m.knownThumbY())
	hover := m.HoverKnown()
	// 0x6EF9E0 l.76-80: row k's ATT_ backdrop and LEARN button are drawn only
	// when the learn slot exists (+0x44D8 + 2k != -1) [C: i56 row 41]; the
	// backdrop shows ATT_OV while hovered and while pressed (0x6211D0 normal
	// ATT_OT, down ATT_OV, over ATT_OV) [C: i56 row 42].
	for k := 0; k < ComboLearnRows && m.LearnScroll+k < len(m.Learnable); k++ {
		out.Sprite(comboLayer, TableAttCombo, m.art("att_", Rect{348, 468 + 40*k, 360, 24}, "ot", "ov", "ov"), 348, 468+40*k)
	}
	for i := 0; i < ComboKnownRows; i++ {
		name := "list_ot"
		if i == hover {
			name = "list_ov"
		}
		out.Sprite(comboLayer, TableAttCombo, name, 349, 105+28*i)
	}
	if hover >= 0 && m.CanAdd(hover) {
		out.Sprite(comboLayer, TableCommonEle, m.art("add_", ComboAddRect(hover), "ot", "ov", "dw"), 695, 108+28*hover)
	}
	out.Sprite(comboLayer, TableCommonEle, m.art("sbup_", ComboUpRect, "out", "ov", "dw"), ComboUpRect.X, ComboUpRect.Y)
	out.Sprite(comboLayer, TableCommonEle, m.art("sbdw_", ComboDownRect, "out", "ov", "dw"), ComboDownRect.X, ComboDownRect.Y)

	f, _ := a.Font(FontComboRow)
	width := func(s string) int {
		if f == nil {
			return 0
		}
		return MeasureText(f, s)
	}
	for i := 0; i < ComboKnownRows && m.KnownScroll+i < len(m.Known); i++ {
		r := m.Known[m.KnownScroll+i]
		x, y := 352, 110+28*i
		out.Text(comboLayer, FontComboRow, r.Name, x, y, White)
		if len(r.Keys) > 0 {
			x += width(r.Name)
			out.Text(comboLayer, FontComboRow, " (", x, y, White)
			x += width(" (")
			for _, k := range r.Keys {
				c := comboRed
				if k == "+" {
					c = White
				}
				out.Text(comboLayer, FontComboRow, k, x, y, c)
				x += width(k)
			}
			out.Text(comboLayer, FontComboRow, ")", x, y, White)
		}
		out.BoxText(comboLayer, FontComboRow, strconv.Itoa(r.Level), 617, 105+28*i, 740, 127+28*i, White)
	}
	for k := 0; k < ComboLearnRows && m.LearnScroll+k < len(m.Learnable); k++ {
		r := m.Learnable[m.LearnScroll+k]
		out.Text(comboLayer, FontComboRow, r.Name, 352, 470+40*k, White)
		out.Num(comboLayer, FontComboRow, Format(a.String("ATTCOMB", 1), r.Cost), 706, 473+40*k, White)
		out.Sprite(comboLayer, TableAttCombo, m.art("learn_", ComboLearnRect(k), "ot", "ov", "dw"), 726, 471+40*k)
	}
	out.Sprite(comboLayer, TableAttCombo, "bg", 344, 32) // heading art, drawn last
	return out
}

// ComboAction is a click result of the combo page.
type ComboAction struct {
	Add   int // skill entry index to raise (0x50D640(8)), -1 none
	Learn int // skill entry index to learn (0x4949F0), -1 none
}

// ComboClick resolves a left click: ADD on the hovered known row, LEARN on a
// learnable row, the scroll arrows (down only while more than 3 remain).
func (m *ComboModel) ComboClick(x, y int) ComboAction {
	act := ComboAction{Add: -1, Learn: -1}
	fx, fy := float32(x), float32(y)
	if h := m.HoverKnown(); h >= 0 && m.CanAdd(h) && ComboAddRect(h).Contains(fx, fy) {
		act.Add = m.Known[m.KnownScroll+h].Index
		return act
	}
	for k := 0; k < ComboLearnRows && m.LearnScroll+k < len(m.Learnable); k++ {
		if ComboLearnRect(k).Contains(fx, fy) {
			act.Learn = m.Learnable[m.LearnScroll+k].Index
			return act
		}
	}
	n := len(m.Known)
	switch { // known-list arrows: one row per click [H: 0x762A00 step not read]
	case ComboKnownUpRect.Contains(fx, fy):
		m.KnownScroll = max(0, m.KnownScroll-1)
		return act
	case ComboKnownDownRect.Contains(fx, fy):
		m.KnownScroll = max(0, min(m.KnownScroll+1, n-ComboKnownRows))
		return act
	}
	total := len(m.Learnable)
	switch {
	case total >= 4 && ComboUpRect.Contains(fx, fy) && m.LearnScroll > 0:
		m.LearnScroll--
	case total >= 4 && ComboDownRect.Contains(fx, fy) && total-m.LearnScroll > 3:
		m.LearnScroll++
	}
	return act
}
