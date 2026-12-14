package ui

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

// ---- mission brief ----

func testBrief() *BriefModel {
	return &BriefModel{
		Title:      "The Arrival",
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
	// Reward hover panel: nothing without a hovered row, gold then experience rows with it.
	m.Tab = TabObjectives
	if strings.Contains(BuildBrief(a, Default, m).String(), "reward_b") {
		t.Fatal("no rewards panel without a hover")
	}
	m.Objectives[0].Gold, m.Objectives[0].Exp = 500, 1000
	m.Hover = "row0"
	l = BuildBrief(a, Default, m)
	checkResolved(t, a, l)
	rs := l.String()
	for _, want := range []string{"REWARDS:", "goldbar @616,522", "reward_b @602,530", "goldicon @614,534", "reward_b @602,582", "expicon @606,592", `"500"`, `"1000"`} {
		if !strings.Contains(rs, want) {
			t.Errorf("rewards panel lacks %q:\n%s", want, rs)
		}
	}
	m.Objectives[0].Paid = true
	if s := BuildBrief(a, Default, m).String(); !strings.Contains(s, "1000 (rewarded)") {
		t.Error("paid reward reads (rewarded)")
	}
	m.Hover = ""
	// No mode-9 shift: the bottom bar sits at 0x298 = 664 (0x721A60), the
	// frame SCR_FHBG at its absolute place [C, FACTS ui partials].
	if s := BuildBrief(a, Default, m).String(); !strings.Contains(s, "COMMELE2/longbar @0,664") || strings.Contains(s, "@0,616") {
		t.Fatalf("absolute layout:\n%s", s)
	}
}

func TestBriefButtonsAndClicks(t *testing.T) {
	a := realAssets(t)
	m := testBrief()
	bs := BriefButtons(a, m)
	if id, ok := HitButton(bs, 470, 664+5); !ok || id != BriefBack {
		t.Fatalf("BACK hit: %q %v", id, ok)
	}
	for _, b := range bs {
		if strings.HasPrefix(b.ID, "tab") {
			t.Fatalf("the tab selector is gone: %s", b.ID)
		}
	}
	// Debrief shell: RESTART / LOAD / NEXT at 162 / 412 / 662, 200x30, no BACK.
	db := BriefButtons(a, &BriefModel{Debrief: true})
	if len(db) != 3 || db[0].Rect != (Rect{162, 664, 200, 30}) || db[1].Rect.X != 412 || db[2].Rect.X != 662 {
		t.Fatalf("debrief buttons %+v", db)
	}
	// Page 5 (battleground): 2D VIEW at 387, BACK moved to 537, no HELP; page 9
	// (siege): BACK moved to 387, HELP at 537 [C: i56 D38]. BACK stays.
	vh := BriefButtons(a, &BriefModel{Tab: TabBattleground})
	if len(vh) != 2 || vh[0].ID != BriefView2D || vh[0].Rect != (Rect{387, 664, 100, 30}) ||
		vh[1].ID != BriefBack || vh[1].Rect != (Rect{537, 664, 100, 30}) {
		t.Fatalf("page 5 buttons %+v", vh)
	}
	sg := BriefButtons(a, &BriefModel{HelpOnly: true})
	if len(sg) != 2 || sg[0].ID != BriefBack || sg[0].Rect != (Rect{387, 664, 100, 30}) ||
		sg[1].ID != BriefHelp || sg[1].Rect != (Rect{537, 664, 100, 30}) {
		t.Fatalf("page 9 buttons %+v", sg)
	}
	if id, ok := HitButton(bs, 100, 220+40+5); !ok || id != "row1" {
		t.Fatalf("row hit: %q", id)
	}
	for _, b := range bs { // BACK must not overlap any other button [i26]
		if b.ID != BriefBack && b.Rect.X < 462+100 && 462 < b.Rect.X+b.Rect.W && b.Rect.Y < 664+30 && 664 < b.Rect.Y+b.Rect.H {
			t.Fatalf("%s overlaps BACK", b.ID)
		}
	}
	if id, ok := HitButton(bs, 500, 664+5); !ok || id != BriefBack {
		t.Fatalf("BACK hit at 462..561: %q %v", id, ok)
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
	// 50 ms 15-step sequence of i37 1: tick 0 is (0,0), the last pair stays.
	if f, x := VictoryStateAt(0); f != 0 || x != 0 {
		t.Fatal("tick 0")
	}
	if f, x := VictoryStateAt(1 << 40); f != 0x10 || x != 4 {
		t.Fatal("final pair")
	}
	if f, x := VictoryStateAt(50); f != 1 || x != 0 {
		t.Fatalf("tick 1: %x %d", f, x)
	}
	if f, x := VictoryStateAt(50*12 + 49); f != 0x40 || x != 1 {
		t.Fatalf("tick 12: %x %d", f, x)
	}
	if _, x := VictoryStateAt(50*14 + 49); x != 3 {
		t.Fatalf("text stage 3 at tick 14: %d", x)
	}
	if _, x := VictoryStateAt(750); x != 4 {
		t.Fatalf("button at 750 ms: %d", x)
	}
	a := realAssets(t)
	m := &VictoryModel{Scenario: 3, AgeMs: 1 << 30}
	l := BuildVictory(a, Default, m)
	checkResolved(t, a, l)
	dump(t, a, "victory", l)
	golden(t, "victory_final", l.String())
	s := l.String()
	if !strings.Contains(s, "captured the English camps") || !strings.Contains(s, "Mission De-brief") || strings.Contains(s, "Next Mission") {
		t.Fatalf("victory text/buttons:\n%s", s)
	}
	// One button: 200x24 at (412, 84+520).
	bs := VictoryButtons(a, Default, m)
	if len(bs) != 1 || bs[0].ID != VictDebrief {
		t.Fatalf("buttons %+v", bs)
	}
	if id, ok := HitButton(bs, 450, 84+520+3); !ok || id != VictDebrief {
		t.Fatalf("hit %q", id)
	}
	early := BuildVictory(a, Default, &VictoryModel{Scenario: 3, AgeMs: 0})
	checkResolved(t, a, early)
	if strings.Contains(early.String(), "captured") {
		t.Fatal("no text during the first stage")
	}
	if n := len(VictoryButtons(a, Default, &VictoryModel{Scenario: 3, AgeMs: 700})); n != 0 {
		t.Fatalf("no button before text stage 4: %d", n)
	}
	if VictoryText(a, 0) != "Yow win!" {
		t.Fatal("scenario 0 text")
	}
}

func TestRealDebrief(t *testing.T) {
	a := realAssets(t)
	m := &DebriefModel{HeroName: "Joan of Arc", TimeText: FormatMissionTime(754000), Slain: 37, SideDone: 1, SideTotal: 2,
		UnitsSlain: 12, Surviving: 9, Deceased: 3,
		Grade: DebriefGrade(GradeInput{Mission: 1, MissionMs: 754000, Kills: 90, EnemyTotal: 100, SideDone: 2, SideTotal: 2, Level: 5, XP: 1, XPPrev: 0, XPNext: 1})}
	l := BuildDebrief(a, Default, m)
	checkResolved(t, a, l)
	dump(t, a, "debrief", l)
	golden(t, "debrief", l.String())
	s := l.String()
	for _, want := range []string{"0:12:34", "JOAN OF ARC", "MISSION COMPLETION TIME", "ENEMIES SLAIN", "SIDE GOALS COMPLETED", "GRADE:", "grade_"} {
		if !strings.Contains(s, want) {
			t.Errorf("debrief lacks %q", want)
		}
	}
	if strings.Contains(s, "rewarded") || strings.Contains(s, "reward_b") || strings.Contains(s, "1/2") {
		t.Errorf("debrief has no rewards block and shows the done count only:\n%s", s)
	}
	m.SideTotal = 0
	if strings.Contains(BuildDebrief(a, Default, m).String(), "SIDE GOALS COMPLETED") {
		t.Error("no side-goal bar without side goals")
	}
}

func TestDebriefPure(t *testing.T) {
	if FormatMissionTime(61000) != "0:01:01" || FormatMissionTime(3723000) != "1:02:03" {
		t.Fatalf("time %q %q", FormatMissionTime(61000), FormatMissionTime(3723000))
	}
	// Mission 1: fast 1620000, slow 1800000, kills 80..95 %, level 3..5.
	best := GradeInput{Mission: 1, MissionMs: 1000, Kills: 100, EnemyTotal: 100, SideDone: 1, SideTotal: 1, Level: 5, XP: 1, XPPrev: 0, XPNext: 1}
	if sc := DebriefGradeScore(best); sc != 100 || DebriefGrade(best) != 5 {
		t.Fatalf("best %v", sc)
	}
	// Integer division: between fast and slow the time part is 0.9 flat, 1 at fast.
	mid := best
	mid.MissionMs = 1700000
	if sc := DebriefGradeScore(mid); sc < 97.4 || sc > 97.6 {
		t.Fatalf("mid score %v, want 97.5", sc)
	}
	mid.MissionMs = 1620000
	if sc := DebriefGradeScore(mid); sc != 100 {
		t.Fatalf("at fast: %v", sc)
	}
	// 0 of 0 side goals count as 1.0; no enemies gives 0 %.
	none := GradeInput{Mission: 8, MissionMs: 99999999, Level: 1}
	if DebriefGrade(none) != 0 {
		t.Fatalf("worst: %v", DebriefGradeScore(none))
	}
	// Thresholds: > 95 a+, > 90 a, > 80 b, > 70 c, > 60 d.
	g := best
	g.Kills = 0 // ks 0, others 1: 75
	if sc := DebriefGradeScore(g); sc != 75 || DebriefGrade(g) != 2 {
		t.Fatalf("kills 0: %v", sc)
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
	b.MouseX, b.MouseY = 400, 200
	l := BuildBuy(a, Default, b, BuyRowID(0, 0)) // hover tooltip of the first shelf item
	checkResolved(t, a, l)
	dump(t, a, "buy", l)
	golden(t, "buy", l.String())
	s := l.String()
	for _, want := range []string{"The Seller's Inventory", "Joan of Arc's Inventory", "Cost: 100", "Quantity: 2", "coins1", "\"250\"", "Small Bread",
		"image L6 item/fd_bread_S#M src 0,0 64x64 @368,140 40x40", "image L6 item/ARROW src 0,0 64x256", "image L6 item/Bkstar src 0,0 64x64 @680,140 40x40"} {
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
	l := Default
	ox, oy := l.Center800()
	if !b.PickUp(0, 0) || b.PickUp(1, 0) || b.CanClose() {
		t.Fatal("one item is carried at a time; nothing closes while carrying")
	}
	b.Drop(l, ox+10, oy+10) // dropped on nothing: back to the shelf
	if b.Carry != nil || len(b.Bag.Items()) != 2 || b.Gold != 250 {
		t.Fatal("a drop outside both grids does nothing")
	}
	b.PickUp(0, 0)
	b.Drop(l, ox+buyBagX+20, oy+buyBagY+20) // drop on the bag grid: buy
	if b.Msg != 9 || b.Gold != 250 {        // the bag holds 2 items only: nothing is paid
		t.Fatalf("a full bag refuses: msg %d gold %d", b.Msg, b.Gold)
	}
	b.Msg = 0
	b.Bag.(*bagFake).cap = 5
	b.PickUp(0, 0)
	b.Drop(l, ox+buyBagX+20, oy+buyBagY+20)
	if b.Gold != 150 || b.Stock[0].Qty != 1 || len(b.Bag.Items()) != 3 {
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
	n := len(b.Bag.Items())
	if b.Sell(0) || b.Msg != 0 || len(b.Bag.Items()) != n {
		t.Fatal("a mission letter cannot be sold, and no message opens")
	}
	b.PickUp(1, 0)
	b.Drop(l, ox+buyStockX+20, oy+buyStockY+20)
	if b.Carry == nil || len(b.Bag.Items()) != n {
		t.Fatal("a refused item stays carried")
	}
	b.Drop(l, ox+10, oy+10)
	g := b.Gold
	b.PickUp(1, 1)
	b.Drop(l, ox+buyStockX+20, oy+buyStockY+20)      // bag item dropped on the seller grid: sell
	if b.Gold != g+40 || len(b.Bag.Items()) != n-1 { // 80 * 0.5, the entry is gone
		t.Fatalf("sell price: %d -> %d", g, b.Gold)
	}
	if p, ok := b.SellPrice(BagItem{Price: 101, CanSell: true}); !ok || p != 50 {
		t.Fatal("selling price truncates")
	}
	b.Quote = func(it BagItem) (int, bool) { return it.Stack * 7, it.CanSell }
	b.Bag.(*bagFake).items = append(b.Bag.(*bagFake).items, BagItem{Code: "ARROW", Stack: 10, CanSell: true})
	g = b.Gold
	if !b.Sell(len(b.Bag.Items())-1) || b.Gold != g+70 {
		t.Fatalf("the quote prices the whole stack: %d", b.Gold-g)
	}
	// Packing: 1x1 at (0,0); the 1x4 arrow below it is placed first-fit at (1,0).
	p := PackStock([]ShopItem{{W: 1, H: 1}, {W: 1, H: 4}, {W: 4, H: 4}, {W: 6, H: 13}})
	if len(p) != 3 || p[0].Col != 0 || p[1].Col != 1 || p[1].Row != 0 || p[2].Col != 2 || p[2].Row != 0 {
		t.Fatalf("pack: %+v", p)
	}
	// Drop cell (0x6C99E0): centred on the cursor, clamped, (-1,-1) outside.
	if c, r := DropCell(l, 2, 2, ox+buyBagX+100, oy+buyBagY+100); c != 2 || r != 2 {
		t.Fatalf("drop cell %d,%d", c, r)
	}
	if c, r := DropCell(l, 3, 3, ox+buyBagX+235, oy+buyBagY+235); c != 3 || r != 4 {
		t.Fatalf("clamped drop cell %d,%d", c, r)
	}
	if c, r := DropCell(l, 1, 1, ox+buyBagX-1, oy+buyBagY); c != -1 || r != -1 {
		t.Fatal("outside the bag")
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
	// Slider: drag area x+80..x+380 of the 464 wide control, music steps 0..100.
	OptionClick(a, m, optSlide+"0", 448+80+150)
	if store["MusicVolume"] != 50 {
		t.Fatalf("slider click: %v", store["MusicVolume"])
	}
	// Spinner: 3D Sound choices [Off(2), On(1)]; the type-2 spinner wraps
	// (0x6B4280, i57 row 4): left at Off (index 1) goes to On, left again to Off.
	OptionClick(a, m, optChoice+"3_l", 0)
	if v, ok := store["Sound3D"]; !ok || v != 1 {
		t.Fatalf("radio wrap to On: %v", v)
	}
	OptionClick(a, m, optChoice+"3_l", 0)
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
	savedAt  int
	loaded   int
	deleted  int
	failLoad bool
}

func (s *saveFake) Slots() []SaveSlot { return s.slots }
func (s *saveFake) Save(i int, d string) error {
	s.savedAt = i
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
		un := BuildSaveLoad(a, Default, NewSaveLoad(save, MissionShift, testSaves())).String() // nothing selected
		if save && !strings.Contains(un, "SAVE NEW") || !save && strings.Contains(un, "SAVE NEW") || strings.Contains(s, "SAVE NEW") {
			t.Errorf("%s: SAVE NEW only on the save page", name)
		}
	}
}

func TestSaveLoadFlow(t *testing.T) {
	a := realAssets(t)
	fb := testSaves()
	m := NewSaveLoad(true, 0, fb)
	if m.Pages() != 2 || len(m.rows()) != SavePerPage || m.rows()[0] != 0 {
		t.Fatalf("paging: pages %d rows %v", m.Pages(), m.rows())
	}
	bs := SaveButtons(a, m)
	if id, ok := HitButton(bs, 130, 300+40*3+4); !ok || id != saveRow+"3" {
		t.Fatalf("row hit %q", id)
	}
	// Nothing selected, save page: BACK (612) and SAVE NEW (262) at y 712.
	want := map[string]int{SaveBack: 612, SaveNew: 262}
	for _, b := range bs {
		if x, ok := want[b.ID]; ok {
			if b.Rect != (Rect{x, 712, 150, 30}) {
				t.Fatalf("%s rect %+v", b.ID, b.Rect)
			}
			delete(want, b.ID)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing buttons %v", want)
	}
	// SAVE NEW enters the name sub-state; Enter saves a new slot with the typed description.
	m.TypeRune('x') // keys are ignored until the entry is open
	if m.Desc != "" {
		t.Fatal("typing needs sub-state 2")
	}
	// While naming only CONFIRM (262) and CANCEL (612) show (i57 row 7).
	if SaveClick(m, SaveNew); !m.Naming || len(SaveButtons(a, m)) != 2 || SaveButtons(a, m)[0].ID != SaveConfirm || SaveButtons(a, m)[1].ID != SaveCancel {
		t.Fatal("SAVE NEW opens the entry")
	}
	for _, r := range "Camp" {
		m.TypeRune(r)
	}
	m.Backspace()
	if SaveEsc(m); m.Naming || len(fb.saved) != 0 {
		t.Fatal("Esc leaves the entry")
	}
	SaveClick(m, SaveNew)
	for _, r := range "Cam" {
		m.TypeRune(r)
	}
	if !SaveEnter(m) || len(fb.saved) != 1 || fb.saved[0] != "Cam" || fb.savedAt != -1 {
		t.Fatalf("save: %v", fb.saved)
	}
	// SAVE on a selected row overwrites it with the row's description as the starting buffer.
	m = NewSaveLoad(true, 0, fb)
	SaveClick(m, saveRow+"2")
	SaveClick(m, SaveAct)
	if !m.Naming || m.NewSlot || m.Desc != fb.slots[2].Name {
		t.Fatalf("overwrite entry: %+v", m)
	}
	if !SaveEnter(m) || fb.savedAt != 2 {
		t.Fatalf("overwrite slot %d", fb.savedAt)
	}
	// Esc: row selected -> deselect; nothing selected -> close.
	m = NewSaveLoad(true, 0, fb)
	SaveClick(m, saveRow+"1")
	if SaveEsc(m) || m.Selected != -1 || !SaveEsc(m) {
		t.Fatal("Esc ladder")
	}
	// No autosave protection: the autosave row selects, saves and deletes like any other [i37 sec 9].
	m = NewSaveLoad(true, 0, fb)
	SaveClick(m, saveRow+"4") // backend slot 4 is the autosave
	if m.Selected != 4 {
		t.Fatalf("select: %d", m.Selected)
	}
	bs = SaveButtons(a, m)
	ids := map[string]Rect{}
	for _, b := range bs {
		ids[b.ID] = b.Rect
	}
	if ids[SaveAct] != (Rect{237, 712, 150, 30}) || ids[SaveDelete] != (Rect{437, 712, 150, 30}) || ids[SaveCancel] != (Rect{637, 712, 150, 30}) {
		t.Fatalf("selected buttons %+v", ids)
	}
	if _, ok := ids[SaveBack]; ok {
		t.Fatal("BACK is hidden while a slot is selected")
	}
	if SaveClick(m, SaveCancel); m.Selected != -1 {
		t.Fatal("CANCEL deselects")
	}
	SaveClick(m, saveRow+"2")
	SaveClick(m, SaveDelete)
	if !m.Confirm || len(SaveButtons(a, m)) != 2 {
		t.Fatal("delete asks first")
	}
	if cb := SaveButtons(a, m); cb[0].Rect.X != 262 || cb[1].Rect.X != 612 {
		t.Fatalf("confirm buttons %+v", cb)
	}
	SaveClick(m, SaveConfirm)
	if fb.deleted != 2 || m.Confirm || m.Selected != -1 {
		t.Fatalf("delete: %d %v %d", fb.deleted, m.Confirm, m.Selected)
	}
	SaveClick(m, SaveNext)
	if m.Page != 1 || len(m.rows()) != 2 {
		// 12 slots after the delete -> 2 on the second page
		t.Fatalf("page 2: %v", m.rows())
	}
	// Load: selects a slot, errors from the backend are shown and keep the menu open.
	ld := NewSaveLoad(false, 0, testSaves())
	if bs := SaveButtons(a, ld); func() bool {
		for _, b := range bs {
			if b.ID == SaveBack {
				return b.Rect.X != 437
			}
		}
		return true
	}() {
		t.Fatal("BACK at 437 on the load page")
	}
	ld.Backend.(*saveFake).failLoad = true
	SaveClick(ld, saveRow+"0")
	if SaveClick(ld, SaveAct) || ld.Err != "not supported" {
		t.Fatalf("load error: %q", ld.Err)
	}
	ld.Backend.(*saveFake).failLoad = false
	if !SaveClick(ld, SaveAct) || ld.Backend.(*saveFake).loaded != 0 {
		t.Fatal("load closes the menu")
	}
	if !SaveClick(NewSaveLoad(false, 0, testSaves()), SaveBack) {
		t.Fatal("BACK")
	}
	// Double click on a save row of the load page loads it at once; slow clicks do not.
	dl := NewSaveLoad(false, 0, testSaves())
	if SaveClickAt(dl, saveRow+"3", 1000) || dl.Backend.(*saveFake).loaded != -9 {
		t.Fatal("one click only selects")
	}
	if !SaveClickAt(dl, saveRow+"3", 1300) || dl.Backend.(*saveFake).loaded != 3 {
		t.Fatal("double click loads")
	}
	dl = NewSaveLoad(false, 0, testSaves())
	SaveClickAt(dl, saveRow+"3", 1000)
	if SaveClickAt(dl, saveRow+"3", 1600) {
		t.Fatal("slow second click is a single click")
	}
	if sv := NewSaveLoad(true, 0, testSaves()); SaveClickAt(sv, saveRow+"3", 0) || SaveClickAt(sv, saveRow+"3", 10) {
		t.Fatal("no double click load on the save page")
	}
}

// ---- RTS layer ----

func TestRealRTS(t *testing.T) {
	a := realAssets(t)
	m := &RTSModel{Order: OrderAttack, Attack: AttackHeavy, CursorX: 400, CursorY: 300, ElapsedMs: 120,
		Drag: DragRect(100, 100, 220, 180)}
	l := BuildRTS(a, Default, m)
	checkResolved(t, a, l)
	dump(t, a, "rts", l)
	golden(t, "rts_layer", l.String())
	s := l.String()
	// The 64 px icons are centred on the pointer; frame = 120/50 = 2.
	if !strings.Contains(s, "RTSICON/HvyAtt02 @368,268") || strings.Contains(s, "text") || !strings.Contains(s, "rgba=255,255,255,204") {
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
	for _, o := range []RTSOrder{OrderNone, OrderMove, OrderMoveCtrl, OrderRefused, OrderAttack, OrderFollow, OrderAssignTo, OrderAssign, OrderAssignRefused, OrderBarracks, OrderWeapon, OrderIron, OrderWood} {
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

// TestOptionSliderHold checks the held-arrow auto-repeat of 0x760DF0: 300 ms
// of hold, then one step per ftol(2000 / (steps * 0.4)) ms with the carry
// kept, the same at 2 ms and 33 ms frames.
func TestOptionSliderHold(t *testing.T) {
	a := newFake()
	run := func(dt, total int, right bool) float64 {
		store := memStore{"MusicVolume": 50}
		m := &OptionsModel{Page: OptAudio, Store: store}
		x := float32(optCtlX + optArrowLDX)
		if right {
			x = float32(optCtlX + optArrowRDX + 5)
		}
		OptionClick(a, m, optSlide+"0", x) // the press: one step
		for ms := 0; ms < total; ms += dt {
			OptionHold(m, optSlide+"0", x, true, dt)
		}
		return store["MusicVolume"]
	}
	// 100 steps: interval ftol(2000 / 40) = 50 ms; 990 ms = 300 hold + 13 steps.
	for _, dt := range []int{2, 33} {
		if got := run(dt, 990, false); got != 50-1-13 {
			t.Errorf("left hold dt=%d: got %v, want 36", dt, got)
		}
		if got := run(dt, 990, true); got != 50+1+13 {
			t.Errorf("right hold dt=%d: got %v, want 64", dt, got)
		}
	}
	if got := run(10, 290, true); got != 51 {
		t.Errorf("no repeat before 300 ms: got %v", got)
	}
	// Releasing drops the pressed flag: no repeat without a new press.
	store := memStore{"MusicVolume": 50}
	m := &OptionsModel{Page: OptAudio, Store: store}
	x := float32(optCtlX + optArrowRDX + 5)
	OptionClick(a, m, optSlide+"0", x)
	OptionHold(m, optSlide+"0", x, false, 10)
	for i := 0; i < 100; i++ {
		OptionHold(m, optSlide+"0", x, true, 10)
	}
	if store["MusicVolume"] != 51 {
		t.Errorf("released arrow repeated: %v", store["MusicVolume"])
	}
	// Mouse sensitivity (20 steps): ftol(2000 / 8) = 250 ms.
	store = memStore{"MouseSensitivity": 0}
	m = &OptionsModel{Page: OptInput, Store: store}
	OptionClick(a, m, optSlide+"1", x)
	for ms := 0; ms < 300+500; ms += 10 {
		OptionHold(m, optSlide+"1", x, true, 10)
	}
	if got := m.Store.Get("MouseSensitivity"); math.Abs(got-0.3) > 1e-9 {
		t.Errorf("20-step slider: got %v, want 0.3", got)
	}
}

// The delete confirmation (0x74F230 sub-state 1) shows CONFIRM and CANCEL
// only: no SAVEMENU 7 text is drawn (0x74E170 has no sub-state 1 branch).
func TestSaveDeleteConfirmNoText(t *testing.T) {
	a := newFake()
	a.strs["SAVEMENU/7"] = "Are you sure that you want to delete this saved game?"
	a.strs["SAVEMENU/4"], a.strs["SAVEMENU/5"] = "CONFIRM", "CANCEL"
	m := NewSaveLoad(true, MissionShift, testSaves())
	SaveClick(m, saveRow+"1")
	SaveClick(m, SaveDelete)
	if !m.Confirm {
		t.Fatal("DELETE did not open the confirmation")
	}
	s := BuildSaveLoad(a, Default, m).String()
	if strings.Contains(s, "Are you sure") {
		t.Fatal("the delete confirmation draws SAVEMENU 7")
	}
	ids := map[string]bool{}
	for _, b := range SaveButtons(a, m) {
		ids[b.ID] = true
	}
	if !ids[SaveConfirm] || !ids[SaveCancel] || len(ids) != 2 {
		t.Fatalf("buttons %v", ids)
	}
}
