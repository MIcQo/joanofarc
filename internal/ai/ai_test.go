package ai

import (
	"reflect"
	"testing"
)

func TestRouteTaskTables(t *testing.T) {
	cases := []struct {
		ai, task int
		leader   bool
		want     uint32
	}{
		{3, 0, false, 0x538C90}, {3, 1, false, 0x539A40}, {3, 3, false, 0x538C90}, {3, 4, false, 0x538C90},
		{3, 5, false, 1}, {3, 7, false, 1}, {3, 6, false, 0x53A060}, {3, 8, false, 1}, {3, 9, false, 1},
		{3, 18, false, 0x5392D0}, {3, 10, false, 0x5392D0}, {3, 13, false, 0x53A6D0}, {3, 17, false, 0x53A9D0},
		{3, 19, false, 0x53B1B0}, {3, 2, false, 1}, {3, 15, false, 1}, {3, 16, false, 1}, {3, 20, false, 1},
		{4, 0, false, 0x53B610}, {4, 1, false, 0x53B610}, {4, 3, false, 1}, {4, 6, false, 0x53BEB0},
		{4, 8, false, 0x53B610}, {4, 9, false, 0x53B610}, {4, 18, false, 0x53B610},
		{4, 10, false, 0x53E9D0}, {4, 10, true, 0x53B610}, {4, 13, false, 0x53C700}, {4, 17, false, 0x53C960},
		{4, 19, false, 0x53CDA0}, {4, 2, false, 0x53B610},
		{5, 0, false, 0x53D3B0}, {5, 1, false, 0x53DB10}, {5, 3, false, 0x53D3B0}, {5, 6, false, 0x53E240},
		{5, 8, false, 1}, {5, 18, false, 0x53E9D0}, {5, 9, false, 1}, {5, 10, false, 0x53E9D0},
		{5, 13, false, 0x53F260}, {5, 17, false, 0x53F4C0}, {5, 19, false, 0x53FA60}, {5, 2, false, 1},
		{6, 0, false, 0x540070}, {6, 1, false, 0x540070}, {6, 3, false, 1}, {6, 6, false, 0x540640},
		{6, 8, false, 0x540C10}, {6, 10, false, 0x542820}, {6, 10, true, 0x540070}, {6, 13, false, 0x540E80},
		{6, 17, false, 0x5410B0}, {6, 19, false, 0x541300}, {6, 2, false, 0x540070},
		{7, 0, false, 0x541600}, {7, 1, false, 0x5420A0}, {7, 6, false, 0x541B10}, {7, 8, false, 0x5425D0},
		{7, 10, true, 0x542820}, {7, 13, false, 0x542E60}, {7, 17, false, 0x543090}, {7, 19, false, 0x543330},
		{7, 4, false, 1}, {7, 15, false, 0x541600},
	}
	for _, c := range cases {
		if got := RouteTask(c.ai, c.task, c.leader).Addr; got != c.want {
			t.Errorf("type %d task %d leader %v: %#x want %#x", c.ai, c.task, c.leader, got, c.want)
		}
	}
	for _, id := range []int{3, 4, 5, 6, 7} {
		if RouteTask(id, TaskRetreat, false).Addr != 0x545D50 || RouteTask(id, TaskRTSMoveTo, false).Addr != 0x545EA0 ||
			RouteTask(id, TaskApproachPlace, false).Addr != 0x546050 {
			t.Errorf("shared handlers type %d", id)
		}
		if !RouteTask(id, TaskFlee, false).NoOp() {
			t.Errorf("FLEE must be no native code (type %d)", id)
		}
	}
}

func TestDispatchIDs(t *testing.T) {
	w := newFake()
	w.add(1, &fu{})
	if Dispatch(w, 0, 1) != 0 || Dispatch(w, 16, 1) != 0 {
		t.Error("only id 1..15 handled; id 0 falls back")
	}
	for id := 1; id <= 15; id++ {
		if Dispatch(w, id, 1) != 1 {
			t.Errorf("id %d must return 1", id)
		}
	}
	w.units[1].dead = true
	w.units[1].behaviour = "x"
	Dispatch(w, 3, 1)
	if w.units[1].behaviour != "x" {
		t.Error("dead unit returns before set_behav")
	}
}

func TestBehaviourStrings(t *testing.T) {
	for id, want := range map[int]string{1: "NEAREST", 2: "NEAREST", 3: "NEAREST", 4: "NEAREST", 5: "NEAREST",
		6: "WEAKEST", 7: "WEAKEST", 8: "WEAKEST", 9: "WEAKEST", 10: "WEAKEST", 11: "NEAREST", 12: "NEAREST",
		13: "NEAREST", 14: "WEAKEST", 15: "NEAREST"} {
		if BehaviourFor(id) != want {
			t.Errorf("behaviour %d", id)
		}
	}
}

func TestHitPreambleIdleTask(t *testing.T) {
	w := newFake()
	w.add(1, &fu{hit: true, task: TaskIdle, leader: 2})
	w.add(2, &fu{task: TaskIdle})
	w.search["E|*"] = 9
	if Dispatch(w, AISpecialGeneral, 1) != 1 {
		t.Fatal()
	}
	if !reflect.DeepEqual(w.ended, []int{1, 2}) {
		t.Errorf("ends own task and leader's idle task: %v", w.ended)
	}
	if w.units[1].q.Len() != 0 {
		t.Error("no orders while hit")
	}
	w.ended = nil
	w.units[1].task, w.units[1].para[1] = TaskIdle, 5
	Dispatch(w, 1, 1)
	if len(w.ended) != 0 {
		t.Error("task param present keeps the task")
	}
}

func TestFleeNoNativeCode(t *testing.T) {
	for id := 1; id <= 7; id++ {
		w := newFake()
		w.add(1, &fu{task: TaskFlee, class: 1})
		w.search["E|*"] = 5
		Dispatch(w, id, 1)
		if w.units[1].q.Len() != 0 || w.units[1].mode != ModeIdle {
			t.Errorf("type %d: FLEE must be a no-op", id)
		}
	}
}

func TestQueuePriorityDedupExpire(t *testing.T) {
	var q OrderQueue
	q.Add(Order{ID: 6, Prio: 1, Deadline: 200})
	q.Add(Order{ID: 4, Prio: 3, Deadline: 50})
	q.Add(Order{ID: 10, Prio: 1, Deadline: 100})
	q.Add(Order{ID: 6, Prio: 1, P: [4]int{9}, Deadline: 300}) // pending same kind: ignored (0x4BAC60)
	got := []int{}
	for _, o := range q.Orders() {
		got = append(got, o.ID)
	}
	if !reflect.DeepEqual(got, []int{4, 6, 10}) {
		t.Fatalf("order %v", got)
	}
	if q.Orders()[1].P[0] != 0 || q.Orders()[1].Deadline != 200 {
		t.Error("a pending same-kind order is not refreshed")
	}
	q.Expire(100) // deadline < now dropped: 50 only
	if q.Len() != 2 || q.Has(4) {
		t.Error("expire")
	}
	q.Expire(101)
	if q.Len() != 1 {
		t.Error("expire strict")
	}
}

// TestQueueAddCurrent is 0x4BAC60 against the running order: same kind is
// ignored, BLOCK refreshes its deadline, APPROACH_ENEMY with new p1..p3
// restarts with the new params (priority and deadline kept).
func TestQueueAddCurrent(t *testing.T) {
	var q OrderQueue
	q.Add(Order{ID: OrderFollowFormation, Prio: -2, P: [4]int{1, 2, 0, 0}, Deadline: 100})
	cur := q.items[0]
	q.Cur = &cur
	q.Add(Order{ID: OrderFollowFormation, Prio: 5, P: [4]int{7, 8, 0, 0}, Deadline: 900})
	if q.Len() != 1 || cur.P[0] != 1 || cur.Deadline != 100 || q.items[0].Prio != -2 {
		t.Fatalf("same kind as current must be ignored: %+v %+v", cur, q.items)
	}

	q = OrderQueue{}
	q.Add(Order{ID: OrderBlock, Prio: 2, Deadline: 100})
	blk := q.items[0]
	q.Cur = &blk
	q.Add(Order{ID: OrderBlock, Prio: 9, P: [4]int{3}, Deadline: 700})
	if blk.Deadline != 700 || q.items[0].Deadline != 700 || blk.P[0] != 0 || q.Len() != 1 {
		t.Fatalf("BLOCK deadline refresh: %+v %+v", blk, q.items)
	}

	q = OrderQueue{}
	q.Add(Order{ID: OrderApproachEnemy, Prio: 1, P: [4]int{5, 60, 60, 0}, Deadline: 100})
	ap := q.items[0]
	q.Cur = &ap
	q.Add(Order{ID: OrderApproachEnemy, Prio: 4, P: [4]int{5, 60, 60, 9}, Deadline: 800})
	if ap.Restart || ap.P[3] != 0 {
		t.Fatalf("same p1..p3: no restart, p4 not taken: %+v", ap)
	}
	q.Add(Order{ID: OrderApproachEnemy, Prio: 4, P: [4]int{6, 60, 60, 9}, Deadline: 800})
	if !ap.Restart || ap.P != [4]int{6, 60, 60, 9} || ap.Deadline != 100 || ap.Prio != 1 || q.items[0].P[0] != 6 {
		t.Fatalf("changed target: restart with new params: %+v %+v", ap, q.items)
	}
}

func TestTeamPropagation(t *testing.T) {
	w := newFake()
	w.clock = 1000
	w.add(1, &fu{leader: 1, rawTask: 6})
	w.add(2, &fu{leader: 1, rawTask: 6})
	w.add(3, &fu{leader: 1, rawTask: 0})
	w.add(4, &fu{leader: 1, rawTask: 9}) // different task: skipped
	w.add(5, &fu{leader: 1, rawTask: 6, dead: true})
	Issue(w, 1, OrderApproachPlace, 5, true, 7, 0, 0, 0, 3000)
	o, _ := w.units[1].q.Head()
	if o.Deadline != 4000 || o.Prio != 5 {
		t.Fatalf("own %+v", o)
	}
	for _, id := range []int{2, 3} {
		m, ok := w.units[id].q.Head()
		if !ok || m.Prio != 4 || m.Deadline != 4000 || m.P[3] != 0 || m.P[0] != 7 || !m.Team || m.Issuer != 1 {
			t.Errorf("member %d: %+v", id, m)
		}
	}
	if w.units[4].q.Len() != 0 || w.units[5].q.Len() != 0 {
		t.Error("task mismatch / dead members skipped")
	}
	// no team flag: no propagation
	w.units[2].q.Clear()
	Issue(w, 1, OrderTurn, 1, false, 0, 0, 0, 0, 100)
	if w.units[2].q.Len() != 0 {
		t.Error("no team flag")
	}
	// APPROACH_ENEMY always propagates, skipping members with target or order 12
	w.units[3].target = 99
	w.units[3].q.Clear()
	Issue(w, 1, OrderApproachEnemy, 1, false, 8, 60, 60, 0, 100)
	if w.units[2].q.Len() != 1 || w.units[3].q.Len() != 0 {
		t.Error("approach enemy skip rules")
	}
	Issue(w, 1, OrderApproachEnemy, 1, false, 8, 60, 60, 0, 100)
	if w.units[2].q.Len() != 1 {
		t.Error("dedupe on member")
	}
}

func TestFollowFormationRules(t *testing.T) {
	w := newFake()
	w.add(1, &fu{leader: 1})
	w.add(2, &fu{leader: 1, class: 8})
	w.add(3, &fu{leader: 1})
	Issue(w, 1, OrderFollowFormation, 2, true, 0, 0, 0, 0, 10000)
	if w.units[2].q.Has(OrderFollowFormation) || !w.units[3].q.Has(OrderFollowFormation) {
		t.Error("class-8 members skipped for FOLLOW_FORMATION")
	}
	w.units[1].q.Clear()
	Issue(w, 1, OrderFollowFormation, 2, true, 0, 0, 0, 0, 10000)
	if w.units[1].q.Len() != 1 {
		t.Error("own order still issued")
	}
}

func TestUpdateThinkCadence(t *testing.T) {
	w := newFake()
	w.clock = 10000
	w.add(1, &fu{class: 13})
	st := &ThinkState{}
	w.rands = []int{123}
	if Update(w, 1, st, true, AICitizen, 500, nil) || st.NextThink != 10123 {
		t.Fatalf("first think is staggered clock+rand(500): %d", st.NextThink)
	}
	w.clock = 10123 + 500
	if Update(w, 1, st, true, AICitizen, 500, nil) {
		t.Error("strict: next+interval < clock")
	}
	w.clock++
	if !Update(w, 1, st, true, AICitizen, 500, nil) || st.NextThink != w.clock {
		t.Error("think sets NextThink=clock")
	}
	w.units[1].q.Add(Order{ID: 1})
	w.clock += 5000
	if Update(w, 1, st, true, AICitizen, 500, nil) {
		t.Error("queued orders suppress AI")
	}
	w.units[1].q.Clear()
	// no AI row: never assigned NextThink, no dispatch
	st2 := &ThinkState{NextThink: 1}
	Update(w, 1, st2, false, 0, 500, nil)
	if st2.NextThink != 1 {
		t.Error("NextThink only written when type has AI row")
	}
	// fallback when dispatcher returns 0
	called := false
	Update(w, 1, &ThinkState{NextThink: 1}, true, 0, 500, func() { called = true })
	if !called {
		t.Error("HUMAN_HORSE falls back to script object")
	}
	// force think ignores cadence
	st3 := &ThinkState{NextThink: w.clock, ForceThink: true}
	if !Update(w, 1, st3, true, AICitizen, 500, nil) {
		t.Error("force think every tick")
	}
}
