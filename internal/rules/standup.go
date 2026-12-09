package rules

// Knock-down stand-up [C: docs/ghidra/i1-hero-states.md sec 1, 0x7C7AB0,
// 0x501190, 0x5045F0, 0x42D0E0]. The engine does not yet knock units down; this
// is the pure per-frame state step the action machine calls.

// Action ids of the fallen family and the stand-up clip.
const (
	ActionDownAttacked = 0x29 // DNATKED
	ActionKnockDn      = 0x40 // KNOCKDN
	ActionKnockDn2     = 0x41
	ActionKnockDn3     = 0x42
	ActionHDrop        = 0x4E // H_DROP: knocked off a horse
	ActionStandUp      = 0x3C
	ActionDie          = 0x2A
)

// InDownState reports whether action is one of the fallen actions
// (0x29, 0x40-0x42, 0x4E) whose clip-end rule is StepDown.
func InDownState(action int) bool {
	switch action {
	case ActionDownAttacked, ActionKnockDn, ActionKnockDn2, ActionKnockDn3, ActionHDrop:
		return true
	}
	return false
}

// DownEvent is the outcome of one StepDown frame.
type DownEvent int

const (
	// DownHold: nothing happens, the unit stays on the ground.
	DownHold DownEvent = iota
	// DownStandUp: stability := 100, request ActionStandUp, clear the DOWN
	// attack flag (+0x1E1 := 0).
	DownStandUp
	// DownDie: AI unit that is dead at the end of the lock: write the DIE
	// action directly (+0x219 = old action, +0x215 = 0x2A, +0x356 = 0).
	DownDie
)

// IsDead is 0x42D0E0: HP < 1 and the unit+0x120 state flag clear.
func IsDead(hp, stateFlag int32) bool { return hp < 1 && stateFlag == 0 }

// StepDown is the per-frame fallen-state rule of 0x7C7AB0. lock is the +0x1D1
// countdown (ms, int32), updated in place; dtMs the frame time; clipDone is
// 0x5045F0 == 0 (the clip has finished and holds its last frame; a looping
// clip is never done).
//
// AI units (and a hero not under direct control): the lock is frozen while the
// clip plays and ticks down by dt afterwards; the first frame with lock < 0
// stands the unit up (or kills it if dead). The directly controlled hero: the
// lock ticks every frame but is ignored; it stands as soon as the clip is done
// and it is not dead.
func StepDown(lock *int32, dtMs int32, clipDone, dead, aiControlled bool) DownEvent {
	if aiControlled {
		if !clipDone {
			return DownHold
		}
		*lock -= dtMs
		if *lock >= 0 {
			return DownHold
		}
		if dead {
			return DownDie
		}
		return DownStandUp
	}
	*lock -= dtMs
	if !clipDone || dead {
		return DownHold
	}
	return DownStandUp
}

// DownAttackLock is the lock a DOWN attack (action 0x22) leaves on a unit that
// is already down: 0, so it stands as soon as the DNATKED clip ends.
const DownAttackLock int32 = 0

// isHitReaction: 0x23, 0x26, 0x27, 0x28 and the knock-downs 0x40-0x42.
func isHitReaction(a int) bool {
	switch a {
	case 0x23, 0x26, 0x27, 0x28, ActionKnockDn, ActionKnockDn2, ActionKnockDn3:
		return true
	}
	return false
}

// FilterDownRequest is the 0x501190 gate for a unit that is in a down state:
// while lock > 0 an AI-controlled unit refuses every request except hit
// reactions (rewritten to DNATKED, the lock is not reset); DIE is refused too
// (death is applied at stand-up). Otherwise the request passes unchanged.
func FilterDownRequest(req int, lock int32, aiControlled bool) (action int, ok bool) {
	if !aiControlled || lock <= 0 {
		return req, true
	}
	if isHitReaction(req) {
		return ActionDownAttacked, true
	}
	return 0, false
}
