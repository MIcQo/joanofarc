package engine

import (
	"encoding/binary"
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/entities"
	"joanofarc/internal/physics"
	"joanofarc/internal/world"
)

// Unit +0x3C9 (on-track id) life cycle: MOVE_ON_TRACK 9 (0x4BFD70 /
// 0x4C17A0), MOVE_TO_TARGET 7 / MOVE_TO_RELATIVE 8 (0x4BFA10 / 0x4C1670),
// the order runner gate 0x4BAF80 and the cancels 0x4BB660 / 0x528300.

func trackWorld(t *testing.T) *t3World {
	w := newT3(t)
	w.rt.tracks = func(id int) [][3]float32 {
		if id != 4 {
			return nil
		}
		return [][3]float32{{0, 0, 0}, {3000, 0, 0}}
	}
	return w
}

func (w *t3World) trackID() int { return w.rt.ps.unitTrackID(2) }

// TestMoveOnTrackStoresThenClearsAtDeadline: order 9 stores p1 (0x4BFD70)
// and its deadline end 0x4C17A0 clears it, at 2 ms and 33 ms frames alike.
func TestMoveOnTrackStoresThenClearsAtDeadline(t *testing.T) {
	for _, dt := range []int{2, 33} {
		w := trackWorld(t)
		queueOrder(w, 2, ai.Order{ID: ai.OrderMoveOnTrack, Prio: 1, P: [4]int{4, 1, 0, 0}, Deadline: 600})
		w.step(300, dt)
		if got := w.trackID(); got != 4 {
			t.Fatalf("dt %d: +0x3C9 = %d while on track 4", dt, got)
		}
		w.step(600, dt)
		if w.rt.ents[2].queue.Has(ai.OrderMoveOnTrack) || w.trackID() != 0 {
			t.Fatalf("dt %d: deadline end: queued %v +0x3C9 = %d", dt, w.rt.ents[2].queue.Has(ai.OrderMoveOnTrack), w.trackID())
		}
		if w.cb.units[2].act.mover != nil {
			t.Fatalf("dt %d: 0x4C17A0 kept the path", dt)
		}
	}
}

// TestMoveOnTrackEndWithoutTrackClears: p1 == 0 and a track with fewer than
// two nodes end order 9 through 0x4C17A0.
func TestMoveOnTrackEndWithoutTrackClears(t *testing.T) {
	for _, p1 := range []int{0, 9} {
		w := trackWorld(t)
		w.rt.ps.setUnitTrackID(2, 7)
		queueOrder(w, 2, ai.Order{ID: ai.OrderMoveOnTrack, Prio: 1, P: [4]int{p1, 0, 0, 0}, Deadline: 5000})
		w.step(33, 33)
		if w.rt.ents[2].queue.Has(ai.OrderMoveOnTrack) || w.trackID() != 0 {
			t.Fatalf("p1 %d: order kept %v, +0x3C9 = %d", p1, w.rt.ents[2].queue.Has(ai.OrderMoveOnTrack), w.trackID())
		}
	}
}

// TestMoveToTargetStoresTrackParam: orders 7 / 8 store a non-zero 4th
// parameter before 0x505DD0; a zero one leaves the field alone.
func TestMoveToTargetStoresTrackParam(t *testing.T) {
	w := trackWorld(t)
	queueOrder(w, 2, ai.Order{ID: ai.OrderMoveToRelative, Prio: 1, P: [4]int{1000, 0, 0, 6}, Deadline: 60000})
	w.step(100, 33)
	if got := w.trackID(); got != 6 {
		t.Fatalf("+0x3C9 = %d, want 6", got)
	}
	w = trackWorld(t)
	w.rt.ps.setUnitTrackID(2, 3)
	queueOrder(w, 2, ai.Order{ID: ai.OrderMoveToRelative, Prio: 1, P: [4]int{1000, 0, 0, 0}, Deadline: 60000})
	w.step(100, 33)
	if got := w.trackID(); got != 3 {
		t.Fatalf("zero 4th parameter wrote +0x3C9 = %d", got)
	}
}

// TestOrderGatePausesMoveOrders: in each of 0x40 / 0x41 / 0x42 / 0x3C /
// 0x29 / 0x4E the runner 0x4BAF80 runs no executor: a running order 7 / 8
// keeps its queue entry and +0x3C9, a new one neither plans nor stores; the
// order resumes once the action ends.
func TestOrderGatePausesMoveOrders(t *testing.T) {
	for _, act := range []int{0x40, 0x41, 0x42, 0x3C, 0x29, 0x4E} {
		// Running, then paused.
		w := trackWorld(t)
		en := w.rt.ents[2]
		queueOrder(w, 2, ai.Order{ID: ai.OrderMoveToRelative, Prio: 1, P: [4]int{1000, 0, 0, 6}, Deadline: 60000})
		w.step(66, 33)
		w.cb.units[2].action = act
		w.step(300, 33)
		if !en.queue.Has(ai.OrderMoveToRelative) || en.cur == nil || w.trackID() != 6 {
			t.Fatalf("action %#x: running order lost (queued %v) or +0x3C9 = %d", act, en.queue.Has(ai.OrderMoveToRelative), w.trackID())
		}
		// Paused before it ever ran.
		w = trackWorld(t)
		en = w.rt.ents[2]
		if w.rt.ps.mp.stage == nil {
			w.rt.ps.mp.stage = &world.Stage{Size: [2]float32{5000, 5000}}
		}
		w.cb.units[2].action = act
		queueOrder(w, 2, ai.Order{ID: ai.OrderMoveToTarget, Prio: 1, P: [4]int{1000, 0, 0, 6}, Deadline: 60000})
		w.step(300, 33)
		if en.cur != nil || w.cb.units[2].act.mover != nil || w.trackID() != 0 || !en.queue.Has(ai.OrderMoveToTarget) {
			t.Fatalf("action %#x: the executor ran in the pause", act)
		}
		w.cb.units[2].action = 0
		w.step(33, 33)
		if w.trackID() != 6 || w.cb.units[2].act.mover == nil {
			t.Fatalf("action %#x: no resume after the pause", act)
		}
	}
	// 0x23 is outside the gate: order 9 (no ready test) runs and stores p1.
	w := trackWorld(t)
	w.cb.units[2].action = 0x23
	queueOrder(w, 2, ai.Order{ID: ai.OrderMoveOnTrack, Prio: 1, P: [4]int{4, 1, 0, 0}, Deadline: 60000})
	w.step(33, 33)
	if w.trackID() != 4 {
		t.Fatal("action 0x23 paused the executor")
	}
}

// TestOrderGateExpiresPendingKeepsRunning: during the pause the pending
// entries expire (0x4BAEE0) but the running order is kept past its deadline
// and ends through 0x4C1670 once the pause ends.
func TestOrderGateExpiresPendingKeepsRunning(t *testing.T) {
	w := trackWorld(t)
	en := w.rt.ents[2]
	queueOrder(w, 2, ai.Order{ID: ai.OrderMoveToRelative, Prio: 2, P: [4]int{1000, 0, 0, 6}, Deadline: 400})
	w.step(66, 33)
	queueOrder(w, 2, ai.Order{ID: ai.OrderIdle, Prio: 1, Deadline: 100})
	w.cb.units[2].action = 0x40
	w.step(600, 33)
	if en.queue.Has(ai.OrderIdle) {
		t.Fatal("pending entry kept past its deadline in the pause")
	}
	if !en.queue.Has(ai.OrderMoveToRelative) || w.trackID() != 6 {
		t.Fatalf("running order ended in the pause (+0x3C9 = %d)", w.trackID())
	}
	w.cb.units[2].action = 0
	w.step(33, 33)
	if en.queue.Has(ai.OrderMoveToRelative) || w.trackID() != 0 {
		t.Fatalf("deadline end after the pause: queued %v +0x3C9 = %d", en.queue.Has(ai.OrderMoveToRelative), w.trackID())
	}
}

// TestMoveToTargetArrivalClearsByParam: the arrival end 0x4C1670 clears
// +0x3C9 only with a non-zero 4th parameter; arrival is within REACH_DT.
func TestMoveToTargetArrivalClearsByParam(t *testing.T) {
	for _, p4 := range []int{0, 7} {
		w := trackWorld(t)
		w.rt.ps.setUnitTrackID(2, 5)
		queueOrder(w, 2, ai.Order{ID: ai.OrderMoveToRelative, Prio: 1, P: [4]int{10, 0, 0, p4}, Deadline: 60000})
		w.step(33, 33)
		if w.rt.ents[2].queue.Has(ai.OrderMoveToRelative) {
			t.Fatalf("p4 %d: no arrival", p4)
		}
		want := 5
		if p4 != 0 {
			want = 0
		}
		if got := w.trackID(); got != want {
			t.Fatalf("p4 %d: +0x3C9 = %d want %d", p4, got, want)
		}
	}
	// Outside the reach radius the order runs on.
	w := trackWorld(t)
	reach := w.rt.reach(w.rt.ents[2])
	queueOrder(w, 2, ai.Order{ID: ai.OrderMoveToRelative, Prio: 1, P: [4]int{int(reach) + 2, 0, 0, 0}, Deadline: 60000})
	w.step(33, 33)
	if !w.rt.ents[2].queue.Has(ai.OrderMoveToRelative) {
		t.Fatalf("ended outside the reach radius %v", reach)
	}
}

// TestTrackOrderDeadlineClears: the deadline end clears +0x3C9 for order 8
// with a non-zero 4th parameter and for order 9, with the queue emptied and
// with another order waiting (the head switch), at 2 ms and 33 ms.
func TestTrackOrderDeadlineClears(t *testing.T) {
	for _, dt := range []int{2, 33} {
		for _, behind := range []bool{false, true} {
			for _, o := range []ai.Order{
				{ID: ai.OrderMoveToRelative, Prio: 2, P: [4]int{3000, 0, 0, 7}, Deadline: 600},
				{ID: ai.OrderMoveOnTrack, Prio: 2, P: [4]int{4, 1, 0, 0}, Deadline: 600},
			} {
				w := trackWorld(t)
				queueOrder(w, 2, o)
				if behind {
					queueOrder(w, 2, ai.Order{ID: ai.OrderIdle, Prio: 1, Deadline: 60000})
				}
				w.step(300, dt)
				if w.trackID() == 0 {
					t.Fatalf("dt %d order %d: nothing stored", dt, o.ID)
				}
				w.step(600, dt)
				if w.rt.ents[2].queue.Has(o.ID) || w.trackID() != 0 {
					t.Fatalf("dt %d order %d behind %v: queued %v +0x3C9 = %d", dt, o.ID, behind, w.rt.ents[2].queue.Has(o.ID), w.trackID())
				}
			}
		}
	}
}

// TestPreemptRunsEndBody: a higher-priority order replaces 7 / 8 / 9 in tick
// through 0x4BB660: 0x4C1670 clears only with a non-zero 4th parameter,
// 0x4C17A0 always.
func TestPreemptRunsEndBody(t *testing.T) {
	cases := []struct {
		o    ai.Order
		want int
	}{
		{ai.Order{ID: ai.OrderMoveToRelative, Prio: 1, P: [4]int{3000, 0, 0, 7}, Deadline: 60000}, 0},
		{ai.Order{ID: ai.OrderMoveToRelative, Prio: 1, P: [4]int{3000, 0, 0, 0}, Deadline: 60000}, 5},
		{ai.Order{ID: ai.OrderMoveOnTrack, Prio: 1, P: [4]int{4, 1, 0, 0}, Deadline: 60000}, 0},
	}
	for _, c := range cases {
		w := trackWorld(t)
		queueOrder(w, 2, c.o)
		w.step(66, 33)
		w.rt.ps.setUnitTrackID(2, 5)
		queueOrder(w, 2, ai.Order{ID: ai.OrderIdle, Prio: 5, Deadline: 60000})
		w.step(33, 33)
		en := w.rt.ents[2]
		if en.cur == nil || en.cur.ID != ai.OrderIdle || en.queue.Has(c.o.ID) {
			t.Fatalf("order %d not preempted", c.o.ID)
		}
		if got := w.trackID(); got != c.want {
			t.Fatalf("order %d p4 %d: +0x3C9 = %d want %d", c.o.ID, c.o.P[3], got, c.want)
		}
	}
}

// TestEndBodyKeepsTrackPath: 0x4C1670 keeps the path when +0x3C9 != 0, the
// plan list has >= 2 nodes and no node was reached yet (+0x3E6 < 1); once a
// node is passed the path is cleared.
func TestEndBodyKeepsTrackPath(t *testing.T) {
	for _, passed := range []bool{false, true} {
		w := trackWorld(t)
		w.rt.moveFn = func(act *missionActor, goal [3]float32) bool {
			act.mover = &physics.Mover{Pos: act.pos, Heading: act.heading, Speed: 20}
			mid := [3]float32{(act.pos[0] + goal[0]) / 2, (act.pos[1] + goal[1]) / 2, goal[2]}
			act.mover.Follow([][3]float32{act.pos, mid, goal})
			return true
		}
		w.rt.ps.setUnitTrackID(2, 5)
		queueOrder(w, 2, ai.Order{ID: ai.OrderMoveToRelative, Prio: 1, P: [4]int{3000, 0, 0, 0}, Deadline: 60000})
		w.step(33, 33)
		a := w.cb.units[2].act
		if a.mover == nil || a.mover.PlanCount() != 2 {
			t.Fatal("no two-node plan")
		}
		if passed {
			w.step(3000, 33) // past the middle node (1500 of 3000 at 20 per tick)
			if a.mover == nil || a.mover.Passed() < 1 {
				t.Fatal("middle node not reached")
			}
		}
		w.rt.cancelRunning(w.rt.ents[2])
		if kept := a.mover != nil; kept == passed {
			t.Fatalf("passed %v: path kept %v", passed, kept)
		}
		if w.trackID() != 5 {
			t.Fatal("0x4C1670 with a zero 4th parameter cleared +0x3C9")
		}
	}
}

// TestCancelOrdersHasNoBody: 0x528300 (cancelOrders, the dead-victim path of
// 0x7C6240 l.458) runs no cancel body: +0x3C9 and the order-13 wait counter
// stay; interruptOrders (0x528300 + 0x4BB660) clears +0x3C9.
func TestCancelOrdersHasNoBody(t *testing.T) {
	w := trackWorld(t)
	queueOrder(w, 2, ai.Order{ID: ai.OrderMoveOnTrack, Prio: 1, P: [4]int{4, 1, 0, 0}, Deadline: 60000})
	w.step(66, 33)
	w.rt.cancelOrders(2)
	if w.rt.ents[2].queue.Len() != 0 || w.trackID() != 4 {
		t.Fatalf("0x528300: queue %d +0x3C9 = %d", w.rt.ents[2].queue.Len(), w.trackID())
	}
	w.rt.Queue(2).Add(ai.Order{ID: ai.OrderMoveOnTrack, Prio: 1, P: [4]int{4, 1, 0, 0}, Deadline: w.rt.clock + 60000}) // 0x4BAC60 with the running order marked
	w.step(66, 33)
	w.rt.interruptOrders(2)
	if w.rt.ents[2].queue.Len() != 0 || w.trackID() != 0 {
		t.Fatalf("0x4BB660: queue %d +0x3C9 = %d", w.rt.ents[2].queue.Len(), w.trackID())
	}
}

// TestOrderCancelBodies13And16 keeps the raw bodies of orders 13 / 0x16.
func TestOrderCancelBodies13And16(t *testing.T) {
	raw := make([]byte, entities.UnitRecordSize)
	binary.LittleEndian.PutUint32(raw[unitOffWaitInit:], 7)
	binary.LittleEndian.PutUint32(raw[unitOffTrackID:], 5)
	orderCancelBody(raw, 13)
	if binary.LittleEndian.Uint32(raw[unitOffWaitCur:]) != 7 || binary.LittleEndian.Uint32(raw[unitOffTrackID:]) != 5 {
		t.Fatal("order 13 body")
	}
}
