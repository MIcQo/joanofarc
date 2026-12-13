package physics

import "math"

// Blocked-path detour of 0x52DAA0 / 0x4F7BF0 [C: docs/ghidra/i30b G3,
// i31 5.2]. Unit fields: wait +0x3F6, waitInit +0x3FA, detour tried +0x3F2,
// phase +0x3EE, travel heading +0x40A, block counter +0x402 / stamp +0x406.

// detourBlockMs is the 500 ms block window of 0x52DAA0 (line 374).
const detourBlockMs = 500

// Detour is a unit's blocked-path state. The zero value is not ready: start
// it with NewDetour (waitInit = INIT_W_C, 0x4F8550).
type Detour struct {
	// Wait and WaitInit are in nominal 33 ms ticks. The original counts unit
	// ticks (frames); the port counts dtMs/33 per call so that the wait lasts
	// the same game time at any frame length [PORT].
	Wait     float32
	WaitInit int
	// Tried is +0x3F2: set by every detour, cleared only by a path clear
	// (0x422F10) that the caller reports with PathCleared.
	Tried bool
	// Phase is +0x3EE, kept modulo 2 by Plan.
	Phase int
	// blockMs is the block counter +0x402, weighted by the frame time [H:
	// the original adds or removes one per tick]; blockStart its stamp.
	blockMs    int
	blockStart int
}

// NewDetour starts the counters at INIT_W_C.
func NewDetour(initWC int) Detour {
	return Detour{Wait: float32(initWC), WaitInit: initWC}
}

// MoveRequested is the reset of 0x505DD0 (every new move request):
// wait = waitInit.
func (d *Detour) MoveRequested() { d.Wait = float32(d.WaitInit) }

// PathCleared is 0x422F10: the tried flag is cleared.
func (d *Detour) PathCleared() { d.Tried = false }

// Waiting reports wait < waitInit: the unit is counting down instead of
// following its path (0x52DAA0 line 284).
func (d *Detour) Waiting() bool { return d.Wait < float32(d.WaitInit) }

// Observe is the block test of a path-following unit that is not waiting
// (0x52DAA0 lines 353-392): blocked is the body contact flag (body+0x298 ==
// 1). The counter grows while blocked and shrinks (to 0) otherwise; its stamp
// is reset whenever it is 0. When more than 500 ms passed since the stamp and
// the counter is not 0, it resets and wait drops by one, which starts the
// countdown (Waiting). It reports that trigger; the caller then records the
// travel heading (0x4360D0) and, for a mounted unit, runs the stop skid.
func (d *Detour) Observe(blocked bool, nowMs, dtMs int) bool {
	if blocked {
		if d.blockMs == 0 {
			d.blockStart = nowMs
		}
		d.blockMs += max(dtMs, 1)
	} else {
		d.blockMs = max(d.blockMs-max(dtMs, 1), 0)
		if d.blockMs == 0 {
			d.blockStart = nowMs
		}
	}
	if nowMs-d.blockStart > detourBlockMs && d.blockMs != 0 {
		d.blockMs, d.blockStart = 0, nowMs
		d.Wait--
		return true
	}
	return false
}

// Countdown is the wait branch of 0x52DAA0 (lines 284-308) for a unit that is
// Waiting: wait drops by dtMs/33; when it falls below 1 the caller clears the
// path (0x422F10, which clears Tried: call PathCleared after reading detour;
// with Tried set the original clears it only when the unit has no usable
// path), and detour reports whether 0x4F7BF0 runs (only when no detour was
// tried since the last path clear; the caller then calls Plan). waitInit then
// grows by one, wrapping to initWC at maxWC (MAX_W_C, DAT_00A3CCDC), and the
// wait restarts. expired reports that the countdown ended this call.
func (d *Detour) Countdown(dtMs, initWC, maxWC int) (expired, detour bool) {
	if !d.Waiting() {
		return false, false
	}
	d.Wait -= float32(dtMs) / turnTickMs
	if d.Wait >= 1 {
		return false, false
	}
	detour = !d.Tried
	d.WaitInit++
	if d.WaitInit >= maxWC {
		d.WaitInit = initWC
	}
	d.Wait = float32(d.WaitInit)
	return true, detour
}

// DetourPlan is the side-step of 0x4F7BF0: Target is the move request.
type DetourPlan struct {
	Target [3]float32
	// SideDeg is the side-step heading in degrees.
	SideDeg float32
}

// Plan draws the side-step of 0x4F7BF0 for the unit at pos with travel
// heading travelDeg (+0x40A) and body heading bodyDeg (+0x1A), both in
// degrees, and advances the phase [C: i31 5.2]. rng(n) is the global
// generator 0x590540 in [0, n); the draws are, in order, rand(25) (phases 0/1)
// or rand(45) (phases 2/3), then rand(100) for X and rand(100) for Y. Phases
// 0/1: side = 90 + rand(25) degrees, negated when the angle from the travel
// heading to the body heading is below 180; heading = travel + side. Phase 2:
// travel - 90 - rand(45); phase 3: travel + 90 + rand(45) (unreachable, the
// phase is kept modulo 2). Target = pos + (cos, sin)(heading) *
// (rand(100) + 20) per axis, z unchanged. The caller sets Tried (done here),
// requests the move (100, 0, 0) and, when it gives a non-empty path, calls
// SecondLeg.
func (d *Detour) Plan(rng func(int) int, pos [3]float32, travelDeg, bodyDeg float32) DetourPlan {
	var h float64
	switch d.Phase {
	case 2:
		h = float64(travelDeg) - 90 - float64(rng(45))
	case 3:
		h = float64(travelDeg) + 90 + float64(rng(45))
	default:
		a := 90 + float64(rng(25))
		rel := math.Mod(float64(bodyDeg-travelDeg), 360)
		if rel < 0 {
			rel += 360
		}
		if rel < 180 {
			a = -a
		}
		h = float64(travelDeg) + a
	}
	rad := h * math.Pi / 180
	sx := float64(rng(100) + 20)
	sy := float64(rng(100) + 20)
	t := [3]float32{pos[0] + float32(math.Cos(rad)*sx), pos[1] + float32(math.Sin(rad)*sy), pos[2]}
	d.Tried = true
	d.Phase = (d.Phase + 1) % 2
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	return DetourPlan{Target: t, SideDeg: float32(h)}
}

// SecondLeg is the forward leg of 0x4F7BF0: from the last node of the
// side-step path, node + (cos, sin)(travel heading) * (rand(100) + 20) per
// axis (two draws, only when the side-step path exists) [C].
func SecondLeg(rng func(int) int, node [3]float32, travelDeg float32) [3]float32 {
	rad := float64(travelDeg) * math.Pi / 180
	sx := float64(rng(100) + 20)
	sy := float64(rng(100) + 20)
	return [3]float32{node[0] + float32(math.Cos(rad)*sx), node[1] + float32(math.Sin(rad)*sy), node[2]}
}

// SecondLegRadius is the search radius and trailing factor of the 0x66CB40
// call in 0x4F7BF0 [C; the factor's meaning is unknown]: BODY_R with -1.0,
// or, for UnitClass 8 engines other than BATTERING_RAM (+0x118 0xB),
// 3 * extent with 0.5. extent is the type's bounding extent by shape type
// (+0x1C3: 1 -> +0x1D3; 2 -> max |+0x1D7|, |+0x1E3|, |+0x1DB|, |+0x1E7|;
// 3 -> +0x1FB), else 2 * BODY_R; the caller passes it (0 = use 2*BODY_R).
func SecondLegRadius(bodyR int, class8NotRam bool, extent float32) (radius, factor float32) {
	if !class8NotRam {
		return float32(bodyR), -1
	}
	if extent == 0 {
		extent = float32(2 * bodyR)
	}
	return 3 * extent, 0.5
}
