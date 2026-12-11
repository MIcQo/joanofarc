package physics

import "math"

// Body heading turner 0x4F2190 [C: docs/ghidra/i30b G2, i31 5.1]: every unit
// tick rotates the body heading (+0x1A) toward the desired heading (+0x1E) by
// (now - lastTick)/33.0 * k degrees, k by the type's Special / body kind
// (+0x118), capped per tick.
const (
	turnTickMs  = 33.0 // 0x9D74D0
	turnCapNear = 25.0 // 0x9D74CC: distance class (unit+0x22) < 2
	turnCapFar  = 90.0 // 0x9CFBA8: otherwise
)

// TurnRateForShape is k of 0x4F2190 in degrees per 33 ms for the type's
// +0x118 value (specialKind): CANNON 4, SEIGE_TOWER 8, BOMBARD 9,
// TREBUCHET 10, BATTERING_RAM 11 and 13 (unknown names) turn 1; FAUCONNEAU 5
// turns 2; CROSSBOW 6 turns 5; everything else 20 [C].
func TurnRateForShape(shape int) float32 {
	switch shape {
	case 4, 8, 9, 0xA, 0xB, 0xD:
		return 1
	case 5:
		return 2
	case 6:
		return 5
	}
	return 20
}

// TurnCap is the per-tick cap of 0x4F2190: 25 degrees for distance class
// (unit+0x22) below 2, else 90 [C].
func TurnCap(distClass int) float32 {
	if distClass < 2 {
		return turnCapNear
	}
	return turnCapFar
}

// BodyTurn is one call of 0x4F2190: body and desired are degrees, rate is
// TurnRateForShape, cap is TurnCap (0 = no cap). The step is
// dtMs/33*rate, clamped to cap when cap <= step; the body turns the shorter
// way, at most the remaining difference, and wraps to [0, 360) (exactly 360
// -> 0). turning is the original's return value step <= remaining: it is
// still true on the call that closes the gap exactly, and AI units skip their
// path step (0x52DAA0) while it is true [C].
func BodyTurn(body, desired float32, dtMs int, rate, cap float32) (newBody float32, turning bool) {
	diff := math.Mod(float64(desired-body), 360)
	if diff < 0 {
		diff += 360
	}
	if diff <= 0 || diff >= 360 {
		return body, false
	}
	step := float64(dtMs) / turnTickMs * float64(rate)
	if cap > 0 && float64(cap) <= step {
		step = float64(cap)
	}
	b := float64(body)
	remaining := diff
	if diff < 180 {
		b += math.Min(diff, step)
	} else {
		remaining = 360 - diff
		b -= math.Min(remaining, step)
	}
	b = math.Mod(b, 360)
	if b < 0 {
		b += 360
	}
	if b >= 360 {
		b = 0
	}
	return float32(b), step <= remaining
}
