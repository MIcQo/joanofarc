package audio

import (
	"testing"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// The front end runs with scenario 0, which disables the range test of
// 0x4B3940 (param_4 == 0): the menu track (scenario 1..8) is found.
func TestChooseTrackScenarioZeroIsUnfiltered(t *testing.T) {
	rows := musicRows()
	i, ok := ChooseTrack(rows, TrackMenu, "", 0, rng.New(1))
	if !ok || rows[i].Code != "MAIN" {
		t.Fatalf("menu pick at scenario 0: %v %v", i, ok)
	}
	r := newMusicRig()
	r.d.Update(16, Situation{Enabled: true, Menu: true})
	if r.code() != "MAIN" || !r.mix.MusicPlaying() {
		t.Fatalf("menu director plays %q (music %v)", r.code(), r.mix.MusicPlaying())
	}
}

// battleLatency runs the director at frame length dt: Normal plays, the battle
// condition turns true at t0, and the result is the game time until the
// battle track starts on the music source.
func battleLatency(t *testing.T, dt int, fromIdle bool) (int, []string) {
	t.Helper()
	r := newMusicRig()
	var pre []string
	r.d.SetPrefetch(func(row resources.MusicRow) { pre = append(pre, row.Code) })
	sit := Situation{Enabled: true, Scenario: 2}
	if !fromIdle {
		for ms := 0; ms < 1000; ms += dt {
			r.d.Update(dt, sit)
		}
		if r.code() != "NORMAL1" {
			t.Fatalf("normal track %q", r.code())
		}
	}
	sit.Battle = true
	starts := len(r.dev.StartsOf(platform.MusicSource))
	for el := 0; el <= 20000; el += dt {
		r.d.Update(dt, sit)
		if len(r.dev.StartsOf(platform.MusicSource)) > starts && r.code() == "BATTLE1" {
			return el, pre
		}
	}
	t.Fatal("battle music never started")
	return 0, nil
}

// Trigger-to-first-sample of the battle track: at once from silence; after
// the 8000 ms fade of the normal track otherwise (0x59B330(2) / 0x59B1C0 [C]),
// identical at 2 ms and 33 ms frames up to one frame. The fade start
// prefetches the row the fade end starts, so no decode stalls the switch.
func TestBattleMusicLatencyIsFrameIndependent(t *testing.T) {
	for _, dt := range []int{2, 33} {
		if l, _ := battleLatency(t, dt, true); l != 0 {
			t.Fatalf("dt %d: from idle battle started after %d ms", dt, l)
		}
		l, pre := battleLatency(t, dt, false)
		if l < MusicFadeMs-dt || l > MusicFadeMs+dt {
			t.Fatalf("dt %d: battle started %d ms after the trigger, want the %d ms fade", dt, l, MusicFadeMs)
		}
		if len(pre) != 1 || pre[0] != "BATTLE1" {
			t.Fatalf("dt %d: prefetch %v, want the battle row at the fade start", dt, pre)
		}
	}
}

// 0x494810 / 0x4551F0: each projectile takes a free slot (no stealing) for
// the looping ARROW row and releases it when it is removed. Twenty arrows in
// the air hold at most the 12 slots, other sounds are never stolen, and after
// the impacts every slot is free again so UI cues still play.
func TestProjectileSoundsBoundedAndReleased(t *testing.T) {
	r := newRig(
		row("ARROW", func(s *resources.SoundRow) { s.LoopFlag = 1; s.Gain, s.MinDist, s.MaxDist, s.Rolloff = 1, 40, 8000, 1 }),
		row("UI", nil),
	)
	r.mix.SetListener([3]float32{}, [3]float32{1, 0, 0}, [3]float32{0, 0, 1})
	var vs []Voice
	for i := 0; i < 20; i++ {
		if v, ok := r.sys.StartProjectileSound("ARROW", [3]float32{float32(i * 10), 0, 0}); ok {
			vs = append(vs, v)
		}
	}
	if len(vs) != platform.SFXSlots {
		t.Fatalf("%d arrow voices, want the %d free slots", len(vs), platform.SFXSlots)
	}
	for _, s := range r.dev.Starts {
		if !s.Params.Loop {
			t.Fatal("ARROW must loop (LOOP_FLAG 1)")
		}
	}
	if len(r.dev.Stops) != 0 {
		t.Fatalf("arrows stole %d slots", len(r.dev.Stops))
	}
	r.sys.MoveProjectileSound(vs[0], [3]float32{5, 6, 7})
	if r.mix.Slot(vs[0].Slot).Pos != [3]float32{5, 6, 7} || r.dev.Positions[vs[0].Slot-1] != [3]float32{5, 6, 7} {
		t.Fatal("projectile slot did not follow")
	}
	if r.sys.PlayCode("UI") {
		t.Fatal("full pool: a 2D cue must fail, not steal")
	}
	for _, v := range vs {
		r.sys.StopProjectileSound(v)
	}
	r.sys.Advance(16)
	if r.mix.FreeSlot() != 1 {
		t.Fatal("slots not released after impact")
	}
	for i := 1; i <= platform.SFXSlots; i++ {
		if r.mix.Slot(i).Active {
			t.Fatalf("slot %d still active", i)
		}
	}
	if !r.sys.PlayCode("UI") {
		t.Fatal("UI cue after the volley failed")
	}
	// 0x4551F0 stops the record's slot unconditionally: a stale handle whose
	// slot was reused by another sound stops that sound too.
	r.sys.StopProjectileSound(vs[0])
	if r.mix.Slot(1).Active {
		t.Fatal("stale arrow handle left the reused slot playing (0x4551F0 has no owner check)")
	}
}

func TestProjectileSoundRefusedWhenBlocked(t *testing.T) {
	r := newRig(row("ARROW", func(s *resources.SoundRow) { s.LoopFlag = 1 }))
	r.sys.SetLoading(true)
	if _, ok := r.sys.StartProjectileSound("ARROW", [3]float32{}); ok {
		t.Fatal("mode 12 must refuse (0x494810)")
	}
	r.sys.SetLoading(false)
	r.sys.SetSFXEnabled(false)
	if _, ok := r.sys.StartProjectileSound("ARROW", [3]float32{}); ok {
		t.Fatal("SFX off must refuse")
	}
}

// Retail data: ARROW is the looping ArrowLoopFlat clip, 16-bit mono 22050 Hz
// (about 0.57 s), and the menu cues exist as SOUND rows.
func TestRealArrowAndMenuRows(t *testing.T) {
	sys, mix, dev, std := dataRig(t)
	r, ok := std.SoundByCode("ARROW")
	if !ok || r.LoopFlag != 1 || r.WaveFile != "ArrowLoopFlat" {
		t.Fatalf("ARROW row %+v", r)
	}
	v, ok := sys.StartProjectileSound("ARROW", [3]float32{100, 0, 0})
	if !ok || !dev.Starts[0].Params.Loop {
		t.Fatal("ARROW did not start looping")
	}
	c := dev.Clips[dev.Starts[0].Clip-1]
	if c.Channels != 1 || c.Rate != 22050 || len(c.Samples) < 10000 {
		t.Fatalf("ARROW clip %d ch %d Hz %d samples", c.Channels, c.Rate, len(c.Samples))
	}
	sys.StopProjectileSound(v)
	if mix.Slot(v.Slot).Active {
		t.Fatal("ARROW slot not released")
	}
	for _, code := range []string{"IF_BUTTON_MOUSE_DOWN", "MENU_SLIDE_IN", "MENU_SLIDE_OUT", "BUTTON_SLIDE_MANY"} {
		if !sys.PlayCode(code) {
			t.Fatalf("menu cue %s did not play", code)
		}
	}
	rows := std.Music
	if i, ok := ChooseTrack(rows, TrackMenu, "", 0, nil); !ok || rows[i].Code != "MAIN_BACK" {
		t.Fatal("no menu track at scenario 0")
	}
}
