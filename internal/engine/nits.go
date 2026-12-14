package engine

import "joanofarc/internal/ai"

// Small rules of REMAINING item 52 (docs/ghidra/i36 3.4, 3.10; i42 2).

// Unit fields of the order cancel bodies.
const (
	unitOffWaitCur   = 0x3F6 // blocked-path wait counter
	unitOffWaitInit  = 0x3FA // its reload value
	unitOffComboStr  = 0x227 // typed combo string (6 bytes)
	unitOffComboLen  = 0x233 // its length
	orderCancelWait  = 13
	orderCancelCombo = 0x16
)

// orderCancelBody is the raw cancel body of 0x4BB660 for orders 13 and 0x16:
// order 13 (0x4C1390) restores the wait counter +0x3F6 from +0x3FA, order
// 0x16 (0x4C18F0) clears the typed combo (+0x233 = 0, +0x227 = 0); both
// return the unit to idle [C i42 2] (the idle return is the caller's queue
// clear in the port). Orders 7 / 8 / 9 run orderEndBody (cancelBody).
func orderCancelBody(raw []byte, id int) {
	switch id {
	case orderCancelWait:
		copy(raw[unitOffWaitCur:unitOffWaitCur+4], raw[unitOffWaitInit:unitOffWaitInit+4])
	case orderCancelCombo:
		raw[unitOffComboLen] = 0
		raw[unitOffComboStr] = 0
	}
}

// moveEndSkid: the mounted move actions (H_WALK 0x44, H_BACK 0x45,
// H_RUN 0x46) for which the end bodies run the stop skid 0x4533E0 instead of
// 0x508B90(0, 1).
func moveEndSkid(act int) bool { return act == 0x44 || act == 0x45 || act == 0x46 }

// orderEndBody is the end and cancel body of the move orders (0x4BB660 cases
// 7 / 8 / 9 call the same functions as the executors' ends) [C dq 0x4C1670,
// 0x4C17A0; i67 Q3b]:
//
//   - MOVE_TO_TARGET 7 / MOVE_TO_RELATIVE 8, 0x4C1670: +0x3C9 = 0 when the
//     order's 4th parameter (+0x2E) is non-zero; MOVE_ON_TRACK 9, 0x4C17A0:
//     +0x3C9 = 0 always;
//   - the idle request 0x508B90(0, 1) (setIdle), or the stop skid 0x4533E0
//     (stopSkid) for a rider (+0x1E2) in action 0x44 / 0x45 / 0x46;
//   - the path clear 0x422F10 (stopWalk, +0x3F2 off) and +0x3F6 = +0x3FA
//     (moveRequested). 0x4C1670 keeps the path when +0x3C9 != 0, the node's
//     track set (+0x339 -> +0x5C, always present for the port's one loaded
//     stage, i69 Q4) exists, the plan list holds >= 2 nodes (0x66E8A0 on
//     +0x432) and no node was reached yet (+0x3E6 < 1, dis 0x4C1728); then
//     only the wait counter is restored.
//
// Other orders are left alone. It runs before the order leaves the queue.
func (rt *aiRuntime) orderEndBody(en *aiEnt, o ai.Order) {
	if o.ID != ai.OrderMoveToTarget && o.ID != ai.OrderMoveToRelative && o.ID != ai.OrderMoveOnTrack {
		return
	}
	if rt.ps != nil && (o.ID == ai.OrderMoveOnTrack || o.P[3] != 0) {
		rt.ps.setUnitTrackID(en.rec, 0)
	}
	a := en.act
	if a == nil {
		return
	}
	if rt.ps != nil && rt.ps.mountOf(en.rec) != 0 && moveEndSkid(rt.unitAction(en)) {
		rt.stopSkid(en) // 0x4533E0
	} else {
		rt.setIdle(en) // 0x508B90(0, 1)
	}
	keep := o.ID != ai.OrderMoveOnTrack && rt.ps != nil && rt.ps.unitTrackID(en.rec) != 0 &&
		a.mover != nil && a.mover.PlanCount() >= 2 && a.mover.Passed() < 1
	if keep {
		rt.pathOf(a).d.MoveRequested() // +0x3F6 = +0x3FA
		return
	}
	rt.stopWalk(en)
	en.walking = false
	rt.moveRequested(a, true) // 0x422F10 + the wait restore
}

// cancelBody runs the 0x4BB660 cancel body of the running order of en:
// orderEndBody for 7 / 8 / 9, the raw bodies of 13 / 0x16; order 13's wait
// counter lives in the detour state (+0x3F6 = +0x3FA is its MoveRequested).
func (rt *aiRuntime) cancelBody(en *aiEnt) {
	if en.cur == nil {
		return
	}
	rt.orderEndBody(en, *en.cur)
	if rt.ps == nil || rt.ps.mp == nil || rt.ps.mp.ents == nil {
		return
	}
	if u, ok := rt.ps.mp.ents.Units.Get(int32(en.rec)); ok {
		orderCancelBody(u.Raw[:], en.cur.ID)
	}
	if rt.paths != nil && en.cur.ID == orderCancelWait {
		if st := rt.paths.units[int32(en.rec)]; st != nil {
			st.d.MoveRequested()
		}
	}
}

// orderGateAction is the action test of the order runner 0x4BAF80 (dis
// 0x4BAFE5-0x4BB02D): with unit +0x215 at 0x40, 0x41, 0x42, 0x3C, 0x29 or
// 0x4E no executor runs; the running order and +0x3C9 are kept (only the
// pending queue entries expire, 0x4BAEE0). The same test at the top of
// 0x4BFA10 is therefore unreachable (its only callers are 0x4BB1F0 /
// 0x4BB244 in 0x4BAF80).
func orderGateAction(act int) bool { return hitSetH(act) }

// moveReady is 0x508AB0 for the port's action model: true for the original
// ids 1-6, 8, 0x43, 0x59, 0x5A; the port's action 0 is the idle state when
// no walk runs (the walker requests idle 0x508B90 at its list end, 0x52DAA0
// l.480-490) and the walk (0x0A / 0x0B, not in the set) while a mover runs.
func (rt *aiRuntime) moveReady(en *aiEnt) bool {
	act := en.action
	if rt.cb != nil {
		if c := rt.cb.actionOf(en.rec); c != 0 {
			act = c
		}
	}
	if act == 0 {
		return en.act == nil || en.act.mover == nil
	}
	return readyAction(act)
}

// readyAction is the action list of 0x508AB0: 1-6, 8, 0x43, 0x59, 0x5A.
func readyAction(act int) bool {
	switch act {
	case 1, 2, 3, 4, 5, 6, 8, 0x43, 0x59, 0x5A:
		return true
	}
	return false
}

// linkedMirrorAction is the table of 0x459970 (called from 0x501190): when a
// unit with a link (+0x1F9) enters action id, the linked unit gets the
// returned action (0x68 CA_IDLE, 0x69 CA_RUN, 0x6A CA_WALK) [C values, S
// that the pair is a puller and its cart, i36 3.10].
func linkedMirrorAction(id int) (int, bool) {
	switch id {
	case 1:
		return 0x68, true
	case 10:
		return 0x6A, true
	case 11, 12, 13:
		return 0x69, true
	}
	return 0, false
}

// mirrorLinked applies linkedMirrorAction to the unit linked to owner.
func (cb *combatSim) mirrorLinked(owner *cunit, id int) bool {
	r := cb.record(owner)
	if r == nil {
		return false
	}
	l := cb.units[rdI32(r.Raw[:], unitOffLinkTarget)]
	act, ok := linkedMirrorAction(id)
	if l == nil || !ok {
		return false
	}
	l.action = act
	return true
}
