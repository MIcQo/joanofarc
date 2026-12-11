package ui

import (
	"fmt"
	"image/color"
	"strconv"
)

// Victory screen (vict ctor 0x6E68F0, draw 0x6E6DC0, mission-win sequence
// 0x6E7900) and the debrief statistics page (objective menu page, draw
// 0x72A620) [C: h5 sec 6 "vict(ory-b)" and "objective_menu", i2 sec 3.4/3.5].
//
// The victory screen is the "G50 / G100 / GGLOW" flash of the VICT table, the
// per-scenario success sentence VICTS n (n = scenario index, "Yow win!" for
// scenario 0) in a wrap box of the centred 800x600 panel, and the VICT 1..5
// buttons. The debrief page lists the completion time, the kills, the side
// goals, the grade and the rewards.

// Victory flash stages (+0xD28): 0x10 is the first frame, bits 8/4/2/1 grow
// four nested G100 rectangles, 0x20/0x40/0x60 fade GGLOW in under G50.
const (
	StageStart = 0x10
	StageGlow1 = 0x20
	StageGlow2 = 0x40
	StageFinal = 0x60
)

// victStageMs is how long each stage lasts in Go; the original ticks every 50 ms [C: i37 sec 1].
const victStageMs = 150

// victStages is the stage sequence [C: i37 sec 1, 15-step pair sequence; S bit values].
var victStages = []int{StageStart, 0x08, 0x0C, 0x0E, 0x0F, StageGlow1, StageGlow2, StageFinal}

// VictoryStageAt is the stage after ms of real time since the win.
func VictoryStageAt(ms int64) int {
	i := int(ms / victStageMs)
	if i < 0 {
		i = 0
	}
	if i >= len(victStages) {
		i = len(victStages) - 1
	}
	return victStages[i]
}

// victRing is one nested G100 rectangle of the grow animation: bit, width,
// height, alpha (0x266x0x99 @0xCC, 0x2CCx0xB3 @0xB2, 0x333x0xCC @0x99,
// 0x399x0xE6 @0xE6) [C sizes; the last alpha is S].
var victRings = [4]struct{ bit, w, h, alpha int }{
	{8, 0x266, 0x99, 0xCC}, {4, 0x2CC, 0xB3, 0xB2}, {2, 0x333, 0xCC, 0x99}, {1, 0x399, 0xE6, 0xE6},
}

// Victory buttons: 200x24 hit rects at (origin+300, origin+row) [C].
const (
	victBtnX, victBtnW, victBtnH = 300, 200, 24
	victTextX1, victTextY1       = 60, 366 // result sentence wrap box (+60,+366)-(+740,+502)
	victTextX2, victTextY2       = 740, 502
)

// Victory button ids (VICT string index).
const (
	VictDebrief = "debrief" // VICT 1
	VictRestart = "restart" // VICT 2
	VictLoad    = "load"    // VICT 3
	VictNext    = "next"    // VICT 4
	VictCont    = "cont"    // VICT 5
)

// victRows maps the buttons to their row offsets inside the panel. The four
// hit rects are at +520, +530, +570, +610; +520/+530 overlap, so the two are
// alternatives [C]; 520 VICT 1, 530 VICT 2, 570 VICT 3, 610 VICT 4 [C: i37 sec 1].
var victRows = []struct {
	id  string
	str int
	row int
}{
	{VictDebrief, 1, 520},
	{VictRestart, 2, 530},
	{VictLoad, 3, 570},
	{VictNext, 4, 610},
}

// VictoryModel is the victory screen state.
type VictoryModel struct {
	Scenario int   // scenario index (VICTS n; 0 = "Yow win!")
	AgeMs    int64 // real ms since the win
	// Won shows the win buttons; a lost mission uses the GAMEOVER screen.
	Hover   string
	Pressed bool
	// Continue replaces the four buttons with the single CONTINUE (VICT 5),
	// the form shown once the debrief has been visited (the original has one De-brief button from text stage 4 [C: i37 sec 1]).
	Continue bool
}

// VictoryButtons are the hit rectangles of the screen.
func VictoryButtons(a Assets, l Layout, m *VictoryModel) []Button {
	ox, oy := l.Center800()
	if m.Continue {
		return []Button{{ID: VictCont, Rect: Rect{ox + victBtnX, oy + 610, victBtnW, victBtnH}, Label: a.String("VICT", 5)}}
	}
	var bs []Button
	for _, r := range victRows {
		if r.id == VictRestart { // restart replaces the de-brief row on a repeat visit (original has no restart row [C: i37 sec 1]); hidden on a win
			continue
		}
		bs = append(bs, Button{ID: r.id, Rect: Rect{ox + victBtnX, oy + r.row, victBtnW, victBtnH}, Label: a.String("VICT", r.str)})
	}
	return bs
}

// VictoryText is the success sentence of the scenario.
func VictoryText(a Assets, scenario int) string {
	if scenario <= 0 {
		return "Yow win!"
	}
	return a.String("VICTS", scenario)
}

// BuildVictory draws the victory screen at the model's stage.
func BuildVictory(a Assets, l Layout, m *VictoryModel) *DrawList {
	out := &DrawList{}
	stage := VictoryStageAt(m.AgeMs)
	cy := func(h int) int { return (l.H - h) / 2 }
	if stage == StageStart {
		out.Sprite(1, TableVict, "g50", (l.W-512)/2, cy(128))
	}
	for _, r := range victRings {
		if stage != StageStart && stage&r.bit != 0 && stage < StageGlow1 {
			out.Image100(1, (l.W-r.w)/2, cy(r.h), r.w, r.h, r.alpha)
		}
	}
	switch stage {
	case StageGlow1, StageGlow2, StageFinal:
		alpha := map[int]uint8{StageGlow1: 0x7F, StageGlow2: 0xBF, StageFinal: 0xFF}[stage]
		out.SpriteTint(1, TableVict, "gglow", (l.W-512)/2, cy(128), color.NRGBA{255, 255, 255, alpha})
		out.Sprite(1, TableVict, "g50", (l.W-512)/2, cy(128))
	}
	if stage == StageFinal {
		ox, oy := l.Center800()
		out.TextBoxEx(1, FontScreenResult, VictoryText(a, m.Scenario), ox+victTextX1, oy+victTextY1,
			victTextX2-victTextX1, AlignCenter, White, 2, 0)
		for _, b := range VictoryButtons(a, l, m) {
			mbutton(out, 1, b, stateOf(b.ID, m.Hover, m.Pressed))
		}
	}
	return out
}

// Image100 is a stretched G100 glow ring (the VICT G100 sprite scaled into a
// w x h rectangle with the given alpha). Sprites cannot be stretched by the
// draw list, so the ring is a translucent rectangle in the glow colour (original: G100 stretched to the ring rectangle [C: i37 sec 1]).
func (l *DrawList) Image100(layer, x, y, w, h, alpha int) {
	l.Rect(layer, x, y, w, h, color.NRGBA{255, 240, 190, uint8(alpha / 8)})
}

// DebriefModel is the statistics page.
type DebriefModel struct {
	Shift     int
	Title     string
	TimeText  string // formatted mission time
	Slain     int    // enemies slain (row 2)
	SideDone  int    // side goals completed
	SideTotal int
	// UnitsSlain is the "enemies slain by units under your command" count,
	// Surviving and Deceased the two squad lines.
	UnitsSlain, Surviving, Deceased int
	Grade                           int // 0..5 -> f d c b a ap
	Gold, XP                        int // rewards paid by the end conditions
	Hover                           string
	Pressed                         bool
}

var gradeSprites = [6]string{"grade_f", "grade_d", "grade_c", "grade_b", "grade_a", "grade_ap"}

// DebriefGrade picks the grade from the share of side goals done and the
// result (the original formula is i37 sec 2 [C]). A lost mission is an F.
func DebriefGrade(won bool, sideDone, sideTotal int) int {
	if !won {
		return 0
	}
	if sideTotal == 0 {
		return 3 // B: the main objectives alone
	}
	return min(5, 2+sideDone*3/sideTotal) // C..A+ by the share of side goals
}

// FormatMissionTime renders ms as H:MM:SS (or M:SS).
func FormatMissionTime(ms int64) string {
	s := ms / 1000
	h, m, sec := s/3600, s/60%60, s%60
	if h > 0 {
		return strconv.FormatInt(h, 10) + ":" + pad2(m) + ":" + pad2(sec)
	}
	return strconv.FormatInt(m, 10) + ":" + pad2(sec)
}

func pad2(n int64) string {
	return fmt.Sprintf("%02d", n)
}

// Geometry of the debrief page [C: 0x72A620, all x relative to 484].
const (
	debBarX    = 484
	debBarW    = 376
	debRowY0   = 204
	debRowStep = 40
	// debRewardY is the first rewards bar: the original shows rewards on the objectives hover panel [C: i37 sec 3].
	debRewardY = 540
)

// DebriefButtons: only BACK (the shared bottom row).
func DebriefButtons(a Assets, m *DebriefModel) []Button {
	return []Button{{ID: BriefBack, Rect: Rect{briefBackX, briefBarBottomY + m.Shift, 100, briefTabH}, Label: a.String("OBJMENU", 9)}}
}

// BuildDebrief draws the debrief statistics.
func BuildDebrief(a Assets, l Layout, m *DebriefModel) *DrawList {
	out := &DrawList{}
	sh := m.Shift
	out.Sprite(7, TableCommon2, "longbar", 0, briefBarTopY+sh)
	out.Sprite(7, TableCommon2, "longbar", 0, briefBarBottomY+sh)
	title := m.Title
	if title == "" {
		title = a.String("OBJMENU", 14)
	}
	out.BoxText(7, FontScreenLabel, title, briefTitleX, briefTitleY+sh, briefTitleX+briefTitleW-1, briefTitleY+sh+briefTitleH-1, White)
	// Header bar (528,164)-(816,204): the debrief caption.
	out.Sprite(7, TableDebrief, "fancybar", 528, 164+sh)
	out.BoxText(7, FontScreenBoldBlack, a.String("OBJMENU", 16), 528, 164+sh, 816, 204+sh, color.NRGBA{0, 0, 0, 255})

	rows := [3]struct {
		label int
		value string
	}{
		{35, m.TimeText},
		{36, strconv.Itoa(m.Slain)},
		{37, strconv.Itoa(m.SideDone) + "/" + strconv.Itoa(m.SideTotal)},
	}
	for i, r := range rows {
		y := debRowY0 + debRowStep*i + sh
		out.Sprite(7, TableDebrief, "largebar", debBarX, y)
		out.BoxText(7, FontScreenBoldBlack, a.String("OBJMENU", r.label), debBarX, y+2, debBarX+debBarW-1, y+14, color.NRGBA{0, 0, 0, 255})
		out.BoxText(7, FontDebriefNumber, r.value, debBarX, y+13, debBarX+debBarW-1, y+30, White)
	}
	out.Sprite(7, TableDebrief, "goldbar", 488, 327+sh)
	small := [3]struct {
		y     int
		label int
		n     int
	}{{336, 41, m.UnitsSlain}, {368, 42, m.Surviving}, {400, 43, m.Deceased}}
	for _, r := range small {
		out.Sprite(7, TableDebrief, "smallbar", 484, r.y+sh)
		out.Sprite(7, TableDebrief, "small_a", 488, r.y+12+sh)
		out.TextBox(7, FontScreenBoldBlack, a.String("OBJMENU", r.label), 504, r.y+sh+9, 340, AlignLeft, color.NRGBA{0, 0, 0, 255})
		out.Num(7, FontDebriefNumber, strconv.Itoa(r.n), 854, r.y+2+sh, White)
	}
	out.Sprite(7, TableDebrief, "goldbar", 488, 436+sh)
	out.TextBox(7, FontScreenBold14, a.String("OBJMENU", 38), 568, 468+sh, 100, AlignLeft, color.NRGBA{0, 0, 0, 255})
	out.Sprite(7, TableDebrief, gradeSprites[max(0, min(5, m.Grade))], 672, 448+sh)
	// Rewards (placement: i37 sec 3 [C]): REWARDS: over two reward_b bars with the gold and
	// experience icons and "%1,4d (rewarded)".
	out.TextBox(7, FontScreenLabel, a.String("OBJMENU", 39), 504, debRewardY-24+sh, 200, AlignLeft, White)
	for i, r := range [2]struct {
		icon string
		n    int
	}{{"goldicon", m.Gold}, {"expicon", m.XP}} {
		y := debRewardY + 56*i + sh
		out.Sprite(7, TableObjMenu, "reward_b", debBarX, y)
		out.Sprite(7, TableObjMenu, r.icon, debBarX+8, y+4)
		out.Num(7, FontDebriefNumber, Format(a.String("OBJMENU", 40), r.n), debBarX+debBarW+16, y+18, White)
	}
	for _, b := range DebriefButtons(a, m) {
		mbutton(out, 7, b, stateOf(b.ID, m.Hover, m.Pressed))
	}
	return out
}
