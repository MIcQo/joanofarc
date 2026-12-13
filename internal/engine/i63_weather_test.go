package engine

import (
	"math"
	"testing"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/savecompat"
)

func rainSched(start float32) *weatherSched {
	return newWeatherSched(savecompat.WeatherParams{RainProbability: 90, RainPercentage: 70},
		savecompat.WeatherRoll{RainStart: start})
}

// i63 Q2.2-2.4: start at the start minute with rand(180)+400 minutes, count
// down by the elapsed game minutes, stop with start = 0.
func TestWeatherSchedStartStop(t *testing.T) {
	w := rainSched(600)
	g := rng.New(5)
	want := float32(rng.New(5).Range(weatherDurRand) + weatherDurBase)
	if st, _ := w.step(599, 0, false, g); st[0] || w.on(0) {
		t.Fatal("no rain before its start minute")
	}
	st, _ := w.step(600, 0, false, g)
	if !st[0] || !w.on(0) || w.k[0].remain != want-1 {
		t.Fatalf("start: on %v remain %v want %v", w.on(0), w.k[0].remain, want-1)
	}
	m := float32(600)
	stopped := false
	for !stopped && m < 1400 {
		m++
		_, sp := w.step(m, 0, false, g)
		stopped = sp[0]
	}
	if !stopped || m != 599+want || w.k[0].start != 0 || w.on(0) {
		t.Fatalf("stop at %v (want %v) start %v", m, 599+want, w.k[0].start)
	}
	if st, _ := w.step(m+10, 0, false, g); st[0] {
		t.Fatal("start 0: no restart")
	}
}

// i63 Q2.8: a cut scene defers the start, never the stop.
func TestWeatherSchedCutLock(t *testing.T) {
	w := rainSched(600)
	g := rng.New(1)
	if st, _ := w.step(610, 0, true, g); st[0] {
		t.Fatal("start deferred under the cut-scene lock")
	}
	if st, _ := w.step(611, 0, false, g); !st[0] {
		t.Fatal("due rain starts on the first frame after the lock")
	}
	w.k[0].remain = 0.5
	if _, sp := w.step(612, 0, true, g); !sp[0] {
		t.Fatal("the stop is not deferred")
	}
}

// i63 Q2.10: a successful day roll sets remaining 0, so active rain stops on
// the next tick and the new start minute is in the calendar span.
func TestWeatherSchedRollover(t *testing.T) {
	w := rainSched(600)
	g := rng.New(3)
	w.step(600, 0, false, g)
	w.k[0].prob = 100 // always succeeds
	w.rollover(g, 300, 1200)
	if w.k[0].remain != 0 || w.k[0].start < 300 || w.k[0].start >= 1200 {
		t.Fatalf("rollover: remain %v start %v", w.k[0].remain, w.k[0].start)
	}
	if _, sp := w.step(601, 0, false, g); !sp[0] {
		t.Fatal("active rain stops after the roll")
	}
}

// i63 Q2.11: a mid-rain save restarts the rain on the first tick with a fresh
// duration (the loader keeps the start minute, zeroes the remaining minutes).
func TestWeatherSchedLoadMidRain(t *testing.T) {
	w := rainSched(600)
	g := rng.New(9)
	w.step(600, 0, false, g)
	w.step(650, 0, false, g)
	words := w.words()
	if math.Float32frombits(words[3]) <= 0 {
		t.Fatal("the save holds the remaining minutes")
	}
	l := &weatherSched{}
	l.fromWords(words)
	if l.on(0) || l.k[0].remain != 0 || l.k[0].start != 600 || l.k[0].pct != 70 {
		t.Fatalf("loaded: %+v", l.k[0])
	}
	if st, _ := l.step(650, 0, false, g); !st[0] || l.k[0].remain < weatherDurBase {
		t.Fatalf("restart on the first tick: remain %v", l.k[0].remain)
	}
}

// The stop minute follows the game clock: 2 ms and 33 ms ticks stop within
// one tick of each other.
func TestWeatherSchedFrameLength(t *testing.T) {
	run := func(dtMs int) float32 {
		w := rainSched(600)
		g := rng.New(11)
		for ms := 0; ; ms += dtMs {
			m := 600 + float32(float64(ms)*float64(dayMinutesPerMs))
			if _, sp := w.step(m, 0, false, g); sp[0] {
				return m
			}
		}
	}
	a, b := run(2), run(33)
	if d := a - b; d > 33*dayMinutesPerMs || d < -33*dayMinutesPerMs {
		t.Fatalf("stop minute %v (2 ms) vs %v (33 ms)", a, b)
	}
}

// i63 Q2.4: the stop edge turns the rain flag off on the same tick, so the
// ambience situation (0x41BF10(1) -> channel 0 RAIN row) drops the rain at
// once; the weather object's +4 loop handle is never set in the original, so
// there is no separate rain loop to stop.
func TestRainStopDropsRainFlagSameTick(t *testing.T) {
	sc := &missionScript{wx: rainSched(600)}
	ps := &playSession{mp: &missionPreview{script: sc}}
	g := rng.New(4)
	if st, _ := sc.wx.step(600, 0, false, g); !st[0] || !ps.raining() {
		t.Fatal("rain starts")
	}
	sc.wx.k[0].remain = 0.5
	if _, sp := sc.wx.step(601, 0, false, g); !sp[0] || ps.raining() {
		t.Fatal("the stop tick must clear the rain flag")
	}
}
