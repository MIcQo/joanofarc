package engine

import (
	"log/slog"
	"math"
	"path"

	"joanofarc/internal/audio"
	"joanofarc/internal/resources"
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
	env := audio.EnvSituation{Battle: sit.Battle, Scenario: ps.scenario, Minutes: ps.pv.minute}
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
