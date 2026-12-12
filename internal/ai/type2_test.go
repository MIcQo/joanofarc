package ai

import "testing"

// i38 2.3: the leader also gets the order when the issuer is a member; the
// order-12 skip looks at the current order, not the queue; Add keeps priority.
func TestTeamPropagationLeaderAndCurrentOrder(t *testing.T) {
	w := newFake()
	w.add(1, &fu{leader: 1})
	w.add(2, &fu{leader: 1})
	w.add(3, &fu{leader: 1})
	Issue(w, 2, OrderApproachPlace, 5, true, 7, 0, 0, 9, 1000)
	if o, ok := w.units[1].q.Head(); !ok || o.Prio != 4 || o.Issuer != 2 || !o.Team || o.P[3] != 9 {
		t.Errorf("leader copy %+v", o)
	}
	if o, _ := w.units[3].q.Head(); o.Issuer != 2 || o.P[3] != 9 {
		t.Errorf("member copy %+v", o)
	}
	// FOLLOW_FORMATION is never put on the leader.
	w.units[1].q.Clear()
	Issue(w, 2, OrderFollowFormation, 2, true, 0, 0, 0, 0, 1000)
	if w.units[1].q.Has(OrderFollowFormation) {
		t.Error("leader gets no FOLLOW_FORMATION")
	}
	// order 12: a member with 12 queued but not running gets the copy, which
	// the insert 0x4BAC60 then drops (same kind pending); one running 12 is
	// skipped.
	w = newFake()
	w.add(1, &fu{leader: 1})
	m2 := w.add(2, &fu{leader: 1})
	m3 := w.add(3, &fu{leader: 1, cur: OrderApproachEnemy})
	m2.q.Add(Order{ID: OrderApproachEnemy, Prio: 7, P: [4]int{4}})
	Issue(w, 1, OrderApproachEnemy, 1, false, 8, 60, 60, 0, 100)
	if o, _ := m2.q.Head(); o.P[0] != 4 || o.Prio != 7 || m2.q.Len() != 1 {
		t.Errorf("queued (not running) 12 is kept unchanged: %+v", o)
	}
	if m3.q.Len() != 0 {
		t.Error("member running 12 skipped")
	}
}

func TestCanPreemptTable(t *testing.T) {
	cases := []struct {
		id   int
		s    PreemptState
		want bool
	}{
		{0, PreemptState{}, true},
		{OrderComboAttack, PreemptState{Action: 0x1C}, false},
		{OrderComboAttack, PreemptState{Action: 1}, true},
		{OrderDownAttack, PreemptState{Action: 0x49}, false},
		{OrderShoot, PreemptState{Action: 0x36}, false},
		{OrderShoot, PreemptState{Action: 0x35}, true},
		{OrderJump, PreemptState{Airborne: true}, false},
		{OrderJump, PreemptState{Airborne: true, ClipDone: true}, true},
		{OrderBlock, PreemptState{Action: 0x2D}, false},
		{OrderMove, PreemptState{Action: 0x0B}, false},
		{OrderShift, PreemptState{Action: 0x1C}, true},
		{OrderApproachEnemy, PreemptState{}, true},
		{OrderTurn, PreemptState{Deadline: 100, Now: 100}, false},
		{OrderTurn, PreemptState{Deadline: 100, Now: 101}, true},
		{OrderIdle, PreemptState{Deadline: 100, Now: 50}, false},
		{OrderIdle, PreemptState{Deadline: 100, Now: 50, ClipDone: true}, true},
		{OrderEnergyAttack, PreemptState{Action: 0x20}, false},
		{OrderRushAttack, PreemptState{Action: 0x53}, false},
		{OrderRushAttack, PreemptState{Action: 0x1C}, true},
		{99, PreemptState{}, false},
	}
	for _, c := range cases {
		if got := CanPreempt(c.id, c.s); got != c.want {
			t.Errorf("CanPreempt(%#x, %+v) = %v", c.id, c.s, got)
		}
	}
}

// i31 3: APPROACH_PLACE 3000 ms with the team flag from task_para(2);
// RETREAT team flag 1 and the unit stops before the task ends.
func TestApproachPlaceRetreatI31(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{leader: 1, task: TaskApproachPlace, rawTask: TaskApproachPlace, para: [4]int{0, 4, 1, 0}})
	m := w.add(2, &fu{leader: 1})
	Dispatch(w, AIHumanHeavyInfantry, 1)
	if o := first(u); o.ID != OrderApproachPlace || o.Deadline != 3000 || o.Prio != 1 {
		t.Errorf("%+v", o)
	}
	if !m.q.Has(OrderApproachPlace) {
		t.Error("team flag from task_para(2)")
	}
	w = newFake()
	u = w.add(1, &fu{leader: 1, task: TaskRetreat, rawTask: TaskRetreat, para: [4]int{0, 4, 0, 0}})
	m = w.add(2, &fu{leader: 1})
	Dispatch(w, AIHumanHeavyInfantry, 1)
	if !m.q.Has(OrderApproachPlace) || len(w.stopped) != 1 || len(w.ended) != 1 {
		t.Errorf("retreat: member=%v stopped=%v ended=%v", m.q.Has(OrderApproachPlace), w.stopped, w.ended)
	}
}

// i31 3 / i34 1.8: RTS_MOVE_TO ends on a planar radius and |trunc(p3-z)| <= 30.
func TestRTSMoveToHeightGate(t *testing.T) {
	for _, c := range []struct {
		z    float32
		done bool
	}{{0, true}, {30.9, true}, {-30.5, true}, {31, false}, {-31.2, false}} {
		w := newFake()
		w.add(1, &fu{task: TaskRTSMoveTo, para: [4]int{0, 100, 0, 0}, x: 110, z: c.z})
		Dispatch(w, AIHumanHeavyInfantry, 1)
		if (len(w.ended) == 1) != c.done {
			t.Errorf("z=%v done=%v", c.z, len(w.ended) == 1)
		}
	}
	// planar only: a far z inside the gate but 16 units away in x is not done
	w := newFake()
	w.add(1, &fu{task: TaskRTSMoveTo, para: [4]int{0, 100, 0, 0}, x: 116})
	Dispatch(w, AIHumanHeavyInfantry, 1)
	if len(w.ended) != 0 {
		t.Error("radius 15")
	}
}

// i40 1.1: type 2 has no leader preamble.
func TestType2NoPreamble(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{leader: 5, class: 1, task: TaskSpecial})
	w.add(5, &fu{})
	Dispatch(w, AIHumanLightGeneral, 1)
	if u.q.Has(OrderFollowFormation) {
		t.Error("type 2 must not queue FOLLOW_FORMATION")
	}
}

// i40 1.1: the attack arm uses attackLG (rand(14) combos with the chain count).
func TestType2AttackLG(t *testing.T) {
	for _, c := range []struct {
		k     int
		combo string
		n     int
	}{{0, ComboA, 1}, {4, ComboAA, 2}, {5, ComboAAA, 3}, {12, ComboAAB, 4}} {
		w := newFake()
		u := w.add(1, &fu{class: 1, task: TaskSpecial, atk: 50})
		w.search["E|150"] = 7
		w.rands = []int{10, c.k, 0} // r, k, shift roll
		Dispatch(w, AIHumanLightGeneral, 1)
		got := u.q.Orders()
		var co Order
		for _, o := range got {
			if o.ID == OrderComboAttack {
				co = o
			}
		}
		if co.P[0] != w.ComboID(c.combo) || co.P[2] != c.n || co.Prio != 2 || !u.q.Has(OrderShift) || !u.q.Has(OrderTurn) {
			t.Errorf("k=%d: %+v", c.k, got)
		}
	}
	// k 13 without energy: nothing besides the TURN
	w := newFake()
	u := w.add(1, &fu{class: 1, task: TaskSpecial, atk: 50})
	w.search["E|150"] = 7
	w.rands = []int{10, 13}
	Dispatch(w, AIHumanLightGeneral, 1)
	if ids := ids(u); len(ids) != 1 || ids[0] != OrderTurn {
		t.Errorf("k=13 no energy: %v", ids)
	}
}

// i40 1.1: task 1 ends with IDLE + APPROACH_PLACE(p1) prio 0 team 1; the
// range2 search uses ang1 135 without a target and fromLeader 1.
func TestType2AttackPlaceTail(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{class: 1, task: TaskAttackPlace, para: [4]int{0, 33, 0, 0}})
	w.rands = []int{1}
	Dispatch(w, AIHumanLightGeneral, 1)
	o := first(u)
	if o.ID != OrderApproachPlace || o.Prio != 0 || o.P[0] != 33 || o.Deadline != 30000 || u.mode != ModeIdle {
		t.Errorf("tail %+v mode %v", o, u.mode)
	}
	r2 := rangeFor(1, 2)
	found := false
	for _, s := range w.searchEx {
		if s[1] == r2 && s[2] == 1 && s[4] == 135 {
			found = true
		}
	}
	if !found {
		t.Errorf("range2 search with ang1 135: %v", w.searchEx)
	}
}

// i40 1.1: circling targets a (nearest in range1), n only gates the class.
func TestType2CircleTargetsA(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{class: 1, task: TaskSpecial})
	w.add(7, &fu{class: 1})
	w.add(8, &fu{class: 1})
	r1 := rangeFor(1, 1)
	w.search["E|"+itoa(r1)] = 7
	w.search["E|"+itoa(r1/2)] = 8
	w.rands = []int{1, 0} // rand(50) != 0, k == 0 -> approach a
	Dispatch(w, AIHumanLightGeneral, 1)
	if o := first(u); o.ID != OrderApproachEnemy || o.P[0] != 7 {
		t.Errorf("approach a: %+v", o)
	}
}

// i40 1.1: task 19 moves to (p1,p2,p3) prio 0 and ends inside 201.
func TestType2Task19(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{class: 1, task: TaskInternal, para: [4]int{0, 100, 0, 0}})
	w.rands = []int{1}
	Dispatch(w, AIHumanLightGeneral, 1)
	if o := first(u); o.ID != OrderMoveToTarget || o.Prio != 0 || o.P[0] != 100 || len(w.ended) != 1 || u.mode != ModeIdle {
		t.Errorf("%+v ended %v", o, w.ended)
	}
}

// i40 1.1: FOLLOW_UNIT re-follows when planar d > FollowRadius + 200.
func TestType2Follow(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{class: 1, task: TaskFollowUnit, para: [4]int{0, 2, 0, 0}, target: 9})
	w.add(2, &fu{x: 501})
	w.followR = 300
	Dispatch(w, AIHumanLightGeneral, 1)
	if o := first(u); o.ID != OrderFollowUnit || o.Prio != 0 || o.P != [4]int{2, 180, 300, 0} || o.Deadline != 5000 || u.target != 0 {
		t.Errorf("%+v target %d", o, u.target)
	}
	w.units[2].x = 500
	u.q.Clear()
	w.rands = []int{1}
	Dispatch(w, AIHumanLightGeneral, 1)
	if u.q.Len() != 0 || u.mode != ModeIdle {
		t.Errorf("near and idle: %v mode %v", ids(u), u.mode)
	}
}
