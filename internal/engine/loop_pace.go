package engine

import "math"

// framePacer evens out the wall-clock frame delta of the windowed loop before
// it reaches the variable-step simulation, when vertical sync is on.
//
// The original's frame time (0x499960, i49 6) is the plain difference of two
// timeGetTime() readings taken at the top of consecutive frames: whole
// milliseconds, no timeBeginPeriod, a wrapped (negative) difference read as
// unsigned and clamped to 1000 ms, the game step ftol(dt * speed). There is
// no smoothing, no minimum step, no fixed sub-step and no catch-up: the 500
// fps limiter 0x58AA90 only sleeps the rest of a 2 ms period (frame work
// longer than that sleeps nothing) and 0x58AB10 zeroes its lag, so render,
// input, update and present run once per loop. The device is full screen
// with PresentationInterval IMMEDIATE (0x5F6C00): Present does not wait for
// the vertical blank, so a frame is shown when it is drawn and the measured
// dt is the time between shown frames.
//
// The port does the same with vertical sync off (the -no-vsync flag): raw
// whole-ms deltas, the 2 ms limiter, the 1000 ms clamp. With vertical sync
// on, which a desktop compositor imposes on a window, the frame is shown at
// the next refresh while the GL swap returns irregularly: on macOS (120 Hz) a
// windowed mission measured dt = 11, 8, 6, 11, 8, 6 ms ... (mean 8.33 ms)
// while the display shows one frame every 8.33 ms, so every shown frame
// advanced the hero and the camera by a different amount: visible stutter
// with nothing else running (render 0.7 ms, update 0.07 ms, GC off the frame
// path). There the pacer feeds the mean of the last paceWindow raw deltas,
// keeping the fraction and paying back the difference to the raw total, so
// game time stays in step with real time (|raw total - fed total| stays
// below a frame). [PORT] a deliberate deviation [i49 #6, i55 Q8]: the
// original feeds the raw whole-ms dt with no averaging; the pacer exists only
// because a compositor imposes vertical sync on a window, which the original's
// full-screen IMMEDIATE present never had. It is off with -no-vsync, where the
// port feeds the raw dt as the original does. A raw delta far above the mean (a
// stall, a load) goes through unchanged and restarts the window, so a real
// hitch is not stretched over later frames.
type framePacer struct {
	hist [paceWindow]int64
	n, i int     // samples held, next slot
	sum  int64   // sum of hist[:n]
	frac float64 // fractional ms carried to the next frame
	debt int64   // raw total - fed total, in ms
}

const (
	// paceWindow is the averaging window in frames. [PORT] 16 frames: 133 ms
	// at 120 Hz, 267 ms at 60 Hz; long enough to flatten the 3-frame swap
	// cadence seen on macOS, short enough to follow a refresh-rate change.
	paceWindow = 16
	// paceHitchMS and paceHitchFactor define a stall: a delta above both
	// passes through unsmoothed. [PORT] tuning, no original counterpart.
	paceHitchMS     = 50
	paceHitchFactor = 3
	// paceMaxCorrMS caps the per-frame pay-back of the raw/fed difference.
	// [PORT] tuning, no original counterpart.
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

// paceStats sums raw and fed deltas for the JOA_PACE_LOG report (spread of
// the frame time before and after the pacer in a real run). Stalls (raw
// above paceHitchMS, loads) are only counted: they pass through unsmoothed.
type paceStats struct {
	n, hitches           int
	raw, raw2, fed, fed2 float64
}

func (s *paceStats) add(raw, fed int64) {
	if raw > paceHitchMS {
		s.hitches++
		return
	}
	s.n++
	s.raw += float64(raw)
	s.raw2 += float64(raw) * float64(raw)
	s.fed += float64(fed)
	s.fed2 += float64(fed) * float64(fed)
}

// spread returns the mean and standard deviation (ms) of the raw and the fed
// deltas.
func (s *paceStats) spread() (rawMean, rawSD, fedMean, fedSD float64) {
	if s.n == 0 {
		return
	}
	n := float64(s.n)
	sd := func(sum, sum2 float64) float64 { return math.Sqrt(max(0, sum2/n-(sum/n)*(sum/n))) }
	return s.raw / n, sd(s.raw, s.raw2), s.fed / n, sd(s.fed, s.fed2)
}
