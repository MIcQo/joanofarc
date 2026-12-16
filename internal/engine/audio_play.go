package engine

import (
	"io/fs"
	"log/slog"
	"math"
	"path"
	"strconv"
	"strings"

	"joanofarc/internal/audio"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
	"joanofarc/internal/world"
)

// scenarioBattleMode is SCENARIO_BATTLE_MODE of set_scenario_mode (the step
// record +0x1AE read by 0x4E6FE0 through 0x4CD840).
const scenarioBattleMode = 3

// attachAudio binds the engine's audio runtime to the play session: the hero
// becomes the main character and the stage's sound triggers are registered.
func (ps *playSession) attachAudio(e *Engine, opts BootOptions) {
	if e.Audio == nil {
		ps.attachSilentDirectors(e)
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
	a.stopShotSounds()
	a.BattleR = 0
	if gp, err := resources.LoadGameplay(e.FS, false); err == nil {
		a.BattleR = battleRange(gp.Raw["BATTLE_R"])
	}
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
		if sd := ps.silent; sd != nil {
			sit, env := ps.audioSituation(sd.battleR)
			sit.Enabled, env.Active = true, true
			sd.music.Update(dtMs, sit)
			sd.env.Update(dtMs, env)
		}
		return
	}
	// 0x50DB80: footsteps only while the controller mode DAT_00A5B9F8 != 4 (RTS).
	// [PORT] and not during a cut scene: the hero's clip is whatever it was
	// when the controls were taken, so a RUN row left playing must not step.
	if footsteps && ps.current != nil && !ps.cb.heroLocked() && !ps.cb.dead(int(ps.recno)) && (ps.rts == nil || !ps.rts.Active) && !ps.cutActive() {
		a.actionSounds(int(ps.recno), ps.pos, ps.current, true)
	}
	p := ps.cam.Pose
	rad := float32(math.Pi / 180)
	cam := audioCamera{
		Target: [3]float32{p.X, p.Y, p.Z}, Dist: p.Dist,
		Yaw: p.HDir * rad, Pitch: p.VDir * rad, // pitch sign convention [C i53 r33, i57 row 45]
	}
	sit, env := ps.audioSituation(a.BattleR)
	a.Update(dtMs, cam, sit, env)
	if footsteps && ps.cb != nil {
		a.syncShotSounds(ps.cb.shots) // after the projectile step of this tick
	}
}

// audioSituation is the world state 0x4E6FE0 reads for the music and the
// ambience directors (battleR is BATTLE_R).
func (ps *playSession) audioSituation(battleR int) (audio.Situation, audio.EnvSituation) {
	sit := audio.Situation{Scenario: ps.scenario, Battle: ps.battleNow(battleR)}
	church, city := ps.heroPlaceAudio()
	sit.Church = church
	env := audio.EnvSituation{Battle: sit.Battle, Scenario: ps.scenario, Minutes: ps.pv.minute,
		Raining: ps.raining(), City: city, SideEnv: true}
	if host := ps.scriptHost(); host != nil && host.State() != nil {
		env.SideEnv = host.State().MusicSideEnv // set_music_side_environment_enable
	}
	return sit, env
}

// silentDirectors are the music and ambience directors of a play session
// without an audio device (headless runs and captures). They make the same
// gameplay-generator draws as the audible ones (0x4E6FE0 runs whether or not
// sound plays), so a headless run keeps the interactive sim sequence; they
// load and play nothing. [PORT] The headless front end has no menu-track
// director, so its draws before the mission are not made.
type silentDirectors struct {
	music   *audio.Director
	env     *audio.EnvDirector
	battleR int
}

// attachSilentDirectors builds the headless directors on a null mixer.
func (ps *playSession) attachSilentDirectors(e *Engine) {
	if ps.mp == nil || len(ps.mp.music) == 0 || e.RNG == nil {
		return
	}
	mix := platform.NewMixer(&platform.NullDevice{}, true)
	load := func(resources.MusicRow) (platform.ClipID, error) { return 0, fs.ErrNotExist }
	log := slog.New(slog.DiscardHandler)
	sd := &silentDirectors{
		music: audio.NewDirector(mix, ps.mp.music, load, e.RNG.Sim, log),
		env:   audio.NewEnvDirector(mix, ps.mp.music, load, e.RNG.Sim, log),
	}
	if gp, err := resources.LoadGameplay(e.FS, false); err == nil {
		sd.battleR = battleRange(gp.Raw["BATTLE_R"])
	}
	ps.silent = sd
}

// battleRange is BATTLE_R as 0x472EE0 stores it: atof then __ftol (1500.0 in
// the retail GAMEPLAY.RES); a missing key gives 0, which the search reads as
// its default range.
func battleRange(v string) int {
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil {
		return 0
	}
	return int(f)
}

// battleNow is the battle half of the music director 0x4E6FE0: the scenario
// step is in SCENARIO_BATTLE_MODE (+0x1AE == 3), or the main character is a
// valid unit and either search_for_unit("E", BATTLE_R, fromLeader 1) finds a
// unit (0x54B480 with the filter string "E" at 0x9CFC2C and the range
// DAT_00A39180), or the hero stands in a territory (+0x47) whose owner is
// hostile to the hero's nation (0x509590) or which is intruded (+0x46).
// The original has no hit-action term (an earlier port rule, dropped).
func (ps *playSession) battleNow(battleR int) bool {
	if host := ps.scriptHost(); host != nil && host.driver.VM != nil && host.driver.VM.State() != nil && host.driver.VM.State().Mode == scenarioBattleMode {
		return true
	}
	if ps.cb == nil {
		return false
	}
	hero := ps.cb.get(int(ps.recno))
	if hero == nil { // 0x428B70: no valid main character
		return false
	}
	if ps.enemyInBattleRange(hero, searchRange(battleR)) {
		return true
	}
	_, _, war := ps.heroPlace()
	return war
}

// enemyInBattleRange is the outcome of the director's "E" search without its
// side effects: the original call draws the simulation generator (the 96 %
// keep and 51 % rolls) and writes the hero's target +0x2D7; the port only
// asks whether a candidate exists, so the music never moves the simulation
// stream [H: deviation kept for determinism]. A candidate is a live hostile
// unit (0x5094D0), not class 8, within r in 3-D of the centre (the hero's
// leader when fromLeader applies, else the hero), with the citizen range
// r/1.2 for r >= 400, and in sight: 0x4E6FE0 calls 0x54B480 directly with
// nothing on top, so the line-of-sight test is the search's own (0x560D80
// from the hero's eye, i48 7), run through the same searchLOS stand-in as
// the AI search (the .por anti-portals and closed gate quads, search_los.go).
// The candidate filter is the
// search's own searchEFilter (prisoner != 2, TRIGGER_ATTACK, 'F' operator,
// 0x54B480 l.350-385). Every selection mode of 0x54B480 returns non-zero once a
// candidate passes, so existence is the director's test.
func (ps *playSession) enemyInBattleRange(hero *cunit, r int) bool {
	cb := ps.cb
	ctr := cb.pos(hero)
	if ps.ai != nil {
		if l := ps.ai.Leader(hero.rec); l != 0 && l != hero.rec {
			if lu := cb.get(l); lu != nil {
				ctr = cb.pos(lu)
			}
		}
	}
	for _, rec := range cb.order {
		u := cb.units[rec]
		if u == nil || u == hero || !cb.alive(u) || u.class == rules.ClassSiege || !cb.hostile(hero, u) {
			continue
		}
		rc := r
		if u.class == rules.ClassCitizen && r >= 400 {
			rc = int(float64(r) / 1.2) // double 1.2 at 0x9D7568, __ftol
		}
		if searchD2(ctr, cb.pos(u)) <= float32(rc*rc) && ps.battleLOS(hero, u) && ps.battleEFilter(u) {
			return true
		}
	}
	return false
}

// battleLOS is the 'E' line-of-sight filter of 0x54B480 between the hero and
// a candidate (searchLOS); without an AI runtime every ray is clear.
func (ps *playSession) battleLOS(hero, c *cunit) bool {
	if ps.ai == nil {
		return true
	}
	he, ce := ps.ai.ents[hero.rec], ps.ai.ents[c.rec]
	if he == nil || ce == nil {
		return true
	}
	return ps.ai.searchLOS(he, ce)
}

// battleEFilter applies the 'E' candidate filter (searchEFilter) to c;
// without an AI runtime nothing is filtered.
func (ps *playSession) battleEFilter(c *cunit) bool {
	if ps.ai == nil {
		return true
	}
	ce := ps.ai.ents[c.rec]
	if ce == nil {
		return true
	}
	return ps.ai.searchEFilter(ce, c.class)
}

// raining is 0x41BF10(1): the rain flag of the weather schedule
// (weather_sched.go); a preview without a mission script keeps the
// environment's rolled weather [PORT].
func (ps *playSession) raining() bool {
	if ps.mp == nil {
		return false
	}
	if sc := ps.mp.script; sc != nil {
		return sc.weather().on(0)
	}
	return ps.mp.env != nil && ps.mp.env.Weather.Kind == world.Rain
}

// footEnvAt is the surface query of 0x50DB80 at a stage-local position: rain
// (0x41BF10(1)), the water test of the stage's CreateWater blocks and the base
// terrain texture of the grid cell (the first of the GRI texture pair). The
// regions are the one water list 0xA527C8 (waterRegions).
func (ps *playSession) footEnvAt(pos [3]float32) audio.FootstepEnv {
	env := audio.FootstepEnv{Raining: ps.raining()}
	env.Water = inWater(ps.waterRegions(), pos)
	if ps.pv == nil || ps.pv.stage == nil || ps.pv.stage.GRI == nil {
		return env
	}
	env.Terrain = terrainTextureAt(ps.pv.stage.GRI, pos[0], pos[1])
	return env
}

// waterRegions lists the water boxes in the stage-local frame in slot order.
// The original keeps one list 0xA527C8 with two writers: the .stg CreateWater
// 0x4F5210 (stage origin added) and the .wor CreateWater 0x553AA0 (world
// coordinates) [C i57 row 46]. Every .wor CreateNode (0x47AD40 -> 0x439FF0 ->
// 0x44E5F0) loads its stage's .stg before the shipped .wor files reach their
// CreateWater blocks (all after the last CreateNode), so the .stg blocks come
// first and the .wor ones after, here shifted to the stage-local frame.
// [PORT] only the current stage's .stg blocks are listed.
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
// Plane 11 is a 1-based index into the .gri texture table, 0 = none (as in
// rendering/terrain.go and world/grass.go).
func terrainTextureAt(g *resources.GRI, x, y float32) string {
	if g == nil || g.W <= 0 || g.H <= 0 || x < 0 || y < 0 {
		return ""
	}
	ix, iy := int(x/resources.GridCellSize), int(y/resources.GridCellSize)
	if ix >= g.W || iy >= g.H {
		return ""
	}
	if t := int(g.BaseTex(ix, iy)); t > 0 && t <= len(g.Textures) {
		return g.Textures[t-1][0]
	}
	return ""
}

// heroPlaceAudio is the place query of the music director 0x4E6FE0 (i19 Q1.18,
// i24): the "place" of the controlled unit is a Section 18 territory record
// (0xE0), selected by the per-frame inside test 0x4E4BB0 (state byte +0x47 =
// inside). Church music needs inside and settlement type +0x25 == 4; the city
// flag needs inside, owner +0x38 (i32) != -1 and type 3 or 4.
func (ps *playSession) heroPlaceAudio() (church, city bool) {
	church, city, _ = ps.heroPlace()
	return church, city
}

// heroPlace returns the director's three place terms; war is the battle term
// (inside, owner != -1, and 0x509590(owner) or the intrusion flag +0x46).
// The territory shapes are in the world frame (.ter coordinates, as the
// intrusion ping tests unit +0xE), so the stage-local hero position is moved
// by the stage origin [H: the earlier port tested the stage-local position].
// 0x4E4BB0 l.14-35 counts recno down and writes unit+8 for every territory
// that contains the hero, so the lowest containing recno wins. The 4000 ms
// throttle (stamp +0x21) gates only the enter / leave messages 0x4DD720..;
// unit+8 is written every tick [C i56 row 7].
func (ps *playSession) heroPlace() (church, city, war bool) {
	if ps.mp == nil || ps.mp.world == nil || len(ps.mp.world.Territories) == 0 {
		return false, false, false
	}
	defs := ps.mp.world.Territories
	if len(ps.terrOrder) != len(defs) {
		ps.terrOrder = territoryOrderOf(defs)
	}
	order := ps.terrOrder
	var side *gscript.SideState
	if ps.mp.script != nil {
		side = ps.mp.script.Side()
	}
	x, y := ps.pos[0], ps.pos[1]
	if ps.mp.stage != nil {
		x, y = x+ps.mp.stage.Origin[0], y+ps.mp.stage.Origin[1]
	}
	for i := 0; i < len(order); i++ {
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
		if owner != -1 {
			city = typ == 3 || typ == 4
			war = ps.ownerHostile(int16(owner))
			ps.mm.pings.syncFlag46(side)
			if st := ps.mm.pings.st; i < len(st) && st[i].Intruded {
				war = true
			}
		}
		return church, city, war
	}
	return false, false, false
}

// ownerHostile is 0x509590(owner) -> 0x4B6860(hero nation, owner): owner 0
// is never hostile, the same nation never, nation 0 against an owner always,
// else the relation record decides (nationsHostile) [H: the record byte +1 is
// read as the hostile flag].
func (ps *playSession) ownerHostile(owner int16) bool {
	var hn int16
	if ps.mp != nil && ps.mp.ents != nil {
		hn = ps.heroNation()
	}
	switch {
	case owner == 0 || owner == hn:
		return false
	case hn == 0:
		return true
	}
	return ps.nationsHostile(hn, owner)
}

// territoryContains is the shape test of 0x4E4BB0: any shape of d holds (x, y).
func territoryContains(d resources.TerritoryDef, x, y float32) bool {
	for _, a := range d.Areas {
		switch a.Type {
		case "circle":
			dx, dy := x-a.Center[0], y-a.Center[1]
			if dx*dx+dy*dy < a.Radius*a.Radius { // 0x4E4BB0: strict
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
