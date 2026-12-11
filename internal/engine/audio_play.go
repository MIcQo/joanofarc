package engine

import (
	"log/slog"
	"math"
	"path"

	"joanofarc/internal/audio"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// battleRadius is _DAT_009CFC2C (69): an enemy this close to the hero makes
// the director pick battle music (0x54B480 / search_for_unit("E")).
const battleRadius = 69

// attachAudio binds the engine's audio runtime to the play session: the hero
// becomes the main character and the stage's sound triggers are registered.
func (ps *playSession) attachAudio(e *Engine, opts BootOptions) {
	if e.Audio == nil {
		return
	}
	a := e.Audio
	ps.audio = a
	a.InMission = true
	a.Scenario = ps.scenario
	a.Sys.SetMainChar(int(ps.recno))
	a.Sys.ClearTriggers()
	a.FootEnvAt = ps.footEnvAt
	if ps.mp == nil || ps.mp.stage == nil || ps.mp.world == nil {
		return
	}
	rel := path.Join("map", ps.mp.world.MapDir, ps.mp.stage.Node.Name+".stg")
	trigs, err := resources.LoadStageTriggers(e.FS, rel)
	if err != nil {
		e.Logger.Debug("stage triggers unavailable", "stage", rel, "err", err)
		return
	}
	a.addStageTriggers(trigs, e.Logger)
}

// addStageTriggers registers the TRIGGER_PLAY_SOUND / TRIGGER_PLAY_AMB_SOUND
// blocks of a stage (0x450EA0 posts them as persistent 0x800 / 0x1000 events).
func (a *AudioRuntime) addStageTriggers(trigs []resources.StageTrigger, log *slog.Logger) {
	if a == nil {
		return
	}
	for _, t := range trigs {
		if t.IsSound() && !a.Sys.AddTrigger(t.Code, t.Pos, t.Radius) {
			log.Debug("stage sound trigger code unknown", "type", t.Type, "code", t.Code)
		}
	}
}

// updateAudio runs the per-tick audio step of a play session: locomotion
// footsteps (SOUND_TIME -1 rows, gated by the row's SOUNDTIME cooldown [H: the
// call cadence of the original is every frame the walk action is requested]),
// the listener, the music/ambience situation and the event queue.
func (ps *playSession) updateAudio(dtMs int) {
	a := ps.audio
	if a == nil {
		return
	}
	if ps.current != nil && !ps.cb.heroLocked() && !ps.cb.dead(int(ps.recno)) {
		a.actionSounds(int(ps.recno), ps.pos, ps.current, true)
	}
	p := ps.cam.Pose
	rad := float32(math.Pi / 180)
	cam := audioCamera{
		Target: [3]float32{p.X, p.Y, p.Z}, Dist: p.Dist,
		Yaw: p.HDir * rad, Pitch: p.VDir * rad, // pitch sign convention [H]
	}
	sit := audio.Situation{Scenario: ps.scenario, Battle: ps.battleNow()}
	church, city := ps.heroPlaceAudio()
	sit.Church = church
	env := audio.EnvSituation{Battle: sit.Battle, Scenario: ps.scenario, Minutes: ps.pv.minute,
		Raining: ps.raining(), City: city, SideEnv: true}
	if host := ps.scriptHost(); host != nil && host.State() != nil {
		env.SideEnv = host.State().MusicSideEnv // set_music_side_environment_enable
	}
	a.Update(dtMs, cam, sit, env)
}

// battleNow is the director's battle test: a live hostile unit within
// battleRadius of the hero, or the hero in a hit/fall action.
func (ps *playSession) battleNow() bool {
	hero := ps.cb.get(int(ps.recno))
	if hero == nil {
		return false
	}
	if inHitSet(hero.action) {
		return true
	}
	hp := ps.cb.pos(hero)
	for _, rec := range ps.cb.order {
		u := ps.cb.units[rec]
		if u == hero || !ps.cb.alive(u) || !ps.cb.hostile(hero, u) {
			continue
		}
		p := ps.cb.pos(u)
		if math.Hypot(float64(p[0]-hp[0]), float64(p[1]-hp[1])) <= battleRadius {
			return true
		}
	}
	return false
}

// raining is 0x41BF10(1): the day cycle's current weather is rain.
func (ps *playSession) raining() bool {
	return ps.mp != nil && ps.mp.env != nil && ps.mp.env.Weather.Kind == world.Rain
}

// footEnvAt is the surface query of 0x50DB80 at a stage-local position: rain
// (0x41BF10(1)) and the base terrain texture of the grid cell. [H] The water
// region test (0x469D10, descending slot scan, strictly below +0xC) needs the
// world's water regions, which the Go stage does not expose, so Water stays
// false; the texture name is the first of the GRI texture pair.
func (ps *playSession) footEnvAt(pos [3]float32) audio.FootstepEnv {
	env := audio.FootstepEnv{Raining: ps.raining()}
	if ps.pv == nil || ps.pv.stage == nil || ps.pv.stage.GRI == nil {
		return env
	}
	env.Terrain = terrainTextureAt(ps.pv.stage.GRI, pos[0], pos[1])
	return env
}

// terrainTextureAt is the base texture name of the grid cell under (x, y).
func terrainTextureAt(g *resources.GRI, x, y float32) string {
	if g == nil || g.W <= 0 || g.H <= 0 || x < 0 || y < 0 {
		return ""
	}
	ix, iy := int(x/resources.GridCellSize), int(y/resources.GridCellSize)
	if ix >= g.W || iy >= g.H {
		return ""
	}
	if t := int(g.BaseTex(ix, iy)); t < len(g.Textures) {
		return g.Textures[t][0]
	}
	return ""
}

// heroPlaceAudio is the place query of the music director 0x4E6FE0 (i19 Q1.18):
// the place of the controlled unit (short at unit +8) is church when +0x47 != 0
// and +0x25 == 4; the city flag needs +0x47 != 0, +0x38 != -1 and +0x25 in {3,4}.
// [H] the place field of a unit is only set from the .UNI placement, it is not
// updated as the hero walks.
func (ps *playSession) heroPlaceAudio() (church, city bool) {
	if ps.mp == nil || ps.mp.ents == nil {
		return false, false
	}
	u, ok := ps.mp.ents.Units.Get(ps.recno)
	if !ok {
		return false, false
	}
	pl, ok := ps.mp.ents.Places.Get(int32(int16(uint16(u.Raw[8]) | uint16(u.Raw[9])<<8)))
	if !ok {
		return false, false
	}
	typ, flag, alt := pl.Raw[0x25], pl.Raw[0x47], int8(pl.Raw[0x38])
	church = flag != 0 && typ == 4
	city = flag != 0 && alt != -1 && (typ == 3 || typ == 4)
	return church, city
}
