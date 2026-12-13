package engine

import "testing"

// TestClbIdleClear: 0x518B90 clears the ladder stamp only once
// stamp + CLB_IDLE < now; a zero stamp stays zero.
func TestClbIdleClear(t *testing.T) {
	cb := &combatSim{clbIdle: 20}
	u := &cunit{clbStamp: 100}
	for _, now := range []uint32{100, 119, 120} {
		cb.clock = now
		cb.clbIdleClear(u)
		if u.clbStamp != 100 {
			t.Fatalf("clock %d: stamp cleared early", now)
		}
	}
	cb.clock = 121
	cb.clbIdleClear(u)
	if u.clbStamp != 0 {
		t.Fatalf("stamp %d, want 0 past CLB_IDLE", u.clbStamp)
	}
}

// TestClbIdleClearFrameLength: with 2 ms and 33 ms frames the stamp is
// cleared on the first frame past stamp + CLB_IDLE, so the two runs differ
// by less than one long frame.
func TestClbIdleClearFrameLength(t *testing.T) {
	clearedAt := func(dt uint32) uint32 {
		cb := &combatSim{clbIdle: 20}
		u := &cunit{clbStamp: 1000}
		for cb.clock = 0; cb.clock < 2000; cb.clock += dt {
			cb.clbIdleClear(u)
			if u.clbStamp == 0 {
				return cb.clock
			}
		}
		return 0
	}
	a, b := clearedAt(2), clearedAt(33)
	if a <= 1020 || b <= 1020 || a > 1020+2 || b > 1020+33 {
		t.Fatalf("cleared at %d (2 ms) / %d (33 ms)", a, b)
	}
}
