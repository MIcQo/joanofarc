package audio

import (
	"log/slog"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// Environment channels (i7 section 5): 0 plays the E loop of the clock minute /
// rain, 1 plays one-shot S sounds after a cooldown, 2 plays battle ambience.
// The structure and the 5000 ms fade length are [C]; the exact choices below
// are [H] (the 0x586xxx players were read only at the structure level).
const (
	EnvLoopCh   = 0
	EnvSideCh   = 1
	EnvBattleCh = 2

	envCooldownBase = 30000 // ms: "random 0..30000 + 30000"
	envCooldownRand = 30000
)

// EnvSituation is the world state the ambience reads.
type EnvSituation struct {
	Active   bool // in a mission; false stops all channels
	Minutes  float32
	Raining  bool
	Battle   bool
	City     bool // [H] the hero is inside a city place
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
	cooldown [2]int // channel 1 and 2 one-shot timers (ms)
}

// NewEnvDirector builds the ambience director.
func NewEnvDirector(mix *platform.Mixer, rows []resources.MusicRow, load TrackLoader, rnd *rng.LCG, log *slog.Logger) *EnvDirector {
	if log == nil {
		log = slog.Default()
	}
	e := &EnvDirector{mix: mix, rows: rows, load: load, rnd: rnd, log: log}
	e.cooldown[0] = e.nextCooldown()
	e.cooldown[1] = e.nextCooldown()
	return e
}

func (e *EnvDirector) nextCooldown() int {
	return envCooldownBase + int(e.rnd.Range(envCooldownRand+1))
}

// Channel reports a channel's row (-1 idle) and whether it is fading out.
func (e *EnvDirector) Channel(c int) (row int, fading bool) {
	if e.ch[c].state == musicIdle {
		return -1, false
	}
	return e.ch[c].row, e.ch[c].state == musicFading
}

// Update runs dtMs of ambience.
func (e *EnvDirector) Update(dtMs int, sit EnvSituation) {
	if !sit.Active {
		for c := range e.ch {
			e.stop(c)
		}
		return
	}
	// Channel 0: E loop for the clock minute or rain, switched through a fade.
	want, ok := ChooseEnvLoop(e.rows, sit.Minutes, sit.Raining)
	e.drive(EnvLoopCh, dtMs, want, ok, true)

	// Channels 1 and 2: one-shots after their cooldown timers.
	e.oneShot(EnvSideCh, 0, dtMs, true, e.sideEType(sit), sit.Scenario)
	war := "W"
	if sit.City {
		war = "I"
	}
	e.oneShot(EnvBattleCh, 1, dtMs, sit.Battle, war, sit.Scenario)
}

func (e *EnvDirector) sideEType(sit EnvSituation) string {
	if sit.Raining {
		return "R"
	}
	return timeOfDayEType(sit.Minutes)
}

// oneShot plays a random S row of eType when the timer ran out and the channel
// is idle, then re-arms the timer. A channel whose gate is closed does not tick.
func (e *EnvDirector) oneShot(c, t, dtMs int, gate bool, eType string, scenario int) {
	e.drive(c, dtMs, e.ch[c].row, e.ch[c].state != musicIdle, false)
	if !gate || e.ch[c].state != musicIdle {
		return
	}
	if e.cooldown[t] -= dtMs; e.cooldown[t] > 0 {
		return
	}
	if row, ok := ChooseTrack(e.rows, TrackEnvSide, eType, scenario, e.rnd); ok {
		e.cooldown[t] = e.nextCooldown()
		e.begin(c, row, false)
	}
}

// drive advances channel c towards (want, ok): a different row fades the
// running one out over EnvFadeMs and then starts the new one.
func (e *EnvDirector) drive(c, dtMs, want int, ok, loop bool) {
	ch := &e.ch[c]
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
