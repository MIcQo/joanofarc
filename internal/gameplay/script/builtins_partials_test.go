package script

import "testing"

// partialsHost is the in-memory unit host with the optional equipment,
// floor, attack-gate and garrison extensions.
type partialsHost struct {
	*gameFake
	sets      map[int][4]int // kind, slot A, slot B, bow
	placed    [][3]int       // clone, item, unit
	rush, eng map[int]bool
	garrisons map[int][]PlaceGarrison
}

func newPartials() *partialsHost {
	return &partialsHost{gameFake: &gameFake{m8bHost: newM8b()}, sets: map[int][4]int{},
		rush: map[int]bool{}, eng: map[int]bool{}, garrisons: map[int][]PlaceGarrison{}}
}

func (p *partialsHost) UnitWeaponSet(u int) (int, int, int, int) {
	s := p.sets[u]
	return s[0], s[1], s[2], s[3]
}
func (p *partialsHost) PlaceDroppedItem(clone, item, u int) bool {
	p.placed = append(p.placed, [3]int{clone, item, u})
	return true
}
func (p *partialsHost) RushAttackGate(u int) bool             { return p.rush[u] }
func (p *partialsHost) EnergyAttackGate(u int) bool           { return p.eng[u] }
func (p *partialsHost) PlaceGarrisons(pl int) []PlaceGarrison { return p.garrisons[pl] }
func (p *partialsHost) handType(u, off int) (item, typ int)   { return p.itemAt(unitRec(p, u).i16(off)) }
func (p *partialsHost) itemAt(i int) (int, int) {
	if r := tabRec(p, TabItem, i); r != nil {
		return i, r.i16(iType)
	}
	return i, -1
}

// get_default_weapon fills the hands from the weapon set (0x65B9B0): kind 1
// slots A and B, kind 2 only slot B from the bow slot; valid items stay,
// deleted ones are re-made; the host refresh runs after the fill.
func TestGetDefaultWeaponFillsHandsFromWeaponSet(t *testing.T) {
	h := newPartials()
	a := h.unit("A", 1, 1)
	b := h.unit("B", 1, 1)
	c := h.unit("C", 1, 1)
	h.sets[a] = [4]int{1, 5, 6, 7}
	h.sets[b] = [4]int{2, 5, 6, 7}
	vm := run(t, h, `INT x INT y INT z INT bad`, `x = FUNC("get_default_weapon", 1) y = FUNC("get_default_weapon", 2)
		z = FUNC("get_default_weapon", 3) bad = FUNC("get_default_weapon", 9)`)
	ints(t, vm, map[string]int{"x": 1, "y": 1, "z": 1, "bad": 0})
	if _, ta := h.handType(a, uHandA); ta != 5 {
		t.Fatalf("kind 1 slot A type %d", ta)
	}
	if _, tb := h.handType(a, uHandB); tb != 6 {
		t.Fatalf("kind 1 slot B type %d", tb)
	}
	if unitRec(h, b).i16(uHandA) != 0 {
		t.Fatal("kind 2 leaves slot A alone")
	}
	if _, tb := h.handType(b, uHandB); tb != 7 {
		t.Fatalf("kind 2 slot B from the bow slot: %d", tb)
	}
	if unitRec(h, c).i16(uHandA) != 0 || unitRec(h, c).i16(uHandB) != 0 {
		t.Fatal("kind 0 touches nothing")
	}
	if len(h.defaulted) != 3 {
		t.Fatalf("refresh hook after the fill: %v", h.defaulted)
	}
	keepA := unitRec(h, a).i16(uHandA)
	oldB := unitRec(h, a).i16(uHandB)
	h.DeleteItem(oldB) // an invalid slot B item is re-made, a valid slot A item kept
	run(t, h, `INT x`, `x = FUNC("get_default_weapon", 1)`)
	if unitRec(h, a).i16(uHandA) != keepA {
		t.Fatal("a valid item is kept")
	}
	if i, tb := h.handType(a, uHandB); tb != 6 || i == oldB {
		t.Fatalf("slot B re-made: item %d type %d", i, tb)
	}
}

// drop_item_on_floor (0x65BCE0): a clone of the item's type goes to the
// floor through the host, then the hand slot is emptied and the held item
// deleted.
func TestDropItemOnFloorClonesAndEmptiesHand(t *testing.T) {
	h := newPartials()
	u := h.unit("A", 1, 1)
	held := h.NewItem(4)
	unitRec(h, u).s16(uHandB, held)
	vm := run(t, h, `INT r INT bad INT nou`, `r = FUNC("drop_item_on_floor", 1, 1, 1)
		bad = FUNC("drop_item_on_floor", 1, 9, 1) nou = FUNC("drop_item_on_floor", 7, 2, 0)`)
	ints(t, vm, map[string]int{"r": 1, "bad": 0, "nou": 0})
	if len(h.placed) != 1 || h.placed[0][1] != held || h.placed[0][2] != u {
		t.Fatalf("placement %v", h.placed)
	}
	clone := h.placed[0][0]
	if clone == held {
		t.Fatal("the clone is a new item")
	}
	if _, typ := h.itemAt(clone); typ != 4 {
		t.Fatalf("clone type %d", typ)
	}
	if unitRec(h, u).i16(uHandB) != 0 || tabRec(h, TabItem, held) != nil {
		t.Fatal("0x50A480(0, 0, 1, 0) empties slot B and deletes the held item")
	}
}

// can_rush_attack / can_energy_attack: hostile to the main character is 1,
// otherwise the host's gate decides; an invalid unit is 0.
func TestRushEnergyAttackGates(t *testing.T) {
	h := newPartials()
	friend := h.unit("F", 1, 1)
	h.main = h.unit("HERO", 1, 1)
	foe := h.unit("E", 2, 1)
	h.eng[friend] = true
	vm := run(t, h, `INT r1 INT e1 INT r2 INT e2 INT bad`, `r1 = FUNC("can_rush_attack", 1) e1 = FUNC("can_energy_attack", 1)
		r2 = FUNC("can_rush_attack", 3) e2 = FUNC("can_energy_attack", 3) bad = FUNC("can_energy_attack", 9)`)
	ints(t, vm, map[string]int{"r1": 0, "e1": 1, "r2": 1, "e2": 1, "bad": 0})
	h.rush[friend], h.eng[friend] = true, false
	vm = run(t, h, `INT r1 INT e1`, `r1 = FUNC("can_rush_attack", 1) e1 = FUNC("can_energy_attack", 1)`)
	ints(t, vm, map[string]int{"r1": 1, "e1": 0})
	_ = foe
}

// The place queries walk the place's class-1 facilities after the units
// (0x4A65D0 / 0x4A8C20 / 0x4AB020 / 0x4B79A0): a queue entry with a count
// (or after a leader type) gives 1, leader-only facilities add up, and the
// place nation must be hostile to the unit (or equal the asked nation).
func TestPlaceQueriesCountGarrisons(t *testing.T) {
	h := newPartials()
	en, fr := h.nation(), h.nation() // ENGLISH 1, FRENCH 2
	rec(h.recs[TabNation][en-1]).s8(relSub(nil, fr)+1, 1)
	rec(h.recs[TabNation][fr-1]).s8(relSub(nil, en)+1, 1)
	pl := h.place("P", en, [6]float32{0, 0, -10, 100, 100, 10})
	u := h.unit("F", fr, 1)
	unitRec(h, u).sf32(uPos, 500) // outside the place
	q := `INT e INT f INT n INT p INT g`
	body := `e = FUNC("enemy_exist_in_place", 1, 1) f = FUNC("fightable_enemy_exist_in_place", 1, 1)
		n = FUNC("number_of_people_by_nation_in_place", 1, "ENGLISH") p = FUNC("people_by_nation_exist_in_place", 1, "ENGLISH")
		g = FUNC("general_by_nation_exist_in_place", 1, "ENGLISH")`
	vm := run(t, h, q, body)
	ints(t, vm, map[string]int{"e": 0, "f": 0, "n": 0, "p": 0, "g": 0})

	h.garrisons[pl] = []PlaceGarrison{{Leader: 0, Counts: []int{0, 3}}}
	vm = run(t, h, q, body)
	ints(t, vm, map[string]int{"e": 1, "f": 1, "n": 1, "p": 3, "g": 0})

	// Two leader-only facilities: no entry resets the running value.
	h.garrisons[pl] = []PlaceGarrison{{Leader: 7}, {Leader: 8}}
	vm = run(t, h, q, body)
	ints(t, vm, map[string]int{"e": 2, "f": 2, "n": 2, "p": 2, "g": 0})

	// A zero entry after the leader resets it.
	h.garrisons[pl] = []PlaceGarrison{{Leader: 7, Counts: []int{-1}}, {Counts: []int{0}}}
	vm = run(t, h, q, body)
	ints(t, vm, map[string]int{"e": 0, "n": 0, "p": 0})

	// A friendly place nation: the enemy queries skip the facilities.
	h.garrisons[pl] = []PlaceGarrison{{Leader: 7}}
	rec(h.recs[TabPlace][pl-1]).s32(pNation, fr)
	vm = run(t, h, q, body)
	ints(t, vm, map[string]int{"e": 0, "f": 0, "n": 0, "p": 0})
	vm = run(t, h, `INT n`, `n = FUNC("number_of_people_by_nation_in_place", 1, "FRENCH")`)
	ints(t, vm, map[string]int{"n": 1})

	// No unit grid (+0x1DE == 0): 0 before any walk.
	rec(h.recs[TabPlace][pl-1]).s32(pActive, 0)
	vm = run(t, h, `INT n`, `n = FUNC("number_of_people_by_nation_in_place", 1, "FRENCH")`)
	ints(t, vm, map[string]int{"n": 0})
}

// change_camera_in_cut_scene with five arguments is the unit form 0x65B030
// -> 0x6CD720: the target is the unit's position with z + 50.0 and the pose
// command is built like the seven-argument form's; an invalid unit gives 0
// and leaves the cut scene alone.
func TestChangeCameraUnitForm(t *testing.T) {
	h := newPartials()
	u := h.unit("A", 1, 1)
	h.at(u, 100, 200, 30)
	w := h.World()
	w.startCut(0, false, false)
	vm := run(t, h, `INT bad`, `bad = FUNC("change_camera_in_cut_scene", 1, 9, 350, -95, 20)`)
	ints(t, vm, map[string]int{"bad": 0})
	if w.Cut.State != 2 || len(w.DrainCamera()) != 0 {
		t.Fatalf("invalid unit changed the cut scene: state %d", w.Cut.State)
	}
	vm = run(t, h, `INT a`, `a = FUNC("change_camera_in_cut_scene", 1, 1, 350, -95, 20)`)
	ints(t, vm, map[string]int{"a": 1})
	cmds := w.DrainCamera()
	if w.Cut.State != 3 || len(cmds) != 1 || !cmds[0].Move || !cmds[0].HasPose {
		t.Fatalf("state %d, commands %+v", w.Cut.State, cmds)
	}
	if want := [6]float64{100, 200, 80, 350, -95, 20}; cmds[0].Pose != want {
		t.Fatalf("pose %v, want %v", cmds[0].Pose, want)
	}
}

// The dispatcher reads arguments 1..7 for any count other than 5 (0x649920
// case 0x12E): 6 arguments (or fewer than 5) miss one and change nothing;
// 7 arguments are the pose form 0x65B070 -> 0x6CCF00.
func TestChangeCameraArgumentCounts(t *testing.T) {
	h := newPartials()
	w := h.World()
	w.startCut(0, false, false)
	vm := run(t, h, `INT six INT four`, `six = FUNC("change_camera_in_cut_scene", 1, 10, 20, 30, 350, -95)
		four = FUNC("change_camera_in_cut_scene", 1, 10, 20, 30)`)
	ints(t, vm, map[string]int{"six": 0, "four": 0})
	if w.Cut.State != 2 || w.Cut.CamMove || len(w.DrainCamera()) != 0 {
		t.Fatalf("a short call changed the cut scene: state %d move %v", w.Cut.State, w.Cut.CamMove)
	}
	vm = run(t, h, `INT seven`, `seven = FUNC("change_camera_in_cut_scene", 0, 10, 20, 30, 350, -95, 20)`)
	ints(t, vm, map[string]int{"seven": 1})
	cmds := w.DrainCamera()
	if len(cmds) != 1 || !cmds[0].HasPose || cmds[0].Pose != [6]float64{10, 20, 30, 350, -95, 20} {
		t.Fatalf("seven-argument pose: %+v", cmds)
	}
}
