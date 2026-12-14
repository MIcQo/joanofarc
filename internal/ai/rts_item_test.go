package ai

import "testing"

// RTS_ATTACK_ITEM of the melee types: types 1..3 (0x535A20, 0x538140,
// 0x53A9D0) end the task unless the item is an existing BOX (0x65B6A0); types
// 4/5 (0x53C960, 0x53F4C0) approach first and test the BOX only in ATTACK.
// Near a BOX: mode ATTACK, TURN(10) prio 4 to the item, the type's attack.
func TestRTSAttackItemShapes(t *testing.T) {
	// Type 1, not a box: ended at once, nothing queued.
	w := newFake()
	u := w.add(1, &fu{task: TaskRTSAttackItem, para: [4]int{0, 7}})
	w.itemDist, w.itClass = 500, 1
	Dispatch(w, AIHumanLightInfantry, 1)
	if len(w.ended) != 1 || u.q.Len() != 0 {
		t.Fatalf("type 1 non-box: ended %v queue %d", w.ended, u.q.Len())
	}
	// Type 4, not a box, far: approach (100, 50), task kept.
	w = newFake()
	u = w.add(1, &fu{task: TaskRTSAttackItem, para: [4]int{0, 7}})
	w.itemDist, w.itClass = 500, 1
	Dispatch(w, AIHumanHeavyInfantry, 1)
	if o := first(u); len(w.ended) != 0 || o.ID != OrderApproachItem || o.P != [4]int{7, 100, 50, 0} || o.Prio != 1 {
		t.Fatalf("type 4 far: ended %v order %+v", w.ended, o)
	}
	// Type 4, not a box, near: ended in ATTACK.
	w = newFake()
	u = w.add(1, &fu{task: TaskRTSAttackItem, para: [4]int{0, 7}})
	w.itemDist, w.itClass = 149, 1
	Dispatch(w, AIHumanHeavyInfantry, 1)
	if len(w.ended) != 1 || u.mode != ModeAttack {
		t.Fatalf("type 4 near non-box: ended %v mode %v", w.ended, u.mode)
	}
	// A gone item: types 1..3 end; type 5 reads ItemDist 0, ends in ATTACK.
	for _, id := range []int{AIHumanLightGeneral, AIHumanHeavyGeneral} {
		w = newFake()
		w.add(1, &fu{task: TaskRTSAttackItem, para: [4]int{0, 7}})
		w.itClass, w.gone = 10, true
		Dispatch(w, id, 1)
		if len(w.ended) != 1 {
			t.Fatalf("type %d gone item: ended %v", id, w.ended)
		}
	}
	// Type 3 near a box: ATTACK, TURN prio 4 with the item rotation.
	w = newFake()
	u = w.add(1, &fu{task: TaskRTSAttackItem, para: [4]int{0, 7}})
	w.itemDist, w.itClass, w.rotItem = 100, 10, 33
	Dispatch(w, AISpecialGeneral, 1)
	turned := false
	for _, o := range u.q.Orders() {
		if o.ID == OrderTurn && o.Prio == 4 && o.P[0] == 33 {
			turned = true
		}
	}
	if len(w.ended) != 0 || u.mode != ModeAttack || !turned {
		t.Fatalf("type 3 near box: ended %v mode %v queue %+v", w.ended, u.mode, u.q.Orders())
	}
}
