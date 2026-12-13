package ui

import (
	"strconv"
	"strings"
)

// Barrack (recruit) screen (ctor 0x6BC530, open 0x6C0310 -> 0x6BDA00, count
// 0x6BD4B0, input 0x6BF630, confirm 0x6BDC00, content draw 0x6BDEA0, row frame
// 0x6C0C00, pane 0x6C1180, buttons 0x6C0570) [C: i30d G3 and the decompile of
// those functions]. Up to six rows (the recruit list of the facility) with
// the workshop geometry (workshop.go), RECRUIT / CANCEL at the bottom, no
// help. The six French slots are hard-coded: a row's slot is found by its
// unit type code. The slides are FacSlide with six slots [C: 0x6BFE00,
// facslide.go].

// BarrackSlotTypes are the six slots of 0x6BDC00 / 0x6BF630.
var BarrackSlotTypes = [6]string{"FRENCH_LIGHT_INFANTRY", "FRENCH_HEAVY_INFANTRY", "FRENCH_MACEMAN",
	"FRENCH_POLEMAN", "FRENCH_ARCHER", "FRENCH_CROSSBOW_MAN"}

// barrackPortraits are the MESSAGE portraits of the slots (0x6BDEA0) and the
// pane icons of a member ("c_") and a recruit ("n_").
var (
	barrackPortraits = [6]string{"flinf", "fhinf", "fmace", "fpole", "f_arch", "fcross"}
	barrackIcons     = [6]string{"linf", "hinf", "mace", "pole", "arch", "cross"}
)

// BarrackSlot is the slot of a unit type code, -1 when it is none of the six.
func BarrackSlot(code string) int {
	for i, c := range BarrackSlotTypes {
		if strings.EqualFold(c, code) {
			return i
		}
	}
	return -1
}

// BarrackRow is one recruitable type.
type BarrackRow struct {
	Code     string
	Name     string // type +0xB4
	Gold     int    // type +0x161
	Ranged   bool   // type +0x177 >= 1
	Strength int    // +0x17B
	Dex      int    // +0x17D
	Defense  int    // +0x17F
}

// BarrackModel is the open screen (ui object of 0x6BC530).
type BarrackModel struct {
	Location   string // recruit list +0x2B
	Population int    // the owner place's pool (BARRACK 6 "POPULATION %1d")
	Rows       []BarrackRow
	Gold       int    // +0x3E
	Cap        int    // +0x72: available citizens; the engine sets clamp(trunc(pool - Population*0.95), 0, 20) [C i65 9]
	Count      int    // +0x76: recruits selected
	Total      int    // +0x7A: team members + selected
	Pending    int    // +0x7E: cost of the selection
	Have       [6]int // +0x42..: the leader's members per slot
	Wanted     [6]int // +0x5A..: the selection per slot
	// Leader is the bound hero (DAT_00A48959 valid): its long name, and
	// TeamMax its troop capacity 0x448080 (20 without a leader).
	Leader     bool
	LeaderName string
	TeamMax    int
	Hover      string
	HoverRow   int
	Pressed    bool
	// Slide is the open / close animation (nil: drawn settled).
	Slide *FacSlide
}

// NewBarrack is the open 0x6BDA00.
func NewBarrack(location string, pool, gold int, rows []BarrackRow, leader bool, leaderName string, have [6]int, teamMax int) *BarrackModel {
	m := &BarrackModel{Location: location, Population: pool, Rows: rows, Gold: gold, Cap: max(0, min(pool, 20)),
		Leader: leader, LeaderName: leaderName, TeamMax: teamMax, HoverRow: -1}
	if !leader {
		m.TeamMax = 20
		return m
	}
	m.Have = have
	for _, n := range have {
		m.Total += n
	}
	return m
}

// Add is the aw_r branch of 0x6BF630: refused when a leader is bound and
// its capacity <= Total, when no citizen is left or the gold cannot pay.
func (m *BarrackModel) Add(i int) bool {
	if i < 0 || i >= len(m.Rows) {
		return false
	}
	s := BarrackSlot(m.Rows[i].Code)
	if s < 0 || (m.Leader && m.TeamMax <= m.Total) || m.Cap < 1 || m.Gold < m.Pending+m.Rows[i].Gold {
		return false
	}
	m.Pending += m.Rows[i].Gold
	m.Cap--
	m.Count++
	m.Total++
	m.Wanted[s]++
	return true
}

// Remove is the aw_l branch: needs a selected unit of the slot.
func (m *BarrackModel) Remove(i int) bool {
	if i < 0 || i >= len(m.Rows) {
		return false
	}
	s := BarrackSlot(m.Rows[i].Code)
	if s < 0 || m.Wanted[s] < 1 {
		return false
	}
	m.Pending -= m.Rows[i].Gold
	m.Cap++
	m.Count--
	m.Total--
	m.Wanted[s]--
	return true
}

// BarrackButtons are the row arrows, RECRUIT and CANCEL.
func BarrackButtons(a Assets, m *BarrackModel) []Button {
	return facRowButtons(len(m.Rows), m.HoverRow, a.String("BARRACK", 1), a.String("BARRACK", 2), m.Slide)
}

// BuildBarrack draws the screen.
func BuildBarrack(a Assets, l Layout, m *BarrackModel) *DrawList {
	out := &DrawList{}
	out.Sprite(3, TableBarrack, "bg", 0, 0)
	labels := [4]string{a.String("BARRACK", 7), a.String("BARRACK", 8), a.String("BARRACK", 9), a.String("BARRACK", 10)}
	gold := a.String("BARRACK", 3)
	content := func(i, x, y int) {
		r := m.Rows[i]
		out.Text(3, FontFacRow, r.Name+" ("+strconv.Itoa(r.Gold)+" "+gold+")", x+96, y+16, White)
		// Pips per 2 points, uncapped: Strength, Defense, Dexterity.
		facPips(out, "att_r", (r.Strength+1)/2, x+96, y+64)
		facPips(out, "att_y", (r.Defense+1)/2, x+200, y+64)
		facPips(out, "att_b", (r.Dex+1)/2, x+304, y+64)
		kind := a.String("BARRACK", 4)
		if r.Ranged {
			kind = a.String("BARRACK", 5)
		}
		out.Text(3, FontFacLabel, kind, x+408, y+64, facBlack)
		portrait := ""
		if s := BarrackSlot(r.Code); s >= 0 {
			portrait = barrackPortraits[s]
		}
		facIconFrame(out, TableMessage, portrait, x+16, y+16)
	}
	facDrawRows(out, len(m.Rows), m.HoverRow, labels, m.Hover, m.Pressed, m.Slide)
	facPaneDraw(out, m.Slide, func() { barrackPane(out, a, m) })
	facFaded(out, m.Slide, func() {
		for _, b := range BarrackButtons(a, m) {
			switch b.ID {
			case FacOK:
				facDrawButton(out, b, "b", "check", m.Hover, m.Pressed)
			case FacCancel:
				facDrawButton(out, b, "b", "cross", m.Hover, m.Pressed)
			}
		}
	})
	facDrawContent(out, len(m.Rows), m.Slide, content)
	facPaneDraw(out, m.Slide, func() {
		px, py := facPaneX, facPaneY
		out.TextBoxEx(3, FontFacRow, m.Location, px+22, py+42, 338-22, AlignLeft, White, 2, 0)
		out.TextBoxEx(3, FontFacRow, Format(a.String("BARRACK", 6), m.Population), px+22, py+94, 338-22, AlignLeft, White, 2, 0)
		out.TextBoxEx(3, FontFacRow, strconv.Itoa(m.Pending)+" "+gold, px+22, py+450, 338-22, AlignLeft, White, 2, 0)
		out.Sprite(3, TableBarrack, "gold", px+256, py+412)
		out.TextBoxEx(3, FontFacRow, strconv.Itoa(m.Gold)+" "+gold, px+22, py+510, 338-22, AlignLeft, White, 2, 0)
		out.Sprite(3, TableBarrack, "gold", px+256, py+472)
		// Citizens: Cap icons, ten per line at y +150, +190.
		for k := 0; k < m.Cap; k++ {
			out.Sprite(3, TableBarrack, "citizen", px+22+30*(k%10), py+150+40*min(k/10, 1))
		}
		// Members (c_) then recruits (n_), ten per line at y +315, +355.
		n := 0
		put := func(icon string) {
			out.Sprite(3, TableBarrack, icon, px+22+30*(n%10), py+315+40*min(n/10, 1))
			n++
		}
		for s := 0; s < 6; s++ {
			for k := 0; k < m.Have[s]; k++ {
				put("c_" + barrackIcons[s])
			}
		}
		for s := 0; s < 6; s++ {
			for k := 0; k < m.Wanted[s]; k++ {
				put("n_" + barrackIcons[s])
			}
		}
	})
	return out
}

// barrackPane is 0x6C1180: FRAME, LOCATION, ABLE CITIZENS, the leader's name
// (with a leader), TOTAL UNITS (MAX: n), RECRUITMENT COST and GOLD bars.
func barrackPane(out *DrawList, a Assets, m *BarrackModel) {
	x, y := facPaneX, facPaneY
	out.Sprite(3, TableBarrack, "frame", x, y)
	bar := func(gold bool, dy int, text string) {
		if gold {
			out.Sprite(3, TableBarrack, "goldbar", x+19, y+dy-12)
		}
		out.Sprite(3, TableBarrack, "titlebar", x+19, y+dy)
		out.Text(3, FontFacRow, text, x+23, y+dy+2, facGrey)
	}
	bar(false, 15, a.String("BARRACK", 11))
	bar(true, 127, a.String("BARRACK", 12))
	out.Sprite(3, TableBarrack, "goldbar", x+19, y+247)
	if m.Leader {
		out.Sprite(3, TableBarrack, "titlebar", x+19, y+259)
		out.Text(3, FontFacRow, m.LeaderName, x+23, y+261, White)
	}
	out.Sprite(3, TableBarrack, "titlebar", x+19, y+287)
	out.Text(3, FontFacRow, Format(a.String("BARRACK", 13), m.TeamMax), x+23, y+289, facGrey)
	bar(true, 422, a.String("BARRACK", 14))
	bar(true, 482, a.String("BARRACK", 3))
}
