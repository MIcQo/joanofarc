package engine

import (
	"testing"

	"joanofarc/internal/ai"
)

func TestOrderSkipCompletesRunningAndQueuedOrders(t *testing.T) {
	t.Parallel()
	ps, _, en := orderActor(t)
	ai.Issue(ps.ai, en.rec, ai.OrderBlock, 2, false, 0, 0, 0, 0, 60000)
	ai.Issue(ps.ai, en.rec, ai.OrderTurn, 1, false, 90, 0, 0, 0, 60000)
	// Queued order that never started.
	if !ps.ai.skipOrder(en.rec, ai.OrderTurn) {
		t.Fatal("queued order not skipped")
	}
	if ps.ai.orderPending(en.rec, ai.OrderTurn) {
		t.Fatal("skipped queued order still pending")
	}
	// Running order.
	drive(ps, 33, 200)
	if en.cur == nil {
		t.Skipf("no running order: q=%v ex=%v", en.queue.Orders(), ps.ai.Executed)
	}
	id := en.cur.ID
	if !ps.ai.skipOrder(en.rec, id) || ps.ai.orderPending(en.rec, id) || en.cur != nil {
		t.Fatalf("running order %d not finalised", id)
	}
	if ps.ai.skipOrder(en.rec, ai.OrderMove) {
		t.Fatal("absent order reported skipped")
	}
}

func TestUnitsHostOrderSkipWithoutHook(t *testing.T) {
	h := &unitsHost{}
	if h.OrderSkip(1, 5) {
		t.Fatal("no hook must report false")
	}
}

// The queued and not-yet-joined branches need no game data.
func TestSkipOrderQueuedAndPendingWithoutData(t *testing.T) {
	rt := &aiRuntime{ents: map[int]*aiEnt{}, pendingOrders: map[int][]ai.Order{}}
	en := &aiEnt{}
	rt.ents[7] = en
	en.queue.Add(ai.Order{ID: ai.OrderTurn, Prio: 1})
	en.queue.Add(ai.Order{ID: ai.OrderMove, Prio: 1})
	if !rt.skipOrder(7, ai.OrderTurn) || en.queue.Has(ai.OrderTurn) || !en.queue.Has(ai.OrderMove) {
		t.Fatal("queued TURN not removed alone")
	}
	if rt.skipOrder(7, ai.OrderTurn) {
		t.Fatal("second skip must report false")
	}
	rt.pendingOrders[9] = []ai.Order{{ID: ai.OrderMove}, {ID: ai.OrderTurn}}
	if !rt.skipOrder(9, ai.OrderMove) || len(rt.pendingOrders[9]) != 1 || rt.pendingOrders[9][0].ID != ai.OrderTurn {
		t.Fatalf("pending order not removed: %v", rt.pendingOrders[9])
	}
}
