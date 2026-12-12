package audio

import (
	"log/slog"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// TrackType is the MUSIC TYPE id (i7 section 5 / S10 section 3.2).
type TrackType int

const (
	TrackNone       TrackType = 0
	TrackNormal     TrackType = 1 // N
	TrackBattle     TrackType = 2 // B
	TrackMenu       TrackType = 3 // M
	TrackEnvLoop    TrackType = 4 // E
	TrackEnvSide    TrackType = 5 // S
	TrackGameOver   TrackType = 6 // G
	TrackWon        TrackType = 7 // W
	TrackChurch     TrackType = 8 // C
	TrackGoodEnding TrackType = 9 // '1'
	TrackBadEnding  TrackType = 10
)

// MusicFadeMs is the fade-out length of 0x59B330(2) (remaining = 8000 ms).
const MusicFadeMs = 8000

// BattleCalmMs is the hysteresis before battle music (B) yields to normal (N):
// the battle condition must stay false for more than 8000 ms (0xA5D0E4).
const BattleCalmMs = 8000

// EnvFadeMs is the environment channel fade length (_DAT_009CFC34 = 5000.0).
const EnvFadeMs = 5000

// RowType maps a MUSIC row's TYPE letter to its id.
func RowType(r resources.MusicRow) TrackType {
	if len(r.Type) == 0 {
		return TrackNone
	}
	switch r.Type[0] {
	case 'N', 'n':
		return TrackNormal
	case 'B', 'b':
		return TrackBattle
	case 'M', 'm':
		return TrackMenu
	case 'E', 'e':
		return TrackEnvLoop
	case 'S', 's':
		return TrackEnvSide
	case 'G', 'g':
		return TrackGameOver
	case 'W', 'w':
		return TrackWon
	case 'C', 'c':
		return TrackChurch
	case '1':
		return TrackGoodEnding
	case '0':
		return TrackBadEnding
	}
	return TrackNone
}

// ChooseTrack is 0x4B3940: a uniform random pick among the rows of type typ
// whose scenario range contains scenario, filtered by eType when non-empty.
// Scenario 0 (the front end: no mission loaded) disables the range test, as
// the original's param_4 == 0 does [C]; the menu track MAIN_BACK (1..8) is
// then found. [H] Rows with STARTSCE = ENDSCE = 0 (the environment rows) have
// no scenario limit. Returns the row index.
func ChooseTrack(rows []resources.MusicRow, typ TrackType, eType string, scenario int, r *rng.LCG) (int, bool) {
	var match []int
	if typ == TrackEnvSide {
		// 0x4B3940 type-5 arm: an E type is required and the scenario argument
		// is ignored (i19 Q1.22).
		if eType == "" {
			return 0, false
		}
		scenario = -1
	}
	for i, row := range rows {
		if RowType(row) != typ {
			continue
		}
		if eType != "" && row.EType != eType {
			continue
		}
		if scenario > 0 && !(row.StartSce == 0 && row.EndSce == 0) && (scenario < row.StartSce || scenario > row.EndSce) {
			continue
		}
		match = append(match, i)
	}
	if len(match) == 0 {
		return 0, false
	}
	if len(match) == 1 || r == nil {
		return match[0], true
	}
	return match[r.Range(uint32(len(match)))], true
}

// ChooseEnvLoop is 0x4B3C70(4, clockMinutes): the E loop whose STARTMIN..ENDMIN
// window contains the clock minute (wrapping past midnight when end <= start).
// [H] Rain selects the E row with E_TYPE R (its window is 0..0).
func ChooseEnvLoop(rows []resources.MusicRow, minutes float32, raining bool) (int, bool) {
	for i, row := range rows {
		if RowType(row) != TrackEnvLoop {
			continue
		}
		if raining {
			if row.EType == "R" {
				return i, true
			}
			continue
		}
		if row.EType == "R" {
			continue
		}
		start, end := float32(row.StartMin), float32(row.EndMin)
		in := minutes >= start && minutes < end
		if end <= start {
			in = minutes >= start || minutes < end
		}
		if in {
			return i, true
		}
	}
	return 0, false
}

// timeOfDayEType maps a clock minute to the E_TYPE letter (S10: morning
// 360-790, afternoon 790-1400, night otherwise).
func timeOfDayEType(minutes float32) string {
	switch {
	case minutes >= 360 && minutes < 790:
		return "M"
	case minutes >= 790 && minutes < 1400:
		return "A"
	}
	return "N"
}

// TrackLoader uploads a MUSIC row's audio and returns its clip. An error keeps
// the director running silently (the ADR-002 conversion may be absent).
type TrackLoader func(row resources.MusicRow) (platform.ClipID, error)

// Situation is everything the music director reads each world update (0x4E6FE0).
type Situation struct {
	Enabled bool // false: DAT_00A5D2F0 != 0, music stopped
	Loading bool // game mode 12: music stopped
	Menu    bool // game modes 0, 1, 3, 15: menu track
	// In-mission inputs:
	Battle   bool // battle state +0x1AE == 3, enemy within 69 of the hero, or hero engaged
	Church   bool // place type +0x25 == 4 && +0x47
	Outcome  int  // DAT_00A59298: 1 = scenario won, 2 = game over
	Ending   int  // 9 / 10 good / bad ending UI active (0xA57ECB selects)
	UIMenu   bool // 0x6E8D20: music stops and the menu track plays
	Scenario int  // DAT_00A58FA7
}

// Desired is the track type the director wants for s (0x4E6FE0).
func (s Situation) Desired() TrackType {
	switch {
	case !s.Enabled || s.Loading:
		return TrackNone
	case s.Menu || s.UIMenu:
		return TrackMenu
	case s.Outcome == 2:
		return TrackGameOver
	case s.Outcome == 1:
		return TrackWon
	case s.Ending == 9:
		return TrackGoodEnding
	case s.Ending == 10:
		return TrackBadEnding
	case s.Battle:
		return TrackBattle
	case s.Church:
		return TrackChurch
	}
	return TrackNormal
}

type musicState int

const (
	musicIdle musicState = iota
	musicPlaying
	musicFading
)

// Director is the music state machine of 0x4E6FE0 / 0x59B330 / 0x59B1C0.
type Director struct {
	mix  *platform.Mixer
	rows []resources.MusicRow
	load TrackLoader
	rnd  *rng.LCG
	log  *slog.Logger

	state     musicState
	cur       TrackType
	curRow    int
	remaining int // fade ms left
	calmCarry int // ms the battle condition has been false while B plays
	loadErrs  map[int]bool
	// prefetch, when set, starts loading the row the director will start at
	// the end of a fade (the 8000 ms fade hides the decode; the original
	// streams the WMA instead, so its switch has no decode stall).
	prefetch func(resources.MusicRow)
	// next is the row picked when the fade began (nextOK); the fade end starts
	// it when the desired type is still nextType.
	next     int
	nextType TrackType
	nextOK   bool
}

// SetPrefetch installs the background loader started when a fade begins.
func (d *Director) SetPrefetch(f func(resources.MusicRow)) { d.prefetch = f }

// NewDirector builds a director. rnd must not be the simulation stream: track
// picks must not shift combat determinism [H: the Cosmetic stream].
func NewDirector(mix *platform.Mixer, rows []resources.MusicRow, load TrackLoader, rnd *rng.LCG, log *slog.Logger) *Director {
	if log == nil {
		log = slog.Default()
	}
	return &Director{mix: mix, rows: rows, load: load, rnd: rnd, log: log, loadErrs: map[int]bool{}}
}

// Playing returns the current track type and row (TrackNone when idle).
func (d *Director) Playing() (TrackType, int) {
	if d.state == musicIdle {
		return TrackNone, -1
	}
	return d.cur, d.curRow
}

// Fading reports whether a fade-out is running and the milliseconds left.
func (d *Director) Fading() (bool, int) { return d.state == musicFading, d.remaining }

// Update runs one world update of dtMs.
func (d *Director) Update(dtMs int, sit Situation) {
	desired := sit.Desired()
	if desired == TrackNone {
		d.stop()
		return
	}
	if sit.UIMenu && d.state != musicIdle && d.cur != TrackMenu {
		d.stop() // 0x6E8D20: stop, then play type 3
	}
	switch d.state {
	case musicIdle:
		d.start(desired, sit.Scenario)
	case musicPlaying:
		if d.cur == desired {
			d.calmCarry = 0
			return
		}
		if d.cur == TrackBattle && desired == TrackNormal {
			d.calmCarry += dtMs
			if d.calmCarry > BattleCalmMs {
				d.beginFade(desired, sit.Scenario)
			}
			return
		}
		if d.cur == TrackMenu || desired == TrackWon || desired == TrackGameOver {
			// 0x4E6FE0: current type 3, or desired 6/7, skips the fade: stop and
			// start the new track at once (0x59AE60 calls 0x59AE00 first).
			d.stop()
			d.start(desired, sit.Scenario)
			return
		}
		d.beginFade(desired, sit.Scenario) // other changes start the fade at once
	case musicFading:
		d.stepFade(dtMs, desired, sit.Scenario)
	}
}

func (d *Director) beginFade(next TrackType, scenario int) {
	d.state, d.remaining, d.calmCarry = musicFading, MusicFadeMs, 0
	// [H] The original picks the new row at the fade end; the port picks it
	// when the fade begins (same stream, same distribution) so the row can be
	// decoded during the 8000 ms fade and an ambience draw in between cannot
	// make the prefetched row a miss.
	d.nextOK = false
	row, ok := ChooseTrack(d.rows, next, "", scenario, d.rnd)
	if !ok {
		return
	}
	d.next, d.nextType, d.nextOK = row, next, true
	if d.prefetch != nil {
		d.prefetch(d.rows[row])
	}
}

// stepFade is 0x59B1C0: gain = vol*0.01*remaining/8000 then remaining -= dt;
// at 0 the track counts as stopped and the director starts the new one.
func (d *Director) stepFade(dtMs int, desired TrackType, scenario int) {
	d.mix.SetMusicFade(float32(d.remaining) / MusicFadeMs)
	d.remaining -= dtMs
	if d.remaining > 0 {
		return
	}
	d.mix.StopMusic()
	d.state = musicIdle
	d.start(desired, scenario)
}

func (d *Director) start(typ TrackType, scenario int) {
	row, ok := d.next, d.nextOK && d.nextType == typ
	d.nextOK = false
	if !ok {
		row, ok = ChooseTrack(d.rows, typ, "", scenario, d.rnd)
	}
	if !ok {
		return
	}
	d.state, d.cur, d.curRow, d.calmCarry = musicPlaying, typ, row, 0
	d.remaining = MusicFadeMs // 0x59AE60 resets remaining = 8000 for a new track
	clip, err := d.load(d.rows[row])
	if err != nil {
		if !d.loadErrs[row] {
			d.loadErrs[row] = true
			d.log.Info("music unavailable", "track", d.rows[row].Code, "err", err)
		}
		return
	}
	d.mix.PlayMusic(clip, true) // looped: 0x59B1C0 restarts an ended track in state 1
}

func (d *Director) stop() {
	if d.state != musicIdle {
		d.mix.StopMusic()
	}
	d.state, d.calmCarry, d.nextOK = musicIdle, 0, false
}

// Prefetch loads the track Update would start for desired/scenario without
// starting it or moving the generator (the pick uses a copy of the stream), so
// the first in-game Update finds the clip cached. Loading-screen use only.
func (d *Director) Prefetch(typ TrackType, scenario int) {
	if d == nil || d.load == nil {
		return
	}
	row, ok := ChooseTrack(d.rows, typ, "", scenario, rng.New(d.rnd.Seed()))
	if !ok {
		return
	}
	_, _ = d.load(d.rows[row])
}
