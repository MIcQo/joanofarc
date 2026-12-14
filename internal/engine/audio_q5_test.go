package engine

import (
	"log/slog"
	"os"
	"testing"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/ui"
)

// The front-end tick plays the menu track (type 3 at scenario 0) and reaps
// finished cue slots, so UI cues keep playing after more than 12 of them.
func TestMenuTickPlaysMenuTrackAndKeepsCuesPlaying(t *testing.T) {
	tab := newSoundRows(resources.SoundRow{SoundCode: "IF_BUTTON_MOUSE_DOWN", WaveFile: "if_button"},
		resources.SoundRow{SoundCode: "MENU_SLIDE_IN", WaveFile: "slide"})
	rows := []resources.MusicRow{
		{Code: "NORMAL_BACK", Filename: "n.wma", Type: "N", StartSce: 1, EndSce: 4},
		{Code: "MAIN_BACK", Filename: "m.wma", Type: "M", StartSce: 1, EndSce: 8},
	}
	var loaded []string
	load := func(r resources.MusicRow) (platform.ClipID, error) { loaded = append(loaded, r.Code); return 99, nil }
	dev := platform.NewFakeDevice()
	a := newAudioRuntime(platform.NewMixer(dev, true), tab, rows, anyBank{}, load, rng.New(1), slog.Default())
	a.menuTick(16)
	if !a.Sys.Mixer().MusicPlaying() || len(loaded) != 1 || loaded[0] != "MAIN_BACK" {
		t.Fatalf("menu track not started: playing=%v loaded=%v", a.Sys.Mixer().MusicPlaying(), loaded)
	}
	for i := 0; i < 30; i++ {
		a.playCode("IF_BUTTON_MOUSE_DOWN")
		if !a.Sys.Mixer().Slot(1).Active {
			t.Fatalf("cue %d did not play", i)
		}
		dev.Finish(0) // the click ends
		a.menuTick(16)
	}
	a.leaveMission() // loading (mode 12): the music stops
	if a.Sys.Mixer().MusicPlaying() {
		t.Fatal("music still playing after leaving the menu for the loading screen")
	}
}

// Battle music trigger: search_for_unit("E", BATTLE_R) around the hero, not
// the old 69-unit melee radius; friendly units and the hero's own hit action
// do not count.
func TestBattleNowUsesBattleRange(t *testing.T) {
	cb, a, v := synthetic(t)
	ps := cb.ps
	ps.cb = cb
	ps.audio = newAudioRuntime(platform.NewMixer(platform.NewFakeDevice(), true), newSoundRows(), nil, anyBank{}, nil, rng.New(1), slog.Default())
	a.class = 2 // a soldier class (citizens get BATTLE_R/1.2)
	ps.audio.BattleR = battleRange("1500.0")
	if ps.audio.BattleR != 1500 {
		t.Fatalf("BATTLE_R %d", ps.audio.BattleR)
	}
	cases := []struct {
		x    float32
		r    int
		want bool
	}{{50, 1500, true}, {1000, 1500, true}, {1499, 1500, true}, {1501, 1500, false}, {1599, 0, true}, {1700, 0, false}}
	for _, c := range cases {
		ps.audio.BattleR = c.r
		a.act.pos = [3]float32{c.x, 0, 0}
		if got := ps.battleNow(ps.audio.BattleR); got != c.want {
			t.Fatalf("enemy at %v, BATTLE_R %d: battle %v, want %v", c.x, c.r, got, c.want)
		}
	}
	a.class = 0 // citizen: range 1500/1.2 = 1250
	ps.audio.BattleR = 1500
	for _, c := range []struct {
		x    float32
		want bool
	}{{1250, true}, {1260, false}} {
		a.act.pos = [3]float32{c.x, 0, 0}
		if got := ps.battleNow(ps.audio.BattleR); got != c.want {
			t.Fatalf("citizen at %v: battle %v, want %v", c.x, got, c.want)
		}
	}
	a.act.pos = [3]float32{5000, 0, 0}
	v.act.pos = [3]float32{10, 0, 0} // friendly
	cb.units[cb.hero].action = 0x23
	if ps.battleNow(ps.audio.BattleR) {
		t.Fatal("friendly unit or hero hit action must not start battle music")
	}
	a.act.pos = [3]float32{10, 0, 0}
	a.hp = 0
	if ps.battleNow(ps.audio.BattleR) {
		t.Fatal("a dead enemy must not count")
	}
}

// Twenty arrows in flight hold at most one slot each, never more than the 12
// SFX slots, and every slot is released once the arrows hit or expire
// (0x5133E0 start, 0x4551F0 stop). Run at 2 ms and 33 ms ticks.
func TestArrowVolleyVoicesBoundedAndReleased(t *testing.T) {
	for _, dt := range []int{2, 33} {
		cb, a, v, rt, dev, tab := combatAudioRig(t)
		for i := range tab.rows {
			if tab.rows[i].SoundCode == "ARROW" {
				tab.rows[i].LoopFlag = 1
			}
		}
		rt.Sys.Mixer().SetListener([3]float32{}, [3]float32{1, 0, 0}, [3]float32{0, 0, 1})
		cb.arw = resources.ProjectileParams{TL: 3000, M: 0.1, FC: 15, GL: 1, ZE: 20}
		for i := 0; i < 20; i++ {
			cb.launchArrow(a, cb.pos(v))
		}
		rt.syncShotSounds(cb.shots)
		if n := rt.ShotVoices(); n != platform.SFXSlots {
			t.Fatalf("dt %d: %d arrow voices for 20 arrows, want the %d slots", dt, n, platform.SFXSlots)
		}
		if len(dev.Stops) != 0 {
			t.Fatalf("dt %d: arrows stole slots", dt)
		}
		for el := 0; el < 10000 && len(cb.shots) > 0; el += dt {
			cb.tick(dt)
			rt.syncShotSounds(cb.shots)
			rt.Advance(dt)
			if rt.ShotVoices() > len(cb.shots) {
				t.Fatalf("dt %d: %d voices for %d shots", dt, rt.ShotVoices(), len(cb.shots))
			}
		}
		if len(cb.shots) != 0 {
			t.Fatalf("dt %d: %d arrows still flying", dt, len(cb.shots))
		}
		if rt.ShotVoices() != 0 {
			t.Fatalf("dt %d: %d arrow voices left after impact", dt, rt.ShotVoices())
		}
		arrow, _ := tab.SoundByCode("ARROW")
		for i := 1; i <= platform.SFXSlots; i++ {
			if s := rt.Sys.Mixer().Slot(i); s.Active && s.SoundID == arrow.ID {
				t.Fatalf("dt %d: slot %d still loops ARROW", dt, i)
			}
		}
	}
}

// 3D sound off (CONFIG +0x43 = 0): no projectile flight sound at all.
func TestArrowSoundNeedsSound3D(t *testing.T) {
	cb, a, v, rt, dev, _ := combatAudioRig(t)
	rt.Sound3D = false
	cb.arw = resources.ProjectileParams{TL: 3000, M: 0.1, FC: 15, GL: 1, ZE: 20}
	cb.launchArrow(a, cb.pos(v))
	if len(dev.Starts) != 0 || rt.ShotVoices() != 0 {
		t.Fatal("ARROW played with 3D sound off")
	}
}

// Retail GAMEPLAY.RES: BATTLE_R is 1500.0 (0x472EE0 -> DAT_00A39180).
func TestRealBattleRange(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Skip(err)
	}
	gp, err := resources.LoadGameplay(fsys, false)
	if err != nil {
		t.Fatal(err)
	}
	if r := battleRange(gp.Raw["BATTLE_R"]); r != 1500 {
		t.Fatalf("BATTLE_R %d, want 1500", r)
	}
}

// The battle row is decoded on a goroutine while the fade runs and collected
// by the fade end (run with -race). Needs the ADR-002 media cache.
func TestRealMusicPrefetchThenLoad(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	dirs, err := vfs.DefaultUserDirs()
	if root == "" || err != nil {
		t.Skip("no data")
	}
	fsys, err := vfs.New(vfs.Options{InstallDir: root, MediaCacheDir: dirs.MediaCacheDir})
	if err != nil {
		t.Skip(err)
	}
	std, err := resources.LoadSTDSet(fsys)
	if err != nil {
		t.Fatal(err)
	}
	var row resources.MusicRow
	for _, r := range std.Music {
		if r.Code == "BATTLE_BACK2" {
			row = r
		}
	}
	if _, err := resources.DecodeMusic(fsys, row); err != nil {
		t.Skip("media cache not converted:", err)
	}
	dev := platform.NewFakeDevice()
	mc := newMusicCache(fsys, platform.NewMixer(dev, true))
	mc.prefetch(row)
	_, _ = fsys.ReadFile("Resource/GAMEPLAY.RES") // the game thread keeps using the VFS
	id, err := mc.load(row)
	if err != nil || id == 0 || len(mc.pending) != 0 {
		t.Fatalf("load after prefetch: id %d err %v pending %d", id, err, len(mc.pending))
	}
	if c := dev.Clips[id-1]; c.Channels != 2 || c.Rate != 44100 || len(c.Samples) == 0 {
		t.Fatalf("clip %d ch %d Hz %d samples", c.Channels, c.Rate, len(c.Samples))
	}
}

// Options page switch cues (0x73D830, 0x73CC00).
func TestOptionPageCues(t *testing.T) {
	tab := newSoundRows(resources.SoundRow{SoundCode: "IF_SETTING_BUTTON_CLICK", WaveFile: "b2"},
		resources.SoundRow{SoundCode: "BUTTON_SLIDE_MANY", WaveFile: "slide"})
	dev := platform.NewFakeDevice()
	a := newAudioRuntime(platform.NewMixer(dev, true), tab, nil, anyBank{}, nil, rng.New(1), slog.Default())
	click, _ := tab.SoundByCode("IF_SETTING_BUTTON_CLICK")
	slide, _ := tab.SoundByCode("BUTTON_SLIDE_MANY")
	ids := func() []int {
		var out []int
		for i := 1; i <= platform.SFXSlots; i++ {
			if s := a.Sys.Mixer().Slot(i); s.Active {
				out = append(out, s.SoundID)
			}
		}
		for i := 0; i < platform.SFXSlots; i++ {
			dev.Finish(i)
		}
		a.Advance(1)
		return out
	}
	a.optionPageCues(ui.OptMain, ui.OptMain, false)
	if got := ids(); len(got) != 0 {
		t.Fatalf("no switch: %v", got)
	}
	a.optionPageCues(ui.OptMain, ui.OptAudio, false)
	if got := ids(); len(got) != 2 || got[0] != click.ID || got[1] != slide.ID {
		t.Fatalf("main -> audio: %v", got)
	}
	a.optionPageCues(ui.OptAudio, ui.OptMain, false)
	if got := ids(); len(got) != 1 || got[0] != slide.ID {
		t.Fatalf("audio -> main: %v", got)
	}
	a.optionPageCues(ui.OptMain, ui.OptMain, true)
	if got := ids(); len(got) != 2 || got[0] != slide.ID || got[1] != slide.ID {
		t.Fatalf("close: %v", got)
	}
}
