package engine

import "time"

// TimeSource is the clock Engine.Run reads and waits on. Injecting it lets
// tests and headless runs execute the original variable-timestep loop
// deterministically and without real waiting.
type TimeSource interface {
	Now() time.Time
	Sleep(d time.Duration)
}

// wallTime is the real clock.
type wallTime struct{}

func (wallTime) Now() time.Time        { return time.Now() }
func (wallTime) Sleep(d time.Duration) { time.Sleep(d) }

// SyntheticTime is a virtual clock: Sleep advances it instantly, so a loop that
// sleeps its 2 ms frame period sees exactly 2 ms per frame and runs as fast as
// the CPU allows. Extra, if set, adds jitter: it returns additional virtual
// time for the n-th Sleep (n from 0), giving a reproducible variable dt
// sequence.
type SyntheticTime struct {
	T     time.Time
	Extra func(n int) time.Duration
	n     int
}

// NewSyntheticTime returns a virtual clock starting at the Unix epoch.
func NewSyntheticTime() *SyntheticTime { return &SyntheticTime{T: time.Unix(0, 0)} }

// Now returns the virtual time.
func (s *SyntheticTime) Now() time.Time { return s.T }

// Sleep advances the virtual time by d (plus any Extra jitter).
func (s *SyntheticTime) Sleep(d time.Duration) {
	if s.Extra != nil {
		d += s.Extra(s.n)
	}
	s.n++
	s.T = s.T.Add(d)
}
