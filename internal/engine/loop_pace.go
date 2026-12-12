package engine

// framePacer evens out the wall-clock frame delta of the windowed loop before
// it reaches the variable-step simulation.
//
// The original measures dt as the difference of two timeGetTime() readings
// (0x499960) and its D3D8 Present blocks on the vertical blank, so dt equals
// the display period. The Go port's GL swap does not block regularly: on
// macOS (120 Hz, vsync on) a windowed mission measured dt = 11, 8, 6, 11, 8,
// 6 ms ... (mean 8.33 ms) while the display shows one frame every 8.33 ms, so
// every shown frame advanced the hero and the camera by a different amount:
// visible stutter with nothing else running (render 0.7 ms, update 0.07 ms,
// GC off the frame path).
//
// The pacer feeds the mean of the last paceWindow raw deltas instead, keeping
// the fraction and paying back the difference to the raw total, so game time
// stays in step with real time (|raw total - fed total| stays below a frame)
// [H: a port-side fix; the original needs none].
// A raw delta far above the mean (a stall, a load) goes through unchanged
// and restarts the window, so a real hitch is not stretched over later
// frames.
type framePacer struct {
	hist [paceWindow]int64
	n, i int     // samples held, next slot
	sum  int64   // sum of hist[:n]
	frac float64 // fractional ms carried to the next frame
	debt int64   // raw total - fed total, in ms
}

const (
	// paceWindow is the averaging window in frames. [H] 16 frames: 133 ms
	// at 120 Hz, 267 ms at 60 Hz; long enough to flatten the 3-frame swap
	// cadence seen on macOS, short enough to follow a refresh-rate change.
	paceWindow = 16
	// paceHitchMS and paceHitchFactor define a stall: a delta above both
	// passes through unsmoothed. [H]
	paceHitchMS     = 50
	paceHitchFactor = 3
	// paceMaxCorrMS caps the per-frame pay-back of the raw/fed difference. [H]
	paceMaxCorrMS = 0.5
)

// next returns the delta (ms) to feed for a raw frame delta (ms).
func (p *framePacer) next(raw int64) int64 {
	if raw < 0 {
		raw = 0
	}
	if p.n > 0 {
		mean := p.sum / int64(p.n)
		if raw > paceHitchMS && raw > paceHitchFactor*mean {
			out := raw + p.debt // pay back what the window still owed
			if out < 0 {
				out = 0
			}
			*p = framePacer{}
			return out
		}
	}
	if p.n == paceWindow {
		p.sum -= p.hist[p.i]
	} else {
		p.n++
	}
	p.hist[p.i] = raw
	p.sum += raw
	p.i = (p.i + 1) % paceWindow
	p.debt += raw

	mean := float64(p.sum) / float64(p.n)
	// Pay back an eighth of the outstanding difference per frame (beyond the
	// fraction already carried), at most paceMaxCorrMS either way, so a fed
	// delta stays within about a millisecond of the mean.
	owed := float64(p.debt) - p.frac - mean
	corr := owed / 8
	if corr > paceMaxCorrMS {
		corr = paceMaxCorrMS
	} else if corr < -paceMaxCorrMS {
		corr = -paceMaxCorrMS
	}
	p.frac += mean + corr
	if p.frac < 0 {
		p.frac = 0
	}
	out := int64(p.frac)
	p.frac -= float64(out)
	p.debt -= out
	return out
}
