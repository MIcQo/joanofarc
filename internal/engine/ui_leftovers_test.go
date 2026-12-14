package engine

import (
	"encoding/binary"
	"testing"
	"time"

	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/ui"
)

// clickAt is a left press + release at a canvas point (the window is 1024x768).
func clickAt(eng *Engine, win *platform.HeadlessWindow, x, y float64) {
	for _, down := range []bool{false, true, false} {
		win.EnqueueInput(platform.InputSnapshot{Focused: true, MouseX: x, MouseY: y,
			MouseDown: map[platform.MouseButton]bool{platform.MouseLeft: down}})
		eng.StepFrame(33 * time.Millisecond)
	}
}

func center(r ui.Rect) (float64, float64) { return float64(r.X + r.W/2), float64(r.Y + r.H/2) }

func buttonCenter(t *testing.T, bs []ui.Button, id string) (float64, float64) {
	t.Helper()
	for _, b := range bs {
		if b.ID == id {
			return center(b.Rect)
		}
	}
	t.Fatalf("button %q missing", id)
	return 0, 0
}

// F12 opens the objective menu hub; Strategic Command (page 8) loads the
// description file and the key names, Esc steps back to the hub and then closes;
// the siege page (9) opens the siege help popup.
func TestBriefHubStrategicAndSiegeHelp(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	h := eng.preview.hud
	pressKey(eng, win, platform.KeyF12)
	frames(eng, win, 2, 33*time.Millisecond)
	n := &h.sc.nav
	if h.pages.Current != ui.PageBrief || n.page != 0 {
		t.Fatalf("F12 must open the hub: page %v nav %d", h.pages.Current, n.page)
	}
	x, y := buttonCenter(t, ui.BriefHubButtons(h.assets, n.hub), "hub5")
	clickAt(eng, win, x, y)
	if n.page != 8 || n.strat == nil {
		t.Fatalf("strategic page not open: %d", n.page)
	}
	x, y = buttonCenter(t, ui.StrategicButtons(h.assets, n.strat), "srow0")
	clickAt(eng, win, x, y)
	if n.strat.Selected != 0 || len(n.strat.Text) == 0 {
		t.Fatalf("entry 0 not loaded: sel %d text %d bytes", n.strat.Selected, len(n.strat.Text))
	}
	if len(n.strat.Keys) != 1 {
		t.Fatalf("entry 0 substitutes one key name, got %v", n.strat.Keys)
	}
	pressKey(eng, win, platform.KeyEscape)
	frames(eng, win, 2, 33*time.Millisecond)
	if n.page != 0 || h.pages.Current != ui.PageBrief {
		t.Fatalf("Esc on page 8 returns to the hub (0x721A60(0)): page %d / %v", n.page, h.pages.Current)
	}
	x, y = buttonCenter(t, ui.BriefHubButtons(h.assets, n.hub), "hub6")
	clickAt(eng, win, x, y)
	if n.page != 9 {
		t.Fatalf("siege page not open: %d", n.page)
	}
	x, y = buttonCenter(t, h.briefButtons(), ui.BriefHelp)
	clickAt(eng, win, x, y)
	if n.popup == nil || n.popup.Body == "" {
		t.Fatal("HELP must open the siege help popup with DES\\siege_help.txt")
	}
	pressKey(eng, win, platform.KeyEscape)
	if n.popup != nil || n.page != 9 {
		t.Fatalf("Esc closes the popup first: popup %v page %d", n.popup, n.page)
	}
	pressKey(eng, win, platform.KeyEscape)
	pressKey(eng, win, platform.KeyEscape)
	frames(eng, win, 2, 33*time.Millisecond)
	if h.pages.Current != ui.PageNone {
		t.Fatalf("Esc on the hub closes the menu: %v", h.pages.Current)
	}
}

func TestKeyNamesFromBindings(t *testing.T) {
	t.Parallel()
	eng, _ := uiEngine(t)
	h, ps := eng.preview.hud, eng.preview.play
	if n := h.keyName(ps, 0xC); n == "" {
		t.Error("action 0xC has a default binding in every scheme")
	}
	// The original action id is the 1-based DEFAULTK row: 0x17 is the RTS toggle,
	// 0x30 / 0x31 the zoom keys (the strategic texts name them).
	rows := h.keyTables().rows
	for id, want := range map[int]string{0x17: "Action/RTS mode toggle", 0x30: "Zoom camera in", 0x31: "Zoom camera out", 0x12: "Range mode toggle"} {
		if rows[id-1].KeyAction != want {
			t.Errorf("DEFAULTK row %#x is %q, want %q", id, rows[id-1].KeyAction, want)
		}
	}
	if h.keyName(ps, 0) != "" || h.keyName(ps, 9999) != "" {
		t.Error("out-of-range actions have no name")
	}
}

// The CRITICAL strip (0x462810): only an armed strip completes; a wrong
// letter resets; completion sets the critical flag for the swing and starts
// the banner on the game clock; the next press clears the flag.
func TestCriticalStripAndBanner(t *testing.T) {
	t.Parallel()
	var c criticalStrip
	if c.Press('A') {
		t.Fatal("an unarmed strip never completes")
	}
	c.Arm("ABA")
	for _, l := range []byte("AB") {
		if c.Press(l) {
			t.Fatal("early completion")
		}
	}
	if c.Press('B') || c.progress != 0 { // wrong letter resets
		t.Fatal("mismatch resets the progress")
	}
	for _, l := range []byte("AB") {
		c.Press(l)
	}
	if !c.Press('A') || c.armed || !c.fired {
		t.Fatalf("completion: %+v", c)
	}

	eng, win := uiEngine(t)
	ps, h := eng.preview.play, eng.preview.hud
	uh := ps.mp.script.unitsHost
	u, _ := ps.mp.ents.Units.Get(ps.recno)
	uh.Side().Set("critical_attack", 1)
	ps.critical().Arm("A")
	ps.critPress('A')
	if u.Raw[entities.UnitOffCritFlag] != 1 {
		t.Fatal("completion arms the hero's critical flag")
	}
	frames(eng, win, 2, 33*time.Millisecond)
	if !ps.crit.banner.Active || ps.crit.banner.Start == 0 {
		t.Fatalf("banner not started: %+v", ps.crit.banner)
	}
	ps.critPress('A')
	if u.Raw[entities.UnitOffCritFlag] != 0 {
		t.Fatal("the next press clears the flag")
	}
	uh.Side().Set("critical_attack", 0)
	ps.critical().Arm("A")
	ps.critPress('A')
	if ps.crit.fired {
		t.Fatal("the script switch gates the whole function")
	}
	_ = h
}

func TestLoadProgressSteps(t *testing.T) {
	t.Parallel()
	eng, _ := uiEngine(t)
	steps := eng.fe.loadSteps()
	if len(steps) < 10 {
		t.Fatalf("%d steps", len(steps))
	}
	prev := -1
	for i, s := range steps {
		if want := ui.LoadProgress(0, len(steps), i+2, 0, 0); s.pct != want || s.pct < prev {
			t.Fatalf("step %d pct %d want %d (prev %d)", i, s.pct, want, prev)
		}
		prev = s.pct
	}
	if prev != 100 {
		t.Fatalf("the last step must reach 100, got %d", prev)
	}
}

func TestTextureQualityAndSFXFromConfig(t *testing.T) {
	t.Parallel()
	eng, _ := uiEngine(t)
	c := eng.configDat()
	for v, want := range map[uint8]resources.TextureQuality{0: resources.QualityLow, 1: resources.QualityMedium, 2: resources.QualityHigh, 9: resources.QualityMedium} {
		c.Raw[savecompat.ConfigOffTextureLevel] = v
		if got := eng.textureQuality(); got != want {
			t.Errorf("detail %d: quality %v want %v", v, got, want)
		}
	}
	c.Raw[savecompat.ConfigOffSFXMaster] = 0
	if c.SFXEnabled() || !audioOptionsFrom(c).SFXOff {
		t.Error("SFX master 0 disables sound effects")
	}
	c.Raw[savecompat.ConfigOffSFXMaster] = 1
	if !c.SFXEnabled() || audioOptionsFrom(c).SFXOff {
		t.Error("SFX master 1")
	}
}

func TestDialogRedFlagFromChoiceEntry(t *testing.T) {
	if choiceRed(nil, 0) || choiceRed(&gscript.Dialog{}, 0) {
		t.Error("the speech entry (+0x335 = 1) is never red")
	}
	d := &gscript.Dialog{ChoiceFlags: []bool{false, true}}
	if !choiceRed(d, 0) || choiceRed(d, 1) || choiceRed(d, 2) {
		t.Error("a choice entry with flag 0 (+0x335 == 0) is red")
	}
}

// Nation counters: every placed unit was counted; killing / deleting one
// does not lower the total [C i40 4].
func TestNationMembersCountedAndKeptOnDeath(t *testing.T) {
	t.Parallel()
	eng, _ := uiEngine(t)
	ents := eng.preview.play.mp.ents
	total := func() int {
		n := 0
		for i := int32(1); i <= 3; i++ {
			n += ents.NationMembers(i)
		}
		return n
	}
	before := total()
	if before == 0 {
		t.Fatal("placed units must count towards their nation (EnemyTotal would be 0)")
	}
	uh := eng.preview.play.mp.script.unitsHost
	rec := uh.AddUnit("JOAN_OF_ARC", "FRENCH")
	if total() != before+1 && rec != 0 {
		t.Fatalf("add_unit counts: %d -> %d", before, total())
	}
	uh.DeleteUnit(rec)
	if total() < before {
		t.Fatal("a delete never decrements")
	}
}

// Items given by script land in the hero's real equipment (so the F1 card shows them).
func TestScriptGivenItemVisibleOnCard(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps, h := eng.preview.play, eng.preview.hud
	u := h.hero(ps)
	items := h.cardItems(ps)
	if u == nil || items == nil {
		t.Fatal("hero or items missing")
	}
	red := 0
	for i, d := range items.Items {
		if d.MaxQuantity >= 5 && d.Width == 1 && d.Height == 1 && d.ItemClass != "" {
			red = i + 1
			break
		}
	}
	if red == 0 {
		t.Skip("no small stackable item")
	}
	u.Equipment = entities.NewHeroEquipment()
	var host any = ps.mp.script // what the built-in receives as its UnitHost
	if _, ok := host.(gscript.ItemGiver); !ok {
		t.Fatal("the script host must expose GiveItem (promoted from unitsHost)")
	}
	uh := ps.mp.script.unitsHost
	uh.GiveItem(int(ps.recno), red, 1, 3, false)
	d := h.invData(ps, u)
	found := 0
	for _, e := range d.Bag {
		if e.ID == red {
			found += e.Count
		}
	}
	if found != 3 {
		t.Fatalf("given potions in the bag: %d (%+v)", found, d.Bag)
	}
	frames(eng, win, 2, 33*time.Millisecond)
	if len(uh.equipDirty) != 0 {
		t.Fatal("the combat mirror refresh must drain the dirty set")
	}
}

// A left press on another unit (ranking > 3) with the card open switches the
// shown unit; the inventory page is forced.
func TestCardShowsSwitchedUnit(t *testing.T) {
	t.Parallel()
	eng, _ := uiEngine(t)
	ps, h := eng.preview.play, eng.preview.hud
	if h.cardRec(ps) != ps.recno {
		t.Fatal("the card shows the hero by default")
	}
	var other int32
	for _, a := range ps.mp.actors {
		if a.recno != ps.recno {
			other = a.recno
			break
		}
	}
	if other == 0 {
		t.Skip("no other unit")
	}
	h.card.shown = other
	if h.cardRec(ps) != other {
		t.Fatal("cardRec follows the switched unit")
	}
	if u := h.cardUnit(ps); u == nil || u == h.hero(ps) {
		t.Fatal("the card must show the other unit's record")
	}
	h.card.shown = 99999
	if h.cardRec(ps) != ps.recno {
		t.Fatal("a stale shown unit falls back to the hero")
	}
}

// 0x512830: the item lands beside the hero on the walk mesh and becomes an item record.
func TestDropToGroundSpawnsItem(t *testing.T) {
	t.Parallel()
	eng, _ := uiEngine(t)
	ps, h := eng.preview.play, eng.preview.hud
	before := ps.mp.ents.Items.LiveCount()
	if !h.dropToGround(ps, ui.InvEntry{ID: 2, Count: 1, Level: 1}) {
		t.Skip("no walkable spot beside the hero in this pose")
	}
	if ps.mp.ents.Items.LiveCount() != before+1 {
		t.Fatal("the drop spawns one world item")
	}
	var last *entities.Item
	ps.mp.ents.Items.ForEachLive(func(_ int32, it *entities.Item) { last = it })
	if int(binary.LittleEndian.Uint16(last.Raw[0x0A:])) != 2 {
		t.Fatal("type id stored")
	}
}

// Known-list scroll bar maps the pointer to an offset inside the range.
func TestComboKnownScrollAt(t *testing.T) {
	m := &ui.ComboModel{}
	for i := 0; i < 25; i++ {
		m.Known = append(m.Known, ui.ComboRow{Name: "x"})
	}
	if m.KnownScrollAt(0) != 0 || m.KnownScrollAt(10000) != 15 {
		t.Fatalf("clamps: %d %d", m.KnownScrollAt(0), m.KnownScrollAt(10000))
	}
	if mid := m.KnownScrollAt(105 + 140); mid != 13 { // 0x62D2F0 on the 214 px band from y 136
		t.Fatalf("middle %d", mid)
	}
	m.Known = m.Known[:5]
	if m.KnownScrollAt(200) != 0 {
		t.Fatal("nothing to scroll")
	}
}

// Enter on the main menu's Load page commits the open delete confirmation.
func TestMainMenuLoadPageEnter(t *testing.T) {
	r := newFERig(t)
	r.until("main menu", 20, r.mode(ModeMainMenu))
	m := r.eng.fe.menu
	r.until("rows", 300, func() bool { return m.m.Active() })
	r.click(256, 300+36)
	r.until("load page", 200, func() bool { return m.page == ui.PageLoad })
	m.sl.Confirm, m.sl.Selected = true, -1
	r.key(platform.KeyEnter)
	if m.sl.Confirm {
		t.Fatal("Enter confirms (and closes) the delete confirmation")
	}
}

// The RTS attack cursor family follows the first selected unit's type id
// (type+2); type 7 keeps the previous family; no selection is infantry.
func TestRTSAttackCursorFamilyByTypeID(t *testing.T) {
	t.Parallel()
	eng, _ := uiEngine(t)
	ps, h := eng.preview.play, eng.preview.hud
	if got := h.attackClass(ps); got != ui.AttackInfantry {
		t.Fatalf("no selection: %v", got)
	}
	ps.rts.Selected[ps.recno] = true
	id := ps.unitTypeIDOf(ps.recno)
	if id == 0 {
		t.Fatal("the hero's type id is unknown")
	}
	want, _ := ui.AttackClassOf(id)
	if got := h.attackClass(ps); got != want {
		t.Fatalf("type %d: family %v want %v", id, got, want)
	}
	units, _ := ps.screenPick(&input.Frame{CursorX: 512, CursorY: 384})
	for _, u := range units {
		if u.Recno == ps.recno && u.TypeID != id {
			t.Fatalf("ScreenUnit.TypeID %d, want %d", u.TypeID, id)
		}
	}
	h.sc.rtsAttack = ui.AttackArcher
	if c, keep := ui.AttackClassOf(7); !keep || c != ui.AttackInfantry {
		t.Fatal("type 7 keeps the previous cursor")
	}
	// 0x4450F0 (dis 0x445365): two selected units write INFATT00 whatever
	// their types, without keeping the previous family.
	ps.rts.Selected[ps.recno+1000] = true
	if got := h.attackClass(ps); got != ui.AttackInfantry || h.sc.rtsAttack != ui.AttackInfantry {
		t.Fatalf("two selected: family %v, want infantry", got)
	}
}
