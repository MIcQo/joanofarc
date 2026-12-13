package ui

import (
	"image/color"
	"strconv"
	"strings"
)

// Workshop screen (i_work.cpp: ctor 0x6E8F40, open 0x6ED3E0 -> 0x6EA020,
// input 0x6EC480, confirm 0x6EA1A0, content draw 0x6EA310, row frame
// 0x6EE210, detail pane 0x6EE790, BUILD/CANCEL 0x6ED650, HELP 0x6EDCE0)
// [C: i32 1.3 / 1.4, i41 1.2, h5 workshop rows, decompile of the functions
// above]. Up to four rows (one per buildable type of the place's recruit list)
// at (36, 104 + 100*i), the detail pane at (635, 91), BUILD (651,702), CANCEL
// (814,702) and HELP (38,702), all 156 x 44. All sprites are in table
// BARRACK except the ICON_1 / ICON_2 frames (MESSAGE) and the arrows
// (COMMELE2). The slides (rows from y -100 and the pane from x 1024 at
// 3500 px/s, the hovered row's portrait and arrows by 76 px at 300 px/s) are
// FacSlide (facslide.go) [C: 0x6ECE80 l.53-63, 0x6EC480 l.50-63]; a nil slide
// draws the settled screen.

// Shared tables and geometry of the barrack and workshop screens.
const (
	TableBarrack = "BARRACK"

	facRowX, facRowY0, facRowPitch = 36, 104, 100
	facRowW, facRowH               = 512, 100
	facRowHoverExtra               = 76 // 0x593980(x, y, x2 + 0x4C, y2)
	facPortraitX, facPortraitHover = 472, 548
	facArrowX, facArrowHover       = 492, 568
	facAddDY, facDelDY             = 20, 52
	facArrowW, facArrowH           = 36, 28
	facPaneX, facPaneY             = 635, 91
	facBtnW, facBtnH               = 156, 44
	facOKX, facCancelX, facHelpX   = 651, 814, 38
	facBtnY                        = 702
	facSlotX, facSlotPitch         = 30, 75

	// FontFacRow is the row text and pane text (Goudy14(22) white, i28 Q4 rows 0x6EA310 / 0x6EE790).
	FontFacRow = FontScreenBody
	// FontFacLabel is the row label and type word font (Goudy12 Bold Black, 0x6EE210).
	FontFacLabel = FontScreenBoldBlack
)

var (
	facGrey  = color.NRGBA{0x20, 0x20, 0x20, 255} // titles and row labels (0x42A260(0x20,0x20,0x20))
	facBlack = color.NRGBA{0, 0, 0, 255}
)

// Facility screen button ids.
const (
	FacOK     = "fac_ok"     // BUILD / RECRUIT (Enter): confirm and close
	FacCancel = "fac_cancel" // CANCEL (Esc): close
	FacHelp   = "fac_help"   // workshop HELP
	facAdd    = "fac_add"    // "fac_add0".. row add arrows (aw_r)
	facDel    = "fac_del"    // "fac_del0".. row remove arrows (aw_l)
)

// FacRowArrow parses an add / remove arrow id: row index and add = true.
func FacRowArrow(id string) (row int, add, ok bool) {
	for _, p := range [2]string{facAdd, facDel} {
		if strings.HasPrefix(id, p) {
			if n, err := strconv.Atoi(id[len(p):]); err == nil {
				return n, p == facAdd, true
			}
		}
	}
	return 0, false, false
}

// FacHoverRow is the 0x6EC480 / 0x6BF630 hover test: the row whose rect,
// widened by 76 px to the right, holds the cursor (-1 none).
func FacHoverRow(n int, x, y float32) int {
	for i := 0; i < n; i++ {
		r := Rect{facRowX, facRowY0 + facRowPitch*i, facRowW + facRowHoverExtra, facRowH}
		if r.Contains(x, y) {
			return i
		}
	}
	return -1
}

// facRowButtons are the add / remove arrows of n rows (the hovered row's
// arrows rest at x 568, the others at 492; with a slide, where the arrow
// widgets are now) and the bottom buttons.
func facRowButtons(n, hoverRow int, okLabel, cancelLabel string, sl *FacSlide) []Button {
	var bs []Button
	for i := 0; i < n; i++ {
		_, x, _, _ := sl.hoverWidgets(i, hoverRow)
		if sl == nil && i != hoverRow {
			x = facArrowX
		}
		y := facRowY0 + facRowPitch*i
		bs = append(bs,
			Button{ID: facAdd + strconv.Itoa(i), Rect: Rect{x, y + facAddDY, facArrowW, facArrowH}},
			Button{ID: facDel + strconv.Itoa(i), Rect: Rect{x, y + facDelDY, facArrowW, facArrowH}})
	}
	return append(bs,
		Button{ID: FacOK, Rect: Rect{facOKX, facBtnY, facBtnW, facBtnH}, Label: okLabel},
		Button{ID: FacCancel, Rect: Rect{facCancelX, facBtnY, facBtnW, facBtnH}, Label: cancelLabel})
}

// facDrawRows draws the row frames (0x6EE210 / 0x6C0C00: I_OT, I_OV when
// hovered, graybar, the four grey labels at y+48) and the hover widgets
// (ia_ov frame and arrows, hidden while transparent). The frame follows the
// slot widget's slide and alpha.
func facDrawRows(out *DrawList, n, hoverRow int, labels [4]string, hover string, pressed bool, sl *FacSlide) {
	for i := 0; i < n; i++ {
		x, y := facRowX, facRowY0+facRowPitch*i
		dy, ra := sl.rowShift(i)
		s := len(out.Cmds)
		spr := "i_ot"
		if i == hoverRow {
			spr = "i_ov"
		}
		out.Sprite(3, TableBarrack, spr, x, y)
		out.Sprite(3, TableBarrack, "graybar", x+92, y+40)
		for k, dx := range [4]int{96, 200, 304, 408} {
			out.Text(3, FontFacLabel, labels[k], x+dx, y+48, facGrey)
		}
		out.adjust(s, len(out.Cmds), 0, dy, ra)
		px, ax, pa, aa := sl.hoverWidgets(i, hoverRow)
		if pa > 0 {
			s = len(out.Cmds)
			out.Sprite(3, TableBarrack, "ia_ov", px, y)
			out.adjust(s, len(out.Cmds), 0, 0, pa)
		}
		if aa > 0 {
			s = len(out.Cmds)
			add, del := facAdd+strconv.Itoa(i), facDel+strconv.Itoa(i)
			out.Sprite(3, TableCommon2, "aw_r"+stateOf(add, hover, pressed).suffix(), ax, y+facAddDY)
			out.Sprite(3, TableCommon2, "aw_l"+stateOf(del, hover, pressed).suffix(), ax, y+facDelDY)
			out.adjust(s, len(out.Cmds), 0, 0, aa)
		}
	}
}

// facDrawContent is the content pass (0x6EA310 / 0x6BDEA0): content(i, x, y)
// draws row i at its resting origin and follows the slot's slide and alpha.
func facDrawContent(out *DrawList, n int, sl *FacSlide, content func(i, x, y int)) {
	for i := 0; i < n; i++ {
		dy, ra := sl.rowShift(i)
		s := len(out.Cmds)
		content(i, facRowX, facRowY0+facRowPitch*i)
		out.adjust(s, len(out.Cmds), 0, dy, ra)
	}
}

// facPaneDraw runs draw (the pane and its content at the resting pane origin)
// and applies the pane's slide and alpha.
func facPaneDraw(out *DrawList, sl *FacSlide, draw func()) {
	dx, a := sl.paneShift()
	s := len(out.Cmds)
	draw()
	out.adjust(s, len(out.Cmds), dx, 0, a)
}

// facFaded runs draw (widgets that only fade with the pane) with the pane alpha.
func facFaded(out *DrawList, sl *FacSlide, draw func()) {
	_, a := sl.paneShift()
	s := len(out.Cmds)
	draw()
	out.adjust(s, len(out.Cmds), 0, 0, a)
}

// facDrawButton is 0x6ED650 / 0x6C0570 (B_OT / B_OV / B_DW, the CHECK icon
// on the confirm button, CROSS on CANCEL, the label at +40,+10) and 0x6EDCE0
// for HELP (H_OT / H_OV / H_DW, no icon).
func facDrawButton(out *DrawList, b Button, prefix, icon, hover string, pressed bool) {
	st := stateOf(b.ID, hover, pressed)
	out.Sprite(3, TableBarrack, prefix+st.suffix(), b.Rect.X, b.Rect.Y)
	if icon != "" {
		out.Sprite(3, TableBarrack, icon, b.Rect.X+5, b.Rect.Y+8)
	}
	d := 0
	if st == BtnDown {
		d = 1 // [C: 0x6ED650 l.165-185, 0x590A20] the pressed label offset (0x590A20 of the pressed scale) is taken as 1 px
	}
	out.Text(3, FontPopupButton, b.Label, b.Rect.X+40+d, b.Rect.Y+10+d, White)
}

// facIconFrame draws a 72 px icon between the MESSAGE ICON_1 / ICON_2 frames.
func facIconFrame(out *DrawList, table, icon string, x, y int) {
	out.Sprite(3, TableMessage, "icon_1", x, y)
	if icon != "" {
		out.Sprite(3, table, icon, x, y)
	}
	out.Sprite(3, TableMessage, "icon_2", x, y)
}

// facPips draws n attribute pips of a sprite 18 px apart.
func facPips(out *DrawList, sprite string, n, x, y int) {
	for k := 0; k < n; k++ {
		out.Sprite(3, TableBarrack, sprite, x+18*k, y)
	}
}

// ---- workshop ---------------------------------------------------------------

// WorkshopRow is one buildable type: the unit type record fields the row shows.
type WorkshopRow struct {
	Code string // unit type code (CANNON, FAUCONNEAU, BATTERRAM, TREBUCHET)
	Name string // type +0xB4 (Name)
	// Gold is type +0x161 (Gold), Resource +0x165 (Resource): the per-unit
	// cost of fund mode 0 and of modes 1 / 2.
	Gold, Resource int
	Ranged         bool    // type +0x177 (SRangeWeaponId) >= 1: RANGE, else MELEE
	Attack         int     // type +0x17D (Dexterity)
	Defense        int     // type +0x17F (Defense)
	Mobility       float32 // type +0xA0 (RunSpeed)
	// Built is the place's per-type built counter +0xDC (ui +0x52); Wanted
	// is the screen's selection ui +0x62.
	Built, Wanted int
}

// WorkshopModel is the open screen (ui object of 0x6E8F40).
type WorkshopModel struct {
	Mode     int    // place +0x79: 0 gold, 1 iron, 2 wood
	Location string // recruit list +0x2B
	Rows     []WorkshopRow
	// Budget (+0x41) is the gold (mode 0) or the workshop fund +0x2F0A;
	// Pending (+0x45) the selection's cost; Total (+0x49) built + wanted;
	// Capacity the place's slot count +0x7D (12).
	Budget, Pending, Total, Capacity int
	Help                             *Popup // the help popup (+0x51), nil when closed
	Hover                            string
	HoverRow                         int // -1 none
	Pressed                          bool
	// Slide is the open / close animation (nil: drawn settled).
	Slide *FacSlide
}

// NewWorkshop is the open 0x6EA020: Total = sum of the built counters, the
// selection cleared, Pending 0.
func NewWorkshop(mode int, location string, budget, capacity int, rows []WorkshopRow) *WorkshopModel {
	m := &WorkshopModel{Mode: mode, Location: location, Budget: budget, Capacity: capacity, Rows: rows, HoverRow: -1}
	for i := range m.Rows {
		m.Rows[i].Wanted = 0
		m.Total += m.Rows[i].Built
	}
	return m
}

// Cost is the per-unit cost of row i: +0x161 in mode 0, +0x165 in modes 1
// and 2 (i41 1.2: wood uses the iron field).
func (m *WorkshopModel) Cost(i int) int {
	if m.Mode == 0 {
		return m.Rows[i].Gold
	}
	return m.Rows[i].Resource
}

// Add is the aw_r branch of 0x6EC480: refused when the slots are full
// (Capacity <= Total) or the budget cannot pay Pending + cost.
func (m *WorkshopModel) Add(i int) bool {
	if i < 0 || i >= len(m.Rows) || m.Capacity <= m.Total || m.Budget < m.Pending+m.Cost(i) {
		return false
	}
	m.Pending += m.Cost(i)
	m.Rows[i].Wanted++
	m.Total++
	return true
}

// Remove is the aw_l branch: needs Wanted >= 1.
func (m *WorkshopModel) Remove(i int) bool {
	if i < 0 || i >= len(m.Rows) || m.Rows[i].Wanted < 1 {
		return false
	}
	m.Pending -= m.Cost(i)
	m.Rows[i].Wanted--
	m.Total--
	return true
}

// Wanted lists the selection per row (the enqueue counts of 0x6EA1A0).
func (m *WorkshopModel) Wanted() []int {
	w := make([]int, len(m.Rows))
	for i, r := range m.Rows {
		w[i] = r.Wanted
	}
	return w
}

// WorkshopWord is the unit word of a fund mode (WORKSHOP 3 GOLD, 4 IRON, 5 WOOD).
func WorkshopWord(a Assets, mode int) string {
	switch mode {
	case 1:
		return a.String("WORKSHOP", 4)
	case 2:
		return a.String("WORKSHOP", 5)
	}
	return a.String("WORKSHOP", 3)
}

// workshopFundIcon is the pane icon of a fund mode (gold / iron / wood).
func workshopFundIcon(mode int) string {
	switch mode {
	case 1:
		return "iron"
	case 2:
		return "wood"
	}
	return "gold"
}

// workshopIcon is the BARRACK icon of a siege type with a prefix: "l_" the
// row, "n_" a built slot, "r_" a wanted slot; "" for other types (no icon).
func workshopIcon(prefix, code string) string {
	s := map[string]string{"CANNON": "cn", "FAUCONNEAU": "fc", "BATTERRAM": "br", "TREBUCHET": "tb"}[strings.ToUpper(code)]
	if s == "" {
		return ""
	}
	return prefix + s
}

// WorkshopButtons are the hit rectangles: with the help popup open only its
// button, else the row arrows, BUILD, CANCEL and HELP.
func WorkshopButtons(a Assets, l Layout, m *WorkshopModel) []Button {
	if m.Help != nil {
		return PopupButtons(a, l, m.Help)
	}
	bs := facRowButtons(len(m.Rows), m.HoverRow, a.String("WORKSHOP", 1), a.String("WORKSHOP", 2), m.Slide)
	return append(bs, Button{ID: FacHelp, Rect: Rect{facHelpX, facBtnY, facBtnW, facBtnH}, Label: a.String("WORKSHOP", 18)})
}

// BuildWorkshop draws the screen.
func BuildWorkshop(a Assets, l Layout, m *WorkshopModel) *DrawList {
	out := &DrawList{}
	out.Sprite(3, TableBarrack, "bg", 0, 0)
	labels := [4]string{a.String("WORKSHOP", 8), a.String("WORKSHOP", 9), a.String("WORKSHOP", 10), a.String("WORKSHOP", 11)}
	word := WorkshopWord(a, m.Mode)
	content := func(i, x, y int) {
		r := m.Rows[i]
		out.Text(3, FontFacRow, r.Name+" ("+strconv.Itoa(m.Cost(i))+" "+word+")", x+96, y+16, White)
		facIconFrame(out, TableBarrack, workshopIcon("l_", r.Code), x+16, y+16)
		// Attack pips: Dexterity per 5 (max 5) for melee, per 20 for ranged
		// types (max 5); Defense per 5 (max 5); Mobility = RunSpeed (max 5).
		step := 5
		if r.Ranged {
			step = 20
		}
		facPips(out, "att_r", pipCount(r.Attack, step), x+96, y+64)
		facPips(out, "att_y", pipCount(r.Defense, 5), x+200, y+64)
		mob := 0
		for k := 1; k <= 5 && float32(k) <= r.Mobility; k++ {
			mob = k
		}
		facPips(out, "att_b", mob, x+304, y+64)
		kind := a.String("WORKSHOP", 6)
		if r.Ranged {
			kind = a.String("WORKSHOP", 7)
		}
		out.Text(3, FontFacLabel, kind, x+408, y+64, facBlack)
	}
	facDrawRows(out, len(m.Rows), m.HoverRow, labels, m.Hover, m.Pressed, m.Slide)
	facPaneDraw(out, m.Slide, func() { workshopPane(out, a, m) })
	facFaded(out, m.Slide, func() {
		for _, b := range WorkshopButtonsNoHelp(a, m) {
			switch b.ID {
			case FacOK:
				facDrawButton(out, b, "b", "check", m.Hover, m.Pressed)
			case FacCancel:
				facDrawButton(out, b, "b", "cross", m.Hover, m.Pressed)
			case FacHelp:
				facDrawButton(out, b, "h", "", m.Hover, m.Pressed)
			}
		}
	})
	facDrawContent(out, len(m.Rows), m.Slide, content)
	facPaneDraw(out, m.Slide, func() {
		px, py := facPaneX, facPaneY
		out.TextBoxEx(3, FontFacRow, m.Location, px+22, py+42, 338-22, AlignLeft, White, 2, 0)
		out.TextBoxEx(3, FontFacRow, strconv.Itoa(m.Pending)+" "+word, px+22, py+436, 338-22, AlignLeft, White, 2, 0)
		heading := a.String("WORKSHOP", 15)
		if m.Mode == 0 {
			heading = a.String("WORKSHOP", 3)
		}
		out.Text(3, FontFacRow, heading, px+23, py+480, facGrey)
		icon := workshopFundIcon(m.Mode)
		out.Sprite(3, TableBarrack, icon, px+256, py+388)
		out.Sprite(3, TableBarrack, icon, px+256, py+468)
		out.TextBoxEx(3, FontFacRow, strconv.Itoa(m.Budget)+" "+word, px+22, py+516, 338-22, AlignLeft, White, 2, 0)
		// Slots: built (n_), wanted (r_), then empty frames up to the capacity,
		// four per line at y +157, +237, +317.
		slot := 0
		put := func(icon string) {
			if slot >= 12 {
				return
			}
			sx := px + facSlotX + facSlotPitch*(slot%4)
			sy := py + 157 + 80*(slot/4)
			facIconFrame(out, TableBarrack, icon, sx, sy)
			slot++
		}
		for _, r := range m.Rows {
			for k := 0; k < r.Built; k++ {
				put(workshopIcon("n_", r.Code))
			}
		}
		for _, r := range m.Rows {
			for k := 0; k < r.Wanted; k++ {
				put(workshopIcon("r_", r.Code))
			}
		}
		for slot < m.Capacity && slot < 12 {
			put("")
		}
	})
	if m.Help != nil {
		out.Append(BuildPopup(a, l, m.Help))
	}
	return out
}

// WorkshopButtonsNoHelp is WorkshopButtons ignoring the popup (the screen's own buttons).
func WorkshopButtonsNoHelp(a Assets, m *WorkshopModel) []Button {
	return WorkshopButtons(a, Default, &WorkshopModel{Rows: m.Rows, HoverRow: m.HoverRow, Slide: m.Slide})
}

// workshopPane is 0x6EE790: FRAME, the four title bars with WORKSHOP 12, 13,
// 14 (the fourth carries the 0x6EA310 heading) and the gold bars.
func workshopPane(out *DrawList, a Assets, m *WorkshopModel) {
	x, y := facPaneX, facPaneY
	out.Sprite(3, TableBarrack, "frame", x, y)
	out.Sprite(3, TableBarrack, "titlebar", x+19, y+15)
	out.Text(3, FontFacRow, a.String("WORKSHOP", 12), x+23, y+17, facGrey)
	out.Sprite(3, TableBarrack, "goldbar", x+19, y+115)
	out.Sprite(3, TableBarrack, "titlebar", x+19, y+127)
	out.Text(3, FontFacRow, a.String("WORKSHOP", 13), x+23, y+129, facGrey)
	out.Sprite(3, TableBarrack, "goldbar", x+19, y+386)
	out.Sprite(3, TableBarrack, "titlebar", x+19, y+398)
	out.Text(3, FontFacRow, a.String("WORKSHOP", 14), x+23, y+400, facGrey)
	out.Sprite(3, TableBarrack, "goldbar", x+19, y+466)
	out.Sprite(3, TableBarrack, "titlebar", x+19, y+478)
}

// pipCount is the loop `for (i = 1; i <= v; i += step)` capped at five.
func pipCount(v, step int) int {
	n := 0
	for i := 1; i <= v && n < 5; i += step {
		n++
	}
	return n
}
