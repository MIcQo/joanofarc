package ui

import (
	"strings"
	"testing"
)

func cmdrFake() *fakeAssets {
	a := newFake().add(TableCommon2, "aw_u_ot", 68, 20, 0, 0).add(TableCommon2, "aw_d_ot", 68, 20, 0, 0).
		add(TableObjMenu, "TXT_FH", 356, 168, 0, 0)
	for i, s := range map[int]string{0x14: "None", 0x15: "SUPPORTING UNITS", 0x16: "ENGLISH", 0x17: "FRENCH", 0x18: "MERCENARY",
		0x19: "Unknown", 0x1C: "Level: %1d", 0x1D: "Light Infantry", 0x1F: "Poleman", 0x21: "Archer"} {
		a.strs["OBJMENU/"+itoaDec(i)] = s
	}
	return a
}

func itoaDec(i int) string {
	if i < 10 {
		return string(rune('0' + i))
	}
	return itoaDec(i/10) + string(rune('0'+i%10))
}

// TestCommandersFill: the three nation passes of 0x728390, the header
// indices and the scroll gates of 0x7277A0.
func TestCommandersFill(t *testing.T) {
	var list []Commander
	for i := 0; i < 5; i++ { // list order mixes the nations
		list = append(list, Commander{Name: "E" + itoaDec(i), Side: CmdrEnglish}, Commander{Name: "F" + itoaDec(i), Side: CmdrFrench})
	}
	list = append(list, Commander{Name: "M0", Side: CmdrMercen})
	m := NewCommanders(list)
	if m.total != 14 || m.Sel != -1 || m.canUp() || !m.canDown() {
		t.Fatalf("total %d sel %d", m.total, m.Sel)
	}
	kinds := func() string {
		var b strings.Builder
		for _, r := range m.rows {
			b.WriteByte(byte('0' + r.kind))
		}
		return b.String()
	}
	if got := kinds(); got != "1444442555" {
		t.Fatalf("rows %s", got)
	}
	if m.rows[1].unit != 1 || m.rows[7].unit != 0 {
		t.Fatalf("row units %d %d", m.rows[1].unit, m.rows[7].unit)
	}
	a := cmdrFake()
	CommandersClick(m, CmdrUp)
	if m.Scroll != 0 {
		t.Fatal("up at the top")
	}
	for i := 0; i < 6; i++ {
		CommandersClick(m, CmdrDown)
	}
	if m.Scroll != 4 || m.canDown() {
		t.Fatalf("scroll %d, want 4 (14 rows)", m.Scroll)
	}
	if got := kinds(); got != "4425555536" {
		t.Fatalf("rows at 4: %s", got)
	}
	s := BuildCommanders(a, m).String()
	for _, want := range []string{
		"aw_u_ot @169,194", `"F3"`, "OBJMENU/icon_f @31,217", "OBJMENU/box_bg @31,217",
		"OBJMENU/fancybar @103,300", `text L2 "ENGLISH" font=Goudy12 Bold Black @103,300 box=201 align=1 vbox=37 rgba=0,0,0,255`,
		"OBJMENU/icon_e @31,337", "OBJMENU/fancybar @103,540", `"MERCENARY"`, "OBJMENU/icon_m @31,577",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "aw_d") || strings.Contains(s, "TXT_FH") || strings.Contains(s, "BG_") {
		t.Fatalf("no down arrow and no panel without a selection:\n%s", s)
	}
	if len(BuildCommandersFrame(m).Cmds) != 0 {
		t.Fatal("IMG_F without a selection")
	}

	// A header row is not a button and cannot be selected; a scroll drops
	// the selection.
	for _, b := range CommandersButtons(a, m) {
		if b.ID == "cmdr2" || b.ID == "cmdr8" || b.ID == CmdrDown {
			t.Fatalf("button %s", b.ID)
		}
	}
	CommandersClick(m, "cmdr2")
	if m.Sel != -1 {
		t.Fatal("header selected")
	}
	CommandersClick(m, "cmdr3")
	if m.Sel != 3 || m.selected().Name != "E0" {
		t.Fatalf("sel %d", m.Sel)
	}
	CommandersClick(m, CmdrUp)
	if m.Sel != -1 || m.Scroll != 3 {
		t.Fatalf("after scroll: sel %d scroll %d", m.Sel, m.Scroll)
	}

	// Without French units the English header keeps index 1 and the
	// mercenary header index 1 + 1 + English count.
	m = NewCommanders([]Commander{{Side: CmdrMercen}, {Side: CmdrEnglish}})
	if got := kinds(); got != "2536000000" || m.total != 4 {
		t.Fatalf("rows %s total %d", got, m.total)
	}
	m.fill(2)
	if got := kinds(); got != "5360000000" {
		t.Fatalf("rows at 2: %s", got)
	}
	m.fill(-1)
	if m.Scroll != 2 {
		t.Fatal("negative offset must do nothing")
	}
}

// TestCommandersPanel: the selected commander's half of 0x725870.
func TestCommandersPanel(t *testing.T) {
	a := cmdrFake()
	c := Commander{Name: "La Hire", Side: CmdrFrench, HasTeam: true, TeamCount: 13}
	for i := 0; i < 6; i++ {
		c.Troops = append(c.Troops, CmdrTroop{Type: "FRENCH_ARCHER", HP: 50, MaxHP: 100, Level: 3},
			CmdrTroop{Type: "french_poleman", HP: 100, MaxHP: 100, Level: 7})
	}
	c.Troops = append(c.Troops, CmdrTroop{Type: "CITIZEN", HP: 0, MaxHP: 100, Level: 1})
	m := NewCommanders([]Commander{c})
	CommandersClick(m, "cmdr1")
	if m.Sel != 1 {
		t.Fatal("select")
	}
	s := BuildCommanders(a, m).String()
	for _, want := range []string{
		"OBJMENU/TXT_FH @550,482", `text L2 "SUPPORTING UNITS" font=Goudy12 Bold Black @550,482 box=356 align=1 vbox=41`,
		"OBJMENU/BG_F @570,202",
		"OBJMENU/f_arch @568,512 rgba=255,255,255,127", "OBJMENU/hp_bg @581,556", "OBJMENU/hp @583,558 crop 10x4",
		"OBJMENU/f_arch @718,512",                          // sixth archer
		"OBJMENU/f_pole @748,512", "hp @763,558 crop 20x4", // the polemen follow as one group
		"OBJMENU/f_pole @838,512", "OBJMENU/f_pole @568,562", // tenth icon, then the second line
		"OBJMENU/f_pole @598,562 ", "OBJMENU/f_pole @628,562", // the unknown type keeps the icon before it
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "hp @643,608") || strings.Contains(s, "Level") || strings.Contains(s, "None") {
		t.Fatalf("zero HP bar, hover text or empty-team text drawn:\n%s", s)
	}
	if f := BuildCommandersFrame(m).String(); !strings.Contains(f, "OBJMENU/IMG_F @550,182") {
		t.Fatalf("frame: %s", f)
	}

	// Hover: full alpha, the class name and the level.
	var hit Button
	for _, b := range CommandersButtons(a, m) {
		if b.ID == "cmdr_troop06" {
			hit = b
		}
	}
	if hit.Rect != (Rect{748, 512, 30, 50}) {
		t.Fatalf("troop rect %+v", hit.Rect)
	}
	m.Hover = "cmdr_troop06"
	s = BuildCommanders(a, m).String()
	for _, want := range []string{"OBJMENU/f_pole @748,512\n", `text L2 "Poleman" font=Goudy12 Bold Black @630,622`, `text L2 "Level: 7" font=Goudy12 Bold Black @0,622 box=827 align=2`} {
		if !strings.Contains(s, want) {
			t.Fatalf("hover: missing %q:\n%s", want, s)
		}
	}

	// An empty team: OBJMENU 20, or 25 for a commander hostile to the hero.
	e := Commander{Side: CmdrEnglish, HasTeam: true}
	m = NewCommanders([]Commander{e})
	CommandersClick(m, "cmdr1")
	if s = BuildCommanders(a, m).String(); !strings.Contains(s, "BG_E") || !strings.Contains(s, `text L2 "None" font=Goudy14(22) white @550,502 box=357 align=1 vbox=51`) {
		t.Fatalf("empty team:\n%s", s)
	}
	m.List[0].Hostile = true
	if s = BuildCommanders(a, m).String(); !strings.Contains(s, `"Unknown"`) {
		t.Fatalf("hostile empty team:\n%s", s)
	}
	m.List[0].HasTeam = false
	if s = BuildCommanders(a, m).String(); strings.Contains(s, "Unknown") || !strings.Contains(s, "BG_E") {
		t.Fatalf("no team object:\n%s", s)
	}
}

// The commanders art and strings resolve in the shipped tables.
func TestCommandersSpritesReal(t *testing.T) {
	a := realAssets(t)
	names := []string{"IMG_F", "TXT_FH", "BG_F", "BG_E", "BG_M", "hp", "hp_bg", "icon_f", "icon_e", "icon_m", "box_bg", "fancybar"}
	for _, art := range cmdrTroopArt {
		names = append(names, art.icon)
		if a.String("OBJMENU", art.name) == "" {
			t.Errorf("OBJMENU %d empty", art.name)
		}
	}
	for _, n := range names {
		if _, ok := a.Sprite(TableObjMenu, n); !ok {
			t.Errorf("OBJMENU %s missing", n)
		}
	}
	if r, _ := a.Sprite(TableObjMenu, "hp"); r.Width != 20 || r.Height != 4 {
		t.Errorf("hp is %dx%d, the full bar source is 20x4", r.Width, r.Height)
	}
	if got := cmdrLevel(a, 12); got != "Level: 12" {
		t.Errorf("level text %q", got)
	}
}
