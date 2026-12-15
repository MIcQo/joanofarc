package ui

// Townships page (objective menu page 3) [C: dq 0x738B50 open, 0x738920 list
// fill, 0x7380B0 input, 0x7370B0 draw, 0x7369C0 widgets; dis 0x738920 text
// call]. The shell is the objectives page's: the TXT_FV frame +0x4C at
// (25,184), the title and BACK (0x71F690 draws pages 2 and 3 the same way).

// TownSide is the icon family of a territory by its owner +0x38 (0x7370B0):
// FRENCH f_, ENGLISH or MERCEN e_, any other owner i_.
type TownSide int

const (
	TownFrench TownSide = iota
	TownEnemy
	TownNeutral
)

// Township is one live territory record in recno order.
type Township struct {
	Name string // +0x04
	// Terrain is +0x26 (camp 0, town 1, city 2, castle 3, church 4, forest
	// 5); the row type +0xE3 is Terrain + 1 and anything else leaves the
	// row's type unset (the switch of 0x738920 has six cases).
	Terrain int
	Side    TownSide
	Pic     string // ScrName +0x3C, "" when its atlas is not loaded (BriefScrPic)
	// Coord is the record's +0x30 / +0x34 (the Coordinate pair), the point
	// the townships camera pans to (0x738340).
	Coord [2]int32
}

// TownshipsModel is the page state: every live territory, the scroll
// offset +0x101 and the hovered button id.
type TownshipsModel struct {
	Towns  []Township
	Scroll int
	Hover  string
}

// Button ids of the townships page.
const (
	TownUp   = "town_up"
	TownDown = "town_down"
	townRow  = "town" // rows "town0".."town9"
)

const (
	townArrowX     = 0xA9 // +0xDB aw_u_* (169,194), +0xDF aw_d_* (169,620)
	townArrowUpY   = 0xC2
	townArrowDownY = 0x26C
)

// rows are the visible rows: 0x738920 counts the live territories in +0x105
// and fills at most ten rows with those past the scroll offset.
func (m *TownshipsModel) rows() []Township {
	if m.Scroll < 0 || m.Scroll >= len(m.Towns) {
		return nil
	}
	return m.Towns[m.Scroll:min(len(m.Towns), m.Scroll+briefRowCount)]
}

// canUp / canDown are the arrow gates of 0x7370B0 and 0x7380B0.
func (m *TownshipsModel) canUp() bool   { return m.Scroll > 0 }
func (m *TownshipsModel) canDown() bool { return m.Scroll < len(m.Towns)-briefRowCount }

// TownshipsButtons are the page's hit rectangles: the row widgets +0x50
// ((23, 220+40i)-(383, 259+40i), made by 0x71D2D0) and the two arrows while
// they are drawn.
func TownshipsButtons(a Assets, m *TownshipsModel) []Button {
	var bs []Button
	arrow := func(id, sprite string, y int) {
		if r, ok := a.Sprite(TableCommon2, sprite); ok {
			bs = append(bs, Button{ID: id, Rect: Rect{townArrowX, y, r.Width, r.Height}})
		}
	}
	if m.canUp() {
		arrow(TownUp, "aw_u_ot", townArrowUpY)
	}
	if m.canDown() {
		arrow(TownDown, "aw_d_ot", townArrowDownY)
	}
	for i := range m.rows() {
		bs = append(bs, Button{ID: townRow + itoa3(i), Rect: Rect{briefRowX, briefRowY0 + briefRowPitch*i, 361, 40}})
	}
	return bs
}

// hoverRow is the visible row under the cursor (-1 none).
func (m *TownshipsModel) hoverRow() int {
	if len(m.Hover) != len(townRow)+1 || m.Hover[:len(townRow)] != townRow {
		return -1
	}
	if r := m.rows(); len(r) > 0 {
		// 0x7370B0 tests the row type +0xE3 > 0 before the widget rect.
		if i := int(m.Hover[len(townRow)] - '0'); i >= 0 && i < len(r) && townIcon(r[i]) != "" {
			return i
		}
	}
	return -1
}

// HoveredTown is the index in Towns of the row 0x738340 pans to: the row
// under the cursor with a row type +0xE3 > 0 (-1 none).
func (m *TownshipsModel) HoveredTown() int {
	if i := m.hoverRow(); i >= 0 {
		return m.Scroll + i
	}
	return -1
}

// townIcon is the row icon of 0x7370B0 by row type and side: camp, town,
// castle (types 3 and 4: city and castle) or i_other (types 5 and 6: church
// and forest, whatever the owner).
func townIcon(t Township) string {
	var kind string
	switch t.Terrain {
	case 0:
		kind = "camp"
	case 1:
		kind = "town"
	case 2, 3:
		kind = "castle"
	case 4, 5:
		return "i_other"
	default:
		return ""
	}
	return [...]string{TownFrench: "f_", TownEnemy: "e_", TownNeutral: "i_"}[t.Side] + kind
}

// BuildTownships draws the list over the brief shell: the arrows, each row's
// name (the row widget's text: Goudy12 Bold Black, white, BOX2 centred in the
// widget rect with spacing 2), icon and box_bg at (31, 217+40i); for the
// hovered row the owner flag fc_fre / fc_eng / fc_neu at (460,308), then
// SCR_FHBG at the frame widget +0xD7 (390,482), the territory picture at
// (399,491) and the SCR_FH frame.
func BuildTownships(a Assets, m *TownshipsModel) *DrawList {
	out := &DrawList{}
	if m.canUp() {
		out.Sprite(2, TableCommon2, "aw_u"+stateOf(TownUp, m.Hover, false).suffix(), townArrowX, townArrowUpY)
	}
	if m.canDown() {
		out.Sprite(2, TableCommon2, "aw_d"+stateOf(TownDown, m.Hover, false).suffix(), townArrowX, townArrowDownY)
	}
	rows := m.rows()
	for i, t := range rows {
		y := briefRowY0 + briefRowPitch*i
		out.TextBoxEx(2, FontScreenBoldBlack, t.Name, briefRowX, y, 361, AlignCenter, White, 2, 40)
		if icon := townIcon(t); icon != "" {
			out.Sprite(2, TableObjMenu, icon, briefIconX, y-3)
			out.Sprite(2, TableObjMenu, "box_bg", briefIconX, y-3)
		}
	}
	i := m.hoverRow()
	if i < 0 {
		return out
	}
	t := rows[i]
	out.Sprite(2, TableObjMenu, [...]string{TownFrench: "fc_fre", TownEnemy: "fc_eng", TownNeutral: "fc_neu"}[t.Side], briefBadgeX, briefBadgeY)
	out.Sprite(2, TableObjMenu, "SCR_FHBG", briefFrameX, briefFrameY)
	if t.Pic != "" {
		out.Sprite(2, TableObjMenu, t.Pic, briefPlaceX, briefPlaceY)
	}
	out.Sprite(2, TableObjMenu, "SCR_FH", briefFrameX, briefFrameY)
	return out
}

// TownshipsClick is the input of 0x7380B0: the up arrow scrolls one row back
// when the offset is above 0, the down arrow one row on while more than ten
// rows remain.
func TownshipsClick(m *TownshipsModel, id string) {
	switch {
	case id == TownUp && m.canUp():
		m.Scroll--
	case id == TownDown && m.canDown():
		m.Scroll++
	}
}
