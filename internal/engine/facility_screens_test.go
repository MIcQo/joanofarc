package engine

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"joanofarc/internal/entities"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/ui"
)

// bootHUD boots a mission with the windowed HUD (headless 1024 x 768).
func bootHUD(t *testing.T, mission int) (*Engine, *playSession, *hudRuntime) {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root, Headless: true, Width: 1024, Height: 768,
		Mission: mission, Play: true, HUD: true, NoAI: true, Scheme: "K", SimSeed: 7, CosmeticSeed: 7,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	win := eng.Window.(*platform.HeadlessWindow)
	win.EnqueueInput(platform.InputSnapshot{Focused: true})
	eng.StepFrame(33 * time.Millisecond)
	if eng.preview == nil || eng.preview.hud == nil || eng.preview.play == nil || eng.preview.mission.script == nil {
		t.Skip("HUD, play session or mission script missing")
	}
	return eng, eng.preview.play, eng.preview.hud
}

// facilityByRec is a live facility by recno (skip when missing).
func facilityByRec(t *testing.T, ps *playSession, rec int, class uint16) *liveFacility {
	t.Helper()
	f := ps.mp.script.fac.get(rec)
	if f == nil || f.Class != class {
		t.Skipf("facility %d of class %d missing", rec, class)
	}
	return f
}

// heroInto puts the hero at the centre of a facility box.
func heroInto(ps *playSession, f *liveFacility) {
	c := [3]float32{(f.Box[0] + f.Box[3]) / 2, (f.Box[1] + f.Box[4]) / 2, (f.Box[2] + f.Box[5]) / 2}
	placeHeroAt(ps, c, 0)
	if u, ok := ps.mp.script.ents.Units.Get(ps.recno); ok {
		u.X, u.Y, u.Z = c[0], c[1], c[2]
		u.SyncToRaw()
	}
}

// canvasPoint finds a window pixel of a canvas point (skip when off-window).
func canvasPoint(t *testing.T, eng *Engine, cx, cy float32) (float64, float64) {
	t.Helper()
	fw, fh := eng.Window.FramebufferSize()
	for py := 0; py < fh; py++ {
		for px := 0; px < fw; px++ {
			if x, y, ok := ui.Default.WindowToCanvas(float32(px), float32(py), fw, fh, eng.Rules.WidescreenUI); ok &&
				x >= cx && x < cx+2 && y >= cy && y < cy+2 {
				return float64(px), float64(py)
			}
		}
	}
	t.Skip("point not on the window")
	return 0, 0
}

// facClick is a mouse move, press and release at a canvas point.
func facClick(t *testing.T, eng *Engine, h *hudRuntime, ps *playSession, cx, cy float32) {
	t.Helper()
	in := keys()
	in.MouseX, in.MouseY = canvasPoint(t, eng, cx, cy)
	h.input(in, ps.mp.script, ps)
	h.econAdvance(1000) // the hover slide settles
	h.input(in, ps.mp.script, ps)
	in.MouseDown[platform.MouseLeft] = true
	h.input(in, ps.mp.script, ps)
	in.MouseDown[platform.MouseLeft] = false
	h.input(in, ps.mp.script, ps)
}

func facKey(h *hudRuntime, ps *playSession, k platform.Key) {
	in := keys()
	in.KeysPressed[k], in.KeysDown[k] = true, true
	h.input(in, ps.mp.script, ps)
}

// econSettle runs the screen slides to their end (open or closed) on the
// real clock and feeds one idle input frame.
func econSettle(h *hudRuntime, ps *playSession) {
	h.econAdvance(2000)
	h.input(keys(), ps.mp.script, ps)
}

// TestBarrackScreenLive: on mission 5 the INTERACT fallback inside the
// Orleans RECRUIT facility opens the barrack screen with the rows of its
// barrack_set_recruit_list list; a click on row 0's add arrow and Enter queue
// one recruit for the hero's group and pay its Gold; Esc closes unpaid.
func TestBarrackScreenLive(t *testing.T) {
	t.Parallel()
	eng, ps, h := bootHUD(t, 5)
	sc := ps.mp.script
	f := facilityByRec(t, ps, 3, facClassRecruit)
	if f.listID != sc.State().Facilities[3].Recruit[1] || f.listID == 0 || f.link == 0 {
		t.Fatalf("recruit list %d link %d", f.listID, f.link)
	}
	heroInto(ps, f)
	sc.State().Gold = 5000
	win := eng.Window.(*platform.HeadlessWindow)
	ws := sc.State()
	ws.Cut.Active, ws.Cut.Busy = false, false // the mission's opening cut takes the controls
	in := interactKey(t, ps)                  // the windowed path: INTERACT -> chain -> 0x43BFE0
	in.Focused = true
	win.EnqueueInput(in)
	eng.StepFrame(33 * time.Millisecond)
	win.EnqueueInput(platform.InputSnapshot{Focused: true})
	eng.StepFrame(33 * time.Millisecond)
	m := h.sc.econ.bk
	if m == nil || len(m.Rows) == 0 || !h.modalOpen(sc) {
		t.Fatal("barrack screen not open")
	}
	econSettle(h, ps)
	facKey(h, ps, platform.KeyEscape)
	if !h.sc.econ.isOpen() || m.Slide.State != ui.FacClosing || h.pages.Current != ui.PageNone {
		t.Fatal("Esc starts the slide-out (and opens no menu)")
	}
	econSettle(h, ps)
	if h.sc.econ.isOpen() || len(f.pending) != 0 || sc.State().Gold != 5000 || h.pages.Current != ui.PageNone {
		t.Fatal("Esc closes without recruiting (and opens no menu)")
	}
	sc.fac.open = &facilityOpen{Barrack: f.Recno, Leader: ps.recno}
	h.input(keys(), sc, ps)
	m = h.sc.econ.bk
	// S5L1's set_unit_ranking(hero, "GENERAL") gives the hero its team
	// (0x5089E0, i58 Q8), whose members fill the capacity: leave room for
	// one recruit.
	m.TeamMax = m.Total + 1
	econSettle(h, ps)
	facClick(t, eng, h, ps, 575, 128) // row 0 hovered: the add arrow sits at (568,124)
	if m.Count != 1 {
		t.Fatalf("add arrow: count %d (hover row %d) leader %v max %d total %d cap %d gold %d", m.Count, m.HoverRow, m.Leader, m.TeamMax, m.Total, m.Cap, m.Gold)
	}
	cost := m.Pending
	pool := 0
	if p, ok := sc.ents.Places.Get(int32(f.Place)); ok {
		pool = rdI32(p.Raw[:], placeOffPool)
	}
	facKey(h, ps, platform.KeyEnter)
	if p, ok := sc.ents.Places.Get(int32(f.Place)); ok && rdI32(p.Raw[:], placeOffPool) != pool-1 {
		t.Fatalf("citizen pool %d -> %d", pool, rdI32(p.Raw[:], placeOffPool))
	}
	econSettle(h, ps)
	if h.sc.econ.isOpen() || len(f.pending) != 1 || sc.State().Gold != 5000-cost || cost <= 0 {
		t.Fatalf("Enter confirms: pending %+v gold %d cost %d", f.pending, sc.State().Gold, cost)
	}
	if !strings.Contains(ui.BuildBarrack(h.assets, ui.Default, m).String(), "RECRUIT") {
		t.Fatal("barrack draw")
	}
}

// TestWorkshopScreenLive: mission 7's "workshop1" (fund mode 0) offers the
// four list types; the help popup only closes with its CLOSE button; BUILD
// enqueues the wanted engine and pays the Gold.
func TestWorkshopScreenLive(t *testing.T) {
	t.Parallel()
	eng, ps, h := bootHUD(t, 7)
	sc := ps.mp.script
	f := facilityByRec(t, ps, 197, facClassWorkshop)
	if f.ws == nil || len(f.ws.Types) != 4 || f.ws.Capacity != 12 || f.ws.Types[0].BuildMs != 2000 {
		t.Fatalf("workshop types from recruit.res: %+v", f.ws)
	}
	if f.ws.FundMode != PayNormal {
		t.Skipf("fund mode %d", f.ws.FundMode)
	}
	heroInto(ps, f)
	if p, ok := sc.ents.Places.Get(int32(f.Place)); ok { // hand the workshop's place to the hero's nation
		u, _ := sc.ents.Units.Get(ps.recno)
		wrI32(p.Raw[:], 0x26, int(u.NationID))
	}
	if !ps.facilityScreens(interactHero{Recno: int(ps.recno), Pos: [3]float32{(f.Box[0] + f.Box[3]) / 2, (f.Box[1] + f.Box[4]) / 2, (f.Box[2] + f.Box[5]) / 2}}) {
		t.Fatal("workshop opener refused")
	}
	sc.State().Gold = 100000
	h.input(keys(), sc, ps)
	m := h.sc.econ.ws
	if m == nil || len(m.Rows) != 4 || m.Budget != 100000 {
		t.Fatalf("workshop screen: %+v", m)
	}
	econSettle(h, ps)
	facClick(t, eng, h, ps, 40, 710) // HELP
	if m.Help == nil {
		t.Fatal("help popup not open")
	}
	facKey(h, ps, platform.KeyEscape)
	if !h.sc.econ.isOpen() || m.Help == nil {
		t.Fatal("Esc does nothing while the help popup is open")
	}
	bs := ui.WorkshopButtons(h.assets, ui.Default, m)
	r := bs[0].Rect
	facClick(t, eng, h, ps, float32(r.X+r.W/2), float32(r.Y+r.H/2))
	if m.Help != nil {
		t.Fatal("CLOSE did not close the help popup")
	}
	if !m.Add(0) {
		t.Fatal("add refused")
	}
	cost := m.Pending
	facClick(t, eng, h, ps, 700, 720) // BUILD
	econSettle(h, ps)
	if h.sc.econ.isOpen() || len(f.ws.Rows) != 1 || sc.State().Gold != 100000-cost || cost <= 0 {
		t.Fatalf("BUILD: rows %d gold %d cost %d", len(f.ws.Rows), sc.State().Gold, cost)
	}
	// The engine completes after its 2 s build time and joins the built count.
	runTicks(ps, 90)
	if f.ws.Types[0].Built != 1 || len(f.ws.Rows) != 0 {
		t.Fatalf("built %d rows %d", f.ws.Types[0].Built, len(f.ws.Rows))
	}
	// 0x46A040 l.139-143: the placed unit puts WORKSHOP row 0x11 on the ticker.
	h.update(0, sc)
	built := h.assets.String("WORKSHOP", workshopBuiltRow)
	found := false
	for _, n := range h.sms.Nodes {
		found = found || n.Text == built
	}
	if built == "" || !found {
		t.Fatalf("no %q ticker line after the build: %+v", built, h.sms.Nodes)
	}
}

// TestWorkshopAlenconRule: a resource workshop (fund modes 1 / 2) does not
// open for Joan.
func TestWorkshopAlenconRule(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 7, true)
	f := facilityByRec(t, ps, 196, facClassWorkshop)
	if f.ws == nil || f.ws.FundMode == PayNormal {
		t.Skip("not a resource workshop")
	}
	sc := ps.mp.script
	u, _ := sc.ents.Units.Get(ps.recno)
	if p, ok := sc.ents.Places.Get(int32(f.Place)); ok {
		wrI32(p.Raw[:], 0x26, int(u.NationID))
	}
	c := [3]float32{(f.Box[0] + f.Box[3]) / 2, (f.Box[1] + f.Box[4]) / 2, (f.Box[2] + f.Box[5]) / 2}
	if ps.facilityScreens(interactHero{Recno: int(ps.recno), Pos: c}) {
		t.Fatal("a resource workshop opened for a non-ALENCON hero")
	}
	f.ws.FundMode = PayNormal
	if !ps.facilityScreens(interactHero{Recno: int(ps.recno), Pos: c}) {
		t.Fatal("fund mode 0 opens for any hero")
	}
}

// TestArmoryLive: the controlled hero receiving a ShowArmoryInterface item
// opens the armory once per item type; BACK / Esc closes it.
func TestArmoryLive(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 2)
	sc := ps.mp.script
	id := 0
	for i, d := range sc.items.Items {
		if d.ShowArmoryInterface {
			id = i + 1
			break
		}
	}
	if id == 0 {
		t.Skip("no armory item")
	}
	sc.GiveItem(sc.MainUnit(), id, 2, 1, false)
	h.input(keys(), sc, ps)
	a := h.sc.econ.ar
	if a == nil || a.Name == "" || a.Effect == "" || !h.modalOpen(sc) {
		t.Fatalf("armory not open: %+v", a)
	}
	facKey(h, ps, platform.KeyEscape)
	if !h.sc.econ.isOpen() {
		t.Fatal("Esc during the slide-in is not polled")
	}
	econSettle(h, ps)
	facKey(h, ps, platform.KeyEscape)
	econSettle(h, ps)
	if h.sc.econ.isOpen() || h.pages.Current != ui.PageNone {
		t.Fatal("Esc closes the armory (and opens no menu)")
	}
	sc.GiveItem(sc.MainUnit(), id, 2, 1, false)
	if sc.fac.armory != nil {
		t.Fatal("a registered item opened the armory again")
	}
}

// TestBuyQuoteShopKind: the live quote uses the list ratio, sells the whole
// stack and refuses weapons at a potion shop.
func TestBuyQuoteShopKind(t *testing.T) {
	pot := buyQuote(resources.SellList{Type: "POTION", SellingRatio: 0.5})
	wpn := buyQuote(resources.SellList{Type: "WEAPON", SellingRatio: 0.5})
	sword := ui.BagItem{Price: 100, Stack: 1, MaxQty: 1, Level: 1, MinLevel: 1, ItemType: 1, CanSell: true}
	if _, ok := pot(sword); ok {
		t.Fatal("a potion shop bought a sword")
	}
	if p, ok := wpn(sword); !ok || p <= 0 {
		t.Fatalf("weapon shop: %d %v", p, ok)
	}
	red := ui.BagItem{Price: 10, Stack: 4, MaxQty: 4, Level: 1, MinLevel: 1, ItemType: 0x15, CanSell: true}
	p1, _ := pot(ui.BagItem{Price: 10, Stack: 1, MaxQty: 4, Level: 1, MinLevel: 1, ItemType: 0x15, CanSell: true})
	if p, ok := pot(red); !ok || p < 3*p1 {
		t.Fatalf("whole stack: %d vs one %d", p, p1)
	}
	if _, ok := wpn(red); ok {
		t.Fatal("a weapon shop bought a potion")
	}
}

// TestBuySellLive: the buy screen opened by the script carries the shop's
// quote; a right click on a bag item sells the whole entry at that price.
func TestBuySellLive(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 2)
	sc := ps.mp.script
	if sc.sells == nil || sc.items == nil {
		t.Skip("no sell lists")
	}
	lid := 0
	for i, l := range sc.sells.Lists {
		if strings.EqualFold(l.Type, "WEAPON") {
			lid = i + 1
			break
		}
	}
	if lid == 0 {
		t.Skip("no weapon shop")
	}
	sword := 0
	for i, d := range sc.items.Items {
		if tp := ui.ItemTypeID(d.ItemType); d.CanSell && tp != 0x15 && tp != 0x17 && tp != 0x19 && d.Price >= 50 && d.MaxQuantity <= 1 && d.Width <= 2 && d.Height <= 4 && d.MinLevel <= 3 {
			sword = i + 1
			break
		}
	}
	if sword == 0 {
		t.Skip("no sellable weapon")
	}
	u, ok := sc.ents.Units.Get(ps.recno)
	if !ok {
		t.Skip("no hero")
	}
	u.Equipment = entities.NewHeroEquipment() // as card_inventory_test: one bag entry, level 3
	var rec [entities.ContainerItemRecSize]byte
	binary.LittleEndian.PutUint16(rec[0:], uint16(sword))
	binary.LittleEndian.PutUint16(rec[2:], 1)
	binary.LittleEndian.PutUint16(rec[4:], 3)
	u.Equipment.Containers[1].Items.Add(rec)
	ws := sc.State()
	sc.side.Set("selllist:77", lid)
	ws.Buy.Open, ws.BuyShop, ws.BuySeller = true, 77, 0
	ws.Gold = 100
	h.input(keys(), sc, ps)
	b := h.sc.buy
	if b == nil || b.Quote == nil || b.Bag == nil {
		t.Fatal("buy screen without the shop quote")
	}
	idx := -1
	for i, it := range b.Bag.Items() {
		if it.Code == sc.items.Items[sword-1].Code && it.Level == 3 && it.ItemType == ui.ItemTypeID(sc.items.Items[sword-1].ItemType) {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatalf("bag item lacks level / type: %+v", b.Bag.Items())
	}
	it := b.Bag.Items()[idx]
	want, ok := b.Quote(it)
	if !ok || want <= 0 {
		t.Fatalf("quote %d %v", want, ok)
	}
	n := len(b.Bag.Items())
	in := keys()
	in.MouseDown[platform.MouseRight] = true
	h.buyRightClick(in, ui.BuyRowID(1, idx)) // 0x594360: right press on the bag item
	if b.Gold != 100+want || len(b.Bag.Items()) != n-1 {
		t.Fatalf("sell: gold %d want %d bag %d", b.Gold, 100+want, len(b.Bag.Items()))
	}
}

// 0x4343E0 l.148-149: both openers run; with the hero inside a recruit box
// and a workshop box, the workshop request (second) is the one left, and a
// recruit-only hit still opens.
func TestFacilityOpenersBothRun(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 7, true)
	sc := ps.mp.script
	ws := facilityByRec(t, ps, 196, facClassWorkshop)
	var rc *liveFacility
	for _, f := range sc.fac.list {
		if f.Class == facClassRecruit {
			rc = f
			break
		}
	}
	if ws.ws == nil || rc == nil {
		t.Skip("no workshop and recruit facility")
	}
	ws.ws.FundMode = PayNormal
	u, _ := sc.ents.Units.Get(ps.recno)
	for _, f := range []*liveFacility{ws, rc} {
		if p, ok := sc.ents.Places.Get(int32(f.Place)); ok {
			wrI32(p.Raw[:], 0x26, int(u.NationID))
		}
	}
	rc.Box = ws.Box
	c := [3]float32{(ws.Box[0] + ws.Box[3]) / 2, (ws.Box[1] + ws.Box[4]) / 2, (ws.Box[2] + ws.Box[5]) / 2}
	// Both openers run and each opens its own screen [i56 row 15].
	if !ps.facilityScreens(interactHero{Recno: int(ps.recno), Pos: c}) || sc.fac.open == nil ||
		sc.fac.open.Workshop != ws.Recno || sc.fac.open.Barrack != rc.Recno {
		t.Fatalf("both boxes: open %+v", sc.fac.open)
	}
	sc.fac.open = nil
	ws.ws = nil // workshop opener finds nothing
	if !ps.facilityScreens(interactHero{Recno: int(ps.recno), Pos: c}) || sc.fac.open == nil || sc.fac.open.Workshop != 0 {
		t.Fatalf("recruit only: open %+v", sc.fac.open)
	}
}
