package engine

import (
	"math"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/world"
)

// Weather schedule of the light object (0x4A7F70 l.140-176, 0x45B160,
// 0x41EA60; docs/ghidra/i63 Q2, i13 1.2). Per kind (rain, snow) the object
// holds probability +0x58C/+0x59C, percentage +0x590/+0x5A0, start minute
// +0x594/+0x5A4 (0 = none) and remaining game minutes +0x598/+0x5A8; the
// weather object 0xA50298 holds the active flags (+1+kind).
//
// Per world tick, for rain then snow [C]:
//   - start when start != 0 && start <= clock && no cut-scene lock (B+0x744,
//     0x4301C0) && the kind is off && remaining <= 0: the light blend
//     0x4C02B0 (rendering/lighting_weather.go), remaining = rand(180) + 400 on
//     the gameplay RNG, the emitters are restarted (0x689FB0 -> 0x677250).
//     The stage test 0x4A9530("RAIN") returns the 1-based index or -1, never
//     0, so it always passes [C];
//   - countdown: remaining -= the game minutes since the previous call;
//   - stop when the kind is on and remaining <= 0: flag off, the emitters are
//     cleared at once (0x68AB40 -> 0x677120: no drain), start = 0, and the
//     light blends back (0x4B21A0). The stop is not deferred by a cut scene.
//
// The day tick 0x4953D0 -> 0x45B160 re-rolls: rand(100) < probability gives
// start = rand(span) + calStart and remaining 0, which stops an active rain on
// the next tick. A load (0x41EA60) keeps the start minutes and zeroes the
// remaining minutes and the flags, so a save taken mid-rain restarts the rain
// on the first tick with a fresh duration and a new 60-minute blend.
//
// The original seeds its RNGs with time(NULL) at process start and saves no
// seed [C i63 Q3.2]; the port rolls the mission-start schedule with the
// mission seed (the same roll the save writes, savefresh.go) [PORT].

const (
	weatherDurBase = 400 // + rand(180) game minutes
	weatherDurRand = 180
)

type weatherKindState struct {
	prob, pct     float32 // percent; pct is saved / 100
	start, remain float32
	active        bool
	ran           bool // a blend ran: the weather record's rate +0x190 = pct
}

// weatherSched is the live schedule (kind 0 rain, 1 snow).
type weatherSched struct {
	k      [2]weatherKindState
	last   float32
	primed bool
}

// newWeatherSched builds the schedule from the .day parameters and the
// mission-start roll.
func newWeatherSched(p savecompat.WeatherParams, r savecompat.WeatherRoll) *weatherSched {
	w := &weatherSched{}
	w.k[0] = weatherKindState{prob: p.RainProbability, pct: p.RainPercentage, start: r.RainStart}
	w.k[1] = weatherKindState{prob: p.SnowProbability, pct: p.SnowPercentage, start: r.SnowStart}
	return w
}

// fromWords restores a loaded section 16: start minutes kept, remaining
// minutes and flags cleared (0x41EA60 -> 0x4A5970).
func (w *weatherSched) fromWords(v [8]uint32) {
	f := func(i int) float32 { return math.Float32frombits(v[i]) }
	w.k[0] = weatherKindState{prob: f(0), pct: f(1) * 100, start: f(2)}
	w.k[1] = weatherKindState{prob: f(4), pct: f(5) * 100, start: f(6)}
	w.primed = false
}

// words are the eight section 16 dwords of the live schedule.
func (w *weatherSched) words() [8]uint32 {
	f := math.Float32bits
	pct := func(v float32) float32 { return float32(float64(v) / 100) }
	return [8]uint32{f(w.k[0].prob), f(pct(w.k[0].pct)), f(w.k[0].start), f(w.k[0].remain),
		f(w.k[1].prob), f(pct(w.k[1].pct)), f(w.k[1].start), f(w.k[1].remain)}
}

// on reports the active flag of kind i (0 rain, 1 snow).
func (w *weatherSched) on(i int) bool { return w != nil && w.k[i].active }

// rollover is 0x45B160 on the day tick.
func (w *weatherSched) rollover(g *rng.LCG, calStart, calEnd float32) {
	if w == nil || g == nil {
		return
	}
	span := uint32(max(int32(calEnd-calStart), 0))
	for i := range w.k {
		if float32(g.Range(100)) < w.k[i].prob && span > 0 {
			w.k[i].start = float32(g.Range(span)) + calStart
			w.k[i].remain = 0
		}
	}
}

// step is the weather part of 0x4A7F70 at clock minute `clock`; started and
// stopped report the edges per kind.
func (w *weatherSched) step(clock, calStart float32, cutLock bool, g *rng.LCG) (started, stopped [2]bool) {
	if w == nil {
		return
	}
	el := float32(0)
	if w.primed {
		el = clock - w.last
		if el < 0 { // the clock wrapped to calStart [S]
			el = (1440 - w.last) + (clock - calStart)
		}
	}
	w.last, w.primed = clock, true
	for i := range w.k {
		k := &w.k[i]
		if k.start != 0 && k.start <= clock && !cutLock && !k.active && k.remain <= 0 && g != nil {
			k.remain = float32(g.Range(weatherDurRand) + weatherDurBase)
			k.active, k.ran = true, true
			started[i] = true
		}
		if k.remain > 0 {
			k.remain -= el
		}
		if k.active && k.remain <= 0 {
			k.active, k.start = false, 0
			stopped[i] = true
		}
	}
	return
}

// ---- play session glue ----

// missionWeatherRoll is the mission-start roll (0x4A5020), made once per
// mission with the mission seed; the save's fresh section 16 uses it too.
func (m *missionScript) missionWeatherRoll(p savecompat.WeatherParams) savecompat.WeatherRoll {
	if m.wxRoll != nil {
		return *m.wxRoll
	}
	cs, ce := float32(0), float32(1440)
	if sd := m.State().StartDate; sd[5] > sd[4] {
		cs, ce = float32(sd[4]), float32(sd[5])
	}
	g := rng.New(m.seed)
	r := savecompat.RollWeather(p, func(n int) int { return int(g.Range(uint32(n))) }, cs, ce)
	m.wxRoll = &r
	return r
}

// weatherParamsOf reads the rain and snow parameters of the world .day.
func (m *missionScript) weatherParamsOf() (savecompat.WeatherParams, bool) {
	if m == nil || m.world == nil || m.world.Day == nil {
		return savecompat.WeatherParams{}, false
	}
	d := m.world.Day
	return savecompat.WeatherParams{RainProbability: d.RainProbability, RainPercentage: d.RainPercentage,
		SnowProbability: d.SnowProbability, SnowPercentage: d.SnowPercentage}, true
}

// weather returns the mission's schedule, made on first use.
func (m *missionScript) weather() *weatherSched {
	if m == nil {
		return nil
	}
	if m.wx == nil {
		p, ok := m.weatherParamsOf()
		if !ok {
			return nil
		}
		m.wx = newWeatherSched(p, m.missionWeatherRoll(p))
	}
	return m.wx
}

// calendar is the calendar span (calStart, calEnd) of the script's
// set_game_start_date, the whole day otherwise.
func (m *missionScript) calendar() (float32, float32) {
	if sd := m.State().StartDate; m.State().DayClock && sd[5] > sd[4] {
		return float32(sd[4]), float32(sd[5])
	}
	return 0, 1440
}

// stepWeatherSched runs the schedule for this world tick (after the light
// entry test of 0x4A7F70) and applies the edges to the emitters.
func (ps *playSession) stepWeatherSched() {
	sc := ps.mp.script
	if sc == nil || ps.pv == nil || ps.pv.day == nil || ps.cb == nil {
		return
	}
	w := sc.weather()
	cs, _ := sc.calendar()
	started, stopped := w.step(ps.pv.day.minute(), cs, ps.cutActive(), ps.cb.rng)
	for i := range started {
		if started[i] {
			ps.weatherFXEdge(i, true)
		}
		if stopped[i] {
			ps.weatherFXEdge(i, false)
		}
	}
}

// weatherRollover is the 0x45B160 call of the day tick.
func (ps *playSession) weatherRollover() {
	sc := ps.mp.script
	if sc == nil || ps.cb == nil {
		return
	}
	cs, ce := sc.calendar()
	sc.weather().rollover(ps.cb.rng, cs, ce)
}

// weatherFXEdge restarts (0x689FB0 -> 0x677250) or clears (0x68AB40 ->
// 0x677120) the emitters of kind i: rain with its ripple, or snow.
//
// The rain loop sound: 0x68AB40 (kinds 0/1) and 0x689D00 stop and free the
// handle at weather object +4 (0xA5029C) when it is non-zero, but no code
// ever writes a non-zero value there: the weather methods 0x689CA0..0x68C40B
// and every function called with ECX = 0xA50298 (0x41BF10, 0x68AA10,
// 0x68C600, 0x689CA0, 0x689FB0, 0x4A9940, 0x68A170, 0x68C2A0, 0x68A010,
// 0x689B10, 0x689BF0, 0x68C570, 0x68C440, 0x652A10, 0x68C6C0) only write it
// back to 0, and no instruction addresses 0xA5029C directly. So the "+4 stop"
// is dead code and has no port counterpart [S: writer scan; this conflicts
// with i63 Q2.4 and its Go spec, which say the loop stops at once]. The
// audible rain is the ambience channel 0 RAIN row, which follows the rain
// flag (raining() -> EnvSituation.Raining) from the same tick and fades as
// any channel 0 switch (0x4E6FE0, i19).
func (ps *playSession) weatherFXEdge(i int, on bool) {
	fx := ps.fx()
	if fx == nil {
		return
	}
	ids := []int{fxRain, fxRipple}
	if i == 1 {
		ids = []int{fxSnow}
	}
	for _, id := range ids {
		s := fx.weather[id]
		if s == nil {
			continue
		}
		if on {
			if id != fxRipple { // [H] the ripple keeps its own start rule (weatherSys)
				s.sys.Restart(fx.nowMs)
			}
			continue
		}
		s.sys.Clear()
	}
}

// snowing is 0x41BF10(2).
func (ps *playSession) snowing() bool {
	if ps.mp == nil {
		return false
	}
	if sc := ps.mp.script; sc != nil {
		return sc.weather().on(1)
	}
	return ps.mp.env != nil && ps.mp.env.Weather.Kind == world.Snow
}
