package rules

import "testing"

func TestStepDownAIFreezesLockWhileClipPlays(t *testing.T) {
	lock := int32(500)
	for i := 0; i < 10; i++ {
		if ev := StepDown(&lock, 33, false, false, true); ev != DownHold || lock != 500 {
			t.Fatalf("clip playing: ev=%v lock=%d", ev, lock)
		}
	}
}

func TestStepDownAIStandsWhenLockNegative(t *testing.T) {
	lock := int32(100)
	// 100 -> 67 -> 34 -> 1 -> -32: stands on the first frame with lock < 0.
	for i := 0; i < 3; i++ {
		if ev := StepDown(&lock, 33, true, false, true); ev != DownHold {
			t.Fatalf("frame %d: %v", i, ev)
		}
	}
	if lock != 1 {
		t.Fatalf("lock=%d", lock)
	}
	if ev := StepDown(&lock, 33, true, false, true); ev != DownStandUp || lock != -32 {
		t.Fatalf("ev=%v lock=%d", ev, lock)
	}
}

func TestStepDownAIExactZeroStillHolds(t *testing.T) {
	lock := int32(33)
	if ev := StepDown(&lock, 33, true, false, true); ev != DownHold || lock != 0 {
		t.Fatalf("lock>=0 holds: ev=%v lock=%d", ev, lock)
	}
	if ev := StepDown(&lock, 1, true, false, true); ev != DownStandUp {
		t.Fatalf("ev=%v", ev)
	}
}

func TestStepDownAIDeadDiesAtStandUp(t *testing.T) {
	lock := int32(-1) // already expired
	if ev := StepDown(&lock, 10, true, true, true); ev != DownDie {
		t.Fatalf("ev=%v", ev)
	}
	lock = 5
	if ev := StepDown(&lock, 10, false, true, true); ev != DownHold {
		t.Fatalf("dead unit still down while clip plays: %v", ev)
	}
}

func TestStepDownDownAttackStandsAtClipEnd(t *testing.T) {
	lock := DownAttackLock
	if ev := StepDown(&lock, 1, true, false, true); ev != DownStandUp {
		t.Fatalf("ev=%v", ev)
	}
}

func TestStepDownHeroIgnoresLock(t *testing.T) {
	lock := int32(2000)
	if ev := StepDown(&lock, 33, false, false, false); ev != DownHold || lock != 1967 {
		t.Fatalf("lock ticks while clip plays: ev=%v lock=%d", ev, lock)
	}
	if ev := StepDown(&lock, 33, true, false, false); ev != DownStandUp {
		t.Fatalf("hero stands at clip end: %v", ev)
	}
	if ev := StepDown(&lock, 33, true, true, false); ev != DownHold {
		t.Fatalf("dead hero: %v", ev)
	}
}

func TestFilterDownRequest(t *testing.T) {
	if a, ok := FilterDownRequest(0x23, 100, true); !ok || a != ActionDownAttacked {
		t.Fatalf("hit reaction -> DNATKED: %x %v", a, ok)
	}
	if a, ok := FilterDownRequest(ActionKnockDn2, 100, true); !ok || a != ActionDownAttacked {
		t.Fatalf("second knock-down -> DNATKED: %x %v", a, ok)
	}
	if _, ok := FilterDownRequest(ActionDie, 100, true); ok {
		t.Fatal("DIE must be refused while the lock is up")
	}
	if _, ok := FilterDownRequest(1, 100, true); ok {
		t.Fatal("idle must be refused while down")
	}
	if a, ok := FilterDownRequest(ActionDie, 0, true); !ok || a != ActionDie {
		t.Fatal("lock expired: passes")
	}
	if a, ok := FilterDownRequest(1, 100, false); !ok || a != 1 {
		t.Fatal("direct hero passes")
	}
}

func TestInDownStateAndIsDead(t *testing.T) {
	for _, a := range []int{0x29, 0x40, 0x41, 0x42, 0x4E} {
		if !InDownState(a) {
			t.Fatalf("%x", a)
		}
	}
	if InDownState(0x3C) || InDownState(1) {
		t.Fatal("stand-up/idle are not down states")
	}
	if !IsDead(0, 0) || IsDead(0, 1) || IsDead(1, 0) {
		t.Fatal("IsDead")
	}
}
