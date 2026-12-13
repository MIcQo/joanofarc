package ui

import (
	"image/color"
	"strconv"
	"strings"
)

// Mission brief / objectives screen (objective_menu, ctor 0x71D2D0, open
// 0x7226A0, F12 = page 6; also the debrief shell) [C geometry: h5 sec 6
// "objective_menu", i2 sec 3.4; S page naming]. The text comes from the
// script state: scenario name and description, and the end-condition records
// (set_end_condition_des).

// BriefTab is a bottom tab button.
type BriefTab int

const (
	TabBackground BriefTab = iota
	TabObjectives
	TabBattleground
)

// ObjState is the completion state of an end-condition record.
type ObjState int

const (
	ObjPending ObjState = iota
	ObjDone             // finish == WIN   -> MAINGAME 1 "COMPLETED!"
	ObjFailed           // finish == LOSE  -> MAINGAME 2 "FAILED!"
)

// ObjKind groups the objectives into the OBJMENU 17..19 headings.
type ObjKind int

const (
	ObjMain       ObjKind = iota // type 0 primary goal: MAIN OBJECTIVES (17)
	ObjSide                      // type 2 bonus goal: SIDE GOALS (18)
	ObjImperative                // type 1 fail condition: IMPERATIVES (19)
)

// Objective is one described end-condition record.
type Objective struct {
	Text  string
	Kind  ObjKind
	State ObjState
	// Gold and Exp are the awards of the end-condition record (+0x11, +0x15);
	// Paid is +0x19 (the amount then reads "(rewarded)") [C: i37 sec 3].
	Gold, Exp int
	Paid      bool
}

// BriefModel is the brief page state.
type BriefModel struct {
	Debrief bool // the same shell titled "Mission De-brief" (OBJMENU 14)
	Shift   int  // 0 or MissionShift (game mode 9 moves every y up 48)
	Title   string
	Tab     BriefTab
	// HelpOnly is the siege page (9): the page switch 0x721A60 slides BACK
	// (+0x70) to x 387 (dis 0x722382) and fades HELP (+0x171, OBJMENU 75) in
	// at x 537; a HELP click opens the siege help popup (0x73A320) [C: i56 D38].
	// The battleground page (5, Tab TabBattleground) slides BACK to 537 and
	// fades 2D VIEW (+0x20D, OBJMENU 26) in at 387 (dis 0x7220D5) [C]. BACK is
	// never replaced.
	HelpOnly   bool
	Selected   int // selected objective row (Objectives tab)
	Background string
	Objectives []Objective
	Hover      string // id of the hovered button
	Pressed    bool
}

// Geometry [C].
const (
	briefBarTopY    = 132 // top LONGBAR
	briefBarBottomY = 664 // bottom LONGBAR; tab buttons, BACK on the same row
	briefListX      = 25  // TXT_FV frame
	briefListY      = 184
	briefRowX       = 23 // row hit (23,y)-(383,y+39)
	briefRowY0      = 220
	briefRowPitch   = 40
	briefRowCount   = 10
	briefFancyX     = 103 // fancybar / name box (103,y)-(303,y+36)
	briefIconX      = 31  // icon_*/box_bg at (31, y-3)
	briefTitleX     = 256 // title hit (256,62) 512x48
	briefTitleY     = 62
	briefTitleW     = 512
	briefTitleH     = 48
	briefDetailX    = 550 // detail text box (550,502)-(906,552)
	briefDetailY    = 502
	briefDetailW    = 356

	// Body: text box (262,210)-(788,610) with a scroll bar [C: i30d G7, i32 sec 2];
	// the Go constants below predate that and are kept (geometry not changed).
	briefBodyX, briefBodyY, briefBodyW = 49, 208, 308 // inside TXT_FV
	briefDetailTop                     = 202          // objective detail starts here
	briefDetailH                       = 280
	briefTabH                          = 30 // every bottom-bar button is 30 high
	// Bottom bar (y 664) [C: i38 sec 2.8]: BACK (462) and 2D VIEW (387) / HELP
	// (537) are 100x30; RESTART MISSION / LOAD GAME / NEXT MISSION (162 / 412 /
	// 662) are 200x30 and exist only on the debrief page, which never shows
	// BACK (they would overlap) [C, i26]. BACK rests at 462 and moves aside on
	// page 5 (to 537, 2D VIEW at 387) and page 9 (to 387, HELP at 537) [C: i56
	// D38]. The old Go tab selector had no original counterpart and is gone;
	// the page is chosen by the caller (BriefModel.Tab).
	briefBackX = 462
	briefLeftX = 387 // 0x183: page 9 BACK, page 5 2D VIEW
	briefRtX   = 537 // 0x219: page 5 BACK, page 9 HELP
)

// Button ids of the brief page.
const (
	BriefBack    = "back"
	BriefRestart = "restart"
	BriefLoad    = "load"
	BriefNext    = "next"
	BriefView2D  = "view2d"
	BriefHelp    = "help"
	briefRow     = "row" // objective rows "row0".."row9"
)

// BriefButtons are the hit rectangles of the page in draw order.
func BriefButtons(a Assets, m *BriefModel) []Button {
	by := briefBarBottomY + m.Shift
	var bs []Button
	if m.Debrief {
		bs = []Button{
			{ID: BriefRestart, Rect: Rect{162, by, 200, briefTabH}, Label: a.String("OBJMENU", 10)},
			{ID: BriefLoad, Rect: Rect{412, by, 200, briefTabH}, Label: a.String("OBJMENU", 11)},
			{ID: BriefNext, Rect: Rect{662, by, 200, briefTabH}, Label: a.String("OBJMENU", 12)},
		}
	} else if m.HelpOnly {
		bs = []Button{
			{ID: BriefBack, Rect: Rect{briefLeftX, by, 100, briefTabH}, Label: a.String("OBJMENU", 9)},
			{ID: BriefHelp, Rect: Rect{briefRtX, by, 100, briefTabH}, Label: a.String("OBJMENU", 75)},
		}
	} else if m.Tab == TabBattleground {
		bs = []Button{
			{ID: BriefView2D, Rect: Rect{briefLeftX, by, 100, briefTabH}, Label: a.String("OBJMENU", 26)},
			{ID: BriefBack, Rect: Rect{briefRtX, by, 100, briefTabH}, Label: a.String("OBJMENU", 9)},
		}
	} else {
		bs = []Button{{ID: BriefBack, Rect: Rect{briefBackX, by, 100, briefTabH}, Label: a.String("OBJMENU", 9)}}
	}
	if m.Tab == TabObjectives {
		for i := 0; i < min(len(m.Objectives), briefRowCount); i++ {
			bs = append(bs, Button{ID: briefRow + itoa3(i), Rect: Rect{briefRowX, briefRowY0 + briefRowPitch*i + m.Shift, 360, 40}})
		}
	}
	return bs
}

func itoa3(i int) string { return string(rune('0' + i%10)) }

// objHeading is the OBJMENU heading string index of a kind.
func objHeading(k ObjKind) int { return 17 + int(k) }

// BuildBrief draws the brief page.
func BuildBrief(a Assets, l Layout, m *BriefModel) *DrawList {
	out := &DrawList{}
	sh := m.Shift
	out.Sprite(2, TableCommon2, "longbar", 0, briefBarTopY+sh)
	out.Sprite(2, TableCommon2, "longbar", 0, briefBarBottomY+sh)
	title := m.Title
	if title == "" {
		title = a.String("OBJMENU", 15)
		if m.Debrief {
			title = a.String("OBJMENU", 14)
		}
	}
	out.BoxText(2, FontScreenLabel, title, briefTitleX, briefTitleY+sh, briefTitleX+briefTitleW-1, briefTitleY+sh+briefTitleH-1, White)
	out.Sprite(2, TableObjMenu, "txt_fv", briefListX, briefListY+sh)

	switch m.Tab {
	case TabObjectives:
		buildObjectives(out, a, m)
		buildRewards(out, a, m)
	case TabBattleground:
		out.TextBoxEx(2, FontScreenBody, m.Title, briefBodyX, briefBodyY+sh, briefBodyW, AlignLeft, White, 2, 0)
	default:
		out.TextBoxEx(2, FontScreenBody, m.Background, briefBodyX, briefBodyY+sh, briefBodyW, AlignLeft, White, 2, 0)
	}

	for _, b := range BriefButtons(a, m) {
		if strings.HasPrefix(b.ID, briefRow) {
			continue
		}
		mbutton(out, 2, b, stateOf(b.ID, m.Hover, m.Pressed)) // art at the rect origin [C: i37 sec 3]
	}
	return out
}

func buildObjectives(out *DrawList, a Assets, m *BriefModel) {
	sh := m.Shift
	// Status boxes box_p / box_c / box_f (pending / complete / failed), then box_bg [C: i37 sec 3].
	box := map[ObjState]string{ObjPending: "box_p", ObjDone: "box_c", ObjFailed: "box_f"}
	for i := 0; i < min(len(m.Objectives), briefRowCount); i++ {
		o := m.Objectives[i]
		y := briefRowY0 + briefRowPitch*i + sh
		out.Sprite(2, TableObjMenu, "fancybar", briefFancyX, y)
		out.Sprite(2, TableObjMenu, box[o.State], briefIconX, y-3)
		out.Sprite(2, TableObjMenu, "box_bg", briefIconX, y-3)
		out.BoxText(2, FontScreenBoldBlack, o.Text, briefFancyX, y, 303, y+36, color.NRGBA{0, 0, 0, 255})
	}
	if m.Selected < 0 || m.Selected >= len(m.Objectives) {
		return
	}
	o := m.Objectives[m.Selected]
	out.Sprite(2, TableObjMenu, "fancybar", briefDetailX, briefDetailTop+sh)
	out.BoxText(2, FontScreenLabel, a.String("OBJMENU", objHeading(o.Kind)), briefDetailX, briefDetailTop+sh, briefDetailX+199, briefDetailTop+sh+39, White)
	out.TextBoxEx(2, FontScreenBody, o.Text, briefDetailX, briefDetailTop+50+sh, briefDetailW, AlignLeft, White, 2, 0)
	switch o.State {
	case ObjDone:
		out.TextBox(2, FontScreenLabel, a.String("MAINGAME", 1), briefDetailX, briefDetailTop+briefDetailH+sh, briefDetailW, AlignLeft, White)
	case ObjFailed:
		out.TextBox(2, FontScreenLabel, a.String("MAINGAME", 2), briefDetailX, briefDetailTop+briefDetailH+sh, briefDetailW, AlignLeft, White)
	}
}

// FontReward is the reward amount font (0x732C70, i28) [C].
const FontReward = "goudy_bold_italic_24"

// rewardRowY is the table 0x9DF47C: the second reward row sits lower when the first exists.
var rewardRowY = [2]int{530, 582}

// hoverRow is the objective row under the cursor (-1 none).
func (m *BriefModel) hoverRow() int {
	if m.Tab != TabObjectives || !strings.HasPrefix(m.Hover, briefRow) || len(m.Hover) != 4 {
		return -1
	}
	if i := int(m.Hover[3] - '0'); i >= 0 && i < len(m.Objectives) && i < briefRowCount {
		return i
	}
	return -1
}

// buildRewards is the hover panel of the objectives page (0x732C70): REWARDS:,
// goldbar, then a reward_b row for gold and for experience. The unit picture
// and SCR_FHBG of the original are not drawn (no unit reference in the model) [C: 0x732C70 l.241-245].
func buildRewards(out *DrawList, a Assets, m *BriefModel) {
	i := m.hoverRow()
	if i < 0 {
		return
	}
	sh := m.Shift
	o := m.Objectives[i]
	amount := func(v int) string {
		if o.Paid {
			return Format(a.String("OBJMENU", 40), v)
		}
		return strconv.Itoa(v)
	}
	out.TextBox(2, FontScreenBody, a.String("OBJMENU", 39), 616, 496+sh, 200, AlignLeft, White)
	out.Sprite(2, TableObjMenu, "goldbar", 616, 522+sh)
	row := 0
	if o.Gold != 0 {
		out.Sprite(2, TableObjMenu, "reward_b", 602, 530+sh)
		out.Sprite(2, TableObjMenu, "goldicon", 614, 534+sh)
		out.Text(2, FontReward, amount(o.Gold), 742, 540+sh, White)
		row = 1
	}
	if o.Exp != 0 {
		y := rewardRowY[row] + sh
		out.Sprite(2, TableObjMenu, "reward_b", 602, y)
		out.Sprite(2, TableObjMenu, "expicon", 606, y+10)
		out.Text(2, FontReward, amount(o.Exp), 742, y+10, White)
	}
}

// ClickBrief applies a click on a button id to the model and reports whether
// the page should close.
func ClickBrief(m *BriefModel, id string) (closed bool) {
	switch {
	case id == BriefBack:
		return true
	case strings.HasPrefix(id, briefRow) && len(id) == 4:
		m.Selected = int(id[3] - '0')
	}
	return false
}
