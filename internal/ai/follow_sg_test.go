package ai

import "testing"

// TestSGFollow: type 3 FOLLOW_UNIT 0x5392D0 queues FOLLOW_UNIT prio 0
// (f, 180, r) 5000 ms and clears the target beyond FollowRadius + 200; near
// the followed unit with nothing to fight it goes IDLE.
func TestSGFollow(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{class: 1, task: TaskFollowUnit, para: [4]int{0, 2, 0, 0}, target: 9})
	w.add(2, &fu{x: 501})
	w.followR = 300
	Dispatch(w, AISpecialGeneral, 1)
	if o := first(u); o.ID != OrderFollowUnit || o.Prio != 0 || o.P != [4]int{2, 180, 300, 0} || o.Deadline != 5000 || u.target != 0 {
		t.Errorf("%+v target %d", o, u.target)
	}
	w.units[2].x = 500
	u.q.Clear()
	w.rands = []int{1}
	Dispatch(w, AISpecialGeneral, 1)
	if u.q.Len() != 0 || u.mode != ModeIdle {
		t.Errorf("near and idle: %v mode %v", ids(u), u.mode)
	}
}

// TestType1FollowNoLeader: a type-1 unit without a leader runs 0x5377B0 for
// FOLLOW_UNIT (0x531F90), the body type 2 shares.
func TestType1FollowNoLeader(t *testing.T) {
	w := newFake()
	u := w.add(1, &fu{class: 1, task: TaskFollowUnit, para: [4]int{0, 2, 0, 0}})
	w.add(2, &fu{x: 501})
	w.followR = 300
	Dispatch(w, AIHumanLightInfantry, 1)
	if o := first(u); o.ID != OrderFollowUnit || o.Prio != 0 {
		t.Errorf("%+v", o)
	}
}
