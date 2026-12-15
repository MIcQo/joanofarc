package ui

import (
	"image/color"
	"strconv"
	"strings"
)

// Commanders page (objective menu page 4) [C: dq + dis 0x724E00 widgets,
// 0x728A90 open, 0x728390 list fill, 0x7277A0 input, 0x725870 draw, 0x727740
// frame]. The shell is the brief's: TXT_FV frame +0x4C at (25,184), the title
// OBJMENU 7 (0x71F690 case 4) and BACK +0x70.
//
// Frame order of 0x4D48F0 for this page: 0x71F690(1, 0) queues the whole
// page (0x725870 included), the 2-D queue is flushed, the menu camera +0x155
// (viewport (571,203)-(886,449), scene +0x151 with the selected commander's
// model built by 0x729200 / 0x729590) is rendered, 0x71F690(2, 0) adds only
// the two clocks and 0x727740 queues the IMG_F frame +0x10D over the view.
// BuildCommanders is the first pass and BuildCommandersFrame the last; the
// camera view between them is not ported (see engine/brief_cmdr.go).
//
// The widget tweens (slides of 0x61E020, fades of 0x61F1B0) are not ported,
// as on the other brief pages: the page shows their end state. IMG_F and
// TXT_FH are only slid in by the open and fade in on a row click (0x7277A0),
// out on a scroll, so the panel exists exactly while a row is selected.

// CmdrSide is the nation group of a commander: 0x728390 lists FRENCH, then
// ENGLISH, then MERCEN units (nation +2 against 0x4B91A0 / 0x4B67E0).
type CmdrSide int

const (
	CmdrFrench CmdrSide = iota
	CmdrEnglish
	CmdrMercen
)

// CmdrTroop is one valid team member other than the commander itself.
type CmdrTroop struct {
	Type      string // unit type code (type record +4)
	HP, MaxHP int    // +0x135, +0x13D
	Level     int    // +0x124
}

// Commander is one unit of the scenario general list that passed the filter
// of 0x728390 (valid, +0x30 == 0, one of the three nations), in list order.
type Commander struct {
	// Recno is the unit id the row keeps in +0x127 (the preview of
	// 0x729200 is built from it).
	Recno int32
	Name  string // +0x3D
	Side  CmdrSide
	// HasTeam is the team object +0x33; TeamCount its signed count byte +2
	// and Troops the members 0x725870 draws (valid, not the commander), in
	// member order.
	HasTeam   bool
	TeamCount int
	Troops    []CmdrTroop
	// Hostile is 0x5094D0(commander, main character): an empty team then
	// reads OBJMENU 25 instead of 20.
	Hostile bool
}

// Row kinds +0x11D: 1..3 are the nation headers, 4..6 the unit rows.
const (
	cmdrRowNone = iota
	cmdrRowHdrFrench
	cmdrRowHdrEnglish
	cmdrRowHdrMercen
	cmdrRowFrench
	cmdrRowEnglish
	cmdrRowMercen
)

type cmdrRow struct {
	kind int
	unit int // index into CommandersModel.List (unit rows)
}

// CommandersModel is the page state: the filtered list, the scroll offset
// +0x147, the selected row +0x14F (-1 none), the ten rows +0x11D / +0x127
// and the virtual row count +0x14B.
type CommandersModel struct {
	List   []Commander
	Scroll int
	Sel    int
	Hover  string

	rows  [briefRowCount]cmdrRow
	total int
}

// Button ids of the commanders page.
const (
	CmdrUp    = "cmdr_up"
	CmdrDown  = "cmdr_down"
	cmdrRowID = "cmdr"       // rows "cmdr0".."cmdr9"
	cmdrTroop = "cmdr_troop" // troop icons "cmdr_troop00".."cmdr_troop19"
)

// Geometry.
const (
	cmdrViewX, cmdrViewY   = 0x226, 0xB6  // IMG_F +0x10D after the open slide
	cmdrPanelX, cmdrPanelY = 0x226, 0x1E2 // TXT_FH +0x111 after the open slide
	cmdrBGX, cmdrBGY       = 0x23A, 0xCA  // BG_F / BG_E / BG_M
	cmdrTroopX             = 0x238        // first icon of a line
	cmdrTroopY1            = 0x200
	cmdrTroopY2            = 0x232 // second line, from the eleventh icon
	cmdrTroopStep          = 0x1E
	cmdrTroopMax           = 20 // the done-flag buffer of 0x725870 (char[20])
)

// NewCommanders is the open 0x728A90 after the list rebuild: 0x728390(0).
func NewCommanders(list []Commander) *CommandersModel {
	m := &CommandersModel{List: list}
	m.fill(0)
	return m
}

// fill is 0x728390(scroll): nothing for a negative offset; else the selection
// is dropped and the three nation passes lay the rows out. A group's header
// sits at virtual index +0x13B / +0x13F / +0x143 (0, French count + 1, that
// plus 1 + English count when there are English units) and its k-th unit at
// header + k; a row is used by everything at or past the scroll offset, at
// most ten. The header indices do not shrink for an absent French group, so
// the offsets of the original are kept as they are.
func (m *CommandersModel) fill(scroll int) {
	if scroll < 0 {
		return
	}
	m.Sel = -1
	m.Scroll = scroll
	m.rows = [briefRowCount]cmdrRow{} // 0x7277A0 / 0x728A90 clear the rows first
	n := 0
	var counts [3]int
	hdr := [3]int{-1, -1, -1}
	for side := CmdrFrench; side <= CmdrMercen; side++ {
		for i, c := range m.List {
			if c.Side != side {
				continue
			}
			counts[side]++
			if hdr[side] == -1 {
				switch side {
				case CmdrFrench:
					hdr[side] = 0
				case CmdrEnglish:
					hdr[side] = counts[CmdrFrench] + 1
				default:
					hdr[side] = counts[CmdrFrench] + 1
					if counts[CmdrEnglish] > 0 {
						hdr[side] += 1 + counts[CmdrEnglish]
					}
				}
				if scroll <= hdr[side] && n < briefRowCount {
					m.rows[n] = cmdrRow{kind: cmdrRowHdrFrench + int(side)}
					n++
				}
			}
			if scroll <= hdr[side]+counts[side] {
				if n < briefRowCount {
					m.rows[n] = cmdrRow{kind: cmdrRowFrench + int(side), unit: i}
				}
				n++
			}
		}
	}
	m.total = 0
	for _, c := range counts {
		m.total += c
		if c != 0 {
			m.total++
		}
	}
}

// canUp / canDown are the arrow gates of 0x725870 and 0x7277A0.
func (m *CommandersModel) canUp() bool   { return m.Scroll > 0 }
func (m *CommandersModel) canDown() bool { return m.Scroll < m.total-briefRowCount }

// selected is the commander of the selected row (nil none).
func (m *CommandersModel) selected() *Commander {
	if m.Sel < 0 || m.Sel >= briefRowCount {
		return nil
	}
	r := m.rows[m.Sel]
	if r.kind <= cmdrRowHdrMercen || r.unit < 0 || r.unit >= len(m.List) {
		return nil
	}
	return &m.List[r.unit]
}

// SelectedRecno is the unit id +0x127[+0x14F] of the selected row; false
// without a selection.
func (m *CommandersModel) SelectedRecno() (int32, bool) {
	if c := m.selected(); c != nil {
		return c.Recno, true
	}
	return 0, false
}

// cmdrTroopArt is the type chain of 0x725870 (case-insensitive 0x7C07B0 on
// the type code): the icon and the OBJMENU row of the class name.
var cmdrTroopArt = map[string]struct {
	icon string
	name int
}{
	"FRENCH_ARCHER":          {"f_arch", 0x21},
	"FRENCH_LIGHT_INFANTRY":  {"f_linf", 0x1D},
	"FRENCH_HEAVY_INFANTRY":  {"f_hinf", 0x1E},
	"FRENCH_POLEMAN":         {"f_pole", 0x1F},
	"FRENCH_MACEMAN":         {"f_mace", 0x20},
	"FRENCH_CROSSBOW_MAN":    {"f_cross", 0x22},
	"ENGLISH_ARCHER":         {"e_arch", 0x21},
	"ENGLISH_EX_ARCHER":      {"e_arch", 0x21},
	"ENGLISH_LIGHT_INFANTRY": {"e_linf", 0x1D},
	"ENGLISH_HEAVY_INFANTRY": {"e_hinf", 0x1E},
	"ENGLISH_POLEMAN":        {"e_pole", 0x1F},
	"ENGLISH_MACEMAN":        {"e_mace", 0x20},
	"ENGLISH_CROSSBOW_MAN":   {"e_cross", 0x22},
	"BUR_LIGHTINFANTRY":      {"b_linf", 0x1D},
	"BUR_HEAVYINFANTRY":      {"b_hinf", 0x1E},
	"BUR_ARCHER":             {"b_arch", 0x21},
	"MER_LIGHT_INFANTRY":     {"m_linf", 0x1D},
	"MER_POLEMAN":            {"m_pole", 0x1F},
	"MER_ARCHER":             {"m_arch", 0x21},
	"MER_EX_ARCHER":          {"m_arch", 0x21},
}

// cmdrSlot is one drawn troop icon.
type cmdrSlot struct {
	x, y  int
	troop CmdrTroop
	icon  string
	label string
}

// slots is the troop walk of 0x725870: the first member not yet drawn opens
// a group, sets the icon and class name when its type is in the chain, is
// drawn, and every later member with the same type code follows it. Icons
// advance 30 px; the tenth one moves the pen to the second line. A type
// outside the chain keeps the icon and name buffers of the group before it
// (they are locals written only by the chain; for the first group the
// original reads them uninitialised, here they are empty and an empty sprite
// name is not drawn). hover is the slot under the cursor: drawing it leaves
// "Level: n" in the name buffer, which a later unmatched group then shows.
func (c *Commander) slots(a Assets, hover int) []cmdrSlot {
	t := c.Troops
	if len(t) > cmdrTroopMax {
		t = t[:cmdrTroopMax]
	}
	var out []cmdrSlot
	done := make([]bool, len(t))
	x, y := cmdrTroopX, cmdrTroopY1
	icon, label := "", ""
	emit := func(i int) {
		out = append(out, cmdrSlot{x: x, y: y, troop: t[i], icon: icon, label: label})
		if len(out)-1 == hover {
			label = cmdrLevel(a, t[i].Level)
		}
		x += cmdrTroopStep
		if len(out) == 10 {
			x, y = cmdrTroopX, cmdrTroopY2
		}
		done[i] = true
	}
	for i := range t {
		if done[i] {
			continue
		}
		if art, ok := cmdrTroopArt[strings.ToUpper(t[i].Type)]; ok {
			icon, label = art.icon, a.String("OBJMENU", art.name)
		}
		emit(i)
		for j := i; j < len(t); j++ {
			if !done[j] && strings.EqualFold(t[i].Type, t[j].Type) {
				emit(j)
			}
		}
	}
	return out
}

// cmdrLevel is 0x4DBFA0: OBJMENU 28 ("Level: %1d") with the level.
func cmdrLevel(a Assets, level int) string { return Format(a.String("OBJMENU", 0x1C), level) }

// hoverTroop is the troop slot named by the hovered id (-1 none).
func (m *CommandersModel) hoverTroop() int {
	if len(m.Hover) != len(cmdrTroop)+2 || m.Hover[:len(cmdrTroop)] != cmdrTroop {
		return -1
	}
	n, err := strconv.Atoi(m.Hover[len(cmdrTroop):])
	if err != nil {
		return -1
	}
	return n
}

// CommandersButtons are the hit rectangles: the arrows while drawn, the unit
// rows (row widgets +0x50, kinds above 2) and, for the selected commander,
// the troop icons ((x, y)-(x+29, y+49) inclusive, 0x593980).
func CommandersButtons(a Assets, m *CommandersModel) []Button {
	var bs []Button
	arrow := func(id, sprite string, y int) {
		if r, ok := a.Sprite(TableCommon2, sprite); ok {
			bs = append(bs, Button{ID: id, Rect: Rect{townArrowX, y, r.Width, r.Height}})
		}
	}
	if m.canUp() {
		arrow(CmdrUp, "aw_u_ot", townArrowUpY)
	}
	if m.canDown() {
		arrow(CmdrDown, "aw_d_ot", townArrowDownY)
	}
	for i, r := range m.rows {
		if r.kind > cmdrRowHdrMercen {
			bs = append(bs, Button{ID: cmdrRowID + itoa3(i), Rect: Rect{briefRowX, briefRowY0 + briefRowPitch*i, 361, 40}})
		}
	}
	if c := m.selected(); c != nil && c.HasTeam {
		for k, s := range c.slots(a, -1) {
			bs = append(bs, Button{ID: cmdrTroopID(k), Rect: Rect{s.x, s.y, 0x1E, 0x32}})
		}
	}
	return bs
}

func cmdrTroopID(k int) string { return cmdrTroop + string(rune('0'+k/10%10)) + string(rune('0'+k%10)) }

// rowOf is the row index of a row button id (-1 none).
func cmdrRowOf(id string) int {
	if len(id) != len(cmdrRowID)+1 || id[:len(cmdrRowID)] != cmdrRowID {
		return -1
	}
	if i := int(id[len(cmdrRowID)] - '0'); i >= 0 && i < briefRowCount {
		return i
	}
	return -1
}

// CommandersClick is the click part of 0x7277A0: the up arrow refills the
// rows one offset back, the down arrow one on (both drop the selection and
// the preview), a unit row becomes the selection.
func CommandersClick(m *CommandersModel, id string) {
	switch {
	case id == CmdrUp:
		if m.canUp() {
			m.fill(m.Scroll - 1)
		}
	case id == CmdrDown:
		if m.canDown() {
			m.fill(m.Scroll + 1)
		}
	default:
		if i := cmdrRowOf(id); i >= 0 && m.rows[i].kind > cmdrRowHdrMercen {
			m.Sel = i
		}
	}
}

// BuildCommanders is 0x725870 (layer 2) over the brief shell: with a
// selection the TXT_FH panel and its title OBJMENU 21 in (x, y)-(x2, y+40);
// the arrows; per row the name (row widget text: Goudy14(22) white, BOX2
// centred with spacing 2, 0x623CE0(.., 1, 2, 0, 2, 2)), then by kind the
// header (fancybar at (103, 220+40i) and OBJMENU 23 / 22 / 24 in black in
// (103, 220+40i)-(303, 256+40i)) or icon_f / icon_e / icon_m and box_bg at
// (31, 217+40i); for the selection the nation backdrop at (570,202) and the
// troops of its team.
func BuildCommanders(a Assets, m *CommandersModel) *DrawList {
	out := &DrawList{}
	sel := m.selected()
	if sel != nil {
		out.Sprite(2, TableObjMenu, "TXT_FH", cmdrPanelX, cmdrPanelY)
		if r, ok := a.Sprite(TableObjMenu, "TXT_FH"); ok { // widget x2 +0xD = x + width - 1 (0x629660)
			out.BoxText(2, FontScreenBoldBlack, a.String("OBJMENU", 0x15), cmdrPanelX, cmdrPanelY, cmdrPanelX+r.Width-1, cmdrPanelY+0x28, White)
		}
	}
	if m.canUp() {
		out.Sprite(2, TableCommon2, "aw_u"+stateOf(CmdrUp, m.Hover, false).suffix(), townArrowX, townArrowUpY)
	}
	if m.canDown() {
		out.Sprite(2, TableCommon2, "aw_d"+stateOf(CmdrDown, m.Hover, false).suffix(), townArrowX, townArrowDownY)
	}
	black := color.NRGBA{0, 0, 0, 255}
	for i, r := range m.rows {
		y := briefRowY0 + briefRowPitch*i
		switch r.kind {
		case cmdrRowHdrFrench, cmdrRowHdrEnglish, cmdrRowHdrMercen:
			hdr := [...]int{cmdrRowHdrFrench: 0x17, cmdrRowHdrEnglish: 0x16, cmdrRowHdrMercen: 0x18}[r.kind]
			out.Sprite(2, TableObjMenu, "fancybar", briefFancyX, y)
			out.BoxText(2, FontScreenBoldBlack, a.String("OBJMENU", hdr), briefFancyX, y, 0x12F, y+0x24, black)
		case cmdrRowFrench, cmdrRowEnglish, cmdrRowMercen:
			out.TextBoxEx(2, FontScreenBody, m.List[r.unit].Name, briefRowX, y, 361, AlignCenter, White, 2, 40)
			icon := [...]string{cmdrRowFrench: "icon_f", cmdrRowEnglish: "icon_e", cmdrRowMercen: "icon_m"}[r.kind]
			out.Sprite(2, TableObjMenu, icon, briefIconX, y-3)
			out.Sprite(2, TableObjMenu, "box_bg", briefIconX, y-3)
		}
	}
	if sel == nil {
		return out
	}
	out.Sprite(2, TableObjMenu, [...]string{CmdrFrench: "BG_F", CmdrEnglish: "BG_E", CmdrMercen: "BG_M"}[sel.Side], cmdrBGX, cmdrBGY)
	if !sel.HasTeam {
		return out
	}
	if sel.TeamCount == 0 {
		row := 0x14
		if sel.Hostile {
			row = 0x19
		}
		out.BoxText(2, FontScreenBody, a.String("OBJMENU", row), 0x226, 0x1F6, 0x38A, 0x228, White)
	}
	hover := m.hoverTroop()
	for k, s := range sel.slots(a, hover) {
		// Alpha ftol(255 * panel fade * 0.5), or * 1.0 under the cursor.
		c := color.NRGBA{255, 255, 255, 127} // __ftol truncates 127.5
		if k == hover {
			c = White
		}
		if s.icon != "" {
			out.SpriteTint(2, TableObjMenu, s.icon, s.x, s.y, c)
		}
		out.SpriteTint(2, TableObjMenu, "hp_bg", s.x+0xD, s.y+0x2C, c)
		// "hp" source rectangle (0, 0, ftol(HP / max HP * 20.0), 4).
		if s.troop.MaxHP != 0 {
			if w := int(float64(s.troop.HP) / float64(s.troop.MaxHP) * 20); w > 0 {
				out.SpriteCrop(2, TableObjMenu, "hp", s.x+0xF, s.y+0x2E, w, 4)
				out.Cmds[len(out.Cmds)-1].Color = c
			}
		}
		if k == hover {
			out.Text(2, FontScreenBoldBlack, s.label, 0x276, 0x26E, White)
			out.Num(2, FontScreenBoldBlack, cmdrLevel(a, s.troop.Level), 0x33A, 0x26E, White)
		}
	}
	return out
}

// BuildCommandersFrame is 0x727740: the IMG_F frame +0x10D, queued after the
// preview camera has been rendered. It exists while a row is selected.
func BuildCommandersFrame(m *CommandersModel) *DrawList {
	out := &DrawList{}
	if m.selected() != nil {
		out.Sprite(2, TableObjMenu, "IMG_F", cmdrViewX, cmdrViewY)
	}
	return out
}
