package rendering

import (
	"math"
	"testing"
)

type lcg15 struct{ s uint32 }

func (g *lcg15) Next15() uint32 { g.s = g.s*214013 + 2531011; return (g.s >> 16) & 0x7FFF }

// TestLightFlickerFrameLength: phases are timed on the game clock, so with
// 2 ms and 33 ms updates the phase count over 20 s agrees once the phase is
// long against the frame (the draws per call are frame coupled as in the
// original, one rand01 per 0x4AFD60 call [C]); the value stays in range.
func TestLightFlickerFrameLength(t *testing.T) {
	run := func(dt uint32) int {
		f := LightFlicker{Mode: 1, Min: 0.5, Max: 1.5, Speed: 2} // ~500 ms phases
		g := &lcg15{s: 7}
		phases := 0
		for now := uint32(1); now < 20000; now += dt {
			before := f.PhaseStart
			f.Step(now, int32(dt), g)
			if f.PhaseStart != before {
				phases++
			}
			if f.Value < f.Min || f.Value > f.Max {
				t.Fatalf("value %v out of range", f.Value)
			}
		}
		return phases
	}
	a, b := run(2), run(33)
	if a < 10 {
		t.Fatalf("only %d phases", a)
	}
	if math.Abs(float64(a-b)) > 0.1*float64(a) {
		t.Fatalf("phases 2 ms %d vs 33 ms %d", a, b)
	}
}
