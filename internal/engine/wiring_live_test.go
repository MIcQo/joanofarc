package engine

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/entities"
	fscript "joanofarc/internal/format/script"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/ui"
)

// runLiveScript runs a one-pass script snippet over the session's script host
// (the same built-ins and world state the mission script uses).
func runLiveScript(t *testing.T, sc *missionScript, src string) {
	t.Helper()
	p, err := fscript.Parse([]byte(src), "live", func(string) ([]byte, error) { return nil, os.ErrNotExist })
	if err != nil {
		t.Fatal(err)
	}
	vm := gscript.New(p, gscript.Config{Host: sc, Seed: 1})
	vm.Tick()
	if vm.Err != nil {
		t.Fatal(vm.Err)
	}
}

// interactKey is a frame with the INTERACT binding of the session's scheme
// pressed.
func interactKey(t *testing.T, ps *playSession) platform.InputSnapshot {
	t.Helper()
	in := keys()
	for _, b := range ps.bindings.Get(ps.scheme, input.ActInteract) {
		if b.Device != input.DeviceKeyboard {
			continue
		}
		if k, ok := input.KeyOf(input.Scancode(b.Code)); ok {
			in.KeysPressed[k] = true
			in.KeysDown[k] = true
			return in
		}
	}
	t.Skip("no keyboard binding for INTERACT")
	return in
}

// placeHeroAt puts the hero at a world point facing headingDeg.
func placeHeroAt(ps *playSession, p [3]float32, headingDeg float32) {
	o := ps.mp.stage.Origin
	ps.pos = [3]float32{p[0] - o[0], p[1] - o[1], p[2]}
	ps.heading = headingDeg
	ps.placeHero()
}

// TestInteractKeyTogglesGateLive: on mission 2 the INTERACT key in front of
// an unowned gate opens it through the gate state machine, the next press
// closes it; a locked gate stays closed and lands in the hero's +0x2E5.
func TestInteractKeyTogglesGateLive(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 2, true)
	var g *structure.Structure
	for _, s := range ps.cb.structs.All() {
		if s.Proto.Class == structure.ClassGate && s.Nation == 0 && s.NeedKey == 0 && s.MaxHP > 0 {
			g = s
			break
		}
	}
	if g == nil {
		t.Skip("no unowned gate on mission 2")
	}
	press := func() {
		yaw := float64(g.Yaw)
		from := [3]float32{g.Pos[0] - 100*float32(math.Cos(yaw)), g.Pos[1] - 100*float32(math.Sin(yaw)), g.Pos[2]}
		placeHeroAt(ps, from, float32(yaw*180/math.Pi))
		ps.feed(interactKey(t, ps))
		ps.tick(33)
	}
	press()
	if g.State != structure.GateOpening {
		t.Fatalf("interact key: gate state %d, want opening", g.State)
	}
	for i := 0; i < 200 && g.State != structure.GateOpen; i++ {
		ps.cb.clock += 33 // the gate clip on the combat clock (no script pass: mission 2 starts a cut scene)
		ps.cb.tickStructures()
	}
	if g.State != structure.GateOpen {
		t.Fatalf("gate never opened: %d", g.State)
	}
	press()
	if g.State != structure.GateClosing && g.State != structure.GateClosePending {
		t.Fatalf("second press: gate state %d", g.State)
	}
	for i := 0; i < 200 && g.State != structure.GateClosed; i++ {
		ps.cb.clock += 33 // the gate clip on the combat clock (no script pass: mission 2 starts a cut scene)
		ps.cb.tickStructures()
	}
	g.NeedKey = 1
	sc := ps.mp.script
	sc.State().Cut.Active, sc.State().Cut.Busy = false, false
	yaw := float64(g.Yaw)
	placeHeroAt(ps, [3]float32{g.Pos[0] - 100*float32(math.Cos(yaw)), g.Pos[1] - 100*float32(math.Sin(yaw)), g.Pos[2]}, float32(yaw*180/math.Pi))
	ps.interact()
	u, _ := sc.ents.Units.Get(ps.recno)
	if g.State != structure.GateClosed || rdI16(u.Raw[:], unitOffInteractI) != g.ID {
		t.Fatalf("locked gate: state %d, hero +0x2E5 = %d, want %d", g.State, rdI16(u.Raw[:], unitOffInteractI), g.ID)
	}
}

// liveTarget moves an existing non-hero unit 50 units in front of the hero
// at a remote point and returns it.
func liveTarget(t *testing.T, ps *playSession) int {
	t.Helper()
	sc := ps.mp.script
	o := ps.mp.stage.Origin
	at := [3]float32{o[0] + 300, o[1] + 300, 0}
	placeHeroAt(ps, at, 0)
	for i := 1; i <= sc.ents.Units.Slots(); i++ {
		u, ok := sc.ents.Units.Get(int32(i))
		if !ok || int32(i) == ps.recno || u.HP < 1 {
			continue
		}
		if ut, ok := sc.utypes.ByCode(unitCode(sc, u)); !ok || !strings.Contains(ut.Def.Raw["triggertype"], "TRIGGER_INTERACT") {
			continue
		}
		u.X, u.Y, u.Z = at[0]+50, at[1], at[2]
		u.SyncToRaw()
		return i
	}
	t.Skip("no unit to interact with")
	return 0
}

// TestInteractPrisonerTalkBribeLive: the INTERACT chain on a live mission
// frees a prisoner, talks to a talkable unit (hero +0x2E3) and bribes a
// hostile bribable unit for the i33 price.
func TestInteractPrisonerTalkBribeLive(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 2, true)
	sc := ps.mp.script
	tgt := liveTarget(t, ps)
	u, _ := sc.ents.Units.Get(int32(tgt))
	hero := ps.heroNation()

	// Prisoner: same nation, prisoner byte set, talk flag clear.
	u.NationID = hero
	u.SyncToRaw()
	u.Raw[unitOffPrisoner] = 1
	u.SyncFromRaw()
	if !ps.interact() || u.Raw[unitOffPrisoner] != 0 || rdI32(u.Raw[:], unitOffVision) != freedVisionR || ps.stats().Freed != 1 {
		t.Fatalf("prisoner not freed: +0x2E1 %d vision %d freed %d", u.Raw[unitOffPrisoner], rdI32(u.Raw[:], unitOffVision), ps.stats().Freed)
	}

	// Talk: set_can_interact_flag through the built-in.
	runLiveScript(t, sc, fmt.Sprintf(`{ FUNC("set_can_interact_flag", %d, 1) }`, tgt))
	if !ps.interact() {
		t.Fatal("talk: no target")
	}
	if hu, _ := sc.ents.Units.Get(ps.recno); rdI16(hu.Raw[:], unitOffInteractU) != tgt || ps.stats().Talks != 1 {
		t.Fatalf("talk: hero +0x2E3 = %d, want %d", rdI16(hu.Raw[:], unitOffInteractU), tgt)
	}
	runLiveScript(t, sc, fmt.Sprintf(`{ FUNC("set_can_interact_flag", %d, 0) }`, tgt))

	// Bribe: a hostile unit with the bribe flag 1.
	enemy := int16(1)
	if hero == 1 {
		enemy = 2
	}
	if !sc.Hostile(int(enemy), int(hero)) {
		t.Skip("nations not hostile")
	}
	u.NationID = enemy
	u.SyncToRaw()
	runLiveScript(t, sc, fmt.Sprintf(`{ FUNC("set_can_bribe_flag", %d, 1) }`, tgt))
	cost := bribeCost(rdI16(u.Raw[:], unitOffLevelI16), rdI32(u.Raw[:], unitOffTierInt), int(u.HP), unitCode(sc, u))
	sc.State().Gold = cost + 7
	// 0x4E8500 l.107-120: its targets and the targets pointing at it clear.
	putU16(u.Raw[:], unitOffTarget, uint16(ps.recno))
	putU16(u.Raw[:], unitOffTarget+4, uint16(ps.recno))
	var other int
	for _, rec := range ps.cb.order {
		if rec != tgt && int32(rec) != ps.recno {
			other = rec
			break
		}
	}
	ou, _ := sc.ents.Units.Get(int32(other))
	if ou != nil {
		putU16(ou.Raw[:], unitOffTarget, uint16(tgt))
		putU16(ou.Raw[:], unitOffTarget+4, uint16(tgt))
	}
	if !ps.interact() {
		t.Fatal("bribe: no target")
	}
	if rdI16(u.Raw[:], unitOffTarget) != 0 || rdI16(u.Raw[:], unitOffTarget+4) != 0 {
		t.Fatal("bribed unit kept its targets")
	}
	if ou != nil && (rdI16(ou.Raw[:], unitOffTarget) != 0 || rdI16(ou.Raw[:], unitOffTarget+4) != 0) {
		t.Fatal("a unit still targets the bribed unit")
	}
	// Ranking < 3 joins the hero's team (0x438F80) when the hero leads one.
	if hu, _ := sc.ents.Units.Get(ps.recno); rdI32(u.Raw[:], entities.UnitOffTier) < 3 && teamLeader(hu) && hu.Sub33 != nil {
		if rdI16(u.Raw[:], entities.UnitOffLeader) != int(ps.recno) {
			t.Fatalf("bribed unit not in the hero's team: leader %d", rdI16(u.Raw[:], entities.UnitOffLeader))
		}
	}
	if u.NationID != hero || rdI16(u.Raw[:], unitOffBribeFlag) != 2 || sc.State().Gold != 7 || ps.stats().Bribed != 1 {
		t.Fatalf("bribe: nation %d flag %d gold %d (cost %d)", u.NationID, rdI16(u.Raw[:], unitOffBribeFlag), sc.State().Gold, cost)
	}
	// i63 Q3.5: B+0x219 count and B+0x21D cost sum feed the script getters.
	if sc.Side().Get("bribed_count") != 1 || sc.Side().Get("bribed_cost") != cost {
		t.Fatalf("bribe counters: count %d cost %d (want 1, %d)", sc.Side().Get("bribed_count"), sc.Side().Get("bribed_cost"), cost)
	}
	// The next script pass rebuilds the actor and the combat unit on the new side.
	runTicks(ps, 1)
	a, cu := ps.mp.actorByRecno(int32(tgt)), ps.cb.get(tgt)
	if a == nil || cu == nil || a.nation != hero || ps.cb.nation(cu) != hero {
		t.Fatalf("bribed unit not rebuilt on the hero's side: actor %v cunit %v", a != nil, cu != nil)
	}
}

// TestBribeCost pins the i33 8.1 formula.
func TestBribeCost(t *testing.T) {
	for _, c := range []struct {
		level, tier, hp int
		code            string
		want            int
	}{
		{1, 0, 100, "X", 250},               // f clamps to 0.5: 100*5*0.5
		{31, 0, 100, "X", 1000},             // f = 2
		{26, 3, 80, "X", 1200},              // f = 1.5, BRI_CAPT
		{31, 0, 100, "MER_EX_ARCHER", 1600}, // * 1.6
	} {
		if got := bribeCost(c.level, c.tier, c.hp, c.code); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
}

// garrisonFacility picks a barrack facility whose rectangle is empty.
func garrisonFacility(t *testing.T, ps *playSession) *liveFacility {
	t.Helper()
	sc := ps.mp.script
	for _, f := range sc.fac.list {
		if f.Class == 1 && f.Place != 0 && f.rectEmpty(sc.ents) && ps.mp.stage.Contains(f.X, f.Y) {
			return f
		}
	}
	t.Skip("no empty barrack facility")
	return nil
}

// TestGarrisonSpawnerLive: facility_barrack_add_leader / _add_member through
// the script built-ins on mission 2; the spawner creates the leader on the
// next frame, nothing while it stands in the rectangle, and one member (in
// the leader's team) per frame once the rectangle is clear. The units become
// live actors.
func TestGarrisonSpawnerLive(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 2, true)
	sc := ps.mp.script
	f := garrisonFacility(t, ps)
	lt, ok := sc.utypes.ByCode("FRENCH_LIGHT_INFANTRY_CAPTAIN")
	mt, ok2 := sc.utypes.ByCode("FRENCH_LIGHT_INFANTRY")
	if !ok || !ok2 {
		t.Skip("unit types missing")
	}
	runLiveScript(t, sc, fmt.Sprintf(`{ INT f
		f = FUNC("search_facility_by_name", "%s")
		FUNC("facility_barrack_add_leader", f, %d, 77, 3, "Test Leader", "Leader")
		FUNC("facility_barrack_add_member", f, %d, 77, 2, 1) }`, f.Name, lt.ID, mt.ID))
	if f.g.LeaderType != lt.ID || len(f.g.Queue) != 1 {
		t.Fatalf("built-ins did not reach the facility: %+v", f.g)
	}
	runTicks(ps, 3)
	leader := f.g.LeaderRecno
	if leader == 0 || sc.fac.Spawned != 1 {
		t.Fatalf("leader not spawned: recno %d spawned %d", leader, sc.fac.Spawned)
	}
	a := ps.mp.actorByRecno(int32(leader))
	if a == nil {
		t.Fatal("leader has no live actor")
	}
	lu, _ := sc.ents.Units.Get(int32(leader))
	if pl, ok := sc.ents.Places.Get(int32(f.Place)); !ok || int(lu.NationID) != rdI32(pl.Raw[:], 0x26) {
		t.Fatalf("leader nation %d is not the owner place's", lu.NationID)
	}
	if rdI16(lu.Raw[:], unitOffGroupID) != 77 || lu.Sub33 == nil || lu.Raw[unitOffAIFlag] != 1 {
		t.Fatalf("leader set-up: group %d team %v ai %d", rdI16(lu.Raw[:], unitOffGroupID), lu.Sub33 != nil, lu.Raw[unitOffAIFlag])
	}
	// The leader stands in the rectangle: no member spawns.
	runTicks(ps, 5)
	if sc.fac.Spawned != 1 {
		t.Fatalf("member spawned into an occupied rectangle: %d", sc.fac.Spawned)
	}
	// Walk the leader out: exactly one member per frame while the rect is empty.
	a.pos[0] += 1000
	runTicks(ps, 2)
	if sc.fac.Spawned != 2 {
		t.Fatalf("after clearing: spawned %d, want 2", sc.fac.Spawned)
	}
	var member int
	for i := 1; i <= sc.ents.Units.Slots(); i++ {
		if u, ok := sc.ents.Units.Get(int32(i)); ok && i != leader && rdI16(u.Raw[:], unitOffGroupID) == 77 {
			member = i
			if rdI16(u.Raw[:], 0x37) != leader {
				t.Fatalf("member %d not in the leader's team (leader field %d)", i, rdI16(u.Raw[:], 0x37))
			}
		}
	}
	if member == 0 || ps.mp.actorByRecno(int32(member)) == nil {
		t.Fatalf("member %d has no live actor", member)
	}
}

// TestBarrackPendingFeedsGarrison: the barrack pending list releases one
// recruit at a time into the empty facility queue; the spawner creates it.
func TestBarrackPendingFeedsGarrison(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 2, true)
	sc := ps.mp.script
	f := garrisonFacility(t, ps)
	var wanted [6]int
	wanted[0] = 2
	gold := sc.State().Gold
	// +0x91 starts 0 and only barrack_set_recruit_list writes it (0x654F10):
	// link the barrack to its own facility as the script would.
	f.link = f.Recno
	sc.barrackConfirm(f, wanted, recruitUnassign, 30) // no leader
	if len(f.pending) != 1 || f.pending[0].Group != recruitUnassign || sc.State().Gold != gold-30 {
		t.Fatalf("confirm: pending %+v gold %d", f.pending, sc.State().Gold)
	}
	runTicks(ps, 1)
	if sc.fac.Spawned != 1 || len(f.pending) != 1 || f.pending[0].N != 1 {
		t.Fatalf("first recruit: spawned %d pending %+v", sc.fac.Spawned, f.pending)
	}
}

// TestPlacePoolRegenLive: the 0x4C3330 pool regen runs on the live places
// and gives the same pool at 2 ms and 33 ms frames away from the threshold.
func TestPlacePoolRegenLive(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 2, true)
	sc := ps.mp.script
	p, ok := sc.ents.Places.Get(1)
	if !ok {
		t.Skip("no place")
	}
	if rdI32(p.Raw[:], placeOffPool) != placePoolDefault || rdI32(p.Raw[:], placeOffPoolMax) != placePoolDefault {
		t.Fatalf("place pool defaults %d/%d", rdI32(p.Raw[:], placeOffPool), rdI32(p.Raw[:], placeOffPoolMax))
	}
	wrI32(p.Raw[:], placeOffPool, 10)
	wrI32(p.Raw[:], placeOffPoolTimer, 59990)
	runTicks(ps, 1)
	if rdI32(p.Raw[:], placeOffPool) != 11 {
		t.Fatalf("pool %d after the regen frame", rdI32(p.Raw[:], placeOffPool))
	}
	run := func(dt int, total int) int {
		wrI32(p.Raw[:], placeOffPool, 10)
		wrI32(p.Raw[:], placeOffPoolTimer, 0)
		for ms := 0; ms < total; ms += dt {
			ps.tickPlacePools(sc, dt)
		}
		return rdI32(p.Raw[:], placeOffPool)
	}
	for _, total := range []int{30000, 61000, 125000} {
		if a, b := run(2, total), run(33, total); a != b {
			t.Fatalf("%d ms: pool %d at 2 ms, %d at 33 ms", total, a, b)
		}
	}
}

// TestWorkshopQueueFrameLength: the workshop build timer completes at the
// same sample times at 2 ms and 33 ms frames; FIFO by stamp, 20 per type.
func TestWorkshopQueueFrameLength(t *testing.T) {
	run := func(dt int) []int {
		w := &workshopQueue{Types: []workshopType{{Type: 5, Need: 10, BuildMs: 3000}, {Type: 6, Need: 10, BuildMs: 1000}}, Workers: 100}
		w.enqueue(5, 1, 0, true)
		w.enqueue(6, 2, 0, true)
		var got, out []int
		next := 500
		for ms := 0; ms <= 6100; ms += dt {
			w.update(uint32(ms), func(typ, group int) { got = append(got, typ) }, nil, nil)
			if ms >= next { // the first frame at or past each 500 ms sample
				out = append(out, len(got))
				next += 500
			}
		}
		return append(out, got...)
	}
	a, b := run(2), run(33)
	if fmt.Sprint(a) != fmt.Sprint(b) {
		t.Fatalf("2 ms %v\n33 ms %v", a, b)
	}
	w := &workshopQueue{Types: []workshopType{{Type: 5, Need: 10, BuildMs: 3000}}, Workers: 100}
	for i := 0; i < 25; i++ {
		w.enqueue(5, 1, 0, true)
	}
	if len(w.Rows) != workshopMaxPerType || w.Types[0].Count != workshopMaxPerType {
		t.Fatalf("per-type cap: %d rows", len(w.Rows))
	}
	if w.enqueue(7, 1, 0, true) || (&workshopQueue{Types: w.Types, Workers: 5}).enqueue(5, 1, 0, true) {
		t.Fatal("unoffered type or short funds accepted")
	}
	gold := w.confirm(nil, 40, 100, 0, true)
	if gold != 60 {
		t.Fatalf("fund mode 0 pays from gold: %d", gold)
	}
	w.FundMode, w.Fund = PayWood, 50
	if gold := w.confirm(nil, 40, 100, 0, true); gold != 100 || w.Fund != 10 {
		t.Fatalf("fund mode 2 pays from the workshop fund: gold %d fund %d", gold, w.Fund)
	}
}

// TestSellPrice pins the i31 4.5 formula and the shop-kind rule.
func TestSellPrice(t *testing.T) {
	it := sellItem{Price: 100, Qty: 3, MaxQty: 4, Level: 5, MinLevel: 3, ItemType: 1, CanSell: true}
	if p, ok := sellPrice(it, 0.5, 1); !ok || p != 112 { // 100*0.5*0.75*3 = 112.5
		t.Fatalf("price %d %v", p, ok)
	}
	if _, ok := sellPrice(it, 0.5, 0); ok {
		t.Fatal("a potion shop bought a weapon")
	}
	it.ItemType = 0x17
	if _, ok := sellPrice(it, 0.5, 0); !ok {
		t.Fatal("a potion shop refused a potion")
	}
	it.CanSell = false
	if _, ok := sellPrice(it, 0.5, 0); ok {
		t.Fatal("CanSell 0 sold")
	}
	// 24-bit x87 chain (dis 0x6C731F-0x6C7375): 1*0.9f*(2/3)*5 rounds to
	// exactly 3.0 per float32 step; a float64 chain gives 2.99999992 -> 2.
	it = sellItem{Price: 1, Qty: 2, MaxQty: 3, Level: 5, MinLevel: 1, ItemType: 1, CanSell: true}
	if p, _ := sellPrice(it, 0.9, 1); p != 3 {
		t.Fatalf("float32 chain price %d, want 3", p)
	}
	// No zero guard: qty/0 = +inf, __ftol gives 0x80000000.
	it.MaxQty = 0
	if p, _ := sellPrice(it, 0.9, 1); p != math.MinInt32 {
		t.Fatalf("MaxQty 0 price %d, want 0x80000000", p)
	}
}

// TestScriptDeleteDropsUniqueLive: del_unit of a unit above level 3 drops its
// unique item on the floor once; a second delete of a unit with the same
// unique finds it lying there and drops nothing.
func TestScriptDeleteDropsUniqueLive(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 2, true)
	sc := ps.mp.script
	mk := func() int {
		u := sc.SpawnUnitByType(1, 2)
		up, _ := sc.ents.Units.Get(int32(u))
		up.X, up.Y, up.Z = 1234, 2345, 7
		up.SyncToRaw()
		wrI32(up.Raw[:], unitOffTierInt, 4)
		putU16(up.Raw[:], unitOffTreasure, 3)
		up.SyncFromRaw()
		return u
	}
	before := sc.ents.Items.LiveCount()
	runLiveScript(t, sc, fmt.Sprintf(`{ FUNC("del_unit", %d) }`, mk()))
	if sc.fac.UniqueDrops != 1 || sc.ents.Items.LiveCount() != before+1 {
		t.Fatalf("unique drop: drops %d items %d -> %d", sc.fac.UniqueDrops, before, sc.ents.Items.LiveCount())
	}
	runLiveScript(t, sc, fmt.Sprintf(`{ FUNC("del_unit", %d) }`, mk()))
	if sc.fac.UniqueDrops != 1 {
		t.Fatalf("second delete dropped again: %d", sc.fac.UniqueDrops)
	}
}

// TestHoldButtonLive: the HOLD strip button toggles the controlled hero in
// RTS mode (task saved and cued empty, then restored) and is ignored
// outside RTS mode; the HUD model shows the HOLD sprite set.
func TestHoldButtonLive(t *testing.T) {
	t.Parallel()
	eng, ps := bootPlay(t, 2, true)
	sc := ps.mp.script
	u, _ := sc.ents.Units.Get(ps.recno)
	wrI32(u.Raw[:], unitOffTaskRec, 12)
	wrI32(u.Raw[:], unitOffTaskP1, 4321)
	r := ui.HoldButtonRect(ui.Default, len(ps.holdSlots()), 0)
	x, y := float32(r.X+r.W/2), float32(r.Y+r.H/2)
	if ps.holdClick(x, y) {
		t.Fatal("hold toggled the controlled hero outside RTS mode")
	}
	ps.rts.Active = true
	if !ps.holdClick(x, y) || !unitOnHold(u.Raw[:]) || rdI32(u.Raw[:], unitOffTaskSave) != 12 {
		t.Fatalf("hold: task %d p1 %d saved %d", rdI32(u.Raw[:], unitOffTaskRec), rdI32(u.Raw[:], unitOffTaskP1), rdI32(u.Raw[:], unitOffTaskSave))
	}
	if h := eng.preview.hud; h != nil {
		if m := h.model(ps, 0); len(m.Slots) == 0 || !m.Slots[0].OnHold {
			t.Fatal("HUD model does not show the hold state")
		}
	}
	if !ps.holdClick(x, y) || unitOnHold(u.Raw[:]) || rdI32(u.Raw[:], unitOffTaskRec) != 12 || rdI32(u.Raw[:], unitOffTaskP1) != 4321 {
		t.Fatalf("resume: task %d p1 %d", rdI32(u.Raw[:], unitOffTaskRec), rdI32(u.Raw[:], unitOffTaskP1))
	}
	h := eng.preview.hud
	if h == nil {
		return
	}
	// In RTS mode the controlled hero's button is drawn.
	if s := ui.BuildHUD(h.assets, ui.Default, h.model(ps, 0)).String(); !strings.Contains(s, "RESUMEOT") {
		t.Fatal("no HOLD / RESUME button in RTS mode")
	}
	// The HUD input path: a real left click on the button (window pixels).
	fw, fh := eng.Window.FramebufferSize()
	wx, wy, found := 0, 0, false
	for py := 0; py < fh && !found; py++ {
		for px := 0; px < fw && !found; px++ {
			if cx, cy, ok := ui.Default.WindowToCanvas(float32(px), float32(py), fw, fh, eng.Rules.WidescreenUI); ok && r.Contains(cx, cy) {
				wx, wy, found = px, py, true
			}
		}
	}
	if !found {
		t.Skip("button not on the window")
	}
	in := keys()
	in.MouseX, in.MouseY = float64(wx), float64(wy)
	h.input(in, sc, ps)
	in.MouseDown[platform.MouseLeft] = true
	h.input(in, sc, ps)
	if !unitOnHold(u.Raw[:]) {
		t.Fatal("a click on the HUD button did not put the hero on hold")
	}
}

// TestAIGateOpenPostsToGate: a GATE_OPEN toggle event of the AI executor
// reaches the gate state machine.
func TestAIGateOpenPostsToGate(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 2, false)
	var g *structure.Structure
	for _, s := range ps.cb.structs.All() {
		if s.Proto.Class == structure.ClassGate {
			g = s
			break
		}
	}
	if g == nil || ps.ai == nil {
		t.Skip("no gate or AI")
	}
	runTicks(ps, 1)
	if ps.ai.gates == nil || ps.ai.gates(g.ID) != int(g.State) {
		t.Fatal("GATE_OPEN state reader not attached")
	}
	ps.ai.GateEvents = append(ps.ai.GateEvents, GateEvent{Gate: g.ID})
	runTicks(ps, 1)
	if g.State != structure.GateOpening {
		t.Fatalf("GATE_OPEN event: gate state %d", g.State)
	}
}

// TestGarrisonRallyOrderAndFollow: 0x467590 posts the block's order template
// +0x101 (set by facility_barrack_add_leader_order 0x654D70, whose fourth
// argument is not stored) on the leader and on each member, with deadline
// clock + the time-out; a member also gets the task FOLLOW_UNIT (10, prio 5)
// on the facility's +0x13C unit.
func TestGarrisonRallyOrderAndFollow(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 2, false)
	sc := ps.mp.script
	f := garrisonFacility(t, ps)
	lt, ok := sc.utypes.ByCode("FRENCH_LIGHT_INFANTRY_CAPTAIN")
	mt, ok2 := sc.utypes.ByCode("FRENCH_LIGHT_INFANTRY")
	if !ok || !ok2 || ps.ai == nil {
		t.Skip("unit types or AI missing")
	}
	runLiveScript(t, sc, fmt.Sprintf(`{ INT f
		f = FUNC("search_facility_by_name", "%s")
		FUNC("facility_barrack_add_leader", f, %d, 78, 3, "Rally Leader", "Leader")
		FUNC("facility_barrack_add_member", f, %d, 78, 2, 1)
		FUNC("facility_barrack_add_leader_order", f, "IDLE", 3, 99, 11, 22, 33, 44, 600000)
		FUNC("set_facility_follow_unit_recno", f, %d) }`, f.Name, lt.ID, mt.ID, ps.recno))
	if r := f.g.Rally; r.ID != ai.OrderIdle || r.Prio != 3 || r.P != [4]int{11, 22, 33, 44} || r.Timeout != 600000 || f.follow != int(ps.recno) {
		t.Fatalf("template %+v follow %d", r, f.follow)
	}
	clock := ps.ai.clock
	runTicks(ps, 3)
	leader := f.g.LeaderRecno
	if leader == 0 {
		t.Fatal("leader not spawned")
	}
	has := func(u int) bool {
		en := ps.ai.ents[u]
		if en == nil {
			return false
		}
		if c := en.cur; c != nil && c.ID == ai.OrderIdle && c.P == [4]int{11, 22, 33, 44} && c.Deadline >= clock+600000 {
			return true
		}
		return en.queue.Has(ai.OrderIdle)
	}
	if !has(leader) {
		t.Fatal("leader did not get the rally order")
	}
	if id, _ := ps.ai.taskOf(leader); id == ai.TaskFollowUnit {
		t.Fatal("the leader got the member's FOLLOW_UNIT task")
	}
	ps.mp.actorByRecno(int32(leader)).pos[0] += 1000
	runTicks(ps, 2)
	member := 0
	for i := 1; i <= sc.ents.Units.Slots(); i++ {
		if u, ok := sc.ents.Units.Get(int32(i)); ok && i != leader && rdI16(u.Raw[:], unitOffGroupID) == 78 {
			member = i
		}
	}
	if member == 0 || !has(member) {
		t.Fatalf("member %d did not get the rally order", member)
	}
	if id, p := ps.ai.taskOf(member); id != ai.TaskFollowUnit || p[0] != int(ps.recno) {
		t.Fatalf("member task %d %v, want FOLLOW_UNIT on the hero", id, p)
	}
}
