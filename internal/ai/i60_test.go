package ai

import "testing"

// Pending excludes the running order (0x417AD0 counts the pending list only).
func TestQueuePendingExcludesCur(t *testing.T) {
	var q OrderQueue
	q.Add(Order{ID: OrderFollowUnit})
	cur := q.items[0]
	q.Cur = &cur
	if q.Pending() != 0 || q.Len() != 1 {
		t.Fatalf("pending %d len %d", q.Pending(), q.Len())
	}
	q.Add(Order{ID: OrderTurn, Prio: 1})
	if q.Pending() != 1 {
		t.Fatalf("pending %d", q.Pending())
	}
}

// A running order does not suppress the think; a pending one does (i60 Q2 1).
func TestUpdateThinksWhileOrderRuns(t *testing.T) {
	w := newFake()
	w.clock = 10000
	u := w.add(1, &fu{class: 13})
	u.q.Add(Order{ID: OrderFollowUnit})
	cur := u.q.items[0]
	u.q.Cur = &cur
	st := &ThinkState{ForceThink: true}
	if !Update(w, 1, st, true, AICitizen, 500, nil) {
		t.Fatal("running order suppressed the think")
	}
	u.q.Add(Order{ID: OrderTurn, Prio: 1})
	if Update(w, 1, st, true, AICitizen, 500, nil) {
		t.Fatal("pending order did not suppress the think")
	}
}

// A self-led captain skips the member preamble (0x6569F0 is 0 for it).
func TestLeaderPreambleSkipsSelfLed(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{leader: 1})
	if leaderPreamble(w, 1) || u.q.Len() != 0 {
		t.Fatalf("self-led ran preamble: %v", ids(u))
	}
	u.leader = 2
	w.add(2, &fu{})
	if !leaderPreamble(w, 1) || !u.q.Has(OrderFollowFormation) {
		t.Fatalf("member skipped preamble: %v", ids(u))
	}
}

// The MARTINGOUGH refill runs even when it cannot rush; a rush returns 1.
func TestMartingoughRefillWithoutRush(t *testing.T) {
	w := newFake()
	w.add(1, &fu{name: "MARTINGOUGH"})
	w.scenario = 7
	w.rands = []int{10}
	attackSG(w, 1)
	if !w.refilled {
		t.Error("no refill without rush")
	}
	w = newFake()
	w.add(1, &fu{name: "MARTINGOUGH", canRush: true, atk: 100})
	w.scenario = 7
	w.rands = []int{10}
	if attackSG(w, 1) != 1 || len(w.randCalls) != 1 {
		t.Errorf("rush must return at once, rand calls %v", w.randCalls)
	}
}

func TestPushOutZero(t *testing.T) {
	if pushOut(0, 50) != 0 || pushOut(5, 50) != 55 || pushOut(-5, 50) != -55 {
		t.Error("pushOut")
	}
}

// The follow leash measures the distance to a dead followed unit too (no dead test).
func TestSGFollowDeadFollowedStillMeasured(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{class: 1, task: TaskFollowUnit, para: [4]int{0, 2, 0, 0}})
	w.add(2, &fu{x: 900, dead: true})
	w.followR = 300
	Dispatch(w, AISpecialGeneral, 1)
	if o := first(u); o.ID != OrderFollowUnit {
		t.Errorf("%+v", o)
	}
}
