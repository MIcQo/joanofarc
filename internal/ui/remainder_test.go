package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// desText reads a DES\ file of the install as latin-1 (the caller's job in the engine).
func desText(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(os.Getenv("JOA_DATA_DIR"), "des", name))
	if err != nil {
		t.Skip("no DES file: ", err)
	}
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

func TestHUDHoldResume(t *testing.T) {
	a := newFake()
	m := &HUDModel{Show: true, Slots: []HeroSlot{
		{Controlled: true, Active: true},
		{Active: true, OnHold: true},
		{Active: true},
		{Active: true, Button: BtnOver},
	}}
	s := BuildHUD(a, Default, m).String()
	for _, want := range []string{"HOLD_OT", "RESUMEOT", "RESUMEOV"} {
		if strings.Count(s, want) != 1 {
			t.Errorf("want one %s:\n%s", want, s)
		}
	}
	if strings.Contains(s, "HOLD_DW") {
		t.Error("no pressed button")
	}
	// The controlled hero has no button; the others are drawn at (slotX - 800 + W, H - 90).
	if r := HoldButtonRect(Default, 4, 1); r != (Rect{69 + 92*5 + 224, 768 - 90, 24, 28}) {
		t.Errorf("hold rect %+v", r)
	}
}

func TestRTSCursorRules(t *testing.T) {
	if dx, dy := cursorHot("Point00", 32, 32); dx != 0 || dy != 0 {
		t.Error("POINT hangs from the corner")
	}
	if dx, dy := cursorHot("MovTo00", 64, 48); dx != -32 || dy != -24 {
		t.Errorf("centred with own width and height: %d,%d", dx, dy)
	}
	for id, want := range map[int]AttackClass{0: AttackInfantry, 1: AttackInfantry, 2: AttackHeavy, 3: AttackHeavy, 4: AttackHeavy, 5: AttackArcher, 6: AttackArcher, 9: AttackInfantry} {
		if c, keep := AttackClassOf(id); c != want || keep {
			t.Errorf("type %d -> %v keep %v", id, c, keep)
		}
	}
	if _, keep := AttackClassOf(7); !keep {
		t.Error("type 7 keeps the previous cursor")
	}
}

func TestRealPopupAndHelp(t *testing.T) {
	a := realAssets(t)
	// Auto size, no title: width 456; buttons at the absolute x of the table.
	p := &Popup{Flags: 3, Body: "Really quit?"}
	if w, h, _ := p.Size(a); w != 456 || h < 96 {
		t.Fatalf("auto size %dx%d", w, h)
	}
	bs := PopupButtons(a, Default, p)
	if len(bs) != 2 || bs[0].Rect.X != 331 || bs[1].Rect.X != 520 || bs[0].Rect.W != 172 {
		t.Fatalf("buttons %+v", bs)
	}
	if popupBtnX(1, 0) != 426 || popupBtnX(3, 0) != 237 || popupBtnX(3, 2) != 615 {
		t.Fatal("button x table")
	}
	// Fixed width below btnRow + 96 is raised.
	if w, _, _ := (&Popup{Flags: 7, W: 300}).Size(a); w != 3*189-17+96 {
		t.Fatalf("raised width %d", w)
	}
	l := BuildPopup(a, Default, p)
	checkResolved(t, a, l)
	golden(t, "popup_generic", l.String())

	h := SiegeHelpPopup(a, desText(t, "siege_help.txt"))
	if w, _, _ := h.Size(a); w != 607 {
		t.Fatalf("siege help width %d", w)
	}
	if bs := PopupButtons(a, Default, h); len(bs) != 1 || bs[0].ID != PopupThird || bs[0].Rect.X != 426 {
		t.Fatalf("one third-button: %+v", bs)
	}
	hl := BuildPopup(a, Default, h)
	checkResolved(t, a, hl)
	golden(t, "popup_siege_help", hl.String())
	if w, _, _ := WorkshopHelpPopup(a, "x").Size(a); w != 610 || WorkshopHelpFile(0) != WorkshopNormalHelpFile || WorkshopHelpFile(2) != WorkshopResourceHelpFile {
		t.Fatal("workshop help")
	}
	// The in-game menu confirmation uses the popup now.
	m := &MenuModel{Confirm: MenuRestart}
	mb := MenuButtons(a, Default, m)
	if len(mb) != 2 || mb[0].ID != MenuOK || mb[1].ID != MenuCancel || mb[0].Rect.X != 331 {
		t.Fatalf("menu confirm buttons %+v", mb)
	}
	checkResolved(t, a, BuildMenu(a, Default, m))
}

func TestParseStrategic(t *testing.T) {
	ls := ParseStrategic("/STitle\n~\n/TPress _%1s_ now\nignored\n/XSame font\n/Nnote", []string{"TAB"})
	if len(ls) != 5 || ls[0].Font != FontStrategyBold || !ls[1].Blank || ls[2].Font != FontStrategyNormal || ls[2].Text != "Press _TAB_ now" ||
		ls[3].Font != FontStrategyNormal || ls[4].Font != FontStrategyItalic {
		t.Fatalf("%+v", ls)
	}
}

func TestStrategicPage(t *testing.T) {
	a := realAssets(t)
	m := NewStrategic(MissionShift)
	ids := func() map[string]bool {
		r := map[string]bool{}
		for _, b := range StrategicButtons(a, m) {
			r[b.ID] = true
		}
		return r
	}
	if r := ids(); r[StrategicUp] || !r[StrategicDown] || !r[StrategicBack] {
		t.Fatalf("offset 0: %v", r)
	}
	for i := 0; i < 9; i++ {
		StrategicClick(m, StrategicDown)
	}
	if m.Offset != 6 || ids()[StrategicDown] || !ids()[StrategicUp] {
		t.Fatalf("offset %d", m.Offset)
	}
	StrategicClick(m, "srow9")
	if m.Selected != 15 || StrategicFile(m.Selected) != `DES\strategic_16.txt` {
		t.Fatalf("selected %d", m.Selected)
	}
	if !StrategicClick(m, StrategicBack) {
		t.Fatal("BACK closes")
	}
	checkResolved(t, a, BuildStrategic(a, Default, m)) // offset 6: both arrows
	m = NewStrategic(MissionShift)
	StrategicClick(m, "srow1")
	m.Text = desText(t, "strategic_2.txt")
	m.Keys = []string{"A", "B", "C", "D"}
	l := BuildStrategic(a, Default, m)
	checkResolved(t, a, l)
	golden(t, "strategic_page", l.String())
	s := l.String()
	for _, want := range []string{"frame_tl", "goldbar @432,272", "ST2_1 @432,284", "ST2_2 @432,416"} {
		if !strings.Contains(s, want) {
			t.Errorf("strategic page lacks %q", want)
		}
	}
	if strings.Contains(s, "%1s") || strings.Contains(s, "_") && strings.Contains(s, "Press _") {
		t.Error("key names substituted, highlight markers removed")
	}
}

func TestCriticalBanner(t *testing.T) {
	a := realAssets(t)
	var c CriticalBanner
	if len(BuildCritical(a, Default, &c, 0).Cmds) != 0 {
		t.Fatal("inactive banner draws nothing")
	}
	c.Trigger(1000)
	layers := func(now int64) map[string]int {
		r := map[string]int{}
		l := BuildCritical(a, Default, &c, now)
		checkResolved(t, a, l)
		for _, cmd := range l.Cmds {
			r[strings.ToUpper(cmd.Sprite)] = cmd.Layer
		}
		return r
	}
	if r := layers(1100); r["CA"] != 10 || len(r) != 1 {
		t.Errorf("fade-in: %v", r)
	}
	if r := layers(1500); r["CA"] != 10 || r["GLOW01"] != 10 {
		t.Errorf("glow 1: %v", r)
	}
	if r := layers(1700); r["GLOW02"] != 2 || r["GLOW01"] != 10 {
		t.Errorf("glow 2 on layer 2: %v", r)
	}
	if r := layers(1900); r["GLOW03"] != 10 || r["GLOW02"] != 2 {
		t.Errorf("glow 3: %v", r)
	}
	if layers(2001); c.Active {
		t.Error("the flag clears after 1000 ms")
	}
	// Alpha follows the clock only: 2 ms vs 33 ms steps agree at the same instant.
	alphaAt := func(step int64) uint8 {
		c.Trigger(0)
		var al uint8
		now := int64(0)
		for ; now+step <= 100; now += step {
			BuildCritical(a, Default, &c, now) // intermediate frames have no state
		}
		for _, cmd := range BuildCritical(a, Default, &c, 100).Cmds {
			al = cmd.Color.A
		}
		return al
	}
	if alphaAt(2) != alphaAt(33) || alphaAt(2) != 127 {
		t.Errorf("alpha %d", alphaAt(2))
	}
}

func TestBriefHub(t *testing.T) {
	a := realAssets(t)
	m := &BriefHubModel{Shift: MissionShift}
	bs := BriefHubButtons(a, m)
	if len(bs) != 8 || bs[0].Rect.Y != 210+MissionShift || bs[6].Rect.Y != 210+63*6+MissionShift || bs[7].ID != BriefBack {
		t.Fatalf("hub buttons %+v", bs)
	}
	if BriefHubPage("hub5") != 8 || BriefHubPage("hub6") != 9 || BriefHubPage("hub0") != 1 || BriefHubPage("back") != 0 || BriefHubPage("hub9") != 0 {
		t.Fatal("hub page mapping")
	}
	m.Hover = "hub2"
	l := BuildBriefHub(a, Default, m)
	checkResolved(t, a, l)
	golden(t, "brief_hub", l.String())
}
