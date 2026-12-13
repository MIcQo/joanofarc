package rendering

import "math"

// LightFlicker is the light-group animation record stepped by 0x4AFD60 (walk
// 0x4B0780, i30b G10, i35 2.7). Value is the number written to every light
// of the group (light+0x4C).
type LightFlicker struct {
	Mode       int32   // [0]: 1 random flicker, 2 linear ping-pong
	Dir        int32   // [2]: 1 rising, -1 falling
	Min, Max   float32 // [3], [4]
	Speed      float32 // [5]: units per second
	PhaseStart uint32  // [6]: game-clock ms of the phase start, 0 = no phase yet
	PhaseLen   int32   // [7]: phase length in ms
	Value      float32 // light+0x4C of the group (all lights share it)
}

// Step runs one call of 0x4AFD60. now is the game clock (DAT_00A500BA) and
// dtMs the scaled step (DAT_00A500BE). g must be the gameplay generator
// (0xA45FA8): mode 1 draws one rand01 per call, plus one more when a phase
// starts or ends, so the stream advances once per call like the original's
// once per frame. The original calls it once per world frame; Go calls it
// once per simulation tick. [H] call rate (per sim tick, not per render frame) (i57 r19).
// The original skips both modes, with no random draw, while the group has
// no lights (0x4B01E0 == 0); the caller must not call Step then, or the Sim
// stream diverges. Returns false when the record has no effect (unknown mode).
func (f *LightFlicker) Step(now uint32, dtMs int32, g Rand15) bool {
	switch f.Mode {
	case 1:
		f.stepFlicker(now, g)
		return true
	case 2:
		f.stepPingPong(dtMs)
		return true
	}
	return false
}

func (f *LightFlicker) stepFlicker(now uint32, g Rand15) {
	var t float64
	if f.PhaseStart != 0 {
		var el uint32
		if f.Dir == 1 {
			el = now - f.PhaseStart
		} else {
			el = f.PhaseStart + uint32(f.PhaseLen) - now
		}
		// fildll of the zero-extended u32 (0x4AFDEE): a falling phase that
		// overshoots wraps to a huge t and restarts as "phase end" below.
		t = float64(float32(float64(el) / float64(f.PhaseLen)))
	}
	var amp float64
	switch {
	case f.PhaseStart == 0 || !(t > 0): // t <= 0 (NaN included: fcomp sets C0/C3)
		amp = 0
		f.Dir = 1
		f.PhaseStart = now
		f.newPhaseLen(g)
	case t < 1:
		t2 := float64(float32(t * t))
		amp = float64(float32(float64(f.Max-f.Min) * float64(float32(t2*t2))))
	default:
		amp = float64(f.Max - f.Min)
		f.Dir = -1
		f.PhaseStart = now
		f.newPhaseLen(g)
	}
	v := (rand01(g)-0.5)*1.0*amp + float64(f.Min)
	f.Value = float32(clampF64(v, float64(f.Min), float64(f.Max)))
}

// newPhaseLen: base = trunc((max - min) * 1000 / speed); length =
// trunc(base + (rand01 - 0.25) * 0.5 * base), 0.875..1.375 x base.
func (f *LightFlicker) newPhaseLen(g Rand15) {
	base := ftol(float64(f.Max-f.Min) * 1000.0 / float64(f.Speed))
	f.PhaseLen = base
	f.PhaseLen = ftol((rand01(g)-0.25)*0.5*float64(base) + float64(float32(base)))
}

func (f *LightFlicker) stepPingPong(dtMs int32) {
	if f.Value == f.Min {
		f.Dir = 1
	}
	if f.Value == f.Max {
		f.Dir = -1
	}
	v := float64(dtMs)*float64(f.Speed)/1000.0*float64(f.Dir) + float64(f.Value)
	f.Value = float32(clampF64(v, float64(f.Min), float64(f.Max)))
}

func clampF64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ftol is MSVC __ftol: truncation toward zero to int32; out of range and NaN
// give 0x80000000.
func ftol(v float64) int32 {
	if math.IsNaN(v) || v >= 2147483648.0 || v < -2147483648.0 {
		return math.MinInt32
	}
	return int32(v)
}
