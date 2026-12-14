package engine

import (
	"math"
	"strings"
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
)

// A flash started by the draw step restores its gamma when the world pauses
// (0x4D48F0 -> 0x68C6C0), and the flash gamma reaches the scene ramp only
// with the config switch on.
func testLightningPauseRestoresGamma(t *testing.T, ps *playSession) {
	lt := ps.lightning
	if lt == nil {
		t.Skip("no lightning state")
	}
	wo := ps.pv.objs
	cfgG := lt.cfgGamma
	lt.flashGamma = true
	lt.l.P.Gamma = 2
	lt.l.P.Flash = 1000
	lt.l.P.Life = 2000
	now := uint32(ps.mm.clock)
	lt.l.Burst(now, 1, lightningCamera(ps.pv.pose), ps.cb.rng)
	lt.Visible = lt.l.Draw(now, lt.Visible[:0])
	if !lt.l.Flashing() {
		t.Fatal("bolt not flashing")
	}
	if g := lt.sceneRamp().Gamma; g != 2 {
		t.Fatalf("flash gamma %v with the switch on, want 2", g)
	}
	ps.pv.syncWeather()
	if ps.pv.weather != rendering.WeatherLightning {
		t.Fatalf("weather %v while flashing", ps.pv.weather)
	}
	wo.e.SetPaused(true)
	wo.lightningPlanes(nil)
	if lt.l.Flashing() || len(lt.l.Bolts) != 0 {
		t.Fatal("flashing bolt kept through the pause")
	}
	if g := ps.pv.stage.Scene.Ramp.Gamma; math.Abs(float64(g-rendering.ClampGamma(cfgG))) > 1e-6 {
		t.Fatalf("paused ramp gamma %v, want CONFIG %v", g, cfgG)
	}
	wo.e.SetPaused(false)
}

func TestLightningFlashGammaOffByDefault(t *testing.T) {
	lt := newLightningRT(&resources.GameplayConfig{}, 0, 1, 0.85)
	lt.l.Gamma = 2 // a flash swapped the gamma
	if g := lt.sceneRamp().Gamma; g != 0.85 {
		t.Fatalf("flash gamma applied with the switch off: %v", g)
	}
	var cfg Config
	if err := ParseTOML([]byte("[video]\nlightning_flash_gamma = true\n"), &cfg); err != nil || !cfg.Video.LightningFlashGamma {
		t.Fatalf("config switch not parsed: %v %+v", err, cfg.Video)
	}
	if DefaultConfig().Video.LightningFlashGamma {
		t.Fatal("switch must default off")
	}
}

// The model particles of Joan_Egy_Atk01 find their textures in
// texture\particle.
func testModelParticleTextures(t *testing.T, ps *playSession) {
	wo := ps.pv.objs
	var sys *resources.ParticleSystem
	for k, v := range wo.fx.raw {
		if strings.EqualFold(k, "Joan_Egy_Atk01") {
			sys = v
		}
	}
	if sys == nil {
		t.Fatal("Joan_Egy_Atk01 not in the particle scripts")
	}
	found := false
	for _, q := range sys.Sequences {
		if q.IsSmo == 0 || q.Model == "" {
			continue
		}
		m := wo.modelTex(q.Model+".SMO", "model", "texture/particle")
		if m == nil || m.rigid == nil {
			t.Fatalf("model %s not loaded", q.Model)
		}
		for _, p := range m.planes("p", mgl32.Ident4()) {
			if p.Tex0 != 0 {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("no model particle plane has a texture")
	}
}

// A launched arrow gives one plane that follows the projectile; the 2 ms and
// 33 ms steps agree on the position at equal simulated time.
func testShotPlanesFollowProjectile(t *testing.T, ps *playSession) {
	cb := ps.cb
	hero := cb.get(int(ps.recno))
	n0 := len(cb.shots)
	spawnEquipment(cb.equipment(hero), cb.items, map[string]string{"srangeweaponid": "ARROW"}) // the profile's equipped arrows
	cb.launchArrow(hero, [3]float32{0, 0, 0})
	sh := cb.shots[len(cb.shots)-1]
	if len(cb.shots) != n0+1 || sh.model != "arrow01_hold.smo" {
		t.Fatalf("arrow model %q, shots %d", sh.model, len(cb.shots))
	}
	wo := ps.pv.objs
	planes := wo.shotPlanes(nil)
	if len(planes) == 0 {
		t.Fatal("no plane for the arrow in flight")
	}
	want := cb.structLocal(sh.pr.Pos)
	got := planes[0].Model.Col(3)
	if got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("plane at %v, projectile %v", got, want)
	}
	for _, code := range []string{"ARROW", "ENGLISH_ARROW", "blot01", "CANNONBALL", "TREB_ROCK", "FAUC_BALL", "Bombard_BALL", "HEAVY_CROSSBOW_ARROW"} {
		it, ok := cb.items.ByCode(code)
		name := shotFlightModel(it)
		t.Logf("%s -> %q (loads %v)", code, name, ok && wo.e.weaponsFor(wo.pv.stage).load(name) != nil)
	}
	// Frame-length independence of the drawn position.
	run := func(dt int) [3]float32 {
		c := *sh.pr
		for a := 0; a < 396; a += dt { // 198 x 2 ms = 12 x 33 ms
			c.Step(int32(dt), nil)
		}
		return c.Pos
	}
	a, b := run(2), run(33)
	for i := range a {
		if math.Abs(float64(a[i]-b[i])) > 1 {
			t.Fatalf("2 ms vs 33 ms position %v vs %v", a, b)
		}
	}
}

func TestShotFlightModelLevels(t *testing.T) {
	it := resources.ItemDef{ModelNames: []string{"arrow01_hold.smo", "arrow01_hold.smo"}, Raw: map[string]string{"model": "arrow.AM1"}}
	if m := shotFlightModel(it); m != "arrow01_hold.smo" {
		t.Fatalf("ARROW flight model %q", m)
	}
	it = resources.ItemDef{ModelNames: []string{"crossbow_arrow.smo", "crossbow_arrow_shootout.smo", "crossbow_arrow_loaded.smo"}}
	if m := shotFlightModel(it); m != "crossbow_arrow_shootout.smo" {
		t.Fatalf("CROSSBOW_ARROW flight model %q", m)
	}
}

// TestRenderTrancheBPlay runs the three real-data checks on one boot.
func TestRenderTrancheBPlay(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	t.Run("lightning pause", func(t *testing.T) { testLightningPauseRestoresGamma(t, ps) })
	t.Run("model particle textures", func(t *testing.T) { testModelParticleTextures(t, ps) })
	t.Run("shot planes", func(t *testing.T) { testShotPlanesFollowProjectile(t, ps) })
}
