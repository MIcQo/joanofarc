package engine

import (
	"log/slog"
	"sort"
	"strings"
	"testing"

	"joanofarc/internal/animation"
	"joanofarc/internal/engine/rng"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/world"
)

// soundRows is a SOUND table with STDSet's sorted-id and variant semantics.
type soundRows struct{ rows []resources.SoundRow }

func newSoundRows(rows ...resources.SoundRow) *soundRows {
	sort.SliceStable(rows, func(i, j int) bool { return strings.ToLower(rows[i].SoundCode) < strings.ToLower(rows[j].SoundCode) })
	for i := range rows {
		rows[i].ID = i + 1
		rows[i].Gain, rows[i].MinDist, rows[i].MaxDist, rows[i].Rolloff = 1, 100, 5000, 1
		if rows[i].WFRandMax < 1 {
			rows[i].WFRandMax = 1
		}
	}
	return &soundRows{rows}
}

func (s *soundRows) SoundByID(id int) (resources.SoundRow, bool) {
	if id < 1 || id > len(s.rows) {
		return resources.SoundRow{}, false
	}
	return s.rows[id-1], true
}

func (s *soundRows) SoundByCode(code string) (resources.SoundRow, bool) {
	for _, r := range s.rows {
		if strings.EqualFold(r.SoundCode, code) {
			return r, true
		}
	}
	return resources.SoundRow{}, false
}

func (s *soundRows) SoundVariant(id int, unit int16) (resources.SoundRow, bool) {
	base, ok := s.SoundByID(id)
	if !ok {
		return resources.SoundRow{}, false
	}
	if base.WFRandMax > 1 {
		id += int(unit) % base.WFRandMax
	}
	return s.SoundByID(id)
}

type anyBank struct{}

func (anyBank) Decode(string) (*resources.PCM, error) {
	return &resources.PCM{SampleRate: 22050, Channels: 1, BitsPerSample: 16, Samples: []int16{1, 2}}, nil
}

func combatAudioRig(t *testing.T) (*combatSim, *cunit, *cunit, *AudioRuntime, *platform.FakeDevice, *soundRows) {
	t.Helper()
	cb, a, v := synthetic(t)
	tab := newSoundRows(
		resources.SoundRow{SoundCode: "HIT_L", WaveFile: "hitl", WFRandMax: 4},
		resources.SoundRow{SoundCode: "HIT_L2", WaveFile: "hitl2"},
		resources.SoundRow{SoundCode: "HIT_L3", WaveFile: "hitl3"},
		resources.SoundRow{SoundCode: "HIT_L4", WaveFile: "hitl4"},
		resources.SoundRow{SoundCode: "A", WaveFile: "a"},
		resources.SoundRow{SoundCode: "DEFEND_R", WaveFile: "defendr"},
		resources.SoundRow{SoundCode: "ARROW", WaveFile: "arrow"},
	)
	dev := platform.NewFakeDevice()
	rt := newAudioRuntime(platform.NewMixer(dev, true), tab, nil, anyBank{}, nil, rng.New(1), slog.Default())
	cb.ps.audio = rt
	row := func(move, snd string) *animation.Action {
		return &animation.Action{Row: resources.ActionRow{Movement: move, Sound1: snd}, HasClip: true, Library: &animation.Library{}}
	}
	actions := &animation.ActionSet{Actions: []*animation.Action{
		row("ATTACKED", "HIT_L"), row("BATTKED", "HIT_L"), row("LATTKED", "HIT_L"), row("RATTKED", "HIT_L"),
		row("GUARDR", "DEFEND_R"),
	}}
	v.char = &animation.Character{Actions: actions}
	return cb, a, v, rt, dev, tab
}

// A melee hit that flinches its victim starts the victim's ATTACKED row, whose
// SOUND column HIT_L plays the variant recno % WF_RANDMAX at the victim's
// position (0x50DB80 via the action start).
func TestCombatHitPlaysSoundCodeVariantAtVictim(t *testing.T) {
	cb, a, v, rt, dev, tab := combatAudioRig(t)
	rt.Sys.Mixer().SetListener([3]float32{0, 0, 0}, [3]float32{1, 0, 0}, [3]float32{0, 0, 1})
	hs := swingHS(0, 100)
	a.sw, a.action = &swing{action: 0x1C, hit: hs, dmg: 2, done: map[int]bool{}}, 0x1C
	hitPos := cb.pos(v) // the event is posted before the knock-back moves the victim
	cb.tick(33)
	if cb.Hits != 1 || v.hp >= 50 || v.action == 0 {
		t.Fatalf("no flinching hit: hits=%d hp=%d action=%#x", cb.Hits, v.hp, v.action)
	}
	rt.Advance(1)
	base, _ := tab.SoundByCode("HIT_L")
	want, _ := tab.SoundByID(base.ID + v.rec%base.WFRandMax)
	if len(dev.Starts) != 1 {
		t.Fatalf("hit produced %d sounds, want 1", len(dev.Starts))
	}
	slot := rt.Sys.Mixer().Slot(1)
	if slot.SoundID != want.ID {
		t.Fatalf("hit played row %d, want %s (%d) for recno %d", slot.SoundID, want.SoundCode, want.ID, v.rec)
	}
	if got := dev.Starts[0].Params.Pos; got != hitPos {
		t.Fatalf("hit sound at %v, want the victim at %v", got, hitPos)
	}
	if sp := dev.Starts[0].Params; sp.RefDist != want.MinDist || sp.MaxDist != want.MaxDist || sp.Rolloff != 1 {
		t.Fatalf("distance params %+v", sp)
	}
}

func TestCombatBlockPlaysGuardRowAndArrowLaunchesPositionalSound(t *testing.T) {
	cb, a, v, rt, dev, tab := combatAudioRig(t)
	v.action = 0x2B // guarding, facing the attacker
	hs := swingHS(0, 100)
	a.sw, a.action = &swing{action: 0x1C, hit: hs, dmg: 2, done: map[int]bool{}}, 0x1C
	cb.tick(33)
	if cb.Blocks != 1 || cb.Hits != 0 {
		t.Fatalf("blocks=%d hits=%d", cb.Blocks, cb.Hits)
	}
	rt.Advance(1)
	def, _ := tab.SoundByCode("DEFEND_R")
	if len(dev.Starts) != 1 || rt.Sys.Mixer().Slot(1).SoundID != def.ID {
		t.Fatalf("block starts = %d, slot %+v, want DEFEND_R (%d)", len(dev.Starts), rt.Sys.Mixer().Slot(1), def.ID)
	}

	cb.arw = resources.ProjectileParams{TL: 30000, M: 0.1, FC: 15, GL: 1, ZE: 20}
	a.ranged = 100
	if !cb.shoot(a.rec, v.rec) {
		t.Fatal("shoot refused")
	}
	arrow, _ := tab.SoundByCode("ARROW")
	if len(dev.Starts) != 2 || rt.Sys.Mixer().Slot(2).SoundID != arrow.ID {
		t.Fatalf("arrow launch did not play ARROW immediately: %d starts", len(dev.Starts))
	}
}

func TestSilentRuntimeIsNilSafe(t *testing.T) {
	cb, a, v := synthetic(t) // ps.audio == nil: headless and captures stay silent
	a.sw, a.action = &swing{action: 0x1C, hit: swingHS(0, 100), dmg: 2, done: map[int]bool{}}, 0x1C
	cb.tick(33)
	cb.blockReact(v)
	var rt *AudioRuntime
	rt.Advance(10)
	rt.actionSounds(1, [3]float32{}, nil, false)
	rt.playCodeAt("ARROW", [3]float32{})
}

func TestAudioOptionsComeFromConfigAccessors(t *testing.T) {
	if d := defaultAudioOptions(); d.Music != 77 || d.Env != 39 || d.SFX != 100 || !d.Sound3D {
		t.Fatalf("defaults %+v", d)
	}
	// CONFIG +0x3A/+0x3C/+0x41/+0x43 via the savecompat accessors.
	if got := audioOptionsFrom(savecompat.DefaultConfig(0)); got != defaultAudioOptions() {
		t.Fatalf("DefaultConfig audio options %+v", got)
	}
	c := savecompat.DefaultConfig(0)
	c.Raw[savecompat.ConfigOffMusicVol] = 10
	c.Raw[savecompat.ConfigOffEnvVol] = 20
	c.Raw[savecompat.ConfigOffSoundVol] = 30
	c.Raw[savecompat.ConfigOffSound3D] = 0
	if got := audioOptionsFrom(c); got != (audioOptions{Music: 10, Env: 20, SFX: 30}) {
		t.Fatalf("options %+v", got)
	}
}

func TestTerrainTextureAtAndPlaceAudio(t *testing.T) {
	g := &resources.GRI{W: 2, H: 2, Textures: [][2]string{{"dirt", ""}, {"Grass_01", ""}}}
	for i := range g.Planes {
		g.Planes[i] = make([]byte, 9)
	}
	// Plane 11 is 1-based: 2 = Textures[1], 1 = Textures[0], 0 = none.
	g.Planes[11][g.Index(1, 0)] = 2
	g.Planes[11][g.Index(0, 1)] = 1
	if got := terrainTextureAt(g, 70, 10); got != "Grass_01" {
		t.Fatalf("texture %q", got)
	}
	if got := terrainTextureAt(g, 10, 70); got != "dirt" {
		t.Fatalf("index 1 texture %q, want dirt", got)
	}
	if got := terrainTextureAt(g, 10, 10); got != "" {
		t.Fatalf("index 0 texture %q, want none", got)
	}
	if terrainTextureAt(g, 500, 10) != "" || terrainTextureAt(nil, 0, 0) != "" {
		t.Fatal("out of range must be empty")
	}
}

func TestHeroPlaceAudioUsesTerritories(t *testing.T) {
	w := &world.World{Territories: []resources.TerritoryDef{
		{Name: "A", Scale: "paris", Areas: []resources.TerritoryArea{{Type: "circle", Center: [2]float32{100, 100}, Radius: 50}}},
		{Name: "B", Scale: "castle", Areas: []resources.TerritoryArea{{Type: "rectangle", Points: [][2]float32{{500, 500}, {600, 600}}}}},
	}}
	ps := &playSession{mp: &missionPreview{world: w}}
	check := func(x, y float32, wantChurch, wantCity bool) {
		t.Helper()
		ps.pos = [3]float32{x, y, 0}
		if c, ct := ps.heroPlaceAudio(); c != wantChurch || ct != wantCity {
			t.Fatalf("(%v,%v): church=%v city=%v", x, y, c, ct)
		}
	}
	check(110, 90, true, true)
	check(550, 550, false, true)
	check(300, 300, false, false)
}

// 0x4E4BB0 l.14-35: recno counts down and every containing territory
// overwrites unit+8, so the lowest containing recno wins; the circle test is
// strict (d^2 < r^2).
func TestHeroPlaceLowestRecnoStrictCircle(t *testing.T) {
	w := &world.World{Territories: []resources.TerritoryDef{
		{Name: "A", Scale: "paris", Areas: []resources.TerritoryArea{{Type: "circle", Center: [2]float32{100, 100}, Radius: 50}}},
		{Name: "B", Scale: "castle", Areas: []resources.TerritoryArea{{Type: "rectangle", Points: [][2]float32{{0, 0}, {600, 600}}}}},
	}}
	ps := &playSession{mp: &missionPreview{world: w}}
	ps.pos = [3]float32{110, 90, 0}
	if c, _ := ps.heroPlaceAudio(); !c {
		t.Fatal("lowest recno (A, church) must win over B")
	}
	ps.pos = [3]float32{150, 100, 0} // on A's rim: outside, B holds
	if c, ct := ps.heroPlaceAudio(); c || !ct {
		t.Fatalf("rim point: church=%v city=%v", c, ct)
	}
}

// 0x5094D0 as the RTS fog gate reads it: nation 0 and dead units (other
// than the main character) are not hostile.
func TestFogHostileDeadAndNationZero(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 2, false)
	hero := ps.heroNation()
	foe := int16(1)
	if hero == 1 {
		foe = 2
	}
	if !ps.nationsHostile(foe, hero) {
		t.Skip("nations not hostile")
	}
	var cu *cunit
	for _, rec := range ps.cb.order {
		if u := ps.cb.units[rec]; u != nil && !u.hero && ps.cb.alive(u) {
			cu = u
			break
		}
	}
	if cu == nil {
		t.Skip("no unit")
	}
	if !ps.fogHostile(cu.rec, foe) {
		t.Fatal("living foe not hostile")
	}
	if ps.fogHostile(cu.rec, 0) {
		t.Fatal("nation 0 hostile")
	}
	cu.hp = 0
	if ps.fogHostile(cu.rec, foe) {
		t.Fatal("dead foe hostile")
	}
}
