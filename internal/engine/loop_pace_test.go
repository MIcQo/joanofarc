package engine

import "testing"

// recordedSwapDeltas are frame deltas (ms) measured in a windowed mission 1
// run on macOS (120 Hz display, vsync on, no AI): mean 8.33 ms, but the swap
// returns on an 11/8/6 cadence.
var recordedSwapDeltas = []int64{
	11, 8, 4, 13, 8, 6, 11, 8, 6, 11, 8, 5, 12, 8, 6, 11, 8, 4, 13, 8, 6, 11, 8, 6, 11, 8, 6, 11, 8, 6,
	11, 8, 6, 11, 8, 5, 12, 8, 5, 12, 8, 3, 14, 8, 6, 11, 8, 6, 11, 8, 6, 11, 8, 6, 11, 8, 5, 12, 8, 6,
	11, 8, 6, 11, 8, 5, 12, 8, 6, 11, 8, 4, 13, 8, 4, 13, 8, 4, 13, 8, 3, 14, 8, 3, 14, 8, 6, 11, 8, 6,
	11, 8, 4, 13, 8, 5, 12, 8, 5, 12, 8, 4, 13, 8, 4, 13, 8, 5, 12, 8, 5, 12, 8, 5, 12, 8, 6, 11, 8, 5,
}

func absI64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// TestFramePacerSmoothsRecordedDeltas feeds the recorded deltas and checks
// that, once the window is full, every frame advances the sim (and a camera
// moving at constant speed) by 7..10 ms with a tenth of the raw variance,
// and that game time never drifts from real time by more than about a frame.
func TestFramePacerSmoothsRecordedDeltas(t *testing.T) {
	var p framePacer
	var rawSum, outSum int64
	const speed = 0.36 // units per ms, a running hero / following camera
	var pos, prevPos float64
	var rawVar, outVar float64
	steady := 0
	for i, raw := range recordedSwapDeltas {
		out := p.next(raw)
		rawSum += raw
		outSum += out
		pos += speed * float64(out)
		if i >= paceWindow {
			if out < 7 || out > 10 {
				t.Fatalf("frame %d: fed %d ms for raw %d, want 7..10", i, out, raw)
			}
			step := pos - prevPos
			if step < speed*7-1e-9 || step > speed*10+1e-9 {
				t.Fatalf("frame %d: camera step %.3f outside [%.2f, %.2f]", i, step, speed*7, speed*10)
			}
			const period = 25.0 / 3 // the display period the cadence averages to
			rawVar += (float64(raw) - period) * (float64(raw) - period)
			outVar += (float64(out) - period) * (float64(out) - period)
			steady++
		}
		if d := absI64(rawSum - outSum); i >= 3 && d > 9 {
			t.Fatalf("frame %d: game time off real time by %d ms", i, d)
		}
		prevPos = pos
	}
	rawVar /= float64(steady)
	outVar /= float64(steady)
	if outVar > 0.5 || outVar*10 > rawVar {
		t.Fatalf("fed delta variance %.2f ms^2 (raw %.2f): not smoothed", outVar, rawVar)
	}
	if d := absI64(rawSum - outSum); d > 9 {
		t.Fatalf("total fed %d ms vs real %d ms", outSum, rawSum)
	}
}

// TestFramePacerHitchPassesThrough: a stall is fed as it happened (plus what
// the window still owed), not spread over the next frames.
func TestFramePacerHitchPassesThrough(t *testing.T) {
	var p framePacer
	var rawSum, outSum int64
	for _, raw := range recordedSwapDeltas[:40] {
		rawSum += raw
		outSum += p.next(raw)
	}
	out := p.next(250)
	rawSum += 250
	outSum += out
	if out < 245 || out > 255 {
		t.Fatalf("hitch fed %d ms, want about 250", out)
	}
	if rawSum != outSum {
		t.Fatalf("after hitch fed %d ms vs real %d ms", outSum, rawSum)
	}
	if got := p.next(8); got != 8 {
		t.Fatalf("first frame after hitch fed %d, want 8", got)
	}
}

// TestFramePacerFrameLengthEquivalence: a steady 2 ms (the original's 500 fps
// limiter) and a steady 33 ms loop are fed unchanged, so one second of either
// advances game time by the same 1 s.
func TestFramePacerFrameLengthEquivalence(t *testing.T) {
	total := func(step int64, frames int) int64 {
		var p framePacer
		var sum int64
		for i := 0; i < frames; i++ {
			out := p.next(step)
			if out != step {
				t.Fatalf("steady %d ms fed %d at frame %d", step, out, i)
			}
			sum += out
		}
		return sum
	}
	if a, b := total(2, 495), total(33, 30); a != 990 || b != 990 {
		t.Fatalf("2 ms x 495 = %d, 33 ms x 30 = %d, want 990 both", a, b)
	}
}

// TestFramePacerSpread reports the raw and fed frame-time spread of the
// recorded windowed run (the JOA_PACE_LOG figures of a live run come from the
// same paceStats).
func TestFramePacerSpread(t *testing.T) {
	var p framePacer
	var st paceStats
	for i, raw := range recordedSwapDeltas {
		out := p.next(raw)
		if i >= paceWindow {
			st.add(raw, out)
		}
	}
	rm, rsd, fm, fsd := st.spread()
	t.Logf("raw %.2f +- %.2f ms, fed %.2f +- %.2f ms over %d frames", rm, rsd, fm, fsd, st.n)
	if fsd*3 > rsd || rm-fm > 0.5 || fm-rm > 0.5 {
		t.Fatalf("raw %.2f +- %.2f, fed %.2f +- %.2f", rm, rsd, fm, fsd)
	}
}
