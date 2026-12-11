package engine

import (
	"log/slog"
	"math"
	"path"
	"strings"

	"joanofarc/internal/audio"
	gscript "joanofarc/internal/gameplay/script"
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
	a.ShooterInfo = ps.shooterInfo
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
func (ps *playSession) updateAudio(dtMs int) { ps.stepAudio(dtMs, true) }

// stepAudio is updateAudio; footsteps false is the paused frame, where the
// world update is skipped but 0x4E5FC0 still runs the music director 0x4E6FE0
// (real dt fades, i5 Q5) and the sound system.
func (ps *playSession) stepAudio(dtMs int, footsteps bool) {
	a := ps.audio
	if a == nil {
		return
	}
	// 0x50DB80: footsteps only while the controller mode DAT_00A5B9F8 != 4 (RTS).
	if footsteps && ps.current != nil && !ps.cb.heroLocked() && !ps.cb.dead(int(ps.recno)) && (ps.rts == nil || !ps.rts.Active) {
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
// (0x41BF10(1)), the water test of the stage's CreateWater blocks and the base
// terrain texture of the grid cell (the first of the GRI texture pair). [H]
// Regions come from the stage .stg (stage-local); the .wor world-level blocks
// and the world origin offset are not used.
func (ps *playSession) footEnvAt(pos [3]float32) audio.FootstepEnv {
	env := audio.FootstepEnv{Raining: ps.raining()}
	env.Water = inWater(ps.waterRegions(), pos)
	if ps.pv == nil || ps.pv.stage == nil || ps.pv.stage.GRI == nil {
		return env
	}
	env.Terrain = terrainTextureAt(ps.pv.stage.GRI, pos[0], pos[1])
	return env
}

// waterRegions lists the water boxes in the stage-local frame in slot order:
// the stage's own .stg CreateWater blocks, then the .wor ones (world frame,
// shifted by the stage origin [H: one global list in the original]).
func (ps *playSession) waterRegions() []resources.WaterRegion {
	var out []resources.WaterRegion
	if ps.pv != nil && ps.pv.stage != nil && ps.pv.stage.Stage != nil {
		out = append(out, ps.pv.stage.Stage.WaterRegions...)
	}
	if ps.mp != nil && ps.mp.world != nil && ps.mp.world.Def != nil && ps.mp.stage != nil {
		for _, w := range ps.mp.world.Def.Waters {
			w.X, w.Y = ps.mp.stage.ToLocal(w.X, w.Y)
			out = append(out, w)
		}
	}
	return out
}

// inWater is the footstep water test 0x469D10 (margin 0): the last region
// (highest slot first) whose XY box contains pos, and then pos z strictly
// below the region z [C i24 s8].
func inWater(regs []resources.WaterRegion, pos [3]float32) bool {
	for i := len(regs) - 1; i >= 0; i-- {
		x0, y0, x1, y1 := regs[i].Bounds()
		if pos[0] >= x0 && pos[0] <= x1 && pos[1] >= y0 && pos[1] <= y1 {
			return pos[2] < regs[i].Z
		}
	}
	return false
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

// heroPlaceAudio is the place query of the music director 0x4E6FE0 (i19 Q1.18,
// i24): the "place" of the controlled unit is a Section 18 territory record
// (0xE0), selected by the per-frame inside test 0x4E4BB0 (state byte +0x47 =
// inside). Church music needs inside and settlement type +0x25 == 4; the city
// flag needs inside, owner +0x38 (i32) != -1 and type 3 or 4.
// [H] the last containing territory in recno order wins (the original loop
// writes unit+8 for every territory that contains the hero); the 4000 ms
// throttle of 0x4E4BB0 is not modelled.
func (ps *playSession) heroPlaceAudio() (church, city bool) {
	if ps.mp == nil || ps.mp.world == nil || len(ps.mp.world.Territories) == 0 {
		return false, false
	}
	defs := ps.mp.world.Territories
	order := territoryOrderOf(defs)
	var side *gscript.SideState
	if ps.mp.script != nil {
		side = ps.mp.script.Side()
	}
	x, y := ps.pos[0], ps.pos[1]
	for i := len(order) - 1; i >= 0; i-- {
		d := order[i]
		if !territoryContains(d, x, y) {
			continue
		}
		typ := territoryScale[strings.ToLower(d.Scale)]
		owner := int32(world.NationForKingdom(d.Kingdom))
		if side != nil {
			if v, ok := side.N[territoryKey(i+1)]; ok {
				owner = int32(v)
			}
		}
		church = typ == 4
		city = owner != -1 && (typ == 3 || typ == 4)
		return church, city
	}
	return false, false
}

// territoryContains is the shape test of 0x4E4BB0: any shape of d holds (x, y).
func territoryContains(d resources.TerritoryDef, x, y float32) bool {
	for _, a := range d.Areas {
		switch a.Type {
		case "circle":
			dx, dy := x-a.Center[0], y-a.Center[1]
			if dx*dx+dy*dy <= a.Radius*a.Radius {
				return true
			}
		case "rectangle":
			if len(a.Points) < 2 {
				continue
			}
			x0, x1 := min(a.Points[0][0], a.Points[1][0]), max(a.Points[0][0], a.Points[1][0])
			y0, y1 := min(a.Points[0][1], a.Points[1][1]), max(a.Points[0][1], a.Points[1][1])
			if x >= x0 && x <= x1 && y >= y0 && y <= y1 {
				return true
			}
		default:
			in := false
			p := a.Points
			for i, j := 0, len(p)-1; i < len(p); j, i = i, i+1 {
				if (p[i][1] > y) != (p[j][1] > y) && x < (p[j][0]-p[i][0])*(y-p[i][1])/(p[j][1]-p[i][1])+p[i][0] {
					in = !in
				}
			}
			if in {
				return true
			}
		}
	}
	return false
}

// shooterInfo feeds audio.RangedSoundGate: the shooter's Special name and the
// item type of its equipped bow slot (0x497560 -> 0x425CE0).
func (ps *playSession) shooterInfo(rec int) (special, bowType string) {
	cb := ps.cb
	if cb == nil {
		return "", ""
	}
	cu := cb.units[rec]
	if cu == nil {
		return "", ""
	}
	if it, ok := cb.slotItem(cb.equipment(cu), eqBow); ok {
		bowType = it.def.ItemType
	}
	return cu.special, bowType
}
