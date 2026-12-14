package ui

import (
	"image/color"
	"strconv"
	"strings"
)

// Siege weapons page (objective menu page 9): ctor 0x738E30, open 0x73B160
// -> 0x73B2E0, input 0x73A320, draw 0x739540, row draw 0x73B770, spin
// 0x73B040, close 0x73B1C0 [C]. Six row buttons (one per SiegeUnits entry)
// at x 0x9DF5A4[i], y 0x218, as large as OBJMENU "cann" (104x104); a row is
// shown and clickable only when a unit of its type exists (+0x1AD[i], set by
// 0x73B2E0 from the live units and never cleared). A click selects the row
// (+0x1BB): the DES\ text, the stat panel and the 3-D preview (engine).

// SiegeRowY is the row button y (0x218).
const SiegeRowY = 0x218

// siegeRowX is the table 0x9DF5A4.
var siegeRowX = [6]int{121, 255, 389, 523, 657, 791}

// siegeRowSprite are the row names 0x73B2E0 writes to widget +0x97
// (OBJMENU, texture mb_siege).
var siegeRowSprite = [6]string{"batt", "cros", "bomb", "cann", "fauc", "treb"}

// siegeRowID is the button id of row i.
func siegeRowID(i int) string { return "siege" + strconv.Itoa(i) }

// SiegeRowOf returns the row of a button id (-1 when it is not a row).
func SiegeRowOf(id string) int {
	if !strings.HasPrefix(id, "siege") {
		return -1
	}
	i, err := strconv.Atoi(id[len("siege"):])
	if err != nil || i < 0 || i >= len(SiegeUnits) {
		return -1
	}
	return i
}

// SiegeStat is what 0x739540 reads of the selected unit type (unit.res,
// loader 0x525080): Name +0xB4, SRangeWeaponId +0x177 (item id, < 1 none),
// Dexterity +0x17D, Defense +0x17F, RunSpeed +0xA0, AttachPointCount +0x1AD.
type SiegeStat struct {
	Name        string
	RangeWeapon int
	Dexterity   int
	Defense     int
	RunSpeed    float32
	Crew        int
}

// SiegeModel is the page 9 state.
type SiegeModel struct {
	Avail [6]bool // +0x1AD[i]
	Sel   int     // +0x1BB, -1 none
	Hover string
	Text  string // the DES\ text of the selected row (+0x1C3)
	Stat  SiegeStat
}

// NewSiege is the page as 0x73B160 leaves it: nothing selected.
func NewSiege(avail [6]bool) *SiegeModel { return &SiegeModel{Avail: avail, Sel: -1} }

// SiegeButtons are the shown rows: (x, 0x218) to (x + w - 1, 0x218 + h - 1)
// with w x h the size of OBJMENU "cann" (0x620B40 in 0x738E30).
func SiegeButtons(a Assets, m *SiegeModel) []Button {
	w, h := 0, 0
	if r, ok := a.Sprite(TableObjMenu, "cann"); ok {
		w, h = r.Width, r.Height
	}
	var bs []Button
	for i, on := range m.Avail {
		if on {
			bs = append(bs, Button{ID: siegeRowID(i), Rect: Rect{siegeRowX[i], SiegeRowY, w, h}})
		}
	}
	return bs
}

// Fonts and colours of 0x739540 (ECX of each text call): 0xA5D3C8 Goudy12
// Bold Black for the name, the DES text, the crew line and the note;
// 0xA51608 Goudy14(22) white for the three stat labels; colour (21,21,21)
// except the name (black).
const (
	FontSiegeText  = "Goudy12 Bold Black"
	FontSiegeLabel = "Goudy14(22) white"
)

var siegeInk = color.NRGBA{0x15, 0x15, 0x15, 0xFF}

// siegeRowAlpha is ftol(255 * widget +0x11): 1.0 for the selected row, 0.4
// (0x3ECCCCCD) for the others (0x739540 l.307-316, 0x73B770).
func siegeRowAlpha(selected bool) uint8 {
	if selected {
		return 255
	}
	return uint8(float32(255) * float32(0.4))
}

// BuildSiege draws the rows and, with a selection, the stat panel (0x739540,
// layer 3). The page shell (title, BACK, HELP) is BuildBrief.
func BuildSiege(a Assets, m *SiegeModel) *DrawList {
	out := &DrawList{}
	if m.Sel >= 0 {
		buildSiegePanel(out, a, m)
	}
	for i, on := range m.Avail {
		if !on {
			continue
		}
		x := siegeRowX[i]
		c := color.NRGBA{255, 255, 255, siegeRowAlpha(i == m.Sel)}
		out.SpriteTint(3, TableObjMenu, siegeRowSprite[i], x+5, SiegeRowY+5, c)
		frame := "sm_f"
		if m.Hover == siegeRowID(i) {
			frame = "sm_fh"
		}
		out.SpriteTint(3, TableDebrief, frame, x, SiegeRowY, c)
	}
	return out
}

// buildSiegePanel is the selected-type half of 0x739540.
func buildSiegePanel(out *DrawList, a Assets, m *SiegeModel) {
	st := m.Stat
	out.Sprite(3, TableDebrief, "frame", 0x1BC, 0xB4) // widget +0x18D (0x738E30)
	out.Sprite(3, TableDebrief, "fancybar", 0x210, 0xA4)
	out.BoxText(3, FontSiegeText, strings.ToUpper(st.Name), 0x210, 0xA4, 0x330, 0xCC, color.NRGBA{0, 0, 0, 255})
	// BOX2 0x626E00(0x1D0, 0xCC, 0x356, 0x186, spacing 2, centred).
	out.TextBoxEx(3, FontSiegeText, m.Text, 0x1D0, 0xCC, 0x356-0x1D0+1, AlignCenter, siegeInk, 2, 0x186-0xCC+1)
	out.Sprite(3, TableDebrief, "goldbar", 0x1E8, 0x188)
	out.Sprite(3, TableDebrief, "goldbar", 0x1E8, 0x1B4)
	out.Text(3, FontSiegeLabel, a.String("OBJMENU", 0x40), 0x1E8, 0x18D, siegeInk)
	out.Text(3, FontSiegeLabel, a.String("OBJMENU", 0x41), 0x270, 0x18D, siegeInk)
	out.Text(3, FontSiegeLabel, a.String("OBJMENU", 0x42), 0x308, 0x18D, siegeInk)
	// Red pips: Dexterity in steps of 5 (no ranged weapon) or 20, at most 5.
	step, last := 5, 0x15
	if st.RangeWeapon >= 1 {
		step, last = 0x14, 0x51
	}
	x := 0x1E4
	for i := 1; i <= st.Dexterity; i += step {
		out.Sprite(3, TableObjMenu, "att_r", x, 0x1A1)
		x += 0x12
		if i == last {
			break
		}
	}
	x = 0x270
	for i := 1; i <= st.Defense; i += 5 {
		out.Sprite(3, TableObjMenu, "att_y", x, 0x1A1)
		x += 0x12
		if i == 0x15 {
			break
		}
	}
	x = 0x2FE
	for i := 1; float32(i) <= st.RunSpeed; i++ {
		out.Sprite(3, TableObjMenu, "att_b", x, 0x1A1)
		x += 0x12
		if i == 5 {
			break
		}
	}
	x = 0x1E8
	for i := 0; i < st.Crew; i++ {
		out.Sprite(3, TableObjMenu, "linf", x, 0x1B0)
		x += 0x2D
	}
	crew := Format(a.String("OBJMENU", 0x44), st.Crew)
	if st.Crew == 1 {
		crew = a.String("OBJMENU", 0x43)
	}
	out.Text(3, FontSiegeText, crew, 0x1D1, 0x1E2, siegeInk)
	out.BoxText(3, FontSiegeText, siegeNote(a, m.Sel), 0x1D1, 0x1F0, 0x370, 0x1FE, siegeInk)
}

// siegeNote is the per-row line of 0x739540 (jump table 0x73A03F): OBJMENU
// 69, "" (crossbow), 70, 71, 72, 73.
func siegeNote(a Assets, row int) string {
	switch row {
	case 0:
		return a.String("OBJMENU", 0x45)
	case 2:
		return a.String("OBJMENU", 0x46)
	case 3:
		return a.String("OBJMENU", 0x47)
	case 4:
		return a.String("OBJMENU", 0x48)
	case 5:
		return a.String("OBJMENU", 0x49)
	}
	return ""
}

// SiegeSpin is 0x73B040: the frame's real ms accumulate in +0x1BF; once it
// is past 49 it drops by 50 and the preview yaw (radians, +0xFE) turns by
// one degree, wrapped below 360. It reports the new yaw and accumulator.
func SiegeSpin(yaw float32, acc, dtMs int) (float32, int) {
	acc += dtMs
	if uint32(acc) <= 0x31 {
		return yaw, acc
	}
	acc -= 0x32
	const deg = float32(0.017453292)
	d := yaw/deg + 1
	if d >= 360 {
		d -= 360
	}
	return d * deg, acc
}
