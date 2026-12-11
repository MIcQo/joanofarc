package ui

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"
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

// Victory flash bits (+0xD28): 0x10 is the G50 title alone, bits 8/4/2/1 grow
// four nested G100 rectangles, 0x20/0x40/0x60 fade GGLOW in under G50.
const (
	victFlashG50 = 0x10
	victTickMs   = 50 // 0x6E7CF0: a tick when the clock moved more than 50 ms [C i37 1]
)

// victSeq is the (flash, text stage) pair after tick 1..15 of the sequence
// shared with the game over screen [C i37 1]; tick 0 is (0, 0) and the last
// pair stays.
var victSeq = [15][2]uint8{{1, 0}, {3, 0}, {7, 0}, {0xF, 0}, {0x1F, 0}, {0x1E, 0}, {0x1C, 0}, {0x18, 0},
	{0x20, 0}, {0x40, 0}, {0x60, 0}, {0x40, 1}, {0x20, 2}, {0x10, 3}, {0x10, 4}}

// seqAt is the pair after ms of real time (the tick needs elapsed > 50 ms).
func seqAt(ms int64) (flash, text int) {
	i := int(min(max(ms, 0)/victTickMs, int64(len(victSeq))))
	if i == 0 {
		return 0, 0
	}
	p := victSeq[i-1]
	return int(p[0]), int(p[1])
}

// VictoryStateAt is (flash bits, text stage) after ms since the win.
func VictoryStateAt(ms int64) (flash, text int) { return seqAt(ms) }

// victRings are the four nested G100 rectangles of the grow animation:
// bit, width, height, alpha [C i37 1].
var victRings = [4]struct{ bit, w, h, alpha int }{
	{8, 614, 153, 0xCC}, {4, 716, 179, 0xB2}, {2, 819, 204, 0x99}, {1, 921, 230, 0x7F},
}

// Victory button: one 200x24 hit rect at (origin+300, origin+520) [C i37 1].
const (
	victBtnX, victBtnW, victBtnH = 300, 200, 24
	victBtnRow                   = 520
	victTextX1, victTextY1       = 60, 366 // result sentence wrap box (+60,+366)-(+740,+502)
	victTextX2, victTextY2       = 740, 502
)

// VictDebrief is the only button of the screen (VICT 1, shown from text
// stage 4); VICT 2..5 widgets are never shown [C i37 0.2].
const VictDebrief = "debrief"

// VictoryModel is the victory screen state.
type VictoryModel struct {
	Scenario int   // scenario index (VICTS n; 0 = "Yow win!")
	AgeMs    int64 // real ms since the win
	Hover    string
	Pressed  bool
}

// VictoryButtons are the hit rectangles of the screen: De-brief at text stage 4.
func VictoryButtons(a Assets, l Layout, m *VictoryModel) []Button {
	if _, text := VictoryStateAt(m.AgeMs); text != 4 {
		return nil
	}
	ox, oy := l.Center800()
	return []Button{{ID: VictDebrief, Rect: Rect{ox + victBtnX, oy + victBtnRow, victBtnW, victBtnH}, Label: a.String("VICT", 1)}}
}

// VictoryText is the success sentence of the scenario.
func VictoryText(a Assets, scenario int) string {
	if scenario <= 0 {
		return "Yow win!"
	}
	return a.String("VICTS", scenario)
}

// BuildVictory draws the victory screen at the model's tick (0x6E6DC0).
func BuildVictory(a Assets, l Layout, m *VictoryModel) *DrawList {
	out := &DrawList{}
	flash, text := VictoryStateAt(m.AgeMs)
	g50 := func() { out.Sprite(1, TableVict, "g50", (l.W-512)/2, (l.H-128)/2) }
	if flash == victFlashG50 {
		g50()
	}
	for _, r := range victRings {
		if flash&r.bit != 0 && flash < 0x20 {
			out.StretchTint(1, TableVict, "g100", (l.W-r.w)/2, (l.H-r.h)/2, r.w, r.h, color.NRGBA{255, 255, 255, uint8(r.alpha)})
		}
	}
	switch flash {
	case 0x20, 0x40, 0x60:
		alpha := map[int]uint8{0x20: 0x7F, 0x40: 0xBF, 0x60: 0xFF}[flash]
		out.SpriteTint(1, TableVict, "gglow", (l.W-512)/2, (l.H-128)/2, color.NRGBA{255, 255, 255, alpha})
		g50()
	}
	if text != 0 && text != 8 {
		ox, oy := l.Center800()
		out.TextBoxEx(1, FontScreenResult, VictoryText(a, m.Scenario), ox+victTextX1, oy+victTextY1,
			victTextX2-victTextX1, AlignCenter, White, 2, 0)
	}
	for _, b := range VictoryButtons(a, l, m) {
		mbutton(out, 1, b, stateOf(b.ID, m.Hover, m.Pressed))
	}
	return out
}

// StretchTint is a sprite scaled into a w x h rectangle (the G100 rings).
func (l *DrawList) StretchTint(layer int, table, name string, x, y, w, h int, c color.NRGBA) {
	l.Cmds = append(l.Cmds, Cmd{Kind: CmdSprite, Layer: layer, Table: table, Sprite: name, X: x, Y: y, DstW: w, DstH: h, Color: c})
}

// DebriefModel is the statistics page.
type DebriefModel struct {
	Shift     int
	Title     string
	HeroName  string // fancybar caption: the hero's name, upper-cased
	TimeText  string // formatted mission time
	Slain     int    // hero kills (row 2)
	SideDone  int    // side goals completed (row 3 shows the count, only with SideTotal > 0)
	SideTotal int
	// UnitsSlain is the "enemies slain by units under your command" count,
	// Surviving and Deceased the two squad lines.
	UnitsSlain, Surviving, Deceased int
	Grade                           int // 0..5 -> f d c b a ap
	Hover                           string
	Pressed                         bool
}

var gradeSprites = [6]string{"grade_f", "grade_d", "grade_c", "grade_b", "grade_a", "grade_ap"}

// gradeRow is one mission of the per-mission tables at 0x9DF1A8..0x9DF264:
// slow / fast time (ms), kill share bounds (%) and hero level bounds.
var gradeRows = [8]struct{ slow, fast, killLo, killHi, lvlLo, lvlHi int }{
	{1800000, 1620000, 80, 95, 3, 5}, {3000000, 2700000, 50, 70, 7, 9},
	{3600000, 3240000, 40, 60, 11, 13}, {9000000, 8100000, 30, 50, 16, 18},
	{9000000, 8100000, 12, 19, 20, 22}, {12600000, 11340000, 14, 22, 24, 26},
	{12600000, 11340000, 25, 40, 27, 29}, {9000000, 8100000, 25, 40, 29, 30},
}

// GradeInput are the numbers the debrief grade is computed from [C i37 2].
type GradeInput struct {
	Mission    int   // 1..8
	MissionMs  int64 // mission clock
	Kills      int   // hero kills (+0x1B0)
	EnemyTotal int   // sum of the member counters of the hostile nations
	SideDone   int
	SideTotal  int
	Level, XP  int // hero level and XP; XPPrev / XPNext bound the level (table 0x4A4E60)
	XPPrev     int
	XPNext     int
}

// banded is the shared 0.9-to-1.0 ramp of the kill and level scores.
func banded(v, lo, hi float64) float64 {
	switch {
	case v > hi:
		return 1
	case v <= lo:
		return v / lo * 0.9
	}
	return 0.9 + 0.1*(v-lo)/(hi-lo)
}

// DebriefGradeScore is 25 * (time + kills + side goals + level) of 0x72A620.
func DebriefGradeScore(in GradeInput) float64 {
	r := gradeRows[max(1, min(8, in.Mission))-1]
	t := float64(in.MissionMs)
	var ts float64
	switch {
	case in.MissionMs < int64(r.fast):
		ts = 1
	case in.MissionMs < int64(r.slow):
		// unsigned integer division: 1 only at T == fast
		ts = 0.9 + 0.1*float64((int64(r.slow)-in.MissionMs)/int64(r.slow-r.fast))
	default:
		ts = max(0, (2-t/float64(r.slow))*0.9)
	}
	pct := 0.0
	if in.EnemyTotal != 0 {
		pct = float64(in.Kills) * 100 / float64(in.EnemyTotal)
	}
	ks := banded(pct, float64(r.killLo), float64(r.killHi))
	ss := 1.0
	if in.SideDone != in.SideTotal {
		ss = float64(in.SideDone)/float64(in.SideTotal)*0.5 + 0.5
	}
	lv := float64(in.Level)
	if span := in.XPNext - in.XPPrev; span > 0 {
		lv += float64(in.XP-in.XPPrev) / float64(span)
	}
	ls := banded(lv, float64(r.lvlLo), float64(r.lvlHi))
	return 25 * (ts + ks + ss + ls)
}

// DebriefGrade is the sprite index 0..5 (f d c b a a+) of the score: > 95 a+,
// > 90 a, > 80 b, > 70 c, > 60 d, else f.
func DebriefGrade(in GradeInput) int {
	switch sc := DebriefGradeScore(in); {
	case sc > 95:
		return 5
	case sc > 90:
		return 4
	case sc > 80:
		return 3
	case sc > 70:
		return 2
	case sc > 60:
		return 1
	}
	return 0
}

// FormatMissionTime renders ms as "%d:%02d:%02d" (hours, minutes, seconds).
func FormatMissionTime(ms int64) string {
	s := ms / 1000
	return strconv.FormatInt(s/3600, 10) + ":" + pad2(s/60%60) + ":" + pad2(s%60)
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
	hero := m.HeroName
	if hero == "" {
		hero = a.String("OBJMENU", 16)
	}
	out.BoxText(7, FontScreenBoldBlack, strings.ToUpper(hero), 528, 164+sh, 816, 204+sh, color.NRGBA{0, 0, 0, 255})

	rows := [3]struct {
		label int
		value string
	}{
		{35, m.TimeText},
		{36, strconv.Itoa(m.Slain)},
		{37, strconv.Itoa(m.SideDone)}, // the number done, not done/total [C i37 2]
	}
	for i, r := range rows {
		if i == 2 && m.SideTotal == 0 { // the third bar exists only with side goals
			continue
		}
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
	for _, b := range DebriefButtons(a, m) {
		mbutton(out, 7, b, stateOf(b.ID, m.Hover, m.Pressed))
	}
	return out
}
