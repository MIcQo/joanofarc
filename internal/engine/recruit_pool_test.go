package engine

import "testing"

type fakeRecruitHost struct {
	valid, inside map[int]bool
	released      []int
}

func (h *fakeRecruitHost) UnitValid(u int) bool { return h.valid[u] }
func (h *fakeRecruitHost) InsideBox(u int) bool { return h.inside[u] }
func (h *fakeRecruitHost) ReleaseUnit(u int)    { h.released = append(h.released, u) }

func TestRecruitPoolRegen(t *testing.T) {
	f := &recruitFacility{Pool: 0, PoolMax: 2}
	f.tick(59999, nil)
	if f.Pool != 0 || f.TimerMs != 59999 {
		t.Fatalf("59999 ms: pool %d timer %d", f.Pool, f.TimerMs)
	}
	f.tick(1, nil)
	if f.Pool != 1 || f.TimerMs != 0 {
		t.Fatalf("60000 ms: pool %d timer %d", f.Pool, f.TimerMs)
	}
	// The remainder is discarded.
	f.tick(70000, nil)
	if f.Pool != 2 || f.TimerMs != 0 {
		t.Fatalf("overshoot: pool %d timer %d", f.Pool, f.TimerMs)
	}
	// Full pool: the timer still resets.
	f.tick(60000, nil)
	if f.Pool != 2 || f.TimerMs != 0 {
		t.Fatalf("full: pool %d timer %d", f.Pool, f.TimerMs)
	}
}

// The original discards the overflow, so 33 ms frames regen every 60027 ms
// and 2 ms frames every 60000 ms; away from the boundaries both agree.
func TestRecruitPoolFrameLength(t *testing.T) {
	run := func(dt, totalMs int) int {
		f := &recruitFacility{PoolMax: 100}
		for t := 0; t+dt <= totalMs; t += dt {
			f.tick(dt, nil)
		}
		return f.Pool
	}
	for _, total := range []int{30000, 90000, 330000, 630000} {
		if a, b := run(2, total), run(33, total); a != b {
			t.Fatalf("%d ms: 2 ms frames %d, 33 ms frames %d", total, a, b)
		}
	}
	if got := run(2, 630000); got != 10 {
		t.Fatalf("10.5 min = %d, want 10", got)
	}
}

func TestRecruitSlotRelease(t *testing.T) {
	h := &fakeRecruitHost{valid: map[int]bool{5: true, 6: true}, inside: map[int]bool{5: true}}
	f := &recruitFacility{Slots: []int{5, 6, 7, 0}}
	f.tick(16, h)
	if f.Slots[0] != 5 || f.Slots[1] != 0 || f.Slots[2] != 0 {
		t.Fatalf("slots %v", f.Slots)
	}
	if len(h.released) != 1 || h.released[0] != 6 {
		t.Fatalf("released %v (an invalid unit only clears the slot)", h.released)
	}
}
