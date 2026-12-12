package audio

import (
	"testing"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/resources"
)

// draws counts how many generator steps r made since it was seeded with seed.
func draws(t *testing.T, seed uint32, r *rng.LCG) int {
	t.Helper()
	c := rng.New(seed)
	for n := 0; n < 1000; n++ {
		if c.Seed() == r.Seed() {
			return n
		}
		c.Next15()
	}
	t.Fatal("generator out of step")
	return -1
}

// 0x4B3940: a single matching row still draws random(1); a 0/0 scenario row
// never matches in a mission (only scenario 0 skips the range test).
func TestChooseTrackDrawsForOneRowAndExcludesZeroRange(t *testing.T) {
	rows := []resources.MusicRow{
		{Code: "ANY", Type: "N"}, // STARTSCE = ENDSCE = 0
		{Code: "N3", Type: "N", StartSce: 3, EndSce: 3},
	}
	r := rng.New(9)
	if i, ok := ChooseTrack(rows, TrackNormal, "", 3, r); !ok || rows[i].Code != "N3" || draws(t, 9, r) != 1 {
		t.Fatalf("scenario 3: %v %v draws %d", i, ok, draws(t, 9, r))
	}
	r = rng.New(9)
	if _, ok := ChooseTrack(rows, TrackNormal, "", 5, r); ok || draws(t, 9, r) != 0 {
		t.Fatal("no row of scenario 5: the 0/0 row must not match and nothing is drawn")
	}
	r = rng.New(9)
	if _, ok := ChooseTrack(rows, TrackNormal, "", 0, r); !ok || draws(t, 9, r) != 1 {
		t.Fatal("scenario 0 matches both rows, one draw")
	}
}

// 0x4E6FE0 draws the wanted type's row on every update, playing or not.
func TestDirectorDrawsOncePerUpdate(t *testing.T) {
	r := newMusicRig()
	seed := uint32(77)
	r.d.rnd = rng.New(seed)
	sit := Situation{Enabled: true, Scenario: 2}
	for i := 0; i < 5; i++ {
		r.d.Update(33, sit)
	}
	if n := draws(t, seed, r.d.rnd); n != 5 {
		t.Fatalf("%d draws for 5 updates", n)
	}
	if r.code() != "NORMAL1" {
		t.Fatalf("plays %q", r.code())
	}
	r.d.Update(33, Situation{Enabled: true, Loading: true}) // mode 12: no pick
	if n := draws(t, seed, r.d.rnd); n != 5 {
		t.Fatalf("loading drew: %d", n)
	}
}

// In rain each of the three channels looks its base loop up with
// 0x4B3940(4, 4, 0): three draws per update; a due one-shot draws its row
// and then the interval, and keeps drawing on every due update while the
// channel is busy (the start stamp only moves when a one-shot starts).
func TestEnvDrawPoints(t *testing.T) {
	r := newMusicRig()
	seed := uint32(5)
	r.e.rnd = rng.New(seed)
	rain := EnvSituation{Active: true, Minutes: 500, Raining: true, Scenario: 2}
	r.e.Update(33, rain)
	if n := draws(t, seed, r.e.rnd); n != 3 {
		t.Fatalf("rain: %d draws, want 3", n)
	}
	r = newMusicRig()
	r.e.rnd = rng.New(seed)
	war := EnvSituation{Active: true, Minutes: 500, Battle: true, Scenario: 2}
	r.e.Update(33, war) // due at once: ENV_WAR row draw + interval draw
	if n := draws(t, seed, r.e.rnd); n != 2 {
		t.Fatalf("first due update: %d draws, want 2", n)
	}
	want := rng.New(seed)
	want.Range(1) // the one W row comes first, then the interval
	if iv := envCooldownBase + int(want.Range(30000)); r.e.interval != iv {
		t.Fatalf("interval %d want %d", r.e.interval, iv)
	}
	if row, _ := r.e.Channel(EnvSideCh); row < 0 || r.row[row].Code != "ENV_WAR" {
		t.Fatal("ENV_WAR not started")
	}
	// Busy channel, forced due: the original draws row + interval again and
	// starts nothing; the stamp stays.
	stamp := r.e.last[EnvSideCh]
	r.e.interval = 0
	r.e.Update(33, war)
	if n := draws(t, seed, r.e.rnd); n != 4 || r.e.last[EnvSideCh] != stamp {
		t.Fatalf("busy due update: %d draws, stamp %d->%d", n, stamp, r.e.last[EnvSideCh])
	}
}
