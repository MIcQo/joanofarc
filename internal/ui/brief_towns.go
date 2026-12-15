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
	// FrameAlpha is the alpha of the hover frame widget +0xD7 (TownFrame).
	FrameAlpha float32
}

// Hover frame widget +0xD7 (SCR_FH, made by 0x7369C0 transparent with
// 0x61F1B0(0, 1.0, .., instant), once per mission reset 0x71D2D0) [C: dq +
// dis 0x738340, 0x7370B0, 0x738D00, 0x721A60]. The menu update 0x721270
// runs 0x738340 every frame while the objective menu is open, whatever the
// page: it first steps the widget (0x61F3B0), then on page 3 fades it in
// (0x61F1B0(1, 6.0)) while a row with a type and a territory is under the
// cursor and out (0x61F1B0(0, 6.0)) otherwise, each only when the widget's
// target +0x60 differs. Leaving page 3 (0x721A60 case 3 -> 0x738D00) fades
// it out too. The draw 0x7370B0 gives the owner flag of the hovered row,
// SCR_FHBG, the hovered territory picture and the widget itself the alpha
// __ftol(255.0 * widget alpha), and draws SCR_FHBG, picture and frame only
// while that alpha is above 0, so the frame fades out without its picture.

// TownFrameStep is the +0xD7 part of 0x738340 on page 3.
func TownFrameStep(w *Tween, m *TownshipsModel) {
	target := float32(0)
	if m != nil && m.HoveredTown() >= 0 {
		target = 1
	}
	if w.fadeTarget() != target {
		w.Fade(target, facFadeRate, false, 0)
	}
}

// TownFrameClose is the +0xD7 fade-out of the page close 0x738D00.
func TownFrameClose(w *Tween) {
	if w.fadeTarget() != 0 {
		w.Fade(0, facFadeRate, false, 0)
	}
}

// fadeTarget is the widget's alpha target +0x60: the running fade's target,
// else the alpha it rests at.
func (w *Tween) fadeTarget() float32 {
	if w.alp != nil {
		return w.alp.target
	}
	return w.Alpha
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
// hovered row the owner flag fc_fre / fc_eng / fc_neu at (460,308); then,
// while the frame widget +0xD7 is visible, SCR_FHBG at its place (390,482),
// the hovered territory's picture at (399,491) and the SCR_FH frame, all at
// the widget's alpha.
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
	i, fa := m.hoverRow(), m.FrameAlpha
	s := len(out.Cmds)
	if i >= 0 {
		out.Sprite(2, TableObjMenu, [...]string{TownFrench: "fc_fre", TownEnemy: "fc_eng", TownNeutral: "fc_neu"}[rows[i].Side], briefBadgeX, briefBadgeY)
	}
	if fa > 0 {
		out.Sprite(2, TableObjMenu, "SCR_FHBG", briefFrameX, briefFrameY)
		if i >= 0 && rows[i].Pic != "" {
			out.Sprite(2, TableObjMenu, rows[i].Pic, briefPlaceX, briefPlaceY)
		}
		out.Sprite(2, TableObjMenu, "SCR_FH", briefFrameX, briefFrameY)
	}
	out.adjust(s, len(out.Cmds), 0, 0, fa)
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
