package engine

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	fscript "joanofarc/internal/format/script"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/input"
	"joanofarc/internal/resources"
)

// liveVM runs src once on the mission host and returns the VM for its
// variables.
func liveVM(t *testing.T, sc *missionScript, src string) *gscript.VM {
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
	return vm
}

func vmInt(t *testing.T, vm *gscript.VM, name string) int {
	t.Helper()
	v, ok := vm.Var(name)
	if !ok {
		t.Fatalf("no variable %s", name)
	}
	return v.AsInt()
}

// The bribe 0x4E8500 of a crew member seated at a valid engine (dq l.68-76):
// the engine's two slot entries and the unit's link are cleared, hand slot
// A is emptied (the slot weapon deleted) and 0x65B9B0 gives the unit its own
// weapons back; the unit then takes the hero's nation.
func TestBribeReleasesCrewSlotAndRearms(t *testing.T) {
	cb, eng, crew, _ := crewFixture(t, "BATTERING_RAM", "M")
	ps := cb.ps
	ps.cb = cb
	sc := ps.mp.script
	rt := &aiRuntime{ps: ps, cb: cb, ents: map[int]*aiEnt{}, hero: cb.hero}
	ps.ai = rt
	rt.ents[eng.rec] = &aiEnt{rec: eng.rec, act: eng.act}
	c := crew[0]
	rt.ents[c.rec] = &aiEnt{rec: c.rec, act: c.act}
	ents := ps.mp.ents
	ents.Items.Delete(int32(armCrew(t, cb, c)))
	r, _ := ents.Units.Get(int32(c.rec))
	putU16(r.Raw[:], unitOffHandA, 0)
	ut, _ := sc.unitsHost.utypes.ByID(1)
	ut.Def.AttachPoints[0].Weapon = "TORCH"
	arr := sc.Side().Attach[eng.rec]
	arr.Occ[0] = 0
	rt.Occupy(c.rec, eng.rec, 0)
	if handType(cb, c.rec, 0) != tTorch || arr.Occ[0] != c.rec {
		t.Fatalf("seated with the slot weapon: slot A %d, occ %v", handType(cb, c.rec, 0), arr.Occ)
	}
	putU16(r.Raw[:], unitOffBribeFlag, 1)
	r.NationID = 1
	sc.State().Gold = 1 << 20
	hero := interactHero{Recno: cb.hero, Controlled: cb.hero, Nation: 2}
	cand := []interactUnit{{Recno: c.rec, Pos: [3]float32{50, 0, 0}, Hostile: true, Hire: 1}}
	if !ps.bribe(hero, cand) {
		t.Fatal("no bribe target")
	}
	if rdI16(r.Raw[:], unitOffBribeFlag) != 2 || r.NationID != 2 {
		t.Fatalf("not bribed: flag %d nation %d", rdI16(r.Raw[:], unitOffBribeFlag), r.NationID)
	}
	if arr.Occ[0] != 0 || arr.Res[0] != 0 || rdI32(r.Raw[:], unitOffAttEngine) != 0 || rdI32(r.Raw[:], unitOffAttCache) != -1 {
		t.Fatalf("slot release: occ %v res %v engine %d", arr.Occ, arr.Res, rdI32(r.Raw[:], unitOffAttEngine))
	}
	if itemsOfType(cb, tTorch) != 0 || handType(cb, c.rec, 0) != tSword || handType(cb, c.rec, 1) != tShield {
		t.Fatalf("rearm: torches %d, slot A %d, slot B %d", itemsOfType(cb, tTorch), handType(cb, c.rec, 0), handType(cb, c.rec, 1))
	}
}

// gateFixture is a combat sim with a friendly unit f (the hero's nation 2)
// and a hostile unit e, both with an ENGATK and a RUSH row, and the live
// game hooks on the script host.
func gateFixture(t *testing.T) (*combatSim, *missionScript, *cunit, *cunit, *animation.ActionSet) {
	t.Helper()
	cb, _, _ := synthetic(t)
	ps := cb.ps
	ps.cb = cb
	h := &unitsHost{ents: ps.mp.ents, utypes: entities.BuildUnitTypeTable(&resources.UnitCatalogue{Units: []resources.UnitDef{{Code: "X"}}}, nil)}
	sc := &missionScript{unitsHost: h, changes: map[int32]bool{}}
	ps.mp.script = sc
	ps.wireGameHooks(sc, nil)
	set := &animation.ActionSet{Actions: []*animation.Action{
		{Row: resources.ActionRow{Position: "STAND", Movement: "ENGATK", ComboAvail: "N"}, HasClip: true},
		{Row: resources.ActionRow{Position: "STAND", Movement: "RUSH", ComboAvail: "N"}, HasClip: true},
	}}
	cb.cc.EgAtkMP, cb.cc.EgAtkHP = 40, 20
	mk := func(nation int16) *cunit {
		rec := ps.mp.ents.Units.Add(entities.Unit{NationID: nation})
		cu := &cunit{rec: int(rec), nation: nation, hp: 50, maxH: 50, ep: 100, maxE: 100,
			char: &animation.Character{Actions: set}, anim: animation.NewAnimator(animation.NewRig(nil, 1))}
		cb.units[int(rec)] = cu
		cb.order = append(cb.order, int(rec))
		return cu
	}
	return cb, sc, mk(2), mk(1), set
}

// An AI runtime without a play session (a unit fixture) asks the attack
// gates without panicking: the rows of its own combat units decide, with no
// skill tables.
func TestAttackGatesWithoutSession(t *testing.T) {
	cb, _, f, e, set := gateFixture(t)
	rt := &aiRuntime{cb: cb, ents: map[int]*aiEnt{f.rec: {rec: f.rec, nation: 2}, e.rec: {rec: e.rec, nation: 1}, cb.hero: {rec: cb.hero, nation: 2}}, hero: cb.hero}
	if rt.CanRush(f.rec) || rt.CanEnergyAttack(f.rec) {
		t.Fatal("closed rows open the gates")
	}
	if !rt.CanRush(e.rec) || !rt.CanEnergyAttack(e.rec) {
		t.Fatal("a unit hostile to the hero passes the shortcut")
	}
	set.Actions[0].Row.ComboAvail, set.Actions[1].Row.ComboAvail = "Y", "Y"
	if !rt.CanRush(f.rec) || !rt.CanEnergyAttack(f.rec) {
		t.Fatal("open rows (EP 100 >= 40, HP 50 > 3 * 10) close the gates")
	}
}

// can_rush_attack / can_energy_attack through the script VM on the live
// host (0x652B00 / 0x652C10, dis 0x652C85-0x652D6C): a hostile unit is 1;
// a friendly one needs EP >= the EP cost (40), HP > 3 * the HP cost (10),
// and an open row: COMBOAVAIL 'Y' or its own skill entry (RUSH_ATTACK
// taken, ENERGY_ATTACK learned >= 1). The AI asks the same gates.
func TestScriptAttackGatesLive(t *testing.T) {
	cb, sc, f, e, set := gateFixture(t)
	rt := &aiRuntime{ps: cb.ps, cb: cb, ents: map[int]*aiEnt{f.rec: {rec: f.rec}, e.rec: {rec: e.rec}, cb.hero: {rec: cb.hero}}, hero: cb.hero}
	ask := func() (int, int, int, int) {
		vm := liveVM(t, sc, fmt.Sprintf(`{ INT r INT en INT hr INT he
			r = FUNC("can_rush_attack", %d) en = FUNC("can_energy_attack", %d)
			hr = FUNC("can_rush_attack", %d) he = FUNC("can_energy_attack", %d) }`, f.rec, f.rec, e.rec, e.rec))
		r, en := vmInt(t, vm, "r"), vmInt(t, vm, "en")
		if (r == 1) != rt.CanRush(f.rec) || (en == 1) != rt.CanEnergyAttack(f.rec) {
			t.Fatalf("AI and script disagree: rush %d / %v, energy %d / %v", r, rt.CanRush(f.rec), en, rt.CanEnergyAttack(f.rec))
		}
		return r, en, vmInt(t, vm, "hr"), vmInt(t, vm, "he")
	}
	sc.unitsHost.main = cb.hero
	if r, en, hr, he := ask(); r != 0 || en != 0 || hr != 1 || he != 1 {
		t.Fatalf("closed rows: rush %d energy %d, hostile %d %d", r, en, hr, he)
	}
	set.Actions[0].Row.ComboAvail, set.Actions[1].Row.ComboAvail = "Y", "Y"
	if r, en, _, _ := ask(); r != 1 || en != 1 {
		t.Fatalf("open rows: rush %d energy %d", r, en)
	}
	f.ep = 39
	if _, en, _, _ := ask(); en != 0 {
		t.Fatal("EP 39 < cost 40")
	}
	f.ep, f.hp = 40, 30
	if _, en, _, _ := ask(); en != 0 {
		t.Fatal("HP 30 is not > 3 * 10")
	}
	f.hp = 31
	if _, en, _, _ := ask(); en != 1 {
		t.Fatal("EP 40 >= 40 and HP 31 > 30")
	}

	// Closed rows opened by the unit's own skill table.
	set.Actions[0].Row.ComboAvail, set.Actions[1].Row.ComboAvail = "N", "N"
	h := sc.unitsHost
	h.std, h.stdTry = &resources.STDSet{UpItem: []resources.UpItemRow{{Type: "RUSH_ATTACK"}, {Type: "ENERGY_ATTACK"}}}, true
	r, _ := h.ents.Units.Get(int32(f.rec))
	binary.LittleEndian.PutUint32(r.SubPtr4[:], 1)
	entry := func(item, slots, taken, learned int) (b [8]byte) {
		for i, v := range []int{item, slots, taken, learned} {
			binary.LittleEndian.PutUint16(b[2*i:], uint16(v))
		}
		return b
	}
	r.SubPtr4Arr = [][8]byte{entry(1, 2, 1, 0), entry(2, 1, 1, 1)}
	if r, en, _, _ := ask(); r != 1 || en != 1 {
		t.Fatalf("skills: rush %d energy %d", r, en)
	}
	r.SubPtr4Arr = [][8]byte{entry(1, 2, 0, 0), entry(2, 2, 1, 1)} // nothing taken; energy not complete
	if r, en, _, _ := ask(); r != 0 || en != 0 {
		t.Fatalf("untaken skills: rush %d energy %d", r, en)
	}
}

// get_default_weapon and drop_item_on_floor on the live mission host: the
// hands are filled from the unit's equipment, then the slot A item is
// cloned onto the floor at the pose of its own drawn model (0x65BCE0 reads
// the item argument's model, not the hand named by the slot argument) and
// the hand the slot argument names is emptied.
func TestScriptDefaultWeaponAndDropLive(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	sc := ps.mp.script
	var a *missionActor
	for _, c := range ps.mp.actors {
		r, ok := sc.ents.Units.Get(c.recno)
		if !ok || r.Equipment == nil || weaponKind(r.Equipment) != 1 || slotType(r.Equipment, eqSlot0) == 0 {
			continue
		}
		for _, w := range c.weapons {
			if !w.slotB {
				a = c
			}
		}
		if a != nil {
			break
		}
	}
	if a == nil {
		t.Skip("no actor with a kind 1 weapon set")
	}
	u := int(a.recno)
	r, _ := sc.ents.Units.Get(a.recno)
	putU16(r.Raw[:], unitOffHandA, 0)
	putU16(r.Raw[:], unitOffHandB, 0)
	vm := liveVM(t, sc, fmt.Sprintf(`{ INT ok ok = FUNC("get_default_weapon", %d) }`, u))
	item, valid := handItem(sc.ents, r, 0)
	itemB, _ := handItem(sc.ents, r, 1)
	if vmInt(t, vm, "ok") != 1 || !valid {
		t.Fatalf("get_default_weapon: ok %d, slot A item %d valid %v", vmInt(t, vm, "ok"), item, valid)
	}
	it, _ := sc.ents.Items.Get(int32(item))
	if typ := int(binary.LittleEndian.Uint16(it.Raw[itemOffType:])); typ != slotType(r.Equipment, eqSlot0) {
		t.Fatalf("slot A type %d, equipment %d", typ, slotType(r.Equipment, eqSlot0))
	}
	// Advance the play so the pose is a live animation frame.
	for i := 0; i < 5; i++ {
		ps.tick(33)
	}
	want, ok := ps.itemModelPose(item)
	if !ok {
		t.Fatal("no model pose for the drawn slot A item")
	}
	// The slot B hand (the slot argument) is not where the item is: either
	// it draws nothing or it draws elsewhere.
	other, okB := ps.itemModelPose(itemB)
	if okB && other.pos == want.pos {
		t.Fatalf("slot B item %d at the slot A pose %v", itemB, want.pos)
	}
	if want.pos == [3]float32{r.X, r.Y, r.Z} {
		t.Fatal("the slot A model pose is the unit position")
	}
	before := sc.ents.Items.Slots()
	// Item from slot A, slot argument 1: the clone takes the slot A item's
	// pose and slot B is emptied.
	vm = liveVM(t, sc, fmt.Sprintf(`{ INT d d = FUNC("drop_item_on_floor", %d, %d, 1) }`, u, item))
	if vmInt(t, vm, "d") != 1 {
		t.Fatal("drop_item_on_floor refused")
	}
	if _, still := sc.ents.Items.Get(int32(itemB)); (itemB != 0 && still) || rdI16(r.Raw[:], unitOffHandB) != 0 || rdI16(r.Raw[:], unitOffHandA) != item {
		t.Fatal("slot B (the slot argument) is emptied, its item deleted; slot A keeps its item")
	}
	var clone int32
	for i := 1; i <= sc.ents.Items.Slots(); i++ {
		if c, ok := sc.ents.Items.Get(int32(i)); ok && c.Tail != nil && int(binary.LittleEndian.Uint16(c.Raw[itemOffType:])) == slotType(r.Equipment, eqSlot0) && (i > before || i == itemB) {
			clone = int32(i)
		}
	}
	if clone == 0 {
		t.Fatal("no clone on the floor")
	}
	cl, _ := sc.ents.Items.Get(clone)
	if got := itemPos(cl); got != want.pos {
		t.Fatalf("clone position %v, slot A item model %v (slot B %v)", got, want.pos, other.pos)
	}
	if got := sc.floorPose(clone, itemPos(cl)); got.angles != want.angles {
		t.Fatalf("clone angles %v, item model %v", got.angles, want.angles)
	}
	if d := math.Hypot(float64(want.pos[0]-r.X), float64(want.pos[1]-r.Y)); d > 300 {
		t.Fatalf("hand pose %v far from the unit (%v, %v)", want.pos, r.X, r.Y)
	}
}

// 0x60C430 then 0x60BF40 give back the rotation of a rotation matrix.
func TestMatrixAnglesRoundTrip(t *testing.T) {
	for _, in := range [][3]float32{{0.3, -0.4, 1.1}, {-2, 0.2, -0.7}, {0, 0, 0}} {
		m := anglesRotation(in)
		got := anglesRotation(matrixAngles(m))
		for i := range m {
			if math.Abs(float64(m[i]-got[i])) > 1e-5 {
				t.Fatalf("angles %v: rotation %v, round trip %v", in, m, got)
			}
		}
	}
	// X axis on Z: the yaw comes from the Y axis image, roll 0.
	m := mgl32.Ident4()
	m.SetCol(0, mgl32.Vec4{0, 0, -1, 0})
	m.SetCol(2, mgl32.Vec4{1, 0, 0, 0})
	if a := matrixAngles(m); math.Abs(float64(a[0])) > 1e-6 || math.Abs(float64(a[1])-math.Pi/2) > 1e-6 || a[2] != 0 {
		t.Fatalf("degenerate angles %v", a)
	}
}

// The place queries count the garrison queue of the place's barrack on the
// live mission (0x4B79A0 adds every queued count, 0x4AB020 returns 1).
func TestPlaceQueriesSeeGarrisonLive(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 2, true)
	sc := ps.mp.script
	f := garrisonFacility(t, ps)
	pl, ok := sc.ents.Places.Get(int32(f.Place))
	if !ok {
		t.Skip("facility without a place")
	}
	pn := rdI32(pl.Raw[:], 0x26)
	name := ""
	for n, id := range nationSlots {
		if id == pn {
			name = n
		}
	}
	mt, ok := sc.utypes.ByCode("FRENCH_LIGHT_INFANTRY")
	if name == "" || !ok {
		t.Skip("place nation or unit type missing")
	}
	vm := liveVM(t, sc, fmt.Sprintf(`{ INT f INT a INT b INT n0 INT n
		f = FUNC("search_facility_by_name", "%s")
		a = FUNC("people_by_nation_exist_in_place", %d, "%s")
		n0 = FUNC("number_of_people_by_nation_in_place", %d, "%s")
		FUNC("facility_barrack_add_member", f, %d, 77, 3, 1)
		b = FUNC("people_by_nation_exist_in_place", %d, "%s")
		n = FUNC("number_of_people_by_nation_in_place", %d, "%s") }`, f.Name, f.Place, name, f.Place, name, mt.ID, f.Place, name, f.Place, name))
	if a, b := vmInt(t, vm, "a"), vmInt(t, vm, "b"); b != a+3 {
		t.Fatalf("queued 3: before %d after %d", a, b)
	}
	// The unit walk finds no unit of the nation in the place (n0 == 0, and
	// the queue adds no unit), so the 1 comes from the garrison walk alone.
	if n0, n := vmInt(t, vm, "n0"), vmInt(t, vm, "n"); n0 != 0 || n != 1 {
		t.Fatalf("number_of_people_by_nation_in_place: before the queue %d, after %d", n0, n)
	}
}

// bodyOffActor picks a drawn non-hero actor with idle and run clips and a
// second actor at least 400 units away (an on-mesh goal).
func bodyOffActor(t *testing.T, ps *playSession) (*missionActor, *missionActor) {
	t.Helper()
	for _, a := range ps.mp.actors {
		if a.recno == ps.recno || a.idle == nil || a.run == nil {
			continue
		}
		for _, b := range ps.mp.actors {
			if b != a && math.Hypot(float64(b.pos[0]-a.pos[0]), float64(b.pos[1]-a.pos[1])) >= 400 {
				return a, b
			}
		}
	}
	t.Skip("no actor pair")
	return nil, nil
}

// enable_unit_physic (0x5102A0) through the script VM, the walk through the
// engine's unit tick: with the physics on the planner walks the unit; off,
// a walking unit stops on the saved position +0x3CD and idles; a new move
// request then walks straight at the goal with no ground snap (z follows
// the goal z, 0x4F0B50); back on, the planner walks it again.
func TestEnableUnitPhysicLive(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	sc := ps.mp.script
	a, b := bodyOffActor(t, ps)
	u := int(a.recno)
	physic := func(on int) {
		vm := liveVM(t, sc, fmt.Sprintf(`{ INT r r = FUNC("enable_unit_physic", %d, %d) }`, u, on))
		if vmInt(t, vm, "r") != 1 {
			t.Fatal("enable_unit_physic refused")
		}
	}
	if !ps.mp.orderMove(a, b.pos) {
		t.Skip("no route")
	}
	start := a.pos
	runTicks(ps, 5)
	if a.pos == start || a.mover == nil {
		t.Fatalf("physics on: the unit walks (%v -> %v)", start, a.pos)
	}

	physic(0)
	saved := a.pos
	runTicks(ps, 5)
	if a.mover != nil || a.pos != saved {
		t.Fatalf("physics off: stopped at %v, now %v (mover %v)", saved, a.pos, a.mover != nil)
	}

	goal := [3]float32{saved[0] + 600, saved[1], saved[2] + 300}
	a.heading = 0 // facing +x: no turn stall
	if !ps.mp.orderMove(a, goal) {
		t.Fatal("body-less move refused")
	}
	runTicks(ps, 4)
	if a.pos[0] <= saved[0] || a.pos[1] != saved[1] || a.pos[2] <= saved[2] {
		t.Fatalf("body-less walk: %v from %v toward %v", a.pos, saved, goal)
	}
	if r, _ := sc.ents.Units.Get(a.recno); rdF32(r.Raw[:], unitOffBodyGoal) != goal[0]+ps.mp.stage.Origin[0] {
		t.Fatal("0x505DD0 stores the goal at +0x3CD")
	}

	physic(1)
	if !ps.mp.orderMove(a, b.pos) {
		t.Skip("no route back")
	}
	from := a.pos
	runTicks(ps, 5)
	if a.pos == from {
		t.Fatal("physics back on: the planner walks the unit")
	}
	if g := ps.mp.stage.Nav.GroundHeight(a.pos[0], a.pos[1], a.pos[2]); math.Abs(float64(g-a.pos[2])) > 1 {
		t.Fatalf("physics on: z %v snaps to the ground %v", a.pos[2], g)
	}
}

// The body-less walk covers the same ground in 330 frames of 2 ms as in 20
// frames of 33 ms.
func TestBodyOffWalkFrameLength(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	a, _ := bodyOffActor(t, ps)
	r, _ := ps.mp.ents.Units.Get(a.recno)
	wrI32(r.Raw[:], unitOffBodyOff, 1)
	start := a.pos
	goal := [3]float32{start[0] + 2000, start[1], start[2] + 500}
	walk := func(dt, n int) [3]float32 {
		a.pos, a.heading, a.mover = start, 0, nil
		if !ps.mp.orderMove(a, goal) {
			t.Fatal("move refused")
		}
		for i := 0; i < n; i++ {
			ps.mp.advanceUnits(dt)
		}
		return a.pos
	}
	p2, p33 := walk(2, 330), walk(33, 20)
	if p33[0]-start[0] < 50 {
		t.Fatalf("barely moved: %v", p33)
	}
	for k := range p2 {
		if math.Abs(float64(p2[k]-p33[k])) > 1 {
			t.Fatalf("2 ms %v vs 33 ms %v", p2, p33)
		}
	}
}

// The unit form of change_camera_in_cut_scene (0x6CD720) aims the live cut
// camera at the unit's position with z + 50.0.
func TestChangeCameraUnitFormLive(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	sc := ps.mp.script
	a, _ := bodyOffActor(t, ps)
	runTicks(ps, 1)
	vm := liveVM(t, sc, fmt.Sprintf(`{ INT r FUNC("set_cut_scene_flag", 1) r = FUNC("change_camera_in_cut_scene", 0, %d, 350, -95, 20) }`, a.recno))
	if vmInt(t, vm, "r") != 1 {
		t.Fatal("change_camera refused")
	}
	at := a.pos
	runTicks(ps, 1)
	p := ps.cam.Pose
	if p.X != at[0] || p.Y != at[1] || p.Z != at[2]+50 || p.Dist != 350 {
		t.Fatalf("camera %+v, unit %v", p, at)
	}
}

// pastOpening runs the mission until its script's opening cut scene has
// started and ended. The opening block calls set_idle on the hero
// (0x508B90(0, 1)), which ends a walk ordered before it, so the hero walk
// tests order theirs afterwards.
func pastOpening(t *testing.T, ps *playSession) {
	t.Helper()
	seen := false
	for i := 0; i < 2000; i++ {
		runTicks(ps, 1)
		if ps.cutActive() {
			seen = true
		} else if seen {
			return
		}
	}
	t.Fatalf("the opening cut scene did not start and end (started %v)", seen)
}

// heroBodyOff switches the controlled hero's physics off through the script
// VM (enable_unit_physic 0x5102A0 flag 0) and orders the hero's walk to the
// stage-local goal (the walker, the hero's path walk 0x52DAA0).
func heroBodyOff(t *testing.T, ps *playSession, goal [3]float32) {
	t.Helper()
	vm := liveVM(t, ps.mp.script, fmt.Sprintf(`{ INT r r = FUNC("enable_unit_physic", %d, 0) }`, ps.recno))
	if vmInt(t, vm, "r") != 1 {
		t.Fatal("enable_unit_physic refused")
	}
	if !ps.IssueOrder(input.OrderRequest{Task: input.TaskRTSMoveTo, Kind: input.RTSKindGround, Units: []int32{ps.recno}, Point: goal}) {
		t.Fatal("hero move refused")
	}
}

// With +0x3B8 set the controlled hero's path walk is the body-less step of
// 0x4F0B50 like any unit's: the goal goes to +0x3CD, the hero walks straight
// at it with z following the goal z (no ground snap), and within 5.0 it is
// put on the goal and idles.
func TestHeroBodyOffWalkLive(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 2, true)
	pastOpening(t, ps)
	ps.heading = 0
	ps.placeHero()
	start := ps.pos
	goal := [3]float32{start[0] + 600, start[1], start[2] + 300}
	heroBodyOff(t, ps, goal)
	r, _ := ps.mp.ents.Units.Get(ps.recno)
	if rdF32(r.Raw[:], unitOffBodyGoal) != goal[0]+ps.mp.stage.Origin[0] || rdF32(r.Raw[:], unitOffBodyGoal+8) != goal[2] {
		t.Fatal("0x505DD0 stores the hero's goal at +0x3CD")
	}
	runTicks(ps, 4)
	if ps.pos[0] <= start[0] || ps.pos[1] != start[1] || ps.pos[2] <= start[2] {
		t.Fatalf("body-less hero walk: %v from %v toward %v", ps.pos, start, goal)
	}
	if g := ps.mp.stage.Nav.GroundHeight(ps.pos[0], ps.pos[1], ps.pos[2]); math.Abs(float64(g-ps.pos[2])) < 1 && math.Abs(float64(start[2]-g)) < 1 {
		t.Fatalf("the hero's z %v snapped to the ground %v", ps.pos[2], g)
	}
	for i := 0; i < 400 && ps.mp.walker.moving; i++ {
		runTicks(ps, 1)
	}
	if ps.mp.walker.moving || ps.pos != goal {
		t.Fatalf("hero at %v (moving %v), goal %v", ps.pos, ps.mp.walker.moving, goal)
	}
	if u, _ := ps.mp.ents.Units.Get(ps.recno); u.Z != goal[2] {
		t.Fatalf("hero record z %v, goal %v", u.Z, goal[2])
	}
}

// The hero's body-less walk covers the same ground in 330 frames of 2 ms as
// in 20 frames of 33 ms.
func TestHeroBodyOffWalkFrameLength(t *testing.T) {
	t.Parallel()
	walk := func(dt, n int) ([3]float32, [3]float32) {
		_, ps := bootPlay(t, 2, true)
		pastOpening(t, ps)
		ps.heading = 0
		ps.placeHero()
		start := ps.pos
		heroBodyOff(t, ps, [3]float32{start[0] + 2000, start[1], start[2] + 500})
		for i := 0; i < n; i++ {
			ps.feed(keys())
			ps.tick(dt)
		}
		return start, ps.pos
	}
	s2, p2 := walk(2, 330)
	s33, p33 := walk(33, 20)
	if s2 != s33 || p33[0]-s33[0] < 50 {
		t.Fatalf("start %v / %v, moved to %v", s2, s33, p33)
	}
	for k := range p2 {
		if math.Abs(float64(p2[k]-p33[k])) > 1 {
			t.Fatalf("2 ms %v vs 33 ms %v", p2, p33)
		}
	}
}

// The engine's hand fill (0x65B9B0 through redrawWeapons) right after the
// hero was placed keeps the new position: neither the fill nor a script
// Touch of the hero reverts it to stale record bytes.
func TestRedrawWeaponsKeepsPlacedHero(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 2, true)
	runTicks(ps, 1)
	ps.pos = [3]float32{ps.pos[0] + 123, ps.pos[1] - 45, ps.pos[2] + 6}
	ps.heading = 77
	ps.placeHero()
	u, _ := ps.mp.ents.Units.Get(ps.recno)
	want := [4]float32{u.X, u.Y, u.Z, u.Heading}
	ps.cb.redrawWeapons(int(ps.recno), false)
	if got := [4]float32{u.X, u.Y, u.Z, u.Heading}; got != want {
		t.Fatalf("after the redraw %v, placed %v", got, want)
	}
	ps.mp.script.Touch(gscript.TabUnit, int(ps.recno))
	if got := [4]float32{u.X, u.Y, u.Z, u.Heading}; got != want {
		t.Fatalf("after a script Touch %v, placed %v", got, want)
	}
}

// drop_item_on_floor on the controlled hero's slot A item: the clone takes
// the pose of the weapon the hero body draws (actorPreview.weapon at its
// bone), not the hero's own position.
func TestDropItemOnFloorHeroLive(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	sc := ps.mp.script
	if ps.hero == nil || ps.hero.weapon == nil {
		t.Skip("hero draws no slot A weapon")
	}
	r, _ := sc.ents.Units.Get(ps.recno)
	vm := liveVM(t, sc, fmt.Sprintf(`{ INT ok ok = FUNC("get_default_weapon", %d) }`, ps.recno))
	item, valid := handItem(sc.ents, r, 0)
	if vmInt(t, vm, "ok") != 1 || !valid {
		t.Skip("hero holds no slot A item")
	}
	runTicks(ps, 3)
	want, ok := ps.itemModelPose(item)
	if !ok {
		t.Fatal("no model pose for the hero's slot A item")
	}
	if want.pos == [3]float32{r.X, r.Y, r.Z} {
		t.Fatal("the hero's slot A model pose is the hero position")
	}
	before := sc.ents.Items.Slots()
	vm = liveVM(t, sc, fmt.Sprintf(`{ INT d d = FUNC("drop_item_on_floor", %d, %d, 0) }`, ps.recno, item))
	if vmInt(t, vm, "d") != 1 || rdI16(r.Raw[:], unitOffHandA) != 0 {
		t.Fatal("drop_item_on_floor on the hero")
	}
	for i := sc.ents.Items.Slots(); i >= 1; i-- {
		if c, ok := sc.ents.Items.Get(int32(i)); ok && c.Tail != nil && (i > before || i == item) {
			if got := itemPos(c); got != want.pos {
				t.Fatalf("clone at %v, hero weapon model %v", got, want.pos)
			}
			return
		}
	}
	t.Fatal("no clone on the floor")
}
