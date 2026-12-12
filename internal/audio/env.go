package audio

import (
	"log/slog"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// Environment channels (i19 Q1.22, 0x4E6FE0): 0 plays the E loop of the clock
// minute (type R in rain); channels 1 and 2 are type-5 (S) one-shots chosen by
// city / battle state, gated by per-channel last-start timestamps and one shared
// interval. The 5000 ms fade length is [C].
const (
	EnvLoopCh   = 0
	EnvSideCh   = 1
	EnvBattleCh = 2

	envCooldownBase = 30000 // ms: "30000 + rng(30000)"
	envCooldownRand = 30000
	envOutsideBase  = 60000 // channel 2 outside a city: 60000 + 2*rng(30000)
)

// EnvSituation is the world state the ambience reads.
type EnvSituation struct {
	Active   bool // in a mission; false stops all channels
	Minutes  float32
	Raining  bool
	Battle   bool
	City     bool // place type 3 or 4 with +0x47 != 0 and +0x38 != -1 (i19 Q1.18)
	SideEnv  bool // set_music_side_environment_enable flag (0xA501DA, default 1)
	Scenario int
}

type envChannel struct {
	state     musicState
	row       int
	remaining int
}

// EnvDirector drives the three environment channels with 5000 ms fades.
type EnvDirector struct {
	mix  *platform.Mixer
	rows []resources.MusicRow
	load TrackLoader
	rnd  *rng.LCG
	log  *slog.Logger

	ch       [platform.EnvChannels]envChannel
	clock    int    // ms of ambience time (the original reads the real clock 0xA500B2)
	last     [3]int // per-channel last-start timestamps (0xA5CD98 + 4*channel)
	interval int    // shared interval (0xA5CD90)
}

// NewEnvDirector builds the ambience director.
func NewEnvDirector(mix *platform.Mixer, rows []resources.MusicRow, load TrackLoader, rnd *rng.LCG, log *slog.Logger) *EnvDirector {
	if log == nil {
		log = slog.Default()
	}
	// 0xA5CD90 starts at 0 (.bss, written only by 0x4E6FE0): the first
	// one-shot test is due on the first update (i50).
	return &EnvDirector{mix: mix, rows: rows, load: load, rnd: rnd, log: log}
}

// draw is 0x590540(n) on the gameplay generator (0 without one).
func (e *EnvDirector) draw(n uint32) int {
	if e.rnd == nil {
		return 0
	}
	return int(e.rnd.Range(n))
}

// Channel reports a channel's row (-1 idle) and whether it is fading out.
func (e *EnvDirector) Channel(c int) (row int, fading bool) {
	if e.ch[c].state == musicIdle {
		return -1, false
	}
	return e.ch[c].row, e.ch[c].state == musicFading
}

// Update runs dtMs of ambience: the channel loop of 0x4E6FE0. Each channel
// looks up its base loop (in rain a gameplay draw per channel, so three per
// update); channel 1 and 2, once their last start plus the shared interval
// is passed, draw their one-shot row and then the new interval, both on
// every due update until a one-shot actually starts (the start stamp is
// only written by the stream start 0x586210, i50).
func (e *EnvDirector) Update(dtMs int, sit EnvSituation) {
	if !sit.Active {
		for c := range e.ch {
			e.stop(c)
		}
		return
	}
	e.clock += dtMs
	var base [3]int
	var ok [3]bool
	for c := range base {
		base[c], ok[c] = ChooseEnvLoop(e.rows, sit.Minutes, sit.Raining, e.rnd)
	}
	// Channel 0: the base loop, switched through a fade.
	e.drive(EnvLoopCh, dtMs, base[0], ok[0], true)
	// Finished one-shots free their channels.
	e.drive(EnvSideCh, dtMs, e.ch[EnvSideCh].row, e.ch[EnvSideCh].state != musicIdle, false)
	e.drive(EnvBattleCh, dtMs, e.ch[EnvBattleCh].row, e.ch[EnvBattleCh].state != musicIdle, false)
	due := func(c int) bool { return e.clock-e.last[c] > e.interval } // strict expiry

	// Channel 1: city battle I, city peace C, battle outside a city W.
	if ok[EnvSideCh] && due(EnvSideCh) {
		et := ""
		switch {
		case sit.City && sit.Battle:
			et = "I"
		case sit.City:
			et = "C"
		case sit.Battle:
			et = "W"
		}
		if et != "" {
			row, found := ChooseTrack(e.rows, TrackEnvSide, et, 0, e.rnd)
			e.interval = envCooldownBase + e.draw(envCooldownRand)
			e.startOneShot(EnvSideCh, row, found)
		}
	}
	// Channel 2: bells (B) in a city; otherwise, with the script flag, a type-5
	// row of the channel's base loop E type on the 60 s + 2*rng interval.
	if ok[EnvBattleCh] && due(EnvBattleCh) {
		switch {
		case sit.City:
			row, found := ChooseTrack(e.rows, TrackEnvSide, "B", 0, e.rnd)
			e.interval = envCooldownBase + e.draw(envCooldownRand)
			e.startOneShot(EnvBattleCh, row, found)
		case sit.SideEnv:
			row, found := ChooseTrack(e.rows, TrackEnvSide, e.rows[base[EnvBattleCh]].EType, 0, e.rnd)
			e.interval = envOutsideBase + 2*e.draw(envCooldownRand)
			e.startOneShot(EnvBattleCh, row, found)
		}
	}
}

// startOneShot starts the drawn type-5 row on channel c when the channel is
// free (0x5864F0 == 0) and stamps the start (0x586210 writes 0xA5CD98 +
// 4*c); a busy channel or a missing row starts nothing and keeps the stamp.
func (e *EnvDirector) startOneShot(c, row int, found bool) {
	if !found || e.ch[c].state != musicIdle {
		return
	}
	e.last[c] = e.clock
	e.begin(c, row, false)
}

// drive advances channel c towards (want, ok): a different row fades the
// running one out over EnvFadeMs and then starts the new one.
func (e *EnvDirector) drive(c, dtMs, want int, ok, loop bool) {
	ch := &e.ch[c]
	if loop && !ok && ch.state != musicIdle {
		e.stop(c) // 0x4E6FE0: a missing candidate stops channel 0 at once (i19 Q1.22)
		return
	}
	switch ch.state {
	case musicIdle:
		if ok && loop {
			e.begin(c, want, true)
		}
	case musicPlaying:
		if !e.mix.EnvPlaying(c) && !loop { // a one-shot ended
			e.stop(c)
			return
		}
		if loop && (!ok || want != ch.row) {
			ch.state, ch.remaining = musicFading, EnvFadeMs
		}
	case musicFading:
		e.mix.SetEnvFade(c, float32(ch.remaining)/EnvFadeMs)
		if ch.remaining -= dtMs; ch.remaining <= 0 {
			e.stop(c)
			if ok && loop {
				e.begin(c, want, true)
			}
		}
	}
}

func (e *EnvDirector) begin(c, row int, loop bool) {
	e.ch[c] = envChannel{state: musicPlaying, row: row, remaining: EnvFadeMs}
	clip, err := e.load(e.rows[row])
	if err != nil {
		return // silent: the conversion is missing; logic keeps running
	}
	e.mix.PlayEnv(c, clip, loop)
}

func (e *EnvDirector) stop(c int) {
	if e.ch[c].state != musicIdle {
		e.mix.StopEnv(c)
	}
	e.ch[c] = envChannel{}
}

// Prefetch loads the base ambience loop for the clock minute without starting
// it (loading-screen use: the first Update then finds the clip cached).
func (e *EnvDirector) Prefetch(minutes float32, raining bool) {
	if e == nil || e.load == nil {
		return
	}
	if row, ok := ChooseEnvLoop(e.rows, minutes, raining, nil); ok {
		_, _ = e.load(e.rows[row])
	}
}

// PrefetchOneShots loads up to n of the type-5 one-shot rows the scenario can
// pick (any E_TYPE), skipping the first skip (loading-screen use, in slices).
func (e *EnvDirector) PrefetchOneShots(scenario, skip, n int) {
	if e == nil || e.load == nil {
		return
	}
	for i, row := range e.rows {
		if RowType(row) != TrackEnvSide {
			continue
		}
		if !(row.StartSce == 0 && row.EndSce == 0) && (scenario < row.StartSce || scenario > row.EndSce) {
			continue
		}
		if skip > 0 {
			skip--
			continue
		}
		if n <= 0 {
			return
		}
		n--
		_, _ = e.load(e.rows[i])
	}
}
