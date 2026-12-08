package engine

import "time"

const (
	// TickHz is the fixed simulation tick rate (doc 07 §4, S01 §5).
	TickHz = 30
	// MaxCatchUpTicks caps catch-up simulation ticks per frame, matching the
	// original engine's speed-factor cap of 5.0 (doc 01 §6, doc 07 §4).
	MaxCatchUpTicks = 5
	// MaxFrameDT clamps wall-clock frame delta to 1,000 ms (doc 01 §6).
	MaxFrameDT = time.Second
	// TickPeriod is the exact duration of one 30 Hz tick (33.333... ms).
	TickPeriod = time.Second / TickHz
)

// TickDeltaMS returns the integer millisecond step for tick t:
//
//	floor((t+1)*1000/30) - floor(t*1000/30)
//
// This produces the exact repeating cadence 33, 33, 34 ms so every 30 ticks
// advance integer-ms clocks by exactly 1,000 ms with zero drift (doc 07 §4).
func TickDeltaMS(tick uint64) int64 {
	next := ((tick + 1) * 1000) / TickHz
	cur := (tick * 1000) / TickHz
	return int64(next - cur)
}

// Clock drives the fixed 30 Hz accumulator and integer-millisecond simulation
// clocks (sys+0x2A real time, sys+0x32 scaled game time, sys+0x2E delta;
// doc 01 §8.1, doc 07 §4).
type Clock struct {
	// Tick is the total number of simulation ticks executed since start.
	Tick uint64
	// RealTimeMS is the monotonically accumulated real-time clock in ms (sys+0x2A).
	RealTimeMS int64
	// GameTimeMS is the accumulated gameplay clock in ms (sys+0x32); does not
	// advance while Paused is true.
	GameTimeMS int64
	// LastDeltaMS is the integer-ms delta applied by the most recent tick (33 or 34).
	LastDeltaMS int64
	// Paused mirrors sys+0x151: skips world/game-clock advancement while menus
	// and real-time timers keep running.
	Paused bool

	accumulator time.Duration
	dropped     int
}

// NewClock returns a zeroed Clock ready for 30 Hz stepping.
func NewClock() *Clock {
	return &Clock{}
}

// Accumulate adds a wall-clock frame delta (clamped to [0, 1000 ms]) to the
// fixed-step accumulator and returns how many simulation ticks should run this
// frame, in [0, MaxCatchUpTicks].
//
// If more than MaxCatchUpTicks ticks are due, the excess backlog is dropped so
// slow frames do not spiral, matching the original's k <= 5.0 cap (doc 07 §4).
func (c *Clock) Accumulate(dt time.Duration) int {
	if dt < 0 {
		dt = 0
	}
	if dt > MaxFrameDT {
		dt = MaxFrameDT
	}
	c.accumulator += dt

	ticks := int(c.accumulator / TickPeriod)
	if ticks == 0 {
		return 0
	}
	if ticks > MaxCatchUpTicks {
		c.dropped += ticks - MaxCatchUpTicks
		// Drop excess accumulated time beyond the catch-up cap.
		c.accumulator = 0
		return MaxCatchUpTicks
	}
	c.accumulator -= time.Duration(ticks) * TickPeriod
	return ticks
}

// StepTick advances the integer-ms clocks by one fixed 30 Hz tick (33/33/34 ms)
// and returns the delta applied in milliseconds.
func (c *Clock) StepTick() int64 {
	dtMS := TickDeltaMS(c.Tick)
	c.Tick++
	c.LastDeltaMS = dtMS
	c.RealTimeMS += dtMS
	if !c.Paused {
		c.GameTimeMS += dtMS
	}
	return dtMS
}

// Alpha returns the fractional progress [0, 1) toward the next tick, used only
// when Rules.SmoothRender is enabled (doc 07 §4, §9).
func (c *Clock) Alpha() float32 {
	if c.accumulator <= 0 {
		return 0
	}
	a := float32(c.accumulator) / float32(TickPeriod)
	if a >= 1 {
		return 1
	}
	return a
}

// DroppedTicks returns the cumulative number of ticks dropped due to the
// MaxCatchUpTicks cap.
func (c *Clock) DroppedTicks() int {
	return c.dropped
}
