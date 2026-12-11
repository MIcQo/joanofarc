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
	// OriginalFPS is the frame limiter the original always uses: sys+0x18 is
	// set to 1 at 0x603726 and never cleared, so the 30 fps branch is dead
	// [C g2 Q1.6]. The loop is variable-timestep with no skip or catch-up.
	OriginalFPS = 500
	// OriginalFramePeriodMS is 1000/OriginalFPS (integer divide) = 2 ms.
	OriginalFramePeriodMS = 1000 / OriginalFPS
	// OriginalMaxDTMS clamps dt per iteration [C 0x499960].
	OriginalMaxDTMS = 1000
	// OriginalMaxSpeedFactor caps k = dt/1000*30.
	OriginalMaxSpeedFactor = 5.0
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
	// TimeScale is the scaled-dt multiplier sys.float[+0x44] (init 1.0).
	TimeScale float32
	// ScaledDeltaMS is sys+0x36 = int(dt*TimeScale) for the last AdvanceFrame.
	ScaledDeltaMS int64

	accumulator time.Duration
	dropped     int
}

// NewClock returns a zeroed Clock ready for 30 Hz stepping.
func NewClock() *Clock {
	return &Clock{TimeScale: 1.0}
}

// Seed sets both clocks to an absolute starting value (the original starts
// sys+0x2A = sys+0x32 = timeGetTime(), never 0 [C 0x499960]).
func (c *Clock) Seed(ms int64) {
	c.RealTimeMS = ms
	c.GameTimeMS = ms
}

// SpeedFactor returns k = clamp(dt/1000*30, max 5.0); dt == 0 gives exactly
// 1.0 [C g2 Q1.6].
func SpeedFactor(dtMS int64) float64 {
	if dtMS <= 0 {
		return 1.0
	}
	k := float64(dtMS) / 1000.0 * TickHz
	if k > OriginalMaxSpeedFactor {
		k = OriginalMaxSpeedFactor
	}
	return k
}

// AdvanceFrame is the original's per-iteration clock update (variable
// timestep): dt is clamped to [0, 1000] ms, +0x2E = dt, +0x2A += dt,
// +0x36 = int(dt*TimeScale), +0x32 += +0x36 (frozen while Paused). The clamped
// dt is applied even while the app is inactive. Returns the clamped dt.
func (c *Clock) AdvanceFrame(dtMS int64) int64 {
	if dtMS < 0 {
		dtMS = 0
	}
	if dtMS > OriginalMaxDTMS {
		dtMS = OriginalMaxDTMS
	}
	c.Tick++
	c.LastDeltaMS = dtMS
	c.ScaledDeltaMS = int64(float32(dtMS) * c.TimeScale)
	c.RealTimeMS += dtMS
	if !c.Paused {
		c.GameTimeMS += c.ScaledDeltaMS
	}
	return dtMS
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
	c.ScaledDeltaMS = int64(float32(dtMS) * c.TimeScale) // sys+0x36: speed 0 (pause) freezes game time
	c.RealTimeMS += dtMS
	if !c.Paused {
		c.GameTimeMS += c.ScaledDeltaMS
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
