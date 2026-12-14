package engine

import (
	"fmt"
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/gameplay/structure"
)

// eSearchPair boots mission 1 and returns a hostile AI searcher with the
// hero placed 150 units from it, its target cleared.
func eSearchPair(t *testing.T) (*playSession, *aiEnt, *aiEnt) {
	t.Helper()
	_, ps := bootPlay(t, 1, false)
	rt := ps.ai
	hero := rt.ents[rt.hero]
	var me *aiEnt
	for _, rec := range rt.order {
		en := rt.ents[rec]
		if en.act != nil && !en.dead && en.class != 8 && rt.hostile(en, hero) {
			me = en
			break
		}
	}
	if me == nil {
		t.Skip("no hostile AI unit")
	}
	o := ps.mp.stage.Origin
	placeHeroAt(ps, [3]float32{me.act.pos[0] + o[0] + 150, me.act.pos[1] + o[1], me.act.pos[2]}, 0)
	ps.ai.syncRecords()
	return ps, me, hero
}

// 0x54B480 l.350-372 'E' scan gates on the live search: the hero is found
// while its prisoner byte +0x2E1 is 0 or 1, skipped at 2 (dis 0x54C056 reads
// the candidate's flag), and skipped when its type lacks TRIGGER_ATTACK
// (type +0x11C & 1). The final 51% roll may leave the target unwritten, so
// the returned recno is checked.
func TestPlayESearchPrisonerAndTriggerGates(t *testing.T) {
	t.Parallel()
	ps, me, hero := eSearchPair(t)
	rt := ps.ai
	r := rt.rec(hero.rec)
	find := func() int {
		me.target = 0
		return rt.Search(me.rec, "E", 300)
	}
	if got := find(); got != hero.rec {
		t.Fatalf("hero not found: %d", got)
	}
	r.Raw[unitOffPrisoner] = 1
	if got := find(); got != hero.rec {
		t.Fatalf("prisoner flag 1 must still be a target: %d", got)
	}
	r.Raw[unitOffPrisoner] = 2
	if got := find(); got == hero.rec {
		t.Fatal("prisoner flag 2 must not be a target")
	}
	r.Raw[unitOffPrisoner] = 0
	if hero.noAtkTrig {
		t.Fatal("JOAN_OF_ARC has TRIGGER_ATTACK")
	}
	hero.noAtkTrig = true
	if got := find(); got == hero.rec {
		t.Fatal("a type without TRIGGER_ATTACK must not be a target")
	}
	hero.noAtkTrig = false
	// Shipped types: horses carry no TRIGGER_ATTACK (unit.res TriggerType).
	sc := ps.mp.script
	if ut, ok := sc.utypes.ByCode("HORSE_01"); ok && ut.Def.TriggerMask&1 != 0 {
		t.Fatalf("HORSE_01 mask %#x", ut.Def.TriggerMask)
	}
	if ut, ok := sc.utypes.ByCode("JOAN_OF_ARC"); !ok || ut.Def.TriggerMask&1 == 0 {
		t.Fatal("JOAN_OF_ARC lacks TRIGGER_ATTACK")
	}
}

// 0x54B480 l.155-163 / l.373-385: a unit crewing a BATTERING_RAM (kind 11)
// on an 'F' slot is neither kept nor found by the 'E' search; on an 'M'
// slot it is.
func TestPlayESearchRamOperatorSkipped(t *testing.T) {
	t.Parallel()
	ps, me, hero := eSearchPair(t)
	rt := ps.ai
	sc := ps.mp.script
	ram, fSlot, mSlot := 0, -1, -1
	for _, ut := range sc.utypes.Types {
		if specialKind(ut.Def.Raw["special"]) != 11 {
			continue
		}
		for i, ap := range ut.Def.AttachPoints {
			switch slotKind(ap.Usage) {
			case 2:
				fSlot = i
			case 1:
				mSlot = i
			}
		}
		ram = ut.ID
		break
	}
	if ram == 0 || fSlot < 0 || mSlot < 0 {
		t.Skip("no battering ram type with F and M slots")
	}
	// Borrow a friendly record far away as the engine: give it the ram type.
	var w int
	for _, rec := range rt.order {
		if rec != me.rec && rt.rec(rec) != nil {
			w = rec
		}
	}
	wr := rt.rec(w)
	wr.Raw[entities.UnitOffType], wr.Raw[entities.UnitOffType+1] = byte(ram), byte(ram>>8)
	hr := rt.rec(hero.rec)
	wrI32(hr.Raw[:], unitOffAttEngine, w)
	wrI32(hr.Raw[:], unitOffAttIndex, fSlot)
	me.target = hero.rec
	for i := 0; i < 20; i++ {
		if got := rt.Search(me.rec, "E", 300); got == hero.rec {
			t.Fatalf("F operator of a ram found (try %d)", i)
		}
		if me.target == hero.rec {
			t.Fatal("F operator of a ram kept")
		}
	}
	wrI32(hr.Raw[:], unitOffAttIndex, mSlot)
	me.target = 0
	if got := rt.Search(me.rec, "E", 300); got != hero.rec {
		t.Fatalf("M crew of a ram must be found: %d", got)
	}
}

// 0x527F10: a unit whose prisoner byte +0x2E1 is non-zero refuses every task;
// give_task after set_prisoner(u, 2) leaves the task unchanged, and after
// free_prisoner the same call is stored.
func TestPlayGiveTaskRefusedWhilePrisoner(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	sc := ps.mp.script
	u := ps.ai.order[0]
	r := ps.ai.rec(u)
	before := rdI32(r.Raw[:], entities.UnitOffTask)
	runLiveScript(t, sc, fmt.Sprintf(`{ FUNC("set_prisoner", %d, 2) FUNC("give_task", %d, "FOLLOW_UNIT", 127, %d, 0, 0, 0) }`, u, u, ps.recno))
	if r.Raw[unitOffPrisoner] != 2 {
		t.Fatalf("set_prisoner: +0x2E1 %d", r.Raw[unitOffPrisoner])
	}
	if got := rdI32(r.Raw[:], entities.UnitOffTask); got != before {
		t.Fatalf("prisoner took task %d (was %d)", got, before)
	}
	runLiveScript(t, sc, fmt.Sprintf(`{ FUNC("free_prisoner", %d) FUNC("give_task", %d, "FOLLOW_UNIT", 127, %d, 0, 0, 0) }`, u, u, ps.recno))
	if got := rdI32(r.Raw[:], entities.UnitOffTask); got != 10 {
		t.Fatalf("freed unit did not take FOLLOW_UNIT: %d", got)
	}
}

// 0x503680 on mission 2's structures: "EGC" finds a closed hostile gate with
// HP, not an open one and not a friendly one; "EW" finds a hostile wall with
// HP. The result is the item recno; 'E' may write it to +0x2D9.
func TestPlaySearchItemGatesAndWalls(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 2, false)
	rt := ps.ai
	if rt.cb.structs == nil {
		t.Skip("no structures")
	}
	var gate, wall *structure.Structure
	for _, s := range rt.cb.structs.All() {
		switch {
		case s.Proto.Class == structure.ClassGate && gate == nil && !s.Removed:
			gate = s
		case s.Proto.Class == structure.ClassWall && wall == nil && !s.Removed:
			wall = s
		}
	}
	if gate == nil {
		t.Skip("no gate")
	}
	me := rt.ents[rt.order[0]]
	nation := rt.nation(me)
	var foe int16
	for n := int16(1); n < 10; n++ {
		if rt.ps.nationsHostile(nation, n) {
			foe = n
			break
		}
	}
	if foe == 0 {
		t.Skip("no hostile nation")
	}
	o := ps.mp.stage.Origin
	me.act.pos = [3]float32{gate.Pos[0] - o[0] + 300, gate.Pos[1] - o[1], gate.Pos[2]}
	me.act.place()
	ps.ai.syncRecords()
	gate.Nation, gate.State, gate.HP = int(foe), structure.GateClosed, 100
	if wall != nil {
		wall.Nation, wall.HP = int(foe), 0
	}
	if got := rt.SearchItemEx(me.rec, "EGC", 3000, 0); got != gate.ID {
		t.Fatalf("EGC: %d want gate %d", got, gate.ID)
	}
	if rt.ItemClass(gate.ID) != 1 || rt.ItemHP(gate.ID) != 100 || rt.ItemDist(me.rec, gate.ID) < 299 || rt.ItemDist(me.rec, gate.ID) > 301 {
		t.Fatalf("item queries: class %d hp %d dist %d", rt.ItemClass(gate.ID), rt.ItemHP(gate.ID), rt.ItemDist(me.rec, gate.ID))
	}
	gate.State = structure.GateOpen
	me.itemTarget = 0
	if got := rt.SearchItemEx(me.rec, "EGC", 3000, 0); got == gate.ID {
		t.Fatal("EGC found an open gate")
	}
	if got := rt.SearchItemEx(me.rec, "EGO", 3000, 0); got != gate.ID {
		t.Fatalf("EGO: %d", got)
	}
	gate.Nation = int(nation)
	me.itemTarget = 0
	if got := rt.SearchItemEx(me.rec, "EGO", 3000, 0); got == gate.ID {
		t.Fatal("friendly gate found")
	}
	if wall == nil {
		return
	}
	me.act.pos = [3]float32{wall.Pos[0] - o[0] + 300, wall.Pos[1] - o[1], wall.Pos[2]}
	me.act.place()
	ps.ai.syncRecords()
	me.itemTarget = 0
	if got := rt.SearchItemEx(me.rec, "EW", 6000, 0); got == wall.ID {
		t.Fatal("EW found a wall without HP")
	}
	wall.HP = 50
	if got := rt.SearchItemEx(me.rec, "EW", 6000, 0); got == 0 || rt.ItemClass(got) != structure.ClassWall {
		t.Fatalf("EW: %d", got)
	}
}
