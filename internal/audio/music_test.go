package audio

import (
	"log/slog"
	"testing"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

func musicRows() []resources.MusicRow {
	return []resources.MusicRow{
		{Code: "NORMAL1", Filename: "n1.wma", Type: "N", StartSce: 1, EndSce: 4},
		{Code: "NORMAL2", Filename: "n2.wma", Type: "N", StartSce: 5, EndSce: 8},
		{Code: "BATTLE1", Filename: "b1.wma", Type: "B", StartSce: 1, EndSce: 8},
		{Code: "MAIN", Filename: "m.wma", Type: "M", StartSce: 1, EndSce: 8},
		{Code: "WON", Filename: "w.wma", Type: "W", StartSce: 1, EndSce: 8},
		{Code: "ENV_AFTERNOON", Filename: "a.wma", Type: "E", StartMin: 790, EndMin: 1400, EType: "A"},
		{Code: "ENV_MORNING", Filename: "mo.wma", Type: "E", StartMin: 360, EndMin: 790, EType: "M"},
		{Code: "ENV_NIGHT", Filename: "ni.wma", Type: "E", StartMin: 1400, EndMin: 360, EType: "N"},
		{Code: "ENV_RAIN", Filename: "r.wma", Type: "E", EType: "R"},
		{Code: "ENV_NIGHT_SIDE1", Filename: "s1.wma", Type: "S", StartMin: 1400, EndMin: 360, EType: "N"},
		{Code: "ENV_WAR", Filename: "war.wma", Type: "S", EType: "W"},
	}
}

type musicRig struct {
	mix *platform.Mixer
	dev *platform.FakeDevice
	d   *Director
	e   *EnvDirector
	row []resources.MusicRow
}

func newMusicRig() *musicRig {
	dev := platform.NewFakeDevice()
	mix := platform.NewMixer(dev, true)
	mix.SetVolumes(100, 100, 100)
	rows := musicRows()
	next := platform.ClipID(0)
	load := func(resources.MusicRow) (platform.ClipID, error) { next++; return next, nil }
	r := rng.New(3)
	return &musicRig{mix, dev, NewDirector(mix, rows, load, r, slog.Default()), NewEnvDirector(mix, rows, load, r, slog.Default()), rows}
}

func (r *musicRig) code() string {
	_, row := r.d.Playing()
	if row < 0 {
		return ""
	}
	return r.row[row].Code
}

func TestDesiredTrackType(t *testing.T) {
	base := Situation{Enabled: true}
	cases := []struct {
		mod  func(*Situation)
		want TrackType
	}{
		{func(s *Situation) {}, TrackNormal},
		{func(s *Situation) { s.Battle = true }, TrackBattle},
		{func(s *Situation) { s.Church = true }, TrackChurch},
		{func(s *Situation) { s.Battle, s.Church = true, true }, TrackBattle},
		{func(s *Situation) { s.Outcome = 2; s.Battle = true }, TrackGameOver},
		{func(s *Situation) { s.Outcome = 1 }, TrackWon},
		{func(s *Situation) { s.Ending = 9 }, TrackGoodEnding},
		{func(s *Situation) { s.Ending = 10 }, TrackBadEnding},
		{func(s *Situation) { s.Menu = true }, TrackMenu},
		{func(s *Situation) { s.UIMenu = true; s.Battle = true }, TrackMenu},
		{func(s *Situation) { s.Loading = true }, TrackNone},
		{func(s *Situation) { s.Enabled = false }, TrackNone},
	}
	for i, c := range cases {
		s := base
		c.mod(&s)
		if got := s.Desired(); got != c.want {
			t.Fatalf("case %d: desired %v, want %v", i, got, c.want)
		}
	}
}

func TestChooseTrackFiltersScenarioAndEType(t *testing.T) {
	rows := musicRows()
	r := rng.New(1)
	for i := 0; i < 20; i++ {
		if idx, ok := ChooseTrack(rows, TrackNormal, "", 6, r); !ok || rows[idx].Code != "NORMAL2" {
			t.Fatalf("scenario 6 picked %v %v", idx, ok)
		}
	}
	if _, ok := ChooseTrack(rows, TrackNormal, "", 9, r); ok {
		t.Fatal("scenario 9 matched a track")
	}
	if idx, ok := ChooseTrack(rows, TrackEnvSide, "W", 3, r); !ok || rows[idx].Code != "ENV_WAR" {
		t.Fatal("E_TYPE filter / zero scenario range failed")
	}
}

func TestChooseTrackIsUniformAndDeterministic(t *testing.T) {
	rows := []resources.MusicRow{{Type: "N"}, {Type: "N"}, {Type: "N"}}
	count := map[int]int{}
	r := rng.New(11)
	for i := 0; i < 300; i++ {
		idx, _ := ChooseTrack(rows, TrackNormal, "", 0, r)
		count[idx]++
	}
	for i := range rows {
		if count[i] < 60 {
			t.Fatalf("row %d picked %d/300 times: %v", i, count[i], count)
		}
	}
	a, b := rng.New(5), rng.New(5)
	for i := 0; i < 10; i++ {
		x, _ := ChooseTrack(rows, TrackNormal, "", 0, a)
		y, _ := ChooseTrack(rows, TrackNormal, "", 0, b)
		if x != y {
			t.Fatal("same seed, different picks")
		}
	}
}

// TestEnvLoopWindowsInTableOrder: the night row (1400-360) matches at
// every minute (0x4B3C70, no wrap); it is picked at night only because the
// fixture lists it after the morning and afternoon rows.
func TestEnvLoopWindowsInTableOrder(t *testing.T) {
	rows := musicRows()
	for min, want := range map[float32]string{400: "ENV_MORNING", 790: "ENV_AFTERNOON", 1399: "ENV_AFTERNOON", 1400: "ENV_NIGHT", 100: "ENV_NIGHT", 359: "ENV_NIGHT"} {
		idx, ok := ChooseEnvLoop(rows, min, false, nil)
		if !ok || rows[idx].Code != want {
			t.Fatalf("minute %v -> %v, want %s", min, rows[idx].Code, want)
		}
	}
	if idx, _ := ChooseEnvLoop(rows, 500, true, nil); rows[idx].Code != "ENV_RAIN" {
		t.Fatal("rain must select the R loop")
	}
}

func TestMusicBattleSwitchFadesOverEightSeconds(t *testing.T) {
	r := newMusicRig()
	sit := Situation{Enabled: true, Scenario: 2}
	r.d.Update(33, sit)
	if r.code() != "NORMAL1" {
		t.Fatalf("started %q", r.code())
	}
	sit.Battle = true
	r.d.Update(100, sit) // battle: fade-out begins at once (no wait)
	fading, left := r.d.Fading()
	if !fading || left != MusicFadeMs {
		t.Fatalf("fading=%v left=%d", fading, left)
	}
	// Gain curve vol*0.01*remaining/8000 with remaining -= dt after each step.
	r.d.Update(1000, sit)
	if got, want := r.dev.Gains[platform.MusicSource], float32(1.0); got != want {
		t.Fatalf("first fade step gain %v, want %v", got, want)
	}
	r.d.Update(1000, sit)
	if got, want := r.dev.Gains[platform.MusicSource], float32(7000)/8000; got != want {
		t.Fatalf("second fade step gain %v, want %v", got, want)
	}
	for i := 0; i < 6; i++ {
		r.d.Update(1000, sit)
	}
	if r.code() != "BATTLE1" {
		t.Fatalf("after the fade the director plays %q, want BATTLE1", r.code())
	}
	if fading, _ := r.d.Fading(); fading {
		t.Fatal("still fading after the new track started")
	}
	if got := r.dev.Gains[platform.MusicSource]; got != 1 {
		t.Fatalf("new track gain %v, want full", got)
	}
}

func TestBattleToNormalWaitsEightSecondsOfCalm(t *testing.T) {
	r := newMusicRig()
	battle := Situation{Enabled: true, Scenario: 2, Battle: true}
	calm := Situation{Enabled: true, Scenario: 2}
	r.d.Update(10, battle)
	if r.code() != "BATTLE1" {
		t.Fatalf("started %q", r.code())
	}
	for i := 0; i < 8; i++ {
		r.d.Update(1000, calm)
	}
	if fading, _ := r.d.Fading(); fading {
		t.Fatal("faded after exactly 8000 ms of calm (needs > 8000)")
	}
	r.d.Update(1, battle) // fighting again resets the timer
	for i := 0; i < 8; i++ {
		r.d.Update(1000, calm)
	}
	if fading, _ := r.d.Fading(); fading {
		t.Fatal("hysteresis timer was not reset by renewed battle")
	}
	r.d.Update(1, calm)
	if fading, _ := r.d.Fading(); !fading {
		t.Fatal("no fade after more than 8000 ms of calm")
	}
}

func TestWonAndOtherSwitchesSkipTheHysteresis(t *testing.T) {
	r := newMusicRig()
	r.d.Update(10, Situation{Enabled: true, Scenario: 2, Battle: true})
	r.d.Update(10, Situation{Enabled: true, Scenario: 2, Outcome: 1})
	if fading, _ := r.d.Fading(); fading || r.code() != "WON" {
		t.Fatalf("won must switch at once without a fade, got %q", r.code())
	}
}

func TestMusicStopsWhenDisabledAndMenuReplacesMission(t *testing.T) {
	r := newMusicRig()
	r.d.Update(10, Situation{Enabled: true, Scenario: 2})
	r.d.Update(10, Situation{Enabled: false})
	if typ, _ := r.d.Playing(); typ != TrackNone || r.mix.MusicPlaying() {
		t.Fatal("music kept playing while disabled")
	}
	r.d.Update(10, Situation{Enabled: true, Scenario: 2})
	r.d.Update(10, Situation{Enabled: true, Scenario: 2, UIMenu: true})
	if r.code() != "MAIN" {
		t.Fatalf("UI flag should stop and play the menu track, got %q", r.code())
	}
}

func TestMusicLoaderFailureKeepsLogicRunning(t *testing.T) {
	dev := platform.NewFakeDevice()
	mix := platform.NewMixer(dev, true)
	fail := func(resources.MusicRow) (platform.ClipID, error) { return 0, errMissing }
	d := NewDirector(mix, musicRows(), fail, rng.New(1), slog.Default())
	d.Update(10, Situation{Enabled: true, Scenario: 2})
	if typ, _ := d.Playing(); typ != TrackNormal || len(dev.Starts) != 0 {
		t.Fatalf("type %v starts %d: the director must run silently without audio", typ, len(dev.Starts))
	}
}

var errMissing = errString("missing conversion")

type errString string

func (e errString) Error() string { return string(e) }

func TestEnvLoopFadesFiveSecondsOnClockChange(t *testing.T) {
	r := newMusicRig()
	sit := EnvSituation{Active: true, Minutes: 500, Scenario: 2}
	r.e.Update(33, sit)
	if row, fading := r.e.Channel(EnvLoopCh); row < 0 || r.row[row].Code != "ENV_MORNING" || fading {
		t.Fatalf("channel 0 row %d fading %v", row, fading)
	}
	if !r.dev.Starts[0].Params.Loop {
		t.Fatal("the E loop must loop")
	}
	sit.Minutes = 900 // afternoon
	r.e.Update(100, sit)
	if _, fading := r.e.Channel(EnvLoopCh); !fading {
		t.Fatal("no fade after the time window changed")
	}
	r.e.Update(2500, sit)
	if got, want := r.dev.Gains[platform.EnvSource0], float32(1.0)*float32(5000)/5000; got != want {
		// first fade step runs at the full 5000/5000
		t.Fatalf("fade gain %v, want %v", got, want)
	}
	r.e.Update(2500, sit)
	r.e.Update(2500, sit)
	row, fading := r.e.Channel(EnvLoopCh)
	if fading || r.row[row].Code != "ENV_AFTERNOON" {
		t.Fatalf("after 5000 ms the channel plays %q (fading %v)", r.row[row].Code, fading)
	}
}

func TestEnvOneShotsWaitTheirCooldownAndStopWhenInactive(t *testing.T) {
	r := newMusicRig()
	sit := EnvSituation{Active: true, Minutes: 100, Scenario: 2, SideEnv: true} // night, outside a city
	// 0xA5CD90 starts at 0 (i50): the first update is already due.
	r.e.Update(1000, sit)
	row, _ := r.e.Channel(EnvBattleCh)
	if row < 0 || r.row[row].Code != "ENV_NIGHT_SIDE1" {
		t.Fatalf("channel 2 plays no base-E-type side sound on the first update (row %d)", row)
	}
	if r.e.interval < envOutsideBase || r.e.interval >= envOutsideBase+2*envCooldownRand {
		t.Fatalf("outside interval %d not 60000 + 2*rng(30000)", r.e.interval)
	}
	first := r.e.last[EnvBattleCh]
	for i := 0; i < 59; i++ {
		r.e.Update(1000, sit)
	}
	if r.e.last[EnvBattleCh] != first {
		t.Fatal("a second one-shot started inside the 60 s interval")
	}
	if r.dev.StartsOf(platform.EnvSource0 + EnvBattleCh)[0].Params.Loop {
		t.Fatal("side sounds are one-shots")
	}
	if row, _ := r.e.Channel(EnvSideCh); row >= 0 {
		t.Fatal("channel 1 has no candidate outside a city at peace")
	}
	r.e.Update(10, EnvSituation{})
	for c := 0; c < platform.EnvChannels; c++ {
		if row, _ := r.e.Channel(c); row >= 0 {
			t.Fatalf("channel %d still active outside a mission", c)
		}
	}
}

func TestEnvChannelRulesQ122(t *testing.T) {
	run := func(sit EnvSituation, ms int) *musicRig {
		r := newMusicRig()
		r.row = append(r.row, resources.MusicRow{Code: "CHURCH", Filename: "c.wma", Type: "S", EType: "C"},
			resources.MusicRow{Code: "BELL", Filename: "b.wma", Type: "S", EType: "B"})
		r.e.rows = r.row
		for t := 0; t < ms; t += 1000 {
			r.e.Update(1000, sit)
		}
		return r
	}
	code := func(r *musicRig, c int) string {
		row, _ := r.e.Channel(c)
		if row < 0 {
			return ""
		}
		return r.row[row].Code
	}
	// city at peace: channel 1 C, channel 2 bells B
	r := run(EnvSituation{Active: true, Minutes: 100, Scenario: 2, City: true}, 130000)
	if code(r, EnvSideCh) != "CHURCH" && r.e.last[EnvSideCh] == 0 {
		t.Fatal("city peace: channel 1 never chose C")
	}
	if r.e.last[EnvBattleCh] == 0 {
		t.Fatal("city: channel 2 never chose bells")
	}
	// outside, SideEnv off: channel 2 never starts; channel 1 on battle W
	r = run(EnvSituation{Active: true, Minutes: 100, Scenario: 2, Battle: true}, 130000)
	if r.e.last[EnvBattleCh] != 0 {
		t.Fatal("channel 2 outside a city needs the script flag")
	}
	if r.e.last[EnvSideCh] == 0 {
		t.Fatal("battle outside a city: channel 1 never chose W")
	}
}

func TestEnvIntervalFrameLengthIndependent(t *testing.T) {
	start := func(dt int) int {
		r := newMusicRig()
		sit := EnvSituation{Active: true, Minutes: 100, Scenario: 2, SideEnv: true}
		for i := 0; i < 130000/dt; i++ {
			r.e.Update(dt, sit)
			if r.e.last[EnvBattleCh] != 0 {
				return r.e.last[EnvBattleCh]
			}
		}
		return -1
	}
	a, b := start(2), start(33)
	if a < 0 || b < 0 || b-a > 33 || a-b > 33 {
		t.Fatalf("one-shot start %d ms (2 ms frames) vs %d ms (33 ms frames)", a, b)
	}
}

func TestMusicWonSwitchesImmediately(t *testing.T) {
	for _, dt := range []int{2, 33} {
		r := newMusicRig()
		sit := Situation{Enabled: true, Scenario: 2}
		r.d.Update(dt, sit)
		sit.Outcome = 1
		r.d.Update(dt, sit)
		if fading, _ := r.d.Fading(); fading || r.code() != "WON" {
			t.Fatalf("dt %d: fading=%v code=%q, want immediate WON", dt, fading, r.code())
		}
	}
}

func TestEnvMissingLoopStopsChannelZeroAtOnce(t *testing.T) {
	r := newMusicRig()
	r.e.rows = r.e.rows[:0:0]             // no candidate rows
	r.e.rows = append(r.e.rows, r.row[5]) // ENV_AFTERNOON only
	sit := EnvSituation{Active: true, Minutes: 900, Scenario: 2}
	r.e.Update(33, sit)
	if row, _ := r.e.Channel(EnvLoopCh); row < 0 {
		t.Fatal("afternoon loop did not start")
	}
	sit.Minutes = 100 // night: no row covers it
	r.e.Update(33, sit)
	if row, fading := r.e.Channel(EnvLoopCh); row >= 0 || fading {
		t.Fatalf("row %d fading %v, want stopped immediately", row, fading)
	}
}

func TestChooseTrackSideIgnoresScenario(t *testing.T) {
	rows := []resources.MusicRow{{Type: "S", EType: "W", StartSce: 1, EndSce: 2}}
	if _, ok := ChooseTrack(rows, TrackEnvSide, "W", 7, rng.New(1)); !ok {
		t.Fatal("type-5 rows must not be filtered by scenario")
	}
	if _, ok := ChooseTrack(rows, TrackEnvSide, "", 1, rng.New(1)); ok {
		t.Fatal("type-5 pick needs an E type")
	}
}

func TestMusicFadeIsFrameLengthIndependent(t *testing.T) {
	for _, dt := range []int{2, 33} {
		r := newMusicRig()
		sit := Situation{Enabled: true, Scenario: 2}
		r.d.Update(dt, sit)
		sit.Church = true // type change: fade starts
		elapsed := 0
		for r.code() != "MAIN" && r.code() != "" && elapsed < 20000 {
			r.d.Update(dt, sit)
			elapsed += dt
			if fading, _ := r.d.Fading(); !fading {
				break
			}
		}
		if elapsed < MusicFadeMs-dt || elapsed > MusicFadeMs+2*dt {
			t.Fatalf("dt %d: fade took %d ms, want about %d", dt, elapsed, MusicFadeMs)
		}
	}
}

// TestEnvLoopNoMidnightWrap: 0x4B3C70 tests m < start || m >= end for an
// end <= start window, which matches every minute, so a night row listed
// first shadows the day rows.
func TestEnvLoopNoMidnightWrap(t *testing.T) {
	rows := musicRows()
	night := -1
	for i, r := range rows {
		if r.Code == "ENV_NIGHT" {
			night = i
		}
	}
	if night < 0 || rows[night].EndMin > rows[night].StartMin {
		t.Skip("fixture has no wrapping night row")
	}
	rows = append([]resources.MusicRow{rows[night]}, rows...)
	for _, min := range []float32{100, 400, 790, 1399, 1400} {
		if idx, ok := ChooseEnvLoop(rows, min, false, nil); !ok || idx != 0 {
			t.Fatalf("minute %v -> row %d, want the first (wrapping) row", min, idx)
		}
	}
}
