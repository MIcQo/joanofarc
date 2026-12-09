package engine

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"joanofarc/internal/ai"
	"joanofarc/internal/animation"
	"joanofarc/internal/engine/rng"
	"joanofarc/internal/format/res"
	"joanofarc/internal/input"
	"joanofarc/internal/physics"
	"joanofarc/internal/rules"
)

// aiRuntime implements ai.World over the drawn mission population and runs
// ai.Update on the 30 Hz logic tick (h3-ai.md: dispatcher 0x5467B0, cadence
// 0x49D810). Orders the handlers queue are executed here through the existing
// mover (path-finding + walking) and the actors' ATTACK/GUARD clips.
//
// Scope (documented gaps): no damage, HP or death (combat resolution is M9),
// no teams/leaders (scripts do not run), no places, siege crews, projectiles or
// facility search filters; SHIFT, TURN-less orders and the energy/rush/down
// attacks are consumed without movement. Only the units the preview draws
// (maxMissionActors) take part. Positions are world coordinates (stage origin
// + local), as in the unit records.
type aiRuntime struct {
	ps    *playSession
	cb    *combatSim
	rng   *rng.LCG
	clock uint32 // ms of simulated play time
	ents  map[int]*aiEnt
	order []int // recnos of AI-run units, ascending (deterministic iteration)
	hero  int
	names []string

	// DefChance is the block chance in percent (0x512070 is not dumped; the
	// original scales 25/50/75/100 by difficulty, Normal = 50).
	defChance int
	// Difficulty multiplier for the attack chance (rules.AtkChance).
	difficulty float32

	// Thinks counts dispatcher runs; Executed counts finished orders by id.
	Thinks   int
	Executed map[int]int
}

type aiEnt struct {
	rec      int
	act      *missionActor // nil for the hero
	nation   int16
	typeName string
	class    int
	ranking  int
	aiID     int
	hasRow   bool
	interval int

	think  ai.ThinkState
	queue  ai.OrderQueue
	task   int
	mode   ai.Mode
	target int
	seed   int
	dead   bool

	behaviour, state string

	// Order execution.
	cur       *ai.Order
	started   bool
	goal      [3]float32 // stage-local goal of the current walk
	replanAt  uint32     // game clock (ms) of the next allowed replan
	attacking bool
	action    int

	// Effects holds the AM2 effects scheduled by the last clip started
	// (animation.EffectsForClip); no particle system renders them yet.
	Effects []animation.ScheduledEffect
}

const (
	aiActionIdle   = 0
	aiActionAttack = 8 // 0x510F80 attack-action set
	aiActionDie    = 0x2A
)

func (e *Engine) loadAINames() []string {
	b, err := e.FS.ReadFile("script/unit/unitAI.res")
	if err != nil {
		return nil
	}
	c, err := res.Parse(b, res.RES38)
	if err != nil {
		return nil
	}
	names := make([]string, len(c.Entries))
	for i, en := range c.Entries {
		names[i] = en.Name
	}
	return names
}

// newAIRuntime binds the AI to the play session's population.
func (e *Engine) newAIRuntime(ps *playSession) *aiRuntime {
	rt := &aiRuntime{
		ps: ps, cb: ps.cb, rng: rng.New(e.RNG.Sim.Seed() ^ 0xA1A1A1A1), ents: map[int]*aiEnt{}, hero: int(ps.recno),
		defChance: ps.cb.DefChance, difficulty: ps.cb.AIDifficul, Executed: map[int]int{},
		names: e.loadAINames(),
	}
	for _, a := range ps.mp.actors {
		rt.addActor(a)
	}
	rt.ents[rt.hero] = &aiEnt{rec: rt.hero, nation: ps.heroNation(), typeName: ps.hero.unit.Code}
	sort.Ints(rt.order)
	return rt
}

func (rt *aiRuntime) addActor(a *missionActor) {
	en := &aiEnt{rec: int(a.recno), act: a, nation: a.nation, typeName: a.unit.Code}
	raw := a.unit.Raw
	en.class = unitClassID(raw["unitclass"])
	en.ranking = rankingID(raw["ranking"])
	row := rules.AIRow(rt.names, raw["scriptfile"])
	en.hasRow = row != 0
	en.aiID = rules.AIDispatchID(rt.names, row)
	en.interval = rules.ParseScriptDuration(raw["scriptduration"])
	en.seed = rules.AttackReseed(en.ranking, en.class)
	en.behaviour, en.state = ai.BehaviourNearest, "DEFAULT"
	rt.ents[en.rec] = en
	if en.hasRow && en.aiID != 0 {
		rt.order = append(rt.order, en.rec)
	}
}

// unitClassID maps the unit.res UnitClass value to type +2 (h3 §1).
func unitClassID(s string) int {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "CITIZEN":
		return rules.ClassCitizen
	case "HEAVY_INFANTRY":
		return 2
	case "POLEMAN":
		return 3
	case "MACEMAN":
		return 4
	case "ARCHER":
		return rules.ClassArcher
	case "CROSSBOW_MAN":
		return rules.ClassCrossbow
	case "CAVALRY":
		return 7
	case "SIEGE_WEAPON":
		return rules.ClassSiege
	case "CART":
		return 9
	}
	return 1
}

func rankingID(s string) int {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "KING":
		return rules.RankKing
	case "GENERAL":
		return rules.RankGeneral
	case "CAPTAIN":
		return rules.RankCaptain
	case "ARCHER":
		return rules.RankArcher
	case "CAVALRY":
		return rules.RankCavalry
	}
	return rules.RankInfantry
}

// ---- ai.World --------------------------------------------------------------

func (rt *aiRuntime) get(u int) *aiEnt {
	if en, ok := rt.ents[u]; ok {
		return en
	}
	return &aiEnt{rec: u, dead: true}
}

func (rt *aiRuntime) Rand(n int) int {
	if n <= 0 {
		return 0
	}
	return int(rt.rng.Intn(int32(n)))
}
func (rt *aiRuntime) Clock() uint32   { return rt.clock }
func (rt *aiRuntime) Dead(u int) bool { return rt.get(u).dead }
func (rt *aiRuntime) Action(u int) int {
	if a := rt.cb.actionOf(u); a != 0 {
		return a
	}
	return rt.get(u).action
}
func (rt *aiRuntime) InHitAction(u int) bool    { return inHitSet(rt.cb.actionOf(u)) }
func (rt *aiRuntime) InAttackAction(u int) bool { return rt.get(u).attacking }
func (rt *aiRuntime) TypeName(u int) string     { return rt.get(u).typeName }
func (rt *aiRuntime) Class(u int) int           { return rt.get(u).class }
func (rt *aiRuntime) Ranking(u int) int         { return rt.get(u).ranking }

// stagePos is the unit's stage-local position.
func (rt *aiRuntime) stagePos(en *aiEnt) [3]float32 {
	if en.act != nil {
		return en.act.pos
	}
	if en.rec == rt.hero {
		return rt.ps.pos
	}
	return [3]float32{}
}

func (rt *aiRuntime) Pos(u int) (x, y, z float32) {
	p := rt.stagePos(rt.get(u))
	o := rt.ps.mp.stage.Origin
	return o[0] + p[0], o[1] + p[1], p[2]
}

func (rt *aiRuntime) Dist(a, b int) float32 {
	pa, pb := rt.stagePos(rt.get(a)), rt.stagePos(rt.get(b))
	return float32(math.Hypot(float64(pa[0]-pb[0]), float64(pa[1]-pb[1])))
}

func (rt *aiRuntime) Task(u int) int          { return rt.get(u).task }
func (rt *aiRuntime) RawTask(u int) int       { return rt.get(u).task }
func (rt *aiRuntime) TaskPara(u, n int) int   { return 0 }
func (rt *aiRuntime) EndTask(u int)           { rt.get(u).task = ai.TaskSpecial }
func (rt *aiRuntime) Leader(u int) int        { return 0 }
func (rt *aiRuntime) TeamMembers(l int) []int { return nil }
func (rt *aiRuntime) Target(u int) int        { return rt.get(u).target }
func (rt *aiRuntime) SetTarget(u, t int)      { rt.get(u).target = t }

func (rt *aiRuntime) hostile(a, b *aiEnt) bool {
	na, nb := rt.nation(a), rt.nation(b)
	return na != 0 && nb != 0 && rt.ps.nationsHostile(na, nb)
}

func (rt *aiRuntime) nation(unit *aiEnt) int16 {
	return rt.ps.unitNation(int32(unit.rec), unit.nation)
}

// Search implements the filters the handlers use that need only positions and
// teams: "T" (current target), "E" (nearest living enemy within rng, 0 = any).
// Other filters (leader, gates, siege, fire...) find nothing.
func (rt *aiRuntime) Search(u int, filter string, r int) int {
	me := rt.get(u)
	switch filter {
	case ai.FilterTarget:
		if t := rt.ents[me.target]; t != nil && !t.dead {
			if rt.ps.scriptHost() == nil || rt.hostile(me, t) {
				return t.rec
			}
		}
	case ai.FilterEnemy:
		best, bestD := 0, float32(math.MaxFloat32)
		for rec, en := range rt.ents {
			if rec == u || en.dead || !rt.hostile(me, en) {
				continue
			}
			d := rt.Dist(u, rec)
			if r > 0 && d > float32(r) {
				continue
			}
			if d < bestD || (d == bestD && rec < best) {
				best, bestD = rec, d
			}
		}
		return best
	}
	return 0
}

func (rt *aiRuntime) SetMode(u int, m ai.Mode)     { rt.get(u).mode = m }
func (rt *aiRuntime) Mode(u int) ai.Mode           { return rt.get(u).mode }
func (rt *aiRuntime) SetBehaviour(u int, b string) { rt.get(u).behaviour = b }
func (rt *aiRuntime) SetState(u int, s string)     { rt.get(u).state = s }
func (rt *aiRuntime) Range(u, kind int) int        { return rules.UnitRange(rt.get(u).class, kind) }
func (rt *aiRuntime) Queue(u int) *ai.OrderQueue   { return &rt.get(u).queue }
func (rt *aiRuntime) AtkChance(u int) int          { return rules.AtkChance(rt.get(u).seed, rt.difficulty) }
func (rt *aiRuntime) AtkSeed(u int) int            { return rt.get(u).seed }
func (rt *aiRuntime) SetAtkSeed(u, v int)          { rt.get(u).seed = v }
func (rt *aiRuntime) DefChance(u int) int          { return rt.defChance }
func (rt *aiRuntime) TerrainBlocked(u, t int) bool { return false }
func (rt *aiRuntime) HeroGateRecno114(u int) int   { return 0 }
func (rt *aiRuntime) CanDownAttack(u int) bool {
	cu := rt.cb.get(u)
	return cu != nil && rt.cb.clip(cu, "DOWNATK") != nil // 0x652AA0 [H: row exists]
}

// DownedEnemyNear is 0x652820: a hostile unit knocked down (0x40-0x42) within
// +-90 degrees and 60 units.
func (rt *aiRuntime) DownedEnemyNear(u int) bool {
	me := rt.cb.get(u)
	if me == nil {
		return false
	}
	for _, rec := range rt.cb.order {
		o := rt.cb.units[rec]
		if o == me || o.action < 0x40 || o.action > 0x42 || !rt.cb.hostile(me, o) {
			continue
		}
		if d := rt.Dist(u, rec); d*d <= 3600 {
			if a := rt.cb.relAngle(me, o); a >= -90 && a <= 90 {
				return true
			}
		}
	}
	return false
}

// CanEnergyAttack is can_energy_attack 0x652C10 (EGATK_MP/EGATK_HP percent costs).
func (rt *aiRuntime) CanEnergyAttack(u int) bool {
	cu := rt.cb.get(u)
	if cu == nil || rt.cb.clip(cu, "ENGATK") == nil {
		return false
	}
	ep, hp := rules.EnergyAttackCost(rt.cb.cc, cu.maxE, cu.maxH, 100)
	return rules.ScriptCanEnergyAttack(rt.HostileToHero(u), cu.ep, cu.hp, ep, hp)
}

// CanRush is 0x652B00: hostile-to-hero shortcut, else the row exists.
func (rt *aiRuntime) CanRush(u int) bool {
	cu := rt.cb.get(u)
	return cu != nil && (rt.HostileToHero(u) || rt.cb.clip(cu, "RUSH") != nil)
}
func (rt *aiRuntime) RefillEnergy(u int) {
	if cu := rt.cb.get(u); cu != nil {
		cu.ep = cu.maxE
	}
}
func (rt *aiRuntime) ScenarioIndex() int                    { return 0 }
func (rt *aiRuntime) NearestHostileProjectile(u, r int) int { return 0 }
func (rt *aiRuntime) AimError(u, e int) float32             { return 0 }
func (rt *aiRuntime) PlaceReached(place, u int) bool        { return false }
func (rt *aiRuntime) BigReach(u int) bool                   { return false }
func (rt *aiRuntime) CutSceneActive() bool                  { return rt.ps.cam.Mode == input.CameraTrack }
func (rt *aiRuntime) CanProcessInCutScene(u int) bool       { return false }
func (rt *aiRuntime) HasSlot(u int, kind string) int        { return 0 }
func (rt *aiRuntime) EngineItemClass(u int) int             { return 0 }

func (rt *aiRuntime) HostileToHero(u int) bool { return rt.hostile(rt.get(u), rt.get(rt.hero)) }
func (rt *aiRuntime) HeroAlive(u int) bool     { return u != rt.hero && !rt.get(rt.hero).dead }
func (rt *aiRuntime) EnemyAttackingMe(u, e int) bool {
	return rt.get(e).attacking && rt.get(e).target == u
}
func (rt *aiRuntime) TargetGone(t int, item bool) bool {
	en, ok := rt.ents[t]
	return item || !ok || en.dead
}

// RotationTo is the signed turn in whole degrees from u's heading to face t.
func (rt *aiRuntime) RotationTo(u, t int) int {
	a, b := rt.stagePos(rt.get(u)), rt.stagePos(rt.get(t))
	return int(wrap180(physics.HeadingTo(a, b) - rt.heading(rt.get(u))))
}

func (rt *aiRuntime) heading(en *aiEnt) float32 {
	if en.act != nil {
		return en.act.heading
	}
	return rt.ps.heading
}

var comboNames = []string{ai.ComboA, ai.ComboAA, ai.ComboAAA, ai.ComboAAAA, ai.ComboAAAB, ai.ComboB}

// ComboID numbers the combo strings 1..6 (0x6511F0 returns the action-table
// combo id; the engine only needs a stable round trip).
func (rt *aiRuntime) ComboID(s string) int {
	for i, c := range comboNames {
		if c == s {
			return i + 1
		}
	}
	return 0
}

// PushHost: no siege engines are crewed in the preview.
func (rt *aiRuntime) EngineValid(int) bool          { return false }
func (rt *aiRuntime) EngineOf(int) int              { return 0 }
func (rt *aiRuntime) EngineGone(int) bool           { return true }
func (rt *aiRuntime) EngineSlots(int) []ai.Slot     { return nil }
func (rt *aiRuntime) CachedSlot(int) int            { return -1 }
func (rt *aiRuntime) SetCachedSlot(int, int)        {}
func (rt *aiRuntime) Reserve(int, int, int)         {}
func (rt *aiRuntime) Occupy(int, int, int)          {}
func (rt *aiRuntime) ReleaseSlot(int)               {}
func (rt *aiRuntime) UpdateEngineFromCrew(int, int) {}
func (rt *aiRuntime) PushReach() float32            { return 50 }

var _ ai.World = (*aiRuntime)(nil)

// replanDelayMs is the minimum time between replans of a chased target: 15
// nominal 33 ms ticks [H], expressed in ms so it is frame-rate independent.
const replanDelayMs = 500

// ---- tick ------------------------------------------------------------------

// tick runs one logic tick: expire and execute queued orders, then let every
// idle unit think (ai.Update). Units with pending orders do not think.
func (rt *aiRuntime) tick(dtMs int) {
	rt.clock += uint32(dtMs)
	for rec, en := range rt.ents {
		en.dead = rt.cb.dead(rec)
	}
	for _, rec := range rt.order {
		en := rt.ents[rec]
		if en.dead {
			continue
		}
		if rt.cb.busy(rec) { // executors abort while hit/down/standing up
			if en.cur != nil {
				en.queue.Remove(en.cur.ID)
				en.cur, en.started, en.attacking, en.action = nil, false, false, aiActionIdle
			}
			continue
		}
		en.queue.Expire(rt.clock)
		rt.execute(en)
		if ai.Update(rt, rec, &en.think, en.hasRow, en.aiID, en.interval, nil) {
			rt.Thinks++
		}
	}
}

func (rt *aiRuntime) pop(en *aiEnt) {
	rt.Executed[en.cur.ID]++
	rt.cb.endAttack(en.rec)
	rt.cb.setGuard(en.rec, false)
	en.queue.Remove(en.cur.ID)
	en.cur, en.started, en.attacking, en.action = nil, false, false, aiActionIdle
	if a := en.act; a != nil && a.mover == nil && a.idle != nil && !rt.idlePlaying(a) {
		a.anim.Play(a.idle.Library, a.idle.Clip, animation.PlayOptions{Loop: true, BlendMs: a.idle.BlendMs()})
	}
}

func (rt *aiRuntime) idlePlaying(a *missionActor) bool {
	_, c, ok := a.anim.Clip()
	return ok && a.idle != nil && c.Name == a.idle.Clip.Name
}

// clipFor finds the actor's action for the order (nil when the unit has none).
func clipFor(a *missionActor, k animation.ActionKey) *animation.Action {
	if a.char == nil || a.char.Actions == nil {
		return nil
	}
	if act, ok := a.char.Actions.Find(k); ok && act.HasClip {
		return act
	}
	return nil
}

// playClip starts an action on the actor and records its AM2 effects.
func (rt *aiRuntime) playClip(en *aiEnt, act *animation.Action, loop bool) {
	en.act.anim.Play(act.Library, act.Clip, animation.PlayOptions{Loop: loop, BlendMs: act.BlendMs()})
	en.Effects = effectsOf(act)
	rt.ps.audio.actionSounds(en.rec, en.act.pos, act, false)
}

// effectsOf lists the AM2 effects a clip schedules when it starts
// (animation.EffectsForClip, 0x5ABE30). They are only recorded: pscript
// particle emitters are not rendered yet.
func effectsOf(act *animation.Action) []animation.ScheduledEffect {
	if act == nil || act.Library == nil || len(act.Library.Effects) == 0 {
		return nil
	}
	defs := make([]animation.EffectDef, len(act.Library.Effects))
	for i, f := range act.Library.Effects {
		defs[i] = animation.EffectDef{Time: f.Time, Ref: f.Ref, Script: f.Script, Flag: f.Flag}
	}
	return animation.EffectsForClip(defs, act.Clip.StartMs, act.Clip.EndMs)
}

// execute drives the head order of en one tick.
func (rt *aiRuntime) execute(en *aiEnt) {
	a := en.act
	if a == nil {
		return
	}
	h, ok := en.queue.Head()
	if !ok {
		if en.cur != nil { // expired
			en.cur, en.started, en.attacking, en.action = nil, false, false, aiActionIdle
		}
		return
	}
	if en.cur == nil || en.cur.ID != h.ID {
		o := h
		en.cur, en.started, en.attacking, en.action = &o, false, false, aiActionIdle
	}
	o := en.cur
	switch o.ID {
	case ai.OrderShoot:
		if !en.started {
			en.started = true
			t := o.P[1]
			if rt.ents[t] == nil || rt.cb.dead(t) {
				t = rt.Search(en.rec, ai.FilterEnemy, 0)
			}
			if t == 0 || !rt.cb.shoot(en.rec, t) {
				rt.pop(en)
				return
			}
			if act := clipFor(a, animation.ActionKey{Movement: "SHTOUT"}); act != nil {
				a.mover = nil
				rt.playClip(en, act, false)
				en.attacking, en.action = true, aiActionAttack
				return
			}
			rt.pop(en)
			return
		}
		if a.anim.Finished() {
			rt.pop(en)
		}
	case ai.OrderComboAttack, ai.OrderDownAttack, ai.OrderEnergyAttack, ai.OrderRushAttack:
		if !en.started {
			en.started = true
			combo := ai.ComboA
			if o.ID == ai.OrderComboAttack && o.P[0] >= 1 && o.P[0] <= len(comboNames) {
				combo = comboNames[o.P[0]-1]
			}
			key, action := animation.ActionKey{Position: "STAND", Movement: "ATTACK", Combo: combo}, 0x1C
			switch o.ID {
			case ai.OrderDownAttack:
				key, action = animation.ActionKey{Movement: "DOWNATK"}, 0x22
			case ai.OrderEnergyAttack:
				key, action = animation.ActionKey{Movement: "ENGATK"}, 0x1E
			case ai.OrderRushAttack:
				key, action = animation.ActionKey{Movement: "RUSH"}, 0x53
			}
			act := clipFor(a, key)
			if act == nil && o.ID != ai.OrderComboAttack { // missing special row: plain strike
				key, action = animation.ActionKey{Position: "STAND", Movement: "ATTACK", Combo: ai.ComboA}, 0x1C
				act = clipFor(a, key)
			}
			if act == nil {
				rt.pop(en)
				return
			}
			if o.ID == ai.OrderEnergyAttack && action == 0x1E && !rt.HostileToHero(en.rec) {
				// hostile-to-hero units pay nothing (0x4BCA60)
				if cu := rt.cb.get(en.rec); cu != nil {
					ep, hp := rules.EnergyAttackCost(rt.cb.cc, cu.maxE, cu.maxH, 100)
					if !rules.CanEnergyAttack(cu.ep, cu.hp, ep, hp) {
						rt.pop(en)
						return
					}
					cu.ep -= ep
					cu.hp -= hp
					rt.cb.syncRecord(cu)
				}
			}
			a.mover = nil
			rt.playClip(en, act, false)
			rt.cb.beginSwing(en.rec, action, act)
			en.attacking, en.action = true, aiActionAttack
			return
		}
		if a.anim.Finished() {
			rt.pop(en)
		}
	case ai.OrderBlock:
		if !en.started {
			en.started = true
			if act := clipFor(a, animation.ActionKey{Position: "STAND", Movement: "GUARD1"}); act != nil {
				a.mover = nil
				rt.playClip(en, act, true)
			}
			rt.cb.setGuard(en.rec, true)
		}
		// Held until the order's deadline expires it.
	case ai.OrderApproachEnemy, ai.OrderMoveToTarget, ai.OrderMoveToRelative, ai.OrderApproachItem:
		rt.walk(en, o)
	case ai.OrderIdle:
		// Held until the deadline.
	case ai.OrderTurn:
		a.heading = float32(math.Mod(float64(a.heading)+float64(o.P[0])+360, 360))
		a.place()
		rt.pop(en)
	default:
		// SHIFT, formations, places, special movement: no executor yet.
		rt.pop(en)
	}
}

// walk path-finds toward the order's goal and completes on arrival.
func (rt *aiRuntime) walk(en *aiEnt, o *ai.Order) {
	a := en.act
	var goal [3]float32
	stop := float32(40)
	switch o.ID {
	case ai.OrderApproachEnemy, ai.OrderApproachItem:
		t := rt.ents[o.P[0]]
		if t == nil || t.dead {
			rt.stopWalk(en)
			rt.pop(en)
			return
		}
		goal = rt.stagePos(t)
		if o.P[1] > 0 {
			stop = float32(o.P[1])
		}
	case ai.OrderMoveToTarget:
		org := rt.ps.mp.stage.Origin
		goal = [3]float32{float32(o.P[0]) - org[0], float32(o.P[1]) - org[1], float32(o.P[2])}
	case ai.OrderMoveToRelative:
		goal = [3]float32{a.pos[0] + float32(o.P[0]), a.pos[1] + float32(o.P[1]), a.pos[2] + float32(o.P[2])}
	}
	d := float32(math.Hypot(float64(goal[0]-a.pos[0]), float64(goal[1]-a.pos[1])))
	if d <= stop {
		rt.stopWalk(en)
		a.heading = physics.HeadingTo(a.pos, goal)
		a.place()
		rt.pop(en)
		return
	}
	moved := math.Hypot(float64(goal[0]-en.goal[0]), float64(goal[1]-en.goal[1])) > 150
	if !en.started || (a.mover == nil) || (moved && rt.clock >= en.replanAt) {
		en.started = true
		en.goal, en.replanAt = goal, rt.clock+replanDelayMs
		if !rt.ps.mp.orderMove(a, goal) {
			rt.pop(en) // unreachable or already there
		}
	}
}

func (rt *aiRuntime) stopWalk(en *aiEnt) {
	if a := en.act; a != nil && a.mover != nil {
		a.mover = nil
	}
}

// syncRecords copies the drawn units' positions into the entity records.
func (rt *aiRuntime) syncRecords() {
	org := rt.ps.mp.stage.Origin
	for _, en := range rt.ents {
		a := en.act
		if a == nil {
			continue
		}
		if u, ok := rt.ps.mp.ents.Units.Get(int32(en.rec)); ok {
			u.X, u.Y, u.Z, u.Heading = org[0]+a.pos[0], org[1]+a.pos[1], a.pos[2], a.heading
		}
	}
}

// Describe summarises the AI state for logs.
func (rt *aiRuntime) Describe() string {
	return fmt.Sprintf("ai units=%d thinks=%d executed=%v", len(rt.order), rt.Thinks, rt.Executed)
}
