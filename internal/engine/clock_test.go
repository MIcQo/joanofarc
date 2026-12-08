package engine

import (
	"testing"
	"time"
)

func TestTickDeltaMSCadenceAndExactSecond(t *testing.T) {
	// First 9 ticks must follow 33, 33, 34 repeating.
	wantPattern := []int64{33, 33, 34, 33, 33, 34, 33, 33, 34}
	for i, want := range wantPattern {
		if got := TickDeltaMS(uint64(i)); got != want {
			t.Fatalf("TickDeltaMS(%d) = %d, want %d", i, got, want)
		}
	}

	// Acceptance criterion (doc 08 M1, doc 09 §3.2):
	// every 30 ticks advance clocks by exactly 1,000 ms with zero drift.
	c := NewClock()
	for sec := 1; sec <= 600; sec++ {
		for i := 0; i < 30; i++ {
			c.StepTick()
		}
		wantMS := int64(sec * 1000)
		if c.RealTimeMS != wantMS {
			t.Fatalf("after %d s (%d ticks): RealTimeMS = %d, want %d", sec, c.Tick, c.RealTimeMS, wantMS)
		}
		if c.GameTimeMS != wantMS {
			t.Fatalf("after %d s (%d ticks): GameTimeMS = %d, want %d", sec, c.Tick, c.GameTimeMS, wantMS)
		}
	}
}

func TestClockCatchUpCapAndPause(t *testing.T) {
	c := NewClock()

	// Small sub-tick frame delta -> 0 ticks.
	if n := c.Accumulate(10 * time.Millisecond); n != 0 {
		t.Fatalf("Accumulate(10ms) = %d, want 0", n)
	}
	// Adding 25ms reaches 35ms -> 1 tick with ~1.67ms left over.
	if n := c.Accumulate(25 * time.Millisecond); n != 1 {
		t.Fatalf("Accumulate(+25ms) = %d, want 1", n)
	}

	// Huge lag spike (2 seconds) clamped to 1s (30 ticks due) -> capped at 5,
	// excess dropped so the next tiny frame does not fire extra ticks.
	if n := c.Accumulate(2 * time.Second); n != MaxCatchUpTicks {
		t.Fatalf("Accumulate(2s) = %d, want MaxCatchUpTicks (%d)", n, MaxCatchUpTicks)
	}
	if c.DroppedTicks() == 0 {
		t.Fatalf("expected DroppedTicks > 0 after 2s spike")
	}
	if n := c.Accumulate(1 * time.Millisecond); n != 0 {
		t.Fatalf("after excess drop, Accumulate(1ms) = %d, want 0", n)
	}

	// Paused clock advances RealTimeMS but freezes GameTimeMS.
	c.StepTick()
	beforeGame := c.GameTimeMS
	beforeReal := c.RealTimeMS
	c.Paused = true
	dt := c.StepTick()
	if c.RealTimeMS != beforeReal+dt {
		t.Fatalf("paused RealTimeMS = %d, want %d", c.RealTimeMS, beforeReal+dt)
	}
	if c.GameTimeMS != beforeGame {
		t.Fatalf("paused GameTimeMS changed from %d to %d", beforeGame, c.GameTimeMS)
	}
}
