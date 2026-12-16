package ui

import "strconv"

// Objective menu page 0, the hub F12 opens (ctor 0x71D2D0, input 0x720CA0,
// page switch 0x721A60) [C: i26 sec 1, FACTS "Mission brief widgets"]: seven
// 512 x 48 title buttons at (256, 210 + 63 k) (OBJMENU 4, 5, 6, 7, 8, 44, 63)
// and BACK. The rows open the pages 1 (7 in a debrief), 2, 3, 4, 5, 8
// (strategic command) and 9 (siege). The row-to-page order is the order of the
// polls in 0x720CA0 [S: the polled widgets hide their ECX, so which widget is
// which row was inferred from the widget order].
const (
	briefHubRows = 7
	briefHubY0   = 210
	briefHubPit  = 63
	briefHubX    = 256
	briefHubW    = 512
	briefHubH    = 48
	briefHubRow  = "hub" // ids "hub0".."hub6"
)

var (
	// BriefHubLabels are the OBJMENU strings of the seven rows.
	BriefHubLabels = [briefHubRows]int{4, 5, 6, 7, 8, 44, 63}
	// BriefHubPages are the pages 0x721A60 opens per row: 1 background text, 2
	// objectives, 3 townships, 4 commanders, 5 battleground, 8 strategic
	// command, 9 siege weapons (labels OBJMENU 4..8, 44, 63).
	BriefHubPages = [briefHubRows]int{1, 2, 3, 4, 5, 8, 9}
)

// BriefHubModel is the hub page state.
type BriefHubModel struct {
	Debrief bool // opened from victory screen (0x7226A0(2)): row 0 = OBJMENU 14 (page 7), bottom = RESTART/LOAD/NEXT
	Hover   string
	Pressed bool
}

// BriefHubButtons are the rows and bottom bar (BACK in mission, RESTART /
// LOAD / NEXT in debrief, 0x721A60(0) / 0x7226A0(2)).
func BriefHubButtons(a Assets, m *BriefHubModel) []Button {
	debrief := m != nil && m.Debrief
	var bs []Button
	for i := 0; i < briefHubRows; i++ {
		lbl := BriefHubLabels[i]
		if i == 0 && debrief {
			lbl = 14 // 0x7226A0(2) -> 0x4DBD60: "Mission De-brief"
		}
		bs = append(bs, Button{ID: briefHubRow + strconv.Itoa(i), Rect: Rect{briefHubX, briefHubY0 + briefHubPit*i, briefHubW, briefHubH},
			Label: a.String("OBJMENU", lbl)})
	}
	if debrief {
		return append(bs,
			Button{ID: BriefRestart, Rect: Rect{162, briefBarBottomY, 200, briefTabH}, Label: a.String("OBJMENU", 10)},
			Button{ID: BriefLoad, Rect: Rect{412, briefBarBottomY, 200, briefTabH}, Label: a.String("OBJMENU", 11)},
			Button{ID: BriefNext, Rect: Rect{662, briefBarBottomY, 200, briefTabH}, Label: a.String("OBJMENU", 12)},
		)
	}
	return append(bs, Button{ID: BriefBack, Rect: Rect{briefBackX, briefBarBottomY, 100, briefTabH}, Label: a.String("OBJMENU", 9)})
}

// BriefHubPage returns the page a hub button id opens, 0 for none.
func BriefHubPage(id string) int {
	if len(id) == len(briefHubRow)+1 && id[:len(briefHubRow)] == briefHubRow {
		if i := int(id[len(briefHubRow)] - '0'); i >= 0 && i < briefHubRows {
			return BriefHubPages[i]
		}
	}
	return 0
}

// BuildBriefHub draws the shell and the seven title buttons (CS_OT / CS_OV /
// CS_DW at the rect origin, label centred [C: i37 sec 3]).
func BuildBriefHub(a Assets, l Layout, m *BriefHubModel) *DrawList {
	out := &DrawList{}
	out.Sprite(2, TableCommon2, "longbar", 0, briefBarTopY)
	out.Sprite(2, TableCommon2, "longbar", 0, briefBarBottomY)
	for _, b := range BriefHubButtons(a, m) {
		st := stateOf(b.ID, m.Hover, m.Pressed)
		if b.ID == BriefBack || b.ID == BriefRestart || b.ID == BriefLoad || b.ID == BriefNext {
			mbutton(out, 2, b, st)
			continue
		}
		out.Sprite(2, TableCommon2, "cs"+st.suffix(), b.Rect.X, b.Rect.Y)
		briefTabLabel(out, a, b, st != BtnOut)
	}
	return out
}

// Tab button draw 0x722990 [C: dq 0x722990]: the label is boxed in
// (x1, y1)-(x2, y2 - 8); pressed (+0x8A) or hovered, two DIAMOND (MENU_B,
// DAT_00A45F88) at (x1 - 32 + (512 - textW) / 2, y1 + 17) and
// (x1 + 10 + (textW + 512) / 2, y1 + 17), integer halves, textW the label
// width (0x624F00).
const (
	briefTabLabelInset = 8
	briefDiamondDY     = 0x11
	briefDiamondLeft   = 0x20
	briefDiamondRight  = 10
	briefDiamondSpan   = 0x200
)

// briefTabLabel queues the label and, when lit, the DIAMOND marks of b.
func briefTabLabel(out *DrawList, a Assets, b Button, lit bool) {
	x1, y1 := b.Rect.X, b.Rect.Y
	out.BoxText(2, FontScreenBody, b.Label, x1, y1, x1+b.Rect.W-1, y1+b.Rect.H-1-briefTabLabelInset, White)
	if !lit {
		return
	}
	w := 0
	if f, err := a.Font(FontScreenBody); err == nil && f != nil {
		w = MeasureText(f, b.Label)
	}
	out.Sprite(2, tblMenuBtn, "DIAMOND", x1-briefDiamondLeft+(briefDiamondSpan-w)/2, y1+briefDiamondDY)
	out.Sprite(2, tblMenuBtn, "DIAMOND", x1+briefDiamondRight+(w+briefDiamondSpan)/2, y1+briefDiamondDY)
}
