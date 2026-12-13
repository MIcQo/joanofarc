package physics

// Timer and distance units of the GAMEPLAY.RES movement keys [C: g3-movement
// Q2.12]. The game clock is real milliseconds (DAT_00A500BA); callers on a
// tick clock convert with the real tick length.

// ClbIdleReady reports whether a unit is idle for CLB_IDLE [C: 0x500BA0]:
// the stamp (unit+0x20F) is in milliseconds and the unit is ready only when
// now ≥ stamp + CLB_IDLE.
func ClbIdleReady(nowMs, stampMs, clbIdle int) bool { return nowMs >= stampMs+clbIdle }

// ClbIdleExpired reports whether the stamp is to be cleared [C: 0x518B90]:
// stamp + CLB_IDLE < now.
func ClbIdleExpired(nowMs, stampMs, clbIdle int) bool { return stampMs+clbIdle < nowMs }

// JumpImpulse is the vertical jump impulse [C: 0x437B60]:
// 5000·min(hold, JUMPMAXD)/JUMPMAXD + 5000, from 5000 (tap) to 10000 (full
// hold), in the engine force units of 0x505CC0. JUMPMIND is dead (never read).
// TODO(ghidra g3 Q2.12): the conversion of this value to velocity is unread.
func JumpImpulse(holdMs, jumpMaxD int) float32 {
	if jumpMaxD <= 0 {
		return 5000
	}
	return 5000*float32(min(max(holdMs, 0), jumpMaxD))/float32(jumpMaxD) + 5000
}
