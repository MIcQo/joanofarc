package ui

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// ---- mission brief ----

func testBrief() *BriefModel {
	return &BriefModel{
		Title:      "The Arrival",
		Shift:      MissionShift,
		Background: "Joan arrives at Chinon and must reach Orleans with the Duke's letter.",
		Objectives: []Objective{
			{Text: "Reach Orleans", Kind: ObjMain, State: ObjDone},
			{Text: "Rescue the prisoners", Kind: ObjSide, State: ObjPending},
			{Text: "Joan must not die", Kind: ObjImperative, State: ObjFailed},
		},
		Tab: TabObjectives, Selected: 1,
	}
}

func TestRealBrief(t *testing.T) {
	a := realAssets(t)
	m := testBrief()
	l := BuildBrief(a, Default, m)
	checkResolved(t, a, l)
	dump(t, a, "brief_objectives", l)
	golden(t, "brief_objectives", l.String())
	m.Tab = TabBackground
	l = BuildBrief(a, Default, m)
	checkResolved(t, a, l)
	golden(t, "brief_background", l.String())
	if s := l.String(); !strings.Contains(s, "Joan arrives at Chinon") || strings.Contains(s, "fancybar") {
		t.Fatalf("background tab:\n%s", s)
	}
	// The in-mission layout is the menu layout moved up 48 px [C h5 1.1].
	m.Shift = 0
	if s := BuildBrief(a, Default, m).String(); !strings.Contains(s, "COMMELE2/longbar @0,664") {
		t.Fatalf("main-menu layout:\n%s", s)
	}
}

func TestBriefButtonsAndClicks(t *testing.T) {
	a := realAssets(t)
	m := testBrief()
	bs := BriefButtons(a, m)
	if id, ok := HitButton(bs, 470, 664-48+5); !ok || id != BriefBack {
		t.Fatalf("BACK hit: %q %v", id, ok)
	}
	if id, ok := HitButton(bs, 200, 132-48+5); !ok || id != "tab0" {
		t.Fatalf("tab hit: %q", id)
	}
	if id, ok := HitButton(bs, 100, 220-48+40+5); !ok || id != "row1" {
		t.Fatalf("row hit: %q", id)
	}
	for _, b := range bs { // BACK must not overlap any other button [i26]
		if b.ID != BriefBack && b.Rect.X < 462+100 && 462 < b.Rect.X+b.Rect.W && b.Rect.Y < 664-48+30 && 664-48 < b.Rect.Y+b.Rect.H {
			t.Fatalf("%s overlaps BACK", b.ID)
		}
	}
	if id, ok := HitButton(bs, 500, 664-48+5); !ok || id != BriefBack {
		t.Fatalf("BACK hit at 462..561: %q %v", id, ok)
	}
	if ClickBrief(m, "tab2") || m.Tab != TabBattleground {
		t.Fatalf("tab click: %+v", m.Tab)
	}
	if ClickBrief(m, "row2"); m.Selected != 2 {
		t.Fatal("row click selects")
	}
	if !ClickBrief(m, BriefBack) {
		t.Fatal("BACK closes")
	}
}

// ---- victory and debrief ----

func TestVictoryStagesAndLayout(t *testing.T) {
	if VictoryStageAt(0) != StageStart || VictoryStageAt(1<<40) != StageFinal {
		t.Fatal("stage bounds")
	}
	prev := -1
	for ms := int64(0); ms < 3000; ms += 50 {
		s := VictoryStageAt(ms)
		if s == prev {
			continue
		}
		prev = s
	}
	a := realAssets(t)
	m := &VictoryModel{Scenario: 3, AgeMs: 1 << 30}
	l := BuildVictory(a, Default, m)
	checkResolved(t, a, l)
	dump(t, a, "victory", l)
	golden(t, "victory_final", l.String())
	s := l.String()
	if !strings.Contains(s, "captured the English camps") || !strings.Contains(s, "Mission De-brief") || !strings.Contains(s, "Next Mission") {
		t.Fatalf("victory text/buttons:\n%s", s)
	}
	// Buttons: 200x24 at (412, 84+520/570/610).
	bs := VictoryButtons(a, Default, m)
	if id, ok := HitButton(bs, 450, 84+570+3); !ok || id != VictLoad {
		t.Fatalf("hit %q", id)
	}
	if id, ok := HitButton(bs, 450, 84+610+3); !ok || id != VictNext {
		t.Fatalf("hit %q", id)
	}
	early := BuildVictory(a, Default, &VictoryModel{Scenario: 3, AgeMs: 0})
	checkResolved(t, a, early)
	if strings.Contains(early.String(), "captured") {
		t.Fatal("no text during the first stage")
	}
	if VictoryText(a, 0) != "Yow win!" {
		t.Fatal("scenario 0 text")
	}
	cont := VictoryButtons(a, Default, &VictoryModel{Continue: true})
	if len(cont) != 1 || cont[0].Label != "CONTINUE" {
		t.Fatalf("continue: %+v", cont)
	}
}

func TestRealDebrief(t *testing.T) {
	a := realAssets(t)
	m := &DebriefModel{Shift: MissionShift, TimeText: FormatMissionTime(754000), Slain: 37, SideDone: 1, SideTotal: 2,
		UnitsSlain: 12, Surviving: 9, Deceased: 3, Grade: DebriefGrade(true, 1, 2), Gold: 500, XP: 250}
	l := BuildDebrief(a, Default, m)
	checkResolved(t, a, l)
	dump(t, a, "debrief", l)
	golden(t, "debrief", l.String())
	s := l.String()
	for _, want := range []string{"12:34", "MISSION COMPLETION TIME", "ENEMIES SLAIN", "SIDE GOALS COMPLETED", "GRADE:", "grade_b", " 500 (rewarded)", " 250 (rewarded)", "1/2"} {
		if !strings.Contains(s, want) {
			t.Errorf("debrief lacks %q", want)
		}
	}
}

func TestDebriefPure(t *testing.T) {
	if FormatMissionTime(61000) != "1:01" || FormatMissionTime(3723000) != "1:02:03" {
		t.Fatalf("time %q %q", FormatMissionTime(61000), FormatMissionTime(3723000))
	}
	if DebriefGrade(false, 2, 2) != 0 || DebriefGrade(true, 0, 0) != 3 || DebriefGrade(true, 2, 2) != 5 || DebriefGrade(true, 0, 2) != 2 {
		t.Fatal("grades")
	}
}

// ---- buy ----

type bagFake struct {
	items []BagItem
	cap   int
}

func (b *bagFake) Items() []BagItem { return b.items }
func (b *bagFake) Add(it BagItem) bool {
	if len(b.items) >= b.cap {
		return false
	}
	b.items = append(b.items, it)
	return true
}
func (b *bagFake) Remove(i, n int) bool {
	if i < 0 || i >= len(b.items) {
		return false
	}
	if b.items[i].Stack > n {
		b.items[i].Stack -= n
		return true
	}
	b.items = append(b.items[:i], b.items[i+1:]...)
	return true
}

func testBuy() *BuyState {
	b := NewBuyState()
	b.SellerName, b.PlayerName = "Merchant", "Joan of Arc"
	b.Ratio, b.Gold = 0.5, 250
	b.Stock = PackStock([]ShopItem{{Code: "fd_bread_S", Name: "Small Bread", Price: 100, Qty: 2, Stack: 1, W: 1, H: 1},
		{Code: "ARROW", Name: "Arrow", Price: 30, Qty: -1, Stack: 10, W: 1, H: 4},
		{Code: "JOAN_ARMOR_LV2", Name: "Armor", Price: 900, Qty: 1, Stack: 1, W: 4, H: 4}})
	b.Bag = &bagFake{cap: 2, items: []BagItem{{Code: "LA_HIRE_LETTER", Name: "Letter from La Hire", Price: 20, Stack: 1, W: 1, H: 1, CanSell: false},
		{Code: "Bkstar", Name: "Old Sword", Price: 80, Stack: 1, W: 1, H: 1, Col: 1, CanSell: true}}}
	b.Side, b.Index = 0, 0
	return b
}

func TestRealBuy(t *testing.T) {
	a := realAssets(t)
	b := testBuy()
	l := BuildBuy(a, Default, b, "")
	checkResolved(t, a, l)
	dump(t, a, "buy", l)
	golden(t, "buy", l.String())
	s := l.String()
	for _, want := range []string{"The Seller's Inventory", "Joan of Arc's Inventory", "Cost: 100", "Quantity: 2", "coins1", "\"250\"", "Small Bread",
		"image L6 item/fd_bread_S#M src 0,0 64x64 @369,141 40x40", "image L6 item/ARROW src 0,0 64x256", "image L6 item/Bkstar src 0,0 64x64 @680,141 40x40"} {
		if !strings.Contains(s, want) {
			t.Errorf("buy lacks %q", want)
		}
	}
	b.Msg = 8
	m := BuildBuy(a, Default, b, BuyOK)
	checkResolved(t, a, m)
	if !strings.Contains(m.String(), "You do not have enough gold") || len(BuyButtons(a, Default, b)) != 1 {
		t.Fatal("message popup is modal with one OK button")
	}
}

func TestBuySellRules(t *testing.T) {
	b := testBuy()
	b.Click(0, 0)                    // already selected: acts
	if b.Msg != 9 || b.Gold != 250 { // the bag holds 2 items only: nothing is paid
		t.Fatalf("a full bag refuses: msg %d gold %d", b.Msg, b.Gold)
	}
	b.Msg = 0
	b.Bag.(*bagFake).cap = 5
	if !b.Buy(0) || b.Gold != 150 || b.Stock[0].Qty != 1 || len(b.Bag.Items()) != 3 {
		t.Fatalf("buy: gold %d qty %d bag %d", b.Gold, b.Stock[0].Qty, len(b.Bag.Items()))
	}
	if !b.Buy(0) || len(b.Stock) != 2 || b.Stock[0].Code != "ARROW" {
		t.Fatalf("a used-up line leaves the list: %+v", b.Stock)
	}
	if !b.Buy(0) || b.Gold != 20 || b.Bag.Items()[len(b.Bag.Items())-1].Stack != 10 { // unlimited arrows, 10 per purchase
		t.Fatalf("unlimited line: gold %d", b.Gold)
	}
	if b.Buy(0) || b.Msg != 8 || b.Gold != 20 {
		t.Fatal("not enough gold -> BUY 8")
	}
	b.Msg = 0
	if b.Sell(0) || b.Msg != 10 {
		t.Fatal("a mission letter cannot be sold -> BUY 10")
	}
	b.Msg = 0
	g := b.Gold
	if !b.Sell(1) || b.Gold != g+40 { // 80 * 0.5
		t.Fatalf("sell price: %d -> %d", g, b.Gold)
	}
	if b.SellPrice(101) != 50 {
		t.Fatal("selling price truncates")
	}
	// Packing: 1x1 at (0,0); the 1x4 arrow below it is placed first-fit at (1,0).
	p := PackStock([]ShopItem{{W: 1, H: 1}, {W: 1, H: 4}, {W: 4, H: 4}, {W: 6, H: 13}})
	if len(p) != 3 || p[0].Col != 0 || p[1].Col != 1 || p[1].Row != 0 || p[2].Col != 2 || p[2].Row != 0 {
		t.Fatalf("pack: %+v", p)
	}
	// Row ids round-trip.
	if s, i, ok := ParseBuyRow(BuyRowID(1, 7)); !ok || s != 1 || i != 7 {
		t.Fatal("row id")
	}
}

// ---- letter ----

func TestRealLetter(t *testing.T) {
	a := realAssets(t)
	l := BuildLetter(a, Default, &LetterModel{Text: "To all my fellow soldiers:\n\nI shall be arriving soon.", Seal: SealFrench})
	checkResolved(t, a, l)
	dump(t, a, "letter", l)
	golden(t, "letter", l.String())
	s := l.String()
	// Panel at ((W-628)/2, (H-742)/2) = (198, 13); text box (+60,+177), 501 wide.
	for _, want := range []string{"LETTER/bg @198,13", "LETTER/f_seal @646,569", "@258,190 box=501"} {
		if !strings.Contains(s, want) {
			t.Errorf("letter lacks %q:\n%s", want, s)
		}
	}
	if s := BuildLetter(a, Default, &LetterModel{Seal: SealEnglish}).String(); !strings.Contains(s, "e_seal @250,101") {
		t.Fatalf("english seal:\n%s", s)
	}
	if SealFor("French") != SealFrench || SealFor("english") != SealEnglish || SealFor("") != SealNone {
		t.Fatal("SealFor")
	}
}

// ---- ingame menu ----

func TestRealMenu(t *testing.T) {
	a := realAssets(t)
	m := &MenuModel{Hover: MenuID(MenuSave)}
	l := BuildMenu(a, Default, m)
	checkResolved(t, a, l)
	dump(t, a, "menu", l)
	golden(t, "menu", l.String())
	s := l.String()
	for _, want := range []string{"Load Game (F8)", "Save Game (F7)", "Mission Brief (F12)", "Message Log (M)", "Restart Mission", "Options (F9)", "Quit To Main Menu", "Quit To Windows", "In-Game Menu", "BACK"} {
		if !strings.Contains(s, want) {
			t.Errorf("menu lacks %q", want)
		}
	}
	m.Confirm = MenuQuitMenu
	c := BuildMenu(a, Default, m)
	checkResolved(t, a, c)
	golden(t, "menu_confirm", c.String())
	if !strings.Contains(c.String(), "Do you really want to quit?") {
		t.Fatal("confirm text")
	}
}

func TestMenuFlow(t *testing.T) {
	a := realAssets(t)
	m := &MenuModel{}
	bs := MenuButtons(a, Default, m)
	if len(bs) != 9 {
		t.Fatalf("%d buttons", len(bs))
	}
	// Eight 512x64 buttons at x 256, pitch 68 from y 114; BACK at (462,712).
	if id, ok := HitButton(bs, 300, 114+68*2+5); !ok || MenuActionOf(id) != MenuBrief {
		t.Fatalf("third button %q", id)
	}
	if id, ok := HitButton(bs, 470, 720); !ok || id != MenuBack {
		t.Fatal("BACK")
	}
	for _, tc := range []struct {
		act  MenuAction
		page Page
	}{{MenuLoad, PageLoad}, {MenuSave, PageSave}, {MenuBrief, PageBrief}, {MenuLog, PageLog}, {MenuOptions, PageOptions}} {
		r := MenuClick(&MenuModel{}, MenuID(tc.act))
		if r.Page != tc.page || !r.Close {
			t.Errorf("%v -> %+v", tc.act, r)
		}
	}
	// Restart / quits ask first; Cancel drops it, OK performs it.
	m = &MenuModel{}
	if r := MenuClick(m, MenuID(MenuQuitWindows)); r.Confirm != MenuQuitWindows || m.Confirm == MenuNone || r.Close {
		t.Fatalf("quit asks: %+v", r)
	}
	if got := MenuButtons(a, Default, m); len(got) != 2 {
		t.Fatalf("confirm is modal: %d buttons", len(got))
	}
	if r := MenuClick(m, MenuCancel); r.Do != MenuNone || m.Confirm != MenuNone {
		t.Fatal("cancel")
	}
	MenuClick(m, MenuID(MenuRestart))
	if r := MenuClick(m, MenuOK); r.Do != MenuRestart || !r.Close {
		t.Fatalf("restart ok: %+v", r)
	}
	if r := MenuClick(&MenuModel{}, MenuBack); !r.Close {
		t.Fatal("back closes")
	}
}

// ---- options ----

type memStore map[string]float64

func (m memStore) Get(k string) float64    { return m[k] }
func (m memStore) Set(k string, v float64) { m[k] = v }
func (m memStore) Default(k string) float64 {
	return map[string]float64{"MusicVolume": 77, "Sound3D": 1}[k]
}

func TestRealOptions(t *testing.T) {
	a := realAssets(t)
	store := memStore{"MusicVolume": 77, "EnvironmentVolume": 39, "SoundVolume": 100, "Sound3D": 1,
		"Brightness": -0.2, "Contrast": 1.1, "Gamma": 1, "DrawDistance": 0x2001, "GrassEnabled": 1, "GrassDrawDistance": 800,
		"GrassDensity": 50, "ShadowLevel": 2, "InputMethod": 3, "MouseSensitivity": 0, "InvertMouse": 0, "RidingCameraAngle": 90,
		"RidingMode": 0, "GameLevel": 1, "MeleeAutoTargetOff": 0}
	for p, name := range map[int]string{OptMain: "options_main", OptVideo: "options_video", OptAudio: "options_audio", OptInput: "options_input", OptGame: "options_game"} {
		m := &OptionsModel{Page: p, Shift: MissionShift, Store: store}
		l := BuildOptions(a, Default, m)
		checkResolved(t, a, l)
		dump(t, a, name, l)
		golden(t, name, l.String())
	}
	if s := BuildOptions(a, Default, &OptionsModel{Page: OptAudio, Store: store}).String(); !strings.Contains(s, "Music Volume") || !strings.Contains(s, "3D Sound") {
		t.Fatalf("audio labels:\n%s", s)
	}
}

func TestOptionMappings(t *testing.T) {
	near := func(a, b float64) bool { d := a - b; return d < 1e-9 && d > -1e-9 }
	rows := OptionRows(OptVideo)
	bright, contrast, gamma, dist := rows[0], rows[1], rows[2], rows[3]
	if !near(bright.Value(0), -1) || !near(bright.Value(100), 1) || !near(bright.Value(40), -0.2) || bright.Selection(-0.2) != 40 {
		t.Fatal("brightness (s-50)*0.02")
	}
	if !near(contrast.Value(0), 0.5) || !near(contrast.Value(50), 1.0) || !near(contrast.Value(100), 3.0) {
		t.Fatalf("contrast %v %v %v", contrast.Value(0), contrast.Value(50), contrast.Value(100))
	}
	if !near(gamma.Value(50), 1) || !near(gamma.Value(75), 3) || !near(gamma.Value(100), 6) || gamma.Selection(1.0) != 50 {
		t.Fatalf("gamma %v %v %v", gamma.Value(50), gamma.Value(75), gamma.Value(100))
	}
	if dist.Value(0) != 0x401 || dist.Value(20) != 0x4001 || dist.Selection(0x2001) != 9 {
		t.Fatal("draw distance 0x401 + s*0x3C00/20")
	}
	in := OptionRows(OptInput)
	if m := in[0]; m.Value(1) != 0 || m.Value(2) != 3 || m.Value(3) != 1 || m.Selection(3) != 2 || m.Selection(1) != 3 || m.Selection(0) != 1 {
		t.Fatal("input method keyboard 0 / keyboard+mouse 3 / gamepad 1")
	}
	if s := in[1]; !near(s.Value(10), 0) || !near(s.Value(0), -1) || !near(s.Value(20), 1) || s.Selection(0) != 10 {
		t.Fatal("mouse sensitivity (s-10)/10")
	}
	if grass := rows[5]; grass.Value(50) != 1000 || grass.Selection(800) != 40 {
		t.Fatal("grass distance s*20")
	}
	if len(OptionRows(OptAudio)) != 4 || len(rows) != 8 || len(in) != 5 || len(OptionRows(OptGame)) != 2 {
		t.Fatal("row counts per h5 2.2-2.5")
	}
}

func TestOptionsInteraction(t *testing.T) {
	a := realAssets(t)
	store := memStore{}
	m := &OptionsModel{Page: OptMain, Store: store}
	bs := OptionButtons(a, m)
	if len(bs) != 5 {
		t.Fatalf("main page: %d buttons", len(bs))
	}
	if OptionClick(a, m, optPageBtn+"2", 0) || m.Page != OptAudio {
		t.Fatal("page button opens audio")
	}
	// Slider: 448..896, music steps 0..100.
	OptionClick(a, m, optSlide+"0", 448+224)
	if store["MusicVolume"] != 50 {
		t.Fatalf("slider click: %v", store["MusicVolume"])
	}
	// Radio: 3D Sound choices [Off(2), On(1)]; the first half selects Off = 0.
	OptionClick(a, m, optChoice+"3_0", 0)
	if v, ok := store["Sound3D"]; !ok || v != 0 {
		t.Fatalf("radio Off: %v", v)
	}
	OptionClick(a, m, OptDefault, 0)
	if store["MusicVolume"] != 77 || store["Sound3D"] != 1 {
		t.Fatalf("DEFAULT: %v", store)
	}
	// Esc / BACK: sub page -> main page; main page closes.
	if OptionEsc(m) || m.Page != OptMain {
		t.Fatal("Esc backs out to the main page")
	}
	if !OptionEsc(m) {
		t.Fatal("Esc on the main page closes")
	}
	m.Page = OptInput
	ib := OptionButtons(a, m)
	for _, b := range ib {
		if b.ID == OptRemap && !b.Disabled {
			t.Fatal("remap page is not built: its button must be inert")
		}
	}
}

// ---- save / load ----

type saveFake struct {
	slots    []SaveSlot
	saved    []string
	loaded   int
	deleted  int
	failLoad bool
}

func (s *saveFake) Slots() []SaveSlot { return s.slots }
func (s *saveFake) Save(i int, d string) error {
	s.saved = append(s.saved, d)
	return nil
}
func (s *saveFake) Load(i int) error {
	if s.failLoad {
		return errors.New("not supported")
	}
	s.loaded = i
	return nil
}
func (s *saveFake) Delete(i int) error {
	s.deleted = i
	s.slots = append(s.slots[:i], s.slots[i+1:]...)
	return nil
}

func testSaves() *saveFake {
	s := &saveFake{loaded: -9, deleted: -9}
	base := time.Date(2026, 12, 8, 20, 14, 0, 0, time.UTC)
	for i := 0; i < 13; i++ {
		s.slots = append(s.slots, SaveSlot{Name: "Slot " + strings.Repeat("x", i%3), Mission: 1 + i%2, Saved: base.Add(-time.Duration(i) * time.Hour), Auto: i == 4})
	}
	return s
}

func TestRealSaveLoad(t *testing.T) {
	a := realAssets(t)
	for _, save := range []bool{true, false} {
		m := NewSaveLoad(save, MissionShift, testSaves())
		name := "load"
		if save {
			name = "save"
			m.Desc = "Before the bridge"
		}
		SaveClick(m, saveRow+"1")
		l := BuildSaveLoad(a, Default, m)
		checkResolved(t, a, l)
		dump(t, a, name, l)
		golden(t, "menu_"+name, l.String())
		s := l.String()
		for _, want := range []string{"PAGE 1 OF 2", "SAVED DATE:", "FILE INFORMATION", "2026-12-08"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s menu lacks %q", name, want)
			}
		}
		if save && !strings.Contains(s, "SAVE NEW") || !save && strings.Contains(s, "SAVE NEW") {
			t.Errorf("%s: SAVE NEW only on the save page", name)
		}
	}
}

func TestSaveLoadFlow(t *testing.T) {
	a := realAssets(t)
	fb := testSaves()
	m := NewSaveLoad(true, 0, fb)
	if m.Pages() != 2 || len(m.rows()) != SavePerPage || m.rows()[0] != -2 {
		t.Fatalf("paging: pages %d rows %v", m.Pages(), m.rows())
	}
	bs := SaveButtons(a, m)
	if id, ok := HitButton(bs, 130, 300+40*3+4); !ok || id != saveRow+"3" {
		t.Fatalf("row hit %q", id)
	}
	// New slot: SAVE NEW is selected at the start, typing fills the description.
	for _, r := range "Camp" {
		m.TypeRune(r)
	}
	m.Backspace()
	if SaveClick(m, SaveAct); len(fb.saved) != 1 || fb.saved[0] != "Cam" {
		t.Fatalf("save: %v", fb.saved)
	}
	// An autosave cannot be overwritten or deleted.
	SaveClick(m, saveRow+"5") // rows: [new, 0, 1, 2, 3, 4(auto)...] -> backend slot 4
	if m.Selected != 4 || m.canAct() || m.canDelete() {
		t.Fatalf("autosave protection: sel %d", m.Selected)
	}
	SaveClick(m, saveRow+"2")
	if !m.canDelete() {
		t.Fatal("a normal slot can be deleted")
	}
	SaveClick(m, SaveDelete)
	if !m.Confirm || len(SaveButtons(a, m)) != 2 {
		t.Fatal("delete asks first")
	}
	SaveClick(m, SaveConfirm)
	if fb.deleted != 1 || m.Confirm || m.Selected != -1 {
		t.Fatalf("delete: %d %v %d", fb.deleted, m.Confirm, m.Selected)
	}
	SaveClick(m, SaveNext)
	if m.Page != 1 || len(m.rows()) != 3+0 {
		// 12 slots + SAVE NEW = 13 rows -> 3 on the second page
		t.Fatalf("page 2: %v", m.rows())
	}
	// Load: selects a slot, errors from the backend are shown and keep the menu open.
	ld := NewSaveLoad(false, 0, testSaves())
	ld.Backend.(*saveFake).failLoad = true
	SaveClick(ld, saveRow+"0")
	if SaveClick(ld, SaveAct) || ld.Err != "not supported" {
		t.Fatalf("load error: %q", ld.Err)
	}
	ld.Backend.(*saveFake).failLoad = false
	if !SaveClick(ld, SaveAct) || ld.Backend.(*saveFake).loaded != 0 {
		t.Fatal("load closes the menu")
	}
	if !SaveClick(ld, SaveBack) {
		t.Fatal("BACK")
	}
}

// ---- RTS layer ----

func TestRealRTS(t *testing.T) {
	a := realAssets(t)
	m := &RTSModel{Order: OrderAttack, Attack: AttackHeavy, CursorX: 400, CursorY: 300, ElapsedMs: 120,
		Drag: DragRect(100, 100, 220, 180), Marks: []RTSMark{{300, 400, 18}}, Count: 7, Group: 2}
	l := BuildRTS(a, Default, m)
	checkResolved(t, a, l)
	dump(t, a, "rts", l)
	golden(t, "rts_layer", l.String())
	s := l.String()
	// The 64 px icons are centred on the pointer; frame = 120/50 = 2.
	if !strings.Contains(s, "RTSICON/HvyAtt02 @368,268") || !strings.Contains(s, `"7  [2]"`) {
		t.Fatalf("rts layer:\n%s", s)
	}
	idle := BuildRTS(a, Default, &RTSModel{CursorX: 10, CursorY: 20})
	if !strings.Contains(idle.String(), "RTSICON/Point0") || strings.Contains(idle.String(), "rect") {
		t.Fatalf("idle cursor:\n%s", idle.String())
	}
}

func TestCursorAnimation(t *testing.T) {
	a := realAssets(t)
	// MovTo00..MovTo10 = 11 frames, 50 ms each, wrapping.
	if CursorSprite(a, OrderMove, 0, 0) != "MovTo00" || CursorSprite(a, OrderMove, 0, 50) != "MovTo01" ||
		CursorSprite(a, OrderMove, 0, 50*10) != "MovTo10" || CursorSprite(a, OrderMove, 0, 50*11) != "MovTo00" {
		t.Fatal("MovTo cycle")
	}
	for _, o := range []RTSOrder{OrderNone, OrderMove, OrderMoveCtrl, OrderRefused, OrderAttack, OrderFollow, OrderAssign, OrderAssignRefused, OrderBarracks, OrderWeapon, OrderIron, OrderWood} {
		for c := AttackInfantry; c <= AttackArcher; c++ {
			if _, ok := a.Sprite(TableRTSIcon, cursorSprite(o, c)); !ok {
				t.Errorf("cursor sprite %q of order %d missing from RTSICON", cursorSprite(o, c), o)
			}
		}
	}
	if DragRect(5, 5, 5, 5) != nil || *DragRect(9, 3, 1, 8) != (Rect{1, 3, 8, 5}) {
		t.Fatal("DragRect")
	}
}

// The next-page arrow's hit rect covers its drawn sprite.
func TestSaveNextArrowHitMatchesSprite(t *testing.T) {
	a := newFake()
	m := NewSaveLoad(true, 0, testSaves())
	var hit Rect
	for _, b := range SaveButtons(a, m) {
		if b.ID == SaveNext {
			hit = b.Rect
		}
	}
	for _, c := range BuildSaveLoad(a, Default, m).Cmds {
		if c.Sprite == "aw_r_ot" && (c.X < hit.X || c.X >= hit.X+hit.W) {
			t.Fatalf("sprite x %d outside hit %+v", c.X, hit)
		}
	}
	if hit.W == 0 {
		t.Fatal("no next arrow")
	}
}
