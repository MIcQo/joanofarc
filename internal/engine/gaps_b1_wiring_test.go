package engine

import (
	"encoding/binary"
	"log/slog"
	"testing"
	"time"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/savecompat"
)

// CONFIG +0x9C / +0x9D / +0x9E are the shadow level, the water reflection
// level and bump water; a played mission uses them, the bare -stage preview
// keeps its flags.
func TestRenderLevelsFromConfig(t *testing.T) {
	c := savecompat.DefaultConfig(0)
	c.Raw[savecompat.ConfigOffQuality], c.Raw[savecompat.ConfigOffWaterRefl], c.Raw[savecompat.ConfigOffBumpWater] = 3, 2, 0
	if s, w, b := renderLevelsFrom(c); s != 3 || w != 2 || b {
		t.Fatalf("levels %d %d %v", s, w, b)
	}
	eng, _ := newTestEngine(t, DefaultConfig())
	cfg := eng.configDat()
	cfg.Raw[savecompat.ConfigOffQuality], cfg.Raw[savecompat.ConfigOffWaterRefl], cfg.Raw[savecompat.ConfigOffBumpWater] = 1, 1, 1
	opts := BootOptions{Play: true, ShadowLevel: 2, WaterLevel: 0}
	if s, w, b := eng.missionRenderLevels(opts, true); s != 1 || w != 1 || !b {
		t.Fatalf("mission levels %d %d %v", s, w, b)
	}
	if s, w, b := eng.missionRenderLevels(opts, false); s != 2 || w != 0 || b {
		t.Fatalf("stage preview levels %d %d %v", s, w, b)
	}
	opts.Play = false
	if s, _, _ := eng.missionRenderLevels(opts, true); s != 2 {
		t.Fatalf("non-play mission keeps the flag, got %d", s)
	}
}

// Live path: the mission scene carries the CONFIG.DAT levels.
func TestMissionSceneUsesConfigLevels(t *testing.T) {
	t.Parallel()
	eng, _ := uiEngine(t)
	s, w, b := renderLevelsFrom(eng.configDat())
	sc := eng.preview.stage.Scene
	if sc.Shadows.Level != s || sc.Water.Level != w || sc.Water.BumpEMBM != b {
		t.Fatalf("scene %d %d %v, config %d %d %v", sc.Shadows.Level, sc.Water.Level, sc.Water.BumpEMBM, s, w, b)
	}
}

// CONFIG +0x96 drives the sampler mip filter: 0 = point, non-zero = linear.
func TestMipFilterFromConfig(t *testing.T) {
	eng, win := newTestEngine(t, DefaultConfig())
	dev := win.RenderDevice().(*platform.NullRenderDevice)
	eng.configDat().Raw[savecompat.ConfigOffMipFilter] = 0
	eng.applyMipFilter()
	if !dev.MipPoint {
		t.Fatal("+0x96 = 0 must give point mip filtering")
	}
	eng.configDat().Raw[savecompat.ConfigOffMipFilter] = 1
	eng.applyMipFilter()
	if dev.MipPoint {
		t.Fatal("+0x96 = 1 must give linear mip filtering")
	}
}

// Game mode 12 blocks the 2-D players (0x4CF0F0); leaving it unblocks them.
func TestLoadingModeBlocksSounds(t *testing.T) {
	eng, _ := newTestEngine(t, DefaultConfig())
	eng.Modes.Register(ModeScenarioLoad, ModeFuncs{}) // no mission load in this test
	eng.Modes.Register(ModeCredits, ModeFuncs{})
	eng.Audio = newAudioRuntime(platform.NewMixer(platform.NewFakeDevice(), true),
		newSoundRows(resources.SoundRow{SoundCode: "CLICK", WaveFile: "click"}), nil, anyBank{}, nil, rng.New(1), slog.Default())
	eng.Modes.SwitchNow(ModeScenarioLoad)
	if eng.Audio.Sys.PlayCode("CLICK") {
		t.Fatal("a 2-D sound played on the loading screen")
	}
	eng.Modes.SwitchNow(ModeCredits)
	if !eng.Audio.Sys.PlayCode("CLICK") {
		t.Fatal("sounds still blocked after the loading screen")
	}
}

// The strip slot's squad: raw member count byte, mean morale over the hero
// and the valid members (0x6FFB40) [C i36 3.7].
func TestHeroStripSquad(t *testing.T) {
	j := entities.UnitType{Code: "JOAN_OF_ARC", Def: resources.UnitDef{Code: "JOAN_OF_ARC", Raw: map[string]string{"cfilename": "JOAN"}}}
	j.ID = 1
	types := &entities.UnitTypeTable{Types: []entities.UnitType{j}}
	ents := entities.NewWorldEntities()
	hero := stripUnit(1, 1, 80, 4)
	hero.Morale = 90
	joan := ents.Units.Add(hero)
	m1 := ents.Units.Add(entities.Unit{NationID: 1, HP: 10, Morale: 40})
	none := func(int32, entities.UnitType) string { return "" }
	if got := heroStrip(ents, types, joan, none, nil); got[0].Squad != 0 || got[0].Morale != 0 {
		t.Fatalf("no team %+v", got[0])
	}
	ju, _ := ents.Units.Get(joan)
	ju.Sub33 = &[0x58]byte{}
	ju.Sub33[teamOffCount] = 2
	binary.LittleEndian.PutUint16(ju.Sub33[3:], uint16(m1))
	binary.LittleEndian.PutUint16(ju.Sub33[5:], 999) // no such record: counted in the box, not in the mean
	got := heroStrip(ents, types, joan, none, nil)
	if got[0].Squad != 2 || got[0].Morale != (90+40)/2 {
		t.Fatalf("squad %+v", got[0])
	}
}

// The attention pop-up fades in (state 3), then state 4 plays the message
// voice once and latches +0x1D; the arrival time does not depend on the
// frame length beyond the per-threshold carry of the original.
func TestAttentionVoiceOnce(t *testing.T) {
	run := func(dt int) (int, []int) {
		var s attentionStack
		s.push(0, 7)
		var played []int
		voice := func(id int) int {
			if id == 7 {
				return 0x4005
			}
			return 0
		}
		shownAt := -1
		for ms := 0; ms < 3000; ms += dt {
			s.update(dt, voice, func(v int) { played = append(played, v) })
			if shownAt < 0 && s.pops[0].State == attnShown {
				shownAt = ms + dt
			}
		}
		if !s.pops[0].Played {
			t.Fatalf("dt %d: latch not set", dt)
		}
		return shownAt, played
	}
	a, pa := run(2)
	b, pb := run(33)
	if len(pa) != 1 || len(pb) != 1 || pa[0] != 0x4005 || pb[0] != 0x4005 {
		t.Fatalf("voice plays %v %v", pa, pb)
	}
	// 200/0.5 + 230/0.7 + 255/1.3 + 255/1.3 = 1121 ms of fade, then one call;
	// long frames arrive early (a crossed threshold feeds the next field the
	// whole step), by at most one step per threshold.
	if a < 1100 || a > 1200 || b < 1000 || b > 1200 || b-a > 5*33 || a-b > 5*33 {
		t.Fatalf("state 4 at %d ms (2 ms frames) vs %d ms (33 ms frames)", a, b)
	}
	// A pop-up dismissed during the fade never reaches an update in state 4.
	var s attentionStack
	s.push(0, 7)
	s.update(33, func(int) int { return 9 }, func(int) { t.Fatal("played") })
	s.dismiss()
	s.update(33, func(int) int { return 9 }, func(int) { t.Fatal("played after dismiss") })
}

// 0x4CF0F0 by id: up to 0x4000 a SOUND row, 0 nothing.
func TestPlaySoundIDRow(t *testing.T) {
	dev := platform.NewFakeDevice()
	a := newAudioRuntime(platform.NewMixer(dev, true),
		newSoundRows(resources.SoundRow{SoundCode: "ATT", WaveFile: "att"}), nil, anyBank{}, nil, rng.New(1), slog.Default())
	a.playSoundID(0)
	if len(dev.Starts) != 0 {
		t.Fatal("id 0 played")
	}
	a.playSoundID(1)
	if len(dev.Starts) != 1 {
		t.Fatalf("row 1 not played: %d starts", len(dev.Starts))
	}
}

// Live path: a script attention message posts a pop-up with its id, and the
// voice stored by set_attention_call_message_voice is latched in state 4.
func TestAttentionVoiceLive(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps := eng.preview.play
	ws := ps.mp.script.State()
	ws.NextMsg++
	id := ws.NextMsg
	ws.Attention = append(ws.Attention, gscript.AttentionMsg{ID: id, Text: "test", Until: ps.mp.script.Clock() + 60000})
	if ws.Misc.AttentionVoice == nil {
		ws.Misc.AttentionVoice = map[int]int{}
	}
	ws.Misc.AttentionVoice[id] = 1
	frames(eng, win, 60, 33*time.Millisecond)
	var p *attnPopup
	for _, q := range ps.attn.pops {
		if q.ID == id {
			p = q
		}
	}
	if p == nil {
		t.Fatal("script message posted no pop-up")
	}
	if p.State != attnShown || !p.Played {
		t.Fatalf("pop-up state %d latch %v", p.State, p.Played)
	}
}
