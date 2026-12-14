package engine

import (
	"joanofarc/internal/ai"
	"joanofarc/internal/rules"
)

// victoryOpen is the world side of the victory interface open 0x6E7900 (the
// end-condition block of 0x471620): [C dis 0x6E795A-0x6E7AA5]
//   - 0x4E4520(7, 0x7F, 1, 0, 0, 0) fills a local 25-byte task block (thiscall
//     on [ebp-0x20], dis 0x6E7966) that 0x527FB0 later stores: task IDLE 7,
//     priority 0x7F, p1 1. It is not a sound or music cue;
//   - the main character, when its record is valid, gets 0x508B90(0, 1);
//   - every valid unit record from the highest down, the main character
//     included: unless the campaign mission DAT_00A58FA7 is 5 (dis 0x6E79E5
//     jumps to 0x6E7A62), the running order +0x2A1 is cancelled (0x4BB660
//     when its +0x1D is set), deleted (0x415220(1)) and nulled, and the IDLE
//     block is stored (0x527FB0); then, in every mission, 0x508B90(0, 1);
//   - 0x42B6E0 by the controller mode DAT_00A5B9F8: 0 and 3 -> (1), 1 -> (0),
//     others are not called. In each called case 0x42B6E0 leaves (mode 1 with
//     0 tests param == 0), so the range mode ends in schemes K, J and FPS and
//     stays under RTS (mode 4); the port has no scheme 2. That is bowLeaveFor.
//
// The result sentence and the panel reset are the screen's (screens.go).
func (ps *playSession) victoryOpen() {
	if ps.mp == nil || ps.mp.ents == nil {
		ps.bowLeaveFor()
		return
	}
	if _, ok := ps.mp.ents.Units.Get(ps.recno); ok {
		ps.heroIdleRequest()
	}
	cancel := ps.scenario != 5
	for rec := ps.unitSlots(); rec >= 1; rec-- {
		if _, ok := ps.mp.ents.Units.Get(int32(rec)); !ok {
			continue
		}
		ps.haltUnit(rec, cancel)
	}
	ps.bowLeaveFor()
}

// unitSlots is the highest unit record number (0x417AD0).
func (ps *playSession) unitSlots() int {
	if ps.mp == nil || ps.mp.ents == nil {
		return 0
	}
	return ps.mp.ents.Units.Slots()
}

// heroIdleRequest is 0x508B90(0, 1) on the main character: a live hero not in
// a ready action (0x508AB0) returns to idle.
func (ps *playSession) heroIdleRequest() {
	if hu := ps.cb.units[int(ps.recno)]; hu != nil && ps.cb.alive(hu) && !readyAction(hu.action) {
		hu.sw = nil
		ps.cb.toIdle(hu)
	}
}

// haltUnit is the per-record body of 0x6B8AF0 and 0x6E7900. With cancel the
// running order is cancelled (0x4BB660) and freed and the task IDLE 7 prio
// 0x7F p1 1 is stored (0x527FB0); then 0x508B90(0, 1) runs.
func (ps *playSession) haltUnit(rec int, cancel bool) {
	var en *aiEnt
	if ps.ai != nil {
		en = ps.ai.ents[rec]
	}
	if cancel {
		if cu := ps.cb.units[rec]; cu != nil && rec != int(ps.recno) {
			cu.sw = nil
		}
		if en != nil {
			if en.cur != nil {
				ps.ai.cancelRunning(en)
			}
			en.queue.Clear()
			en.cur, en.started = nil, false
		}
		if sc := ps.mp.script; sc != nil && sc.unitsHost != nil {
			sc.unitsHost.GiveTask(rec, ai.TaskIdle, [5]int{0x7F, 1, 0, 0, 0}, false)
		}
	}
	if rec == int(ps.recno) {
		ps.heroIdleRequest()
		return
	}
	switch cu := ps.cb.units[rec]; {
	case en != nil && en.act != nil && !en.dead:
		ps.ai.setIdle(en)
	case en == nil && cu != nil && ps.cb.alive(cu) && !inHitSet(cu.action) && cu.action != rules.ActionStandUp:
		ps.cb.toIdle(cu) // a unit the AI runtime does not drive
	}
}
