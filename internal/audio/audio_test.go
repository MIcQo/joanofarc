package audio

import (
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"testing"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// fakeTable mimics STDSet's SOUND accessors over rows sorted by code.
type fakeTable struct{ rows []resources.SoundRow }

func newFakeTable(rows ...resources.SoundRow) *fakeTable {
	sort.SliceStable(rows, func(i, j int) bool {
		return strings.ToLower(rows[i].SoundCode) < strings.ToLower(rows[j].SoundCode)
	})
	for i := range rows {
		rows[i].ID = i + 1
		if rows[i].WFRandMax < 1 {
			rows[i].WFRandMax = 1
		}
		if rows[i].Gain == 0 {
			rows[i].Gain = 1
		}
		if rows[i].MinDist == 0 {
			rows[i].MinDist = 100
		}
		if rows[i].MaxDist == 0 {
			rows[i].MaxDist = 1500
		}
		if rows[i].Rolloff == 0 {
			rows[i].Rolloff = 1
		}
	}
	return &fakeTable{rows}
}

func (t *fakeTable) SoundByID(id int) (resources.SoundRow, bool) {
	if id < 1 || id > len(t.rows) {
		return resources.SoundRow{}, false
	}
	return t.rows[id-1], true
}

func (t *fakeTable) SoundByCode(code string) (resources.SoundRow, bool) {
	for _, r := range t.rows {
		if strings.EqualFold(r.SoundCode, code) {
			return r, true
		}
	}
	return resources.SoundRow{}, false
}

func (t *fakeTable) SoundVariant(id int, unit int16) (resources.SoundRow, bool) {
	base, ok := t.SoundByID(id)
	if !ok {
		return resources.SoundRow{}, false
	}
	if base.WFRandMax > 1 {
		id += int(unit) % base.WFRandMax
	}
	return t.SoundByID(id)
}

type fakeBank struct{ decoded []string }

func (b *fakeBank) Decode(key string) (*resources.PCM, error) {
	b.decoded = append(b.decoded, key)
	return &resources.PCM{SampleRate: 22050, Channels: 1, BitsPerSample: 16, Samples: []int16{1, 2, 3, 4}}, nil
}

func row(code string, mod func(*resources.SoundRow)) resources.SoundRow {
	r := resources.SoundRow{SoundCode: code, WaveFile: strings.ToLower(code) + "_wav"}
	if mod != nil {
		mod(&r)
	}
	return r
}

type rig struct {
	sys  *System
	mix  *platform.Mixer
	dev  *platform.FakeDevice
	bank *fakeBank
	tab  *fakeTable
}

func newRig(rows ...resources.SoundRow) *rig {
	dev := platform.NewFakeDevice()
	mix := platform.NewMixer(dev, true)
	tab := newFakeTable(rows...)
	bank := &fakeBank{}
	sys := New(Config{Mixer: mix, Table: tab, Bank: bank, Log: slog.Default()})
	return &rig{sys, mix, dev, bank, tab}
}

func (r *rig) played() []int {
	var ids []int
	for _, s := range r.dev.Starts {
		ids = append(ids, r.mix.Slot(s.Src+1).SoundID)
	}
	return ids
}

func TestVariantSelectionByUnitId(t *testing.T) {
	r := newRig(
		row("HIT_L", func(x *resources.SoundRow) { x.WFRandMax = 4 }),
		row("HIT_L2", nil), row("HIT_L3", nil), row("HIT_L4", nil),
		row("ZZZ", nil))
	base, _ := r.tab.SoundByCode("HIT_L")
	for unit := int16(0); unit < 8; unit++ {
		rr := newRig(
			row("HIT_L", func(x *resources.SoundRow) { x.WFRandMax = 4 }),
			row("HIT_L2", nil), row("HIT_L3", nil), row("HIT_L4", nil))
		rr.sys.PostActionSound(ActionSound{Unit: unit, Code: "HIT_L", DelayMs: 0})
		rr.sys.Advance(1)
		want := base.ID + int(unit)%4
		if got := rr.mix.Slot(1).SoundID; got != want {
			t.Fatalf("unit %d played row %d, want %d", unit, got, want)
		}
	}
}

func TestPlayByCodeNeverAppliesVariantOffset(t *testing.T) {
	r := newRig(row("HIT_L", func(x *resources.SoundRow) { x.WFRandMax = 4 }), row("HIT_L2", nil))
	if !r.sys.PlayCode("HIT_L") {
		t.Fatal("PlayCode failed")
	}
	if got := r.mix.Slot(1).SoundID; got != 1 {
		t.Fatalf("code play used row %d, want the base row 1", got)
	}
}

func TestMainCharRowsOnlyPlayForTheHero(t *testing.T) {
	r := newRig(row("JOV", func(x *resources.SoundRow) { x.MainChar = 1 }))
	r.sys.SetMainChar(5)
	r.sys.PostActionSound(ActionSound{Unit: 6, Code: "JOV"})
	r.sys.Advance(1)
	if len(r.dev.Starts) != 0 {
		t.Fatal("MAIN_CHAR row played for another unit")
	}
	r.sys.PostActionSound(ActionSound{Unit: 5, Code: "JOV"})
	r.sys.Advance(1)
	if len(r.dev.Starts) != 1 {
		t.Fatal("MAIN_CHAR row did not play for the hero")
	}
}

func TestDelayedPostFiresOnGameClock(t *testing.T) {
	r := newRig(row("AAA", nil))
	r.sys.PostActionSound(ActionSound{Unit: 1, Code: "AAA", DelayMs: 100})
	r.sys.Advance(99)
	if len(r.dev.Starts) != 0 || r.sys.Pending() != 1 {
		t.Fatal("event fired before its time")
	}
	r.sys.Advance(1)
	if len(r.dev.Starts) != 1 || r.sys.Pending() != 0 {
		t.Fatalf("starts=%d pending=%d, want the event consumed at t=100", len(r.dev.Starts), r.sys.Pending())
	}
}

func TestEventsDrainInDueOrder(t *testing.T) {
	r := newRig(row("A1", nil), row("B1", nil), row("C1", nil))
	r.sys.PostActionSound(ActionSound{Unit: 1, Code: "C1", DelayMs: 30, Pos: [3]float32{3, 0, 0}})
	r.sys.PostActionSound(ActionSound{Unit: 1, Code: "A1", DelayMs: 10, Pos: [3]float32{1, 0, 0}})
	r.sys.PostActionSound(ActionSound{Unit: 1, Code: "B1", DelayMs: 10, Pos: [3]float32{2, 0, 0}})
	r.sys.Advance(50)
	got := r.played()
	want := []int{1, 2, 3} // A1, B1 (same due, post order), C1
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("play order %v, want %v", got, want)
	}
}

func TestDuplicatePositionIsSkippedAndCullByMaxDist(t *testing.T) {
	r := newRig(row("AAA", func(x *resources.SoundRow) { x.MaxDist = 500 }))
	r.mix.SetListener([3]float32{0, 0, 0}, [3]float32{1, 0, 0}, [3]float32{0, 0, 1})
	at := [3]float32{100, 0, 0}
	r.sys.PostActionSound(ActionSound{Unit: 1, Code: "AAA", Pos: at})
	// Action sounds (expiry != 0) skip the duplicate test (0x4C0680, entry+0x2A).
	r.sys.PostActionSound(ActionSound{Unit: 2, Code: "AAA", Pos: at})
	r.sys.PostActionSound(ActionSound{Unit: 3, Code: "AAA", Pos: [3]float32{900, 0, 0}}) // out of radius
	r.sys.Advance(1)
	if len(r.dev.Starts) != 2 {
		t.Fatalf("starts = %d, want 2 (out-of-radius dropped, same-position action sound kept)", len(r.dev.Starts))
	}
	// A persistent stage trigger at an occupied position is the duplicate case.
	r.sys.AddTrigger("AAA", at, 0)
	r.sys.Advance(1)
	if len(r.dev.Starts) != 2 {
		t.Fatalf("starts = %d, want the trigger duplicate dropped", len(r.dev.Starts))
	}
}

func TestPositionalPathStealsButCodePlaysFailWhenFull(t *testing.T) {
	r := newRig(row("AAA", nil))
	r.mix.SetListener([3]float32{0, 0, 0}, [3]float32{1, 0, 0}, [3]float32{0, 0, 1})
	for i := 0; i < platform.SFXSlots; i++ {
		r.sys.PostActionSound(ActionSound{Unit: 1, Code: "AAA", Pos: [3]float32{float32(10 * (i + 1)), 0, 0}})
	}
	r.sys.Advance(1)
	if r.mix.FreeSlot() != 0 {
		t.Fatal("pool not full")
	}
	if r.sys.PlayCode("AAA") || r.sys.PlayCodeAt("AAA", [3]float32{1, 1, 1}) {
		t.Fatal("non-positional plays must fail when full")
	}
	r.sys.PostActionSound(ActionSound{Unit: 1, Code: "AAA", Pos: [3]float32{5, 0, 0}})
	r.sys.Advance(1)
	if got := r.mix.Slot(12).Pos[0]; got != 5 {
		t.Fatalf("queued event did not steal the farthest slot (12): %v", got)
	}
}

func TestFootstepNamesAndCooldown(t *testing.T) {
	foot := func(x *resources.SoundRow) { x.SoundTime = 800 }
	r := newRig(
		row("TS_JOAN_GRASS", foot), row("TS_JOAN_GROUND", foot), row("TS_JOAN_SNOW", foot),
		row("TS_JOAN_WATER", func(x *resources.SoundRow) { x.SoundTime = 400 }), row("TS_JOAN_WET", foot))
	r.sys.SetMainChar(7)
	cases := []struct {
		env  FootstepEnv
		want string
	}{
		{FootstepEnv{Terrain: "Grass_01"}, "TS_JOAN_GRASS"},
		{FootstepEnv{Terrain: "dirt"}, "TS_JOAN_GROUND"},
		{FootstepEnv{Terrain: "snow_a"}, "TS_JOAN_SNOW"},
		{FootstepEnv{Terrain: "grass", Raining: true}, "TS_JOAN_WET"},
		{FootstepEnv{Terrain: "grass", Raining: true, Water: true}, "TS_JOAN_WATER"},
	}
	for i, c := range cases {
		rr := newRig(r.tab.rows...)
		rr.sys.SetMainChar(7)
		rr.sys.Advance(10000)
		rr.sys.PostActionSound(ActionSound{Unit: 7, Code: "TS_JOAN", DelayMs: -1, Env: c.env, Pos: [3]float32{1, 2, 3}})
		rr.sys.Advance(1)
		want, _ := rr.tab.SoundByCode(c.want)
		if got := rr.mix.Slot(1).SoundID; got != want.ID {
			t.Fatalf("case %d: played %d, want %s (%d)", i, got, c.want, want.ID)
		}
	}

	// Cooldown: SOUNDTIME must be < now - stamp (no variant, hero only).
	r = newRig(r.tab.rows...)
	r.sys.SetMainChar(7)
	r.sys.Advance(10000)
	step := func() int {
		n := len(r.dev.Starts)
		r.sys.PostActionSound(ActionSound{Unit: 7, Code: "TS_JOAN", DelayMs: -1, Pos: [3]float32{float32(n), 0, 0}})
		r.sys.Advance(0)
		return len(r.dev.Starts) - n
	}
	if step() != 1 {
		t.Fatal("first footstep suppressed")
	}
	r.sys.Advance(800) // exactly SOUNDTIME: still suppressed (needs <)
	if step() != 0 {
		t.Fatal("footstep inside the cooldown played")
	}
	r.sys.Advance(1)
	if step() != 1 {
		t.Fatal("footstep after the cooldown suppressed")
	}
	// Other units never footstep.
	r.sys.Advance(5000)
	r.sys.PostActionSound(ActionSound{Unit: 8, Code: "TS_JOAN", DelayMs: -1})
	r.sys.Advance(0)
	if len(r.dev.Starts) != 2 {
		t.Fatal("non-hero unit produced a footstep")
	}
	// Water and land cooldowns are separate stamps.
	r.sys.PostActionSound(ActionSound{Unit: 7, Code: "TS_JOAN", DelayMs: -1, Env: FootstepEnv{Water: true}, Pos: [3]float32{9, 9, 9}})
	r.sys.Advance(0)
	if len(r.dev.Starts) != 3 {
		t.Fatal("water footstep suppressed by the land stamp")
	}
}

func TestTriggersRetryEveryStepUntilDuplicate(t *testing.T) {
	r := newRig(row("WATER_F", func(x *resources.SoundRow) { x.LoopFlag = 1 }))
	r.mix.SetListener([3]float32{0, 0, 0}, [3]float32{1, 0, 0}, [3]float32{0, 0, 1})
	if !r.sys.AddTrigger("WATER_F", [3]float32{3868, 10147, -462}, 2000) || r.sys.AddTrigger("NOPE", [3]float32{}, 0) {
		t.Fatal("AddTrigger code lookup")
	}
	r.sys.Advance(1) // listener is ~10 km away: culled by the trigger radius
	if len(r.dev.Starts) != 0 {
		t.Fatal("trigger audible outside its radius")
	}
	r.mix.SetListener([3]float32{3868, 9000, -462}, [3]float32{1, 0, 0}, [3]float32{0, 0, 1})
	r.sys.Advance(1)
	r.sys.Advance(1) // running emitter: duplicate position test keeps one source
	if len(r.dev.Starts) != 1 || !r.dev.Starts[0].Params.Loop {
		t.Fatalf("starts = %d, want one looping source", len(r.dev.Starts))
	}
	r.dev.Finish(0)
	r.sys.Advance(1) // ended source is reaped; the persistent trigger restarts it
	if len(r.dev.Starts) != 2 {
		t.Fatalf("starts = %d, want a restart after the source ended", len(r.dev.Starts))
	}
	r.sys.ClearTriggers()
	r.dev.Finish(0)
	r.dev.Finish(1)
	r.sys.Advance(1)
	if len(r.dev.Starts) != 2 || r.sys.Pending() != 0 {
		t.Fatal("cleared triggers kept playing")
	}
}

func TestClipsAreDecodedOncePerWaveFileWithUpperCaseKey(t *testing.T) {
	r := newRig(row("AAA", nil))
	r.sys.PlayCode("AAA")
	r.sys.PlayCode("AAA")
	if len(r.bank.decoded) != 1 || r.bank.decoded[0] != "AAA_WAV" {
		t.Fatalf("decoded %v, want one upper-cased bank key", r.bank.decoded)
	}
}

func TestSettingsReachTheMixer(t *testing.T) {
	r := newRig(row("AAA", nil))
	r.sys.SetOptions(10, 20, 30)
	if m, e, s := r.mix.Volumes(); m != 10 || e != 20 || s != 30 {
		t.Fatalf("volumes %d %d %d", m, e, s)
	}
	r.sys.PlayCode("AAA")
	r.sys.SetFocus(false)
	if r.dev.Gains[0] != 0 {
		t.Fatal("focus loss did not silence the slot")
	}
	r.sys.SetFocus(true)
	if r.dev.Gains[0] == 0 {
		t.Fatal("focus gain did not restore the slot")
	}
}

func TestLoadingBlocksTwoDPlays(t *testing.T) {
	r := newRig(row("AAA", nil))
	r.sys.SetLoading(true)
	if r.sys.PlayCode("AAA") {
		t.Fatal("0x4CF0F0 must fail in game mode 12")
	}
}

func TestVoicePlaysTwoDAndStops(t *testing.T) {
	r := newRig(row("AAA", nil))
	r.mix.SetListener([3]float32{4, 5, 6}, [3]float32{1, 0, 0}, [3]float32{0, 0, 1})
	pcm := &resources.PCM{SampleRate: 11025, Channels: 2, Samples: []int16{1, 1}}
	vrow := resources.SoundRow{ID: 0x4001, Gain: 1, MinDist: 10000, MaxDist: 15000, Rolloff: 1, WFRandMax: 1}
	v, ok := r.sys.PlayVoice(0x4001, pcm, vrow)
	if !ok || !r.sys.VoicePlaying(v) {
		t.Fatal("voice not playing")
	}
	if got := r.dev.Starts[0].Params; got.Pos != [3]float32{4, 5, 6} || got.MaxDist != 15000 || got.Loop {
		t.Fatalf("voice params %+v", got)
	}
	r.sys.StopVoice(v)
	if r.sys.VoicePlaying(v) {
		t.Fatal("voice still playing after stop")
	}
}

func TestFootstepSuffixOrder(t *testing.T) {
	cases := map[FootstepEnv]string{
		{Water: true, Raining: true, Terrain: "grass"}: "WATER",
		{Raining: true, Terrain: "snow"}:               "WET",
		{Terrain: "TerrainGRASS2"}:                     "GRASS",
		{Terrain: "snow"}:                              "SNOW",
		{}:                                             "GROUND",
	}
	for env, want := range cases {
		if got := env.Suffix(); got != want {
			t.Fatalf("%+v -> %s, want %s", env, got, want)
		}
	}
}

func TestRangedActionGate(t *testing.T) {
	r := newRig(row("BOW_SHOT", nil))
	r.sys.PostActionSound(ActionSound{Unit: 7, Code: "BOW_SHOT", Gated: true, Pass: RangedBodyGate("Longbow")})
	r.sys.Advance(1)
	if len(r.dev.Starts) != 0 {
		t.Fatal("gated ranged column played")
	}
	r.sys.PostActionSound(ActionSound{Unit: 7, Code: "BOW_SHOT", Gated: true, Pass: RangedBodyGate("crossbow")})
	r.sys.Advance(1)
	if len(r.dev.Starts) != 1 {
		t.Fatal("CROSSBOW shooter must pass the body-kind gate")
	}
}

// CONFIG +0x40 == 0: every SFX play call is refused (0x59EBD0, 0x59E400, 0x59E460).
func TestSFXMasterSwitchRefusesPlays(t *testing.T) {
	r := newRig(row("HIT_L", nil))
	r.sys.SetSFXEnabled(false)
	if r.sys.PlayCode("HIT_L") || r.sys.PlayCodeAt("HIT_L", [3]float32{}) {
		t.Fatal("sfx off: 2D and positional plays fail")
	}
	r.sys.PostActionSound(ActionSound{Code: "HIT_L"})
	r.sys.Advance(5)
	if len(r.dev.Starts) != 0 {
		t.Fatalf("sfx off: %d sources started", len(r.dev.Starts))
	}
	r.sys.SetSFXEnabled(true)
	if !r.sys.PlayCode("HIT_L") {
		t.Fatal("sfx on again")
	}
}

// Footsteps post event radius 0, so a hero footstep beyond the row's MAX_DIST
// from the listener is not range-culled (0x50DB80 id -99 path, i72 Q8a).
func TestFootstepNeverRangeCulled(t *testing.T) {
	r := newRig(row("TS_JOAN_GROUND", func(x *resources.SoundRow) { x.SoundTime = 10; x.MaxDist = 100 }))
	r.mix.SetListener([3]float32{0, 0, 0}, [3]float32{1, 0, 0}, [3]float32{0, 0, 1})
	r.sys.SetMainChar(7)
	r.sys.Advance(10000)
	r.sys.PostActionSound(ActionSound{Unit: 7, Code: "TS_JOAN", DelayMs: -1, Env: FootstepEnv{Terrain: "dirt"}, Pos: [3]float32{50000, 0, 0}})
	r.sys.Advance(1)
	if len(r.dev.Starts) != 1 {
		t.Fatalf("far footstep culled: starts %d", len(r.dev.Starts))
	}
}

// 0x494810 and 0x4950A0 both refuse playback while game mode == 12 (loading).
func TestPlayCodeAtRefusedWhileLoading(t *testing.T) {
	r := newRig(row("PICKUP", nil))
	r.sys.SetLoading(true)
	if r.sys.PlayCodeAt("PICKUP", [3]float32{10, 20, 0}) {
		t.Fatal("PlayCodeAt must fail in loading mode (0x494810/0x4950A0)")
	}
	r.sys.SetLoading(false)
	if !r.sys.PlayCodeAt("PICKUP", [3]float32{10, 20, 0}) {
		t.Fatal("PlayCodeAt should play once loading ends")
	}
}
