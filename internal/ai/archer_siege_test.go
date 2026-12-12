package ai

import "testing"

// Archer task rows of i34 1.1 and siege rows of i34 1.2, one test per row.

// archer returns a fake with an archer (class 5: range1 250, range2 1200,
// range3 1600) as unit 1.
func archer(task int, name string) (*fakeWorld, *fu) {
	w := newFake()
	u := w.add(1, &fu{class: 5, task: task, rawTask: task, atk: 100, name: name})
	return w, u
}

func exCall(w *fakeWorld, filter string, rng int) ([7]int, bool) {
	for i, c := range w.searchEx {
		if w.searchExF[i] == filter && c[1] == rng {
			return c, true
		}
	}
	return [7]int{}, false
}

func TestArcherEngageLeaderBlockType6Only(t *testing.T) {
	for _, c := range []struct {
		ai     int
		follow bool
	}{{AIArcher, true}, {AIArcherGeneral, false}} {
		w, u := archer(TaskSpecial, "")
		u.leader = 2
		w.add(2, &fu{class: 5})
		Dispatch(w, c.ai, 1) // "L" not found
		if got := u.q.Has(OrderFollowFormation); got != c.follow {
			t.Errorf("type %d: follow=%v want %v (%v)", c.ai, got, c.follow, ids(u))
		}
		if c.follow && find(u, OrderFollowFormation).Prio != 2 {
			t.Errorf("type 6 follow prio %+v", find(u, OrderFollowFormation))
		}
	}
}

func TestArcherEngageIdleFromLeader(t *testing.T) {
	w, u := archer(TaskSpecial, "")
	w.search["E|*"] = 0
	Dispatch(w, AIArcherGeneral, 1)
	var re [7]int
	n := 0
	for _, c := range w.searchEx {
		if c[2] == 1 {
			re, n = c, n+1
		}
	}
	if n != 1 || re[1] != 1200 || re[5] != 0x41 {
		t.Fatalf("idle re-search fromLeader=1 range2 ang2 65: %v", w.searchEx)
	}
	if u.mode != ModeIdle {
		t.Fatal("no enemy -> IDLE")
	}
	// The target approach is nested under task_para(1) == 0.
	w, u = archer(TaskSpecial, "")
	u.para[1] = 5
	w.search["T|0"] = 9
	w.add(9, &fu{})
	Dispatch(w, AIArcher, 1)
	if u.q.Has(OrderApproachEnemy) {
		t.Fatalf("p1 != 0 skips the T approach: %v", ids(u))
	}
	w, u = archer(TaskSpecial, "")
	w.search["T|0"] = 9
	w.add(9, &fu{})
	w.dist = 1600
	Dispatch(w, AIArcher, 1)
	if o := find(u, OrderApproachEnemy); o.P[0] != 9 || o.P[1] != 800 || o.P[2] != 400 {
		t.Fatalf("T approach %+v", o)
	}
}

func TestArcherAttackPlaceType7Tail(t *testing.T) {
	w, u := archer(TaskAttackPlace, "")
	u.para[1] = 42
	u.mode = ModeActive
	Dispatch(w, AIArcherGeneral, 1)
	if o := find(u, OrderApproachPlace); o.ID != OrderApproachPlace || o.Prio != 0 || o.P[0] != 42 || o.Deadline != 30000 {
		t.Fatalf("APPROACH_PLACE tail %+v", o)
	}
	if u.mode == ModeIdle {
		t.Fatal("type 7 ATTACK_PLACE does not set IDLE")
	}
	if c, ok := exCall(w, "E", 1200); !ok || c[3] != 42 {
		t.Fatalf("searches pass place p: %v", w.searchEx)
	}
}

func TestArcherDefendPlaceEP(t *testing.T) {
	for _, ai := range []int{AIArcher, AIArcherGeneral} {
		w, u := archer(TaskDefendPlace, "")
		u.para[1] = 7
		Dispatch(w, ai, 1)
		for i, c := range w.searchEx {
			if w.searchExF[i] != "EP" || c[3] != 7 || c[5] != 0x41 {
				t.Fatalf("type %d: search %s %v", ai, w.searchExF[i], c)
			}
		}
		if c, ok := exCall(w, "EP", 1200); !ok {
			t.Fatalf("type %d: no EP range2 search", ai)
		} else if last := w.searchEx[len(w.searchEx)-1]; last[2] != 1 || last[1] != 1200 {
			t.Fatalf("type %d: idle re-search %v (first %v)", ai, last, c)
		}
		if u.mode != ModeIdle {
			t.Fatalf("type %d: IDLE", ai)
		}
		if got := u.q.Has(OrderApproachPlace); got != (ai == AIArcherGeneral) {
			t.Fatalf("type %d: approach place %v", ai, ids(u))
		}
	}
	// T outside the place is not approached; inside it is.
	for _, in := range []bool{false, true} {
		w, u := archer(TaskDefendPlace, "")
		w.search["T|0"] = 9
		w.add(9, &fu{})
		w.reached = in
		Dispatch(w, AIArcher, 1)
		if got := u.q.Has(OrderApproachEnemy); got != in {
			t.Fatalf("inside=%v: approach %v", in, ids(u))
		}
	}
	// Type 6 with a leader in reach and no target: FOLLOW_FORMATION prio -2 only.
	w, u := archer(TaskDefendPlace, "")
	u.leader = 2
	w.add(2, &fu{})
	w.search["L|1000"] = 2
	Dispatch(w, AIArcher, 1)
	if o := find(u, OrderFollowFormation); o.Prio != -2 {
		t.Fatalf("defend follow %+v", o)
	}
}

func TestArcherTowerShootsBoth(t *testing.T) {
	for _, c := range []struct {
		ai       int
		name     string
		ssRange  int
		behavior string
	}{{AIArcher, "ENGLISH_EX_ARCHER", 1200, BehaviourNearestArcher}, {AIArcherGeneral, "ENGLISH_EX_ARCHER_CAPTAIN", 900, BehaviourNearestArcher}} {
		w, u := archer(8, c.name)
		u.para[1] = 900
		w.search["E|900"] = 5
		w.search["EGC|"+itoa(c.ssRange)] = 6
		Dispatch(w, c.ai, 1)
		// Both shots are issued in one think (two rolls); the insert
		// 0x4BAC60 drops the second SHOOT (same kind pending), so the unit
		// shot's parameters stay.
		if len(w.randCalls) != 2 || find(u, OrderShoot).P != [4]int{1, 5, 0, 0} {
			t.Fatalf("type %d: two shots in one think, rolls %v (%v)", c.ai, w.randCalls, u.q.Orders())
		}
		if u.behaviour != c.behavior {
			t.Fatalf("behaviour %s", u.behaviour)
		}
		if ex, _ := exCall(w, "E", 900); ex[5] != 0x41 {
			t.Fatalf("E search %v", w.searchEx)
		}
	}
}

func TestArcherFollowPreamble(t *testing.T) {
	w, u := archer(TaskFollowUnit, "")
	u.para[1] = 2
	w.add(2, &fu{x: 400})
	w.followR = 200
	Dispatch(w, AIArcherGeneral, 1)
	o := find(u, OrderFollowUnit)
	if o.ID != OrderFollowUnit || o.Prio != -1 || o.Team || o.P != [4]int{2, 180, 200, 0} || o.Deadline != 5000 {
		t.Fatalf("follow %+v", o)
	}
	// 350 = R + 150 is not beyond: engage body runs.
	w, u = archer(TaskFollowUnit, "")
	u.para[1] = 2
	w.add(2, &fu{x: 350})
	w.followR = 200
	Dispatch(w, AIArcherGeneral, 1)
	if u.q.Has(OrderFollowUnit) || u.mode != ModeIdle {
		t.Fatalf("inside R+150: %v mode %d", ids(u), u.mode)
	}
}

func TestArcherRTSUnit(t *testing.T) {
	w, u := archer(TaskRTSAttackUnit, "")
	u.para[1] = 9
	w.add(9, &fu{})
	w.dist = 1200
	Dispatch(w, AIArcher, 1)
	if o := find(u, OrderApproachEnemy); o.P[0] != 9 || o.P[1] != 800 {
		t.Fatalf("far -> APPR %+v", o)
	}
	w, u = archer(TaskRTSAttackUnit, "")
	u.para[1] = 9
	w.add(9, &fu{})
	w.dist = 1199
	Dispatch(w, AIArcher, 1)
	if find(u, OrderTurn).Prio != 4 || !u.q.Has(OrderShoot) || u.q.Has(OrderApproachEnemy) {
		t.Fatalf("in range: %+v", u.q.Orders())
	}
	w, u = archer(TaskRTSAttackUnit, "")
	u.para[1] = 9
	u.blocked = true
	w.add(9, &fu{})
	Dispatch(w, AIArcher, 1)
	if u.mode != ModeActive || !u.q.Has(OrderApproachEnemy) {
		t.Fatalf("blocked -> ACTIVE + APPR: %v", ids(u))
	}
	w, u = archer(TaskRTSAttackUnit, "")
	u.para[1] = 9
	w.add(9, &fu{})
	w.gone = true
	Dispatch(w, AIArcher, 1)
	if len(w.ended) != 1 {
		t.Fatal("gone target ends the task")
	}
}

func TestArcherRTSItemType7NoRoll(t *testing.T) {
	w, u := archer(TaskRTSAttackItem, "")
	u.para[1] = 50
	u.atk = 0 // a roll would never pass
	w.itClass = 10
	w.itemDist = 100
	w.rotItem = 33
	Dispatch(w, AIArcherGeneral, 1)
	if o := find(u, OrderShoot); o.Prio != 3 || o.P[0] != 2 || o.P[1] != 50 || o.Deadline != 1500 {
		t.Fatalf("type 7 shot %+v", o)
	}
	if o := find(u, OrderTurn); o.Prio != 4 || o.P[0] != 33 {
		t.Fatalf("type 7 turn %+v", o)
	}
	if len(w.randCalls) != 0 {
		t.Fatalf("no roll: %v", w.randCalls)
	}
	// Type 6: rolled shot, no TURN.
	w, u = archer(TaskRTSAttackItem, "")
	u.para[1] = 50
	w.itClass = 10
	Dispatch(w, AIArcher, 1)
	if u.q.Has(OrderTurn) || find(u, OrderShoot).Prio != 2 || len(w.randCalls) != 1 {
		t.Fatalf("type 6: %+v rolls %v", u.q.Orders(), w.randCalls)
	}
	// Item class other than 10 ends the task; far approaches the item.
	w, u = archer(TaskRTSAttackItem, "")
	w.itClass = 1
	Dispatch(w, AIArcher, 1)
	if len(w.ended) != 1 {
		t.Fatal("class != 10 ends")
	}
	w, u = archer(TaskRTSAttackItem, "")
	u.para[1] = 50
	w.itemDist = 1200
	Dispatch(w, AIArcherGeneral, 1)
	if o := find(u, OrderApproachItem); o.P != [4]int{50, 800, 400, 0} {
		t.Fatalf("approach item %+v", o)
	}
}

func TestArcherInternalMoveTail(t *testing.T) {
	w, u := archer(TaskInternal, "ENGLISH_EX_ARCHER")
	u.para = [4]int{0, 100, 0, 0}
	Dispatch(w, AIArcher, 1)
	if o := find(u, OrderMoveToTarget); o.P != [4]int{100, 0, 0, 0} || o.Prio != 0 {
		t.Fatalf("MOVE_TO_TARGET %+v", o)
	}
	if len(w.ended) != 1 || u.mode != ModeIdle {
		t.Fatal("inside 201 ends the task, mode IDLE")
	}
	if len(w.searchItem) != 0 {
		t.Fatalf("task 19 has no structure search: %v", w.searchItem)
	}
}

// ---- siege -----------------------------------------------------------------

func cannon(task int) (*fakeWorld, *fu) {
	w := newFake()
	u := w.add(1, &fu{class: 8, task: task, rawTask: task})
	w.slots["F"] = 1
	return w, u
}

func TestSiegeDispatchGates(t *testing.T) {
	for _, ai := range []int{AICannon, AITrebuchet} {
		w, u := cannon(TaskSpecial)
		u.hit = true
		u.q.Add(Order{ID: 5})
		w.slots["F"] = 0
		Dispatch(w, ai, 1)
		if u.q.Len() != 1 {
			t.Fatalf("type %d: hit action returns before the crew test", ai)
		}
		// -1 (gone) counts as crewed.
		w, u = cannon(TaskSpecial)
		w.slots["F"] = -1
		u.q.Add(Order{ID: 5})
		Dispatch(w, ai, 1)
		if !u.q.Has(5) {
			t.Fatalf("type %d: has_slot -1 must not clear", ai)
		}
	}
}

func TestCannonNoPrioMinus2(t *testing.T) {
	w, u := cannon(TaskSpecial)
	u.leader = 2
	w.add(2, &fu{})
	w.search["L|1000"] = 2
	Dispatch(w, AICannon, 1)
	if u.q.Has(OrderFollowFormation) {
		t.Fatalf("no prio -2 follow: %v", u.q.Orders())
	}
	w, u = cannon(TaskSpecial)
	u.leader = 2
	w.add(2, &fu{})
	Dispatch(w, AICannon, 1)
	if o := find(u, OrderFollowFormation); o.Prio != 2 || u.target != 0 {
		t.Fatalf("leader out of reach: %+v", o)
	}
}

func TestCannonBlockedFallsToIdle(t *testing.T) {
	w, u := cannon(TaskSpecial)
	u.blocked = true
	w.search["S|1600"] = 5
	w.search["EC|4000"] = 8
	Dispatch(w, AICannon, 1)
	if u.mode != ModeActive {
		t.Fatalf("blocked -> ACTIVE, mode %d", u.mode)
	}
	if o := find(u, OrderApproachItem); o.P != [4]int{8, 800, 400, 0} {
		t.Fatalf("idle EC approach %+v", o)
	}
	if c, _ := exCall(w, "S", 1600); c[5] != 0x41 || c[4] != 0 {
		t.Fatalf("S search args %v", c)
	}
}

func TestCannonStructureTurnsToItem(t *testing.T) {
	w, u := cannon(TaskSpecial)
	w.search["EC|3000"] = 6
	w.rotItem = 77
	Dispatch(w, AICannon, 1)
	if find(u, OrderTurn).P[0] != 77 || find(u, OrderShoot).P != [4]int{2, 6, 0, 0} {
		t.Fatalf("EC shot %+v", u.q.Orders())
	}
	if len(w.searchItem) == 0 || w.searchItem[0] != "EC|3000" {
		t.Fatalf("EC is an item search: %v", w.searchItem)
	}
}

func TestCannonInternal(t *testing.T) {
	w, u := cannon(TaskInternal)
	w.slots["M"] = 1
	u.para = [4]int{0, 1000, 0, 0}
	Dispatch(w, AICannon, 1)
	if !u.q.Has(OrderMoveToTarget) || len(w.ended) != 0 || u.mode != ModeIdle {
		t.Fatalf("cannon 19: %v ended %v", ids(u), w.ended)
	}
	// Trebuchet task 19 is RTS_MOVE_TO.
	w, u = cannon(TaskInternal)
	w.slots["M"] = 1
	Dispatch(w, AITrebuchet, 1)
	if find(u, OrderMoveToTarget).Prio != 99 {
		t.Fatalf("trebuchet 19 is 0x545EA0 (RTS_MOVE_TO): %+v", u.q.Orders())
	}
}

func TestCannonRTSUnit(t *testing.T) {
	w, u := cannon(TaskRTSAttackUnit)
	u.para[1] = 9
	w.add(9, &fu{})
	w.dist = 1600
	Dispatch(w, AICannon, 1)
	if o := find(u, OrderApproachEnemy); o.P != [4]int{9, -400, 2000, 0} {
		t.Fatalf("approach %+v", o)
	}
	w, u = cannon(TaskRTSAttackUnit)
	u.para[1] = 9
	w.add(9, &fu{})
	w.rands = []int{3}
	Dispatch(w, AICannon, 1)
	if find(u, OrderTurn).Prio != 4 || !u.q.Has(OrderShoot) {
		t.Fatalf("fire %+v", u.q.Orders())
	}
}

func TestCannonRTSItem(t *testing.T) {
	w, u := cannon(TaskRTSAttackItem)
	u.para[1] = 50
	w.itClass, w.itemHP, w.itemSize = 1, 10, 301
	w.itemDist = 1600
	Dispatch(w, AICannon, 1)
	if o := find(u, OrderApproachItem); o.P != [4]int{50, 1750, 400, 0} {
		t.Fatalf("approach range2 + size/2: %+v", o)
	}
	for _, c := range []struct {
		rot   int
		shoot bool
	}{{0, true}, {1, true}, {-1, true}, {2, false}, {-2, false}} {
		w, u = cannon(TaskRTSAttackItem)
		u.para[1] = 50
		w.itClass, w.itemHP = 10, 0 // class 10: hp 999, field unused
		w.rotItem = c.rot
		Dispatch(w, AICannon, 1)
		if u.q.Has(OrderShoot) != c.shoot || u.q.Has(OrderTurn) == c.shoot {
			t.Fatalf("rot %d: %+v", c.rot, u.q.Orders())
		}
	}
	w, u = cannon(TaskRTSAttackItem)
	w.itClass, w.itemHP = 4, 0
	Dispatch(w, AICannon, 1)
	if len(w.ended) != 1 {
		t.Fatal("wall hp 0 ends")
	}
	w, u = cannon(TaskRTSAttackItem)
	w.itClass = 3
	Dispatch(w, AICannon, 1)
	if len(w.ended) != 1 {
		t.Fatal("class 3 ends on attack")
	}
}

func TestTrebuchetEngage(t *testing.T) {
	w, u := cannon(TaskSpecial)
	u.leader = 2
	w.add(2, &fu{})
	w.search["E|1600"] = 5
	w.rands = []int{9}
	Dispatch(w, AITrebuchet, 1)
	if u.q.Has(OrderFollowFormation) || u.q.Has(OrderTurn) {
		t.Fatalf("no follow, no TURN: %v", ids(u))
	}
	if o := find(u, OrderShoot); o.P != [4]int{1, 5, 0, 0} || o.Deadline != 5000 {
		t.Fatalf("shot without roll %+v", o)
	}
	if c, _ := exCall(w, "E", 1600); c[4] != 90 || c[5] != 0x41 {
		t.Fatalf("E ang1 90: %v", c)
	}
	if w.searchItem[0] != "EC|3200" {
		t.Fatalf("EC radius %v", w.searchItem)
	}
	w, u = cannon(TaskSpecial)
	w.itemClass = 0xB
	w.search["EC|3200"] = 6
	Dispatch(w, AITrebuchet, 1)
	if o := find(u, OrderShoot); o.P != [4]int{2, 6, 0, 0} || o.Deadline != 5000 || u.q.Has(OrderTurn) {
		t.Fatalf("EC shot %+v", u.q.Orders())
	}
	if _, ok := exCall(w, "S", 1600); !ok {
		t.Fatal("trebuchet range fixed at 1600")
	}
}

func TestTrebuchetAttackPlace(t *testing.T) {
	w, u := cannon(TaskAttackPlace)
	u.para[1] = 4
	w.search["EP|16384"] = 5
	Dispatch(w, AITrebuchet, 1)
	if c, _ := exCall(w, "EP", 0x4000); c[3] != 4 || c[5] != 0x41 {
		t.Fatalf("EP args %v", w.searchEx)
	}
	if find(u, OrderTurn).Prio != 3 || find(u, OrderShoot).Deadline != 5000 {
		t.Fatalf("shot %+v", u.q.Orders())
	}
	w, u = cannon(TaskAttackPlace)
	Dispatch(w, AITrebuchet, 1)
	if u.mode != ModeIdle || u.q.Len() != 0 {
		t.Fatalf("nothing -> IDLE, %v", ids(u))
	}
}

func TestTrebuchetRTS(t *testing.T) {
	w, u := cannon(TaskRTSAttackUnit)
	u.para[1] = 9
	w.add(9, &fu{})
	w.dist = 9600
	Dispatch(w, AITrebuchet, 1)
	if u.q.Len() != 0 {
		t.Fatalf("beyond 3*range4: nothing, %v", ids(u))
	}
	w.dist = 9599
	Dispatch(w, AITrebuchet, 1)
	if find(u, OrderTurn).Prio != 4 || find(u, OrderShoot).Deadline != 5000 {
		t.Fatalf("inside: %+v", u.q.Orders())
	}
	w, u = cannon(TaskRTSAttackItem)
	u.para[1] = 50
	w.itClass = 4
	Dispatch(w, AITrebuchet, 1)
	if o := find(u, OrderShoot); o.Prio != 3 || o.P != [4]int{2, 50, 0, 0} || find(u, OrderTurn).Prio != 4 {
		t.Fatalf("item shot %+v", u.q.Orders())
	}
	w, u = cannon(TaskRTSAttackItem)
	w.itemDist = 9600
	Dispatch(w, AITrebuchet, 1)
	if u.q.Len() != 0 || u.q.Has(OrderApproachItem) {
		t.Fatal("no approach")
	}
}

func TestAutobowClearsTargetOnAim(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{task: TaskSpecial, target: 5})
	w.search["E|3000"] = 5
	w.aim = 12
	Dispatch(w, AIAutobow, 1)
	if u.target != 0 || u.q.Has(OrderShoot) {
		t.Fatalf("failed aim clears +0x2D7: target %d", u.target)
	}
	if c, _ := exCall(w, "E", 3000); c[4] != 10 || c[5] != 0x41 {
		t.Fatalf("autobow search %v", c)
	}
	w.aim = 9
	Dispatch(w, AIAutobow, 1)
	if !u.q.Has(OrderShoot) {
		t.Fatal("aimed shot")
	}
}

func ram(task int) (*fakeWorld, *fu) {
	w := newFake()
	u := w.add(1, &fu{class: 8, task: task, rawTask: task})
	w.slots["F"], w.slots["M"] = 1, 1
	return w, u
}

func TestRamGatesAndItem(t *testing.T) {
	w, u := ram(TaskRTSMoveTo)
	u.action = ActionDie
	u.q.Add(Order{ID: 5})
	w.slots["F"], w.slots["M"] = 0, 0
	Dispatch(w, AIBatterRam, 1)
	if u.q.Len() != 1 {
		t.Fatal("dying ram returns first")
	}
	// Open gate: nothing.
	w, u = ram(TaskRTSAttackItem)
	u.para[1] = 50
	w.itClass, w.gate = 1, 1
	Dispatch(w, AIBatterRam, 1)
	if u.q.Len() != 0 || len(w.ended) != 0 {
		t.Fatalf("open gate %v", ids(u))
	}
	// Closed gate far: approach item 100/100.
	w, u = ram(TaskRTSAttackItem)
	u.para[1] = 50
	w.itClass, w.itemHP, w.itemDist = 1, 10, 300
	Dispatch(w, AIBatterRam, 1)
	if o := find(u, OrderApproachItem); o.P != [4]int{50, 100, 100, 0} || u.mode != ModeActive {
		t.Fatalf("approach %+v", o)
	}
	// Close with pusher: TURN 4 + combo 50%.
	w, u = ram(TaskRTSAttackItem)
	u.para[1] = 50
	w.itClass, w.itemHP, w.itemDist = 1, 10, 299
	w.rands = []int{4}
	Dispatch(w, AIBatterRam, 1)
	if find(u, OrderTurn).Prio != 4 || !u.q.Has(OrderComboAttack) || u.mode != ModeAttack {
		t.Fatalf("ram %+v", u.q.Orders())
	}
	// Without pusher: facing window +-30.
	for _, c := range []struct {
		a   int
		hit bool
	}{{30, true}, {-30, true}, {31, false}} {
		w, u = ram(TaskRTSAttackItem)
		w.slots["M"] = 0
		w.itClass, w.itemHP, w.itemDist, w.relItem = 4, 10, 10, c.a
		Dispatch(w, AIBatterRam, 1)
		if u.q.Has(OrderComboAttack) != c.hit || u.q.Has(OrderTurn) {
			t.Fatalf("angle %d: %v", c.a, ids(u))
		}
	}
	// Wall HP 0 ends.
	w, u = ram(TaskRTSAttackItem)
	w.itClass = 4
	Dispatch(w, AIBatterRam, 1)
	if len(w.ended) != 1 {
		t.Fatal("hp 0 ends")
	}
}

func TestRamTrack(t *testing.T) {
	w, u := ram(TaskWander)
	u.para = [4]int{0, 3, 1, 50}
	w.itClass = 4 // not a gate
	Dispatch(w, AIBatterRam, 1)
	if o := find(u, OrderMoveOnTrack); o.P != [4]int{3, 1, 0, 0} || o.Prio != 1 || u.mode != ModeActive {
		t.Fatalf("track %+v", o)
	}
	w, u = ram(TaskWander)
	u.para = [4]int{0, 3, 1, 50}
	w.itClass, w.itemDist = 1, 300
	w.slots["M"] = 0
	Dispatch(w, AIBatterRam, 1)
	if u.q.Len() != 0 {
		t.Fatal("far gate without pusher: nothing")
	}
	w, u = ram(TaskWander)
	u.para = [4]int{0, 3, 1, 50}
	w.itClass, w.itemDist = 1, 299
	w.rands = []int{0}
	Dispatch(w, AIBatterRam, 1)
	if find(u, OrderTurn).Prio != 4 || !u.q.Has(OrderComboAttack) {
		t.Fatalf("ram gate %+v", u.q.Orders())
	}
}

// i34 1.3: a citizen on top of its enemy gets atan(0/0) = NaN; __ftol turns
// the NaN offsets into 0x80000000 on every platform.
func TestCitizenFleeNaNOffsets(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{task: TaskSpecial, x: 10, y: 10})
	w.add(2, &fu{x: 10, y: 10})
	w.search["E|600"] = 2
	w.rands = []int{300, 200, 3}
	Dispatch(w, AICitizen, 1)
	if o := find(u, OrderMoveToRelative); o.P[0] != -2147483648 || o.P[1] != -2147483648 {
		t.Fatalf("NaN offsets %+v", o)
	}
	if ftol(-1.9) != -1 || ftol(1.9) != 1 {
		t.Fatal("ftol truncates toward zero")
	}
}
