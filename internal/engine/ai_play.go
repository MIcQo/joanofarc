package engine

import (
	"fmt"
	"joanofarc/internal/world"
	"log/slog"
	"math"
	"slices"
	"sort"
	"strings"

	"joanofarc/internal/ai"
	"joanofarc/internal/animation"
	"joanofarc/internal/engine/rng"
	"joanofarc/internal/format/res"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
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
	// pendingOrders are orders posted on a unit created this frame, before
	// its actor joins the runtime (garrison rally order, 0x467590).
	pendingOrders map[int][]ai.Order
	hero          int
	names         []string
	dt            int // ms of the tick being run
	// ShiftSteps counts the position steps of SHIFT and the slide executors,
	// which are not mesh-checked (diagnostics for the on-mesh regression test).
	ShiftSteps int

	idle2Ch, idle3Ch float32 // GAMEPLAY IDLE2_CH / IDLE3_CH

	// los is the line-of-sight test of the searches and the battle music
	// (0x560D80, searchRay in search_los.go); tests may replace it.
	los func(a, b *aiEnt) bool
	// losSet are the stage's obstacle quads, built on first use.
	losSet   []losQuad
	losBuilt bool
	// losNode is the node losSet was built for; losByNode keeps every
	// node's quads (search_los.go), dropped when the stream changes.
	losNode   *world.Stage
	losByNode map[*world.Stage][]losQuad

	// Thinks counts dispatcher runs; Executed counts finished orders by id.
	Thinks   int
	Executed map[int]int

	// T3 hooks: moveFn starts a path-found walk (default mp.orderMove), tracks
	// resolves a track id to world node positions, gates reads a gate's state
	// byte, RecruitHook buys and spawns one soldier for a leader (0 = none).
	items       *resources.ItemCatalogue // potion amounts of the auto-heal
	moveFn      func(a *missionActor, goal [3]float32) bool
	tracks      func(id int) [][3]float32
	gates       func(id int) int
	RecruitHook func(leader int) int
	// GateEvents lists the 0x20 toggle events GATE_OPEN posted.
	GateEvents []GateEvent
	// mission returns the campaign mission number DAT_00A58FA7 (1..8).
	mission func() int
	// paths is the blocked-path detour state of the movers (path_block.go).
	paths *aiPaths
	// handModel loads an item model for the shot arrow in the hand (nil
	// headless).
	handModel func(name string) *weaponModel
	// shotClips indexes the shot clips per action set (hero_shot_swap.go).
	shotClips shotClipIndex
	// items0 / items1: the item recno-sorted structures of the item search
	// (itemOrder).
	items0, items1 []*structure.Structure
	// order0 is the cached recno-sorted scan order of ents (searchOrder).
	order0 []int
	// tr is the -ai-trace tracer (ai_trace.go), nil when off.
	tr *aiTracer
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
	taskP  [4]int // own task params when the unit has no record (tests)
	mode   ai.Mode
	target int
	seed   int
	dead   bool
	// noAtkTrig: the type mask +0x11C lacks TRIGGER_ATTACK (bit 0, 0x525080);
	// the 'E' search skips such units (0x54B480).
	noAtkTrig bool
	// stoneTrig: the type mask has TRIGGER_STONE_ATTACK (0x40); only such
	// class 8 units are 'S' targets (0x54B480 l.409-431).
	stoneTrig bool
	// itemTarget is the item target +0x2D9 (0x503680 writes it).
	itemTarget int
	// rootMs is the clip time up to which the pinned attack clip's root
	// travel has been applied to the unit (aiRootMotion).
	rootMs int

	behaviour, state string

	// Order execution.
	cur       *ai.Order
	started   bool
	goal      [3]float32 // stage-local goal of the current walk
	slot      [3]float32 // APPROACH_ENEMY ring slot, unit +0x3D9/+0x3DD/+0x3E1
	attacking bool
	action    int
	// airborne is the +0x213 latch [C: i53; 0x501190 @0x501FFA, 0x52DAA0]:
	// set when JUMP 0x1A is requested from 0, cleared by a DOWN request
	// (0x52DAA0 once the action left 0x1A), a hit/knock/die request and the
	// MOVE 0x4BF5F0 / SHIFT 0x4BF780 executors (0x500D10(0)).
	airborne bool

	// COMBO_ATTACK chain: the order's combo string, letters played so far and
	// the clock when the current step started.
	comboStr   string
	comboStep  int
	comboStart uint32
	// turnGoal is the heading a TURN order rotates to; blockEnd the clock a
	// BLOCK may be held no longer than.
	turnGoal float32

	// T3 executor state: walking says a route was requested for the current
	// order, placeGoal is the world point APPROACH_PLACE picked, teamSig/
	// teamInit the leader's last dealt membership.
	walking   bool
	placeGoal [3]float32
	// shot is the running 0x7C7AB0 shot chain (ai_shoot.go).
	shot     shotChain
	teamSig  uint64
	teamInit bool

	// Effects holds the AM2 effects scheduled by the last clip started
	// (animation.EffectsForClip); clipEffects spawns their emitters.
	Effects []animation.ScheduledEffect
}

const (
	aiActionIdle   = 0
	aiActionAttack = 8 // 0x510F80 attack-action set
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
		// The AI draws from the one gameplay stream 0xA45FA8 (0x590540), the
		// same generator as combat, the script VM and the drops [C i21 Q4.19],
		// not a private stream.
		ps: ps, cb: ps.cb, rng: e.RNG.Sim, ents: map[int]*aiEnt{}, hero: int(ps.recno),
		Executed: map[int]int{},
		names:    e.loadAINames(),
	}
	// 0x560D80 tests the ray against the .por anti-portals and the gate quads
	// only (0x530F20), not the nav mesh (search_los.go).
	rt.los = rt.searchRay
	rt.RecruitHook = rt.recruitOne
	rt.mission = e.missionNumber
	rt.items, _ = resources.LoadItems(e.FS)
	gp, err := resources.LoadGameplay(e.FS, false)
	if err == nil {
		rt.idle2Ch, rt.idle3Ch = gp.Idle2Ch, gp.Idle3Ch
	}
	if e.aiTracePath != "" {
		if tr, err := newAITracer(e.aiTracePath); err == nil {
			rt.tr = tr
		} else {
			slog.Warn("ai-trace: cannot open file", "path", e.aiTracePath, "err", err)
		}
	}
	rt.attachPaths(gp) // path_block.go
	rt.wireTracks()    // unit_tracks.go
	if ps.cb != nil {
		ps.cb.onHit, ps.cb.onKnockdown = rt.onHit, rt.onKnockdown
		ps.cb.onBlast = func(v *cunit) { rt.bumpAtk(v, 10, false) } // 0x505650
		ps.cb.heal = rt.autoHeal
		ps.cb.cancelOrders = rt.cancelOrders
	}
	if sc := ps.mp.script; sc != nil && sc.unitsHost != nil {
		sc.unitsHost.TaskSet = rt.onTaskSet
		sc.unitsHost.Orders = orderHooks{Give: rt.scriptGiveOrder, StopAll: rt.stopAllOrder, Pending: rt.orderPending, Skip: rt.skipOrder}
		sc.unitsHost.ItemHook = rt.SearchItemEx
		sc.unitsHost.SearchHook = rt.scriptSearch
		if ps.cb != nil {
			sc.unitsHost.DeadHook = ps.cb.setUnitDead
		}
		sc.unitsHost.TargetHook = func(u, t int) {
			if en := rt.ents[u]; en != nil {
				old := en.target
				en.target = t
				rt.traceTarget(u, old, t, "script set_target (builtin 0x6558D0)")
			}
		}
	}
	ps.mp.onAction = func(a *missionActor, act *animation.Action) {
		ps.mirrorAction(int(a.recno), act)
		ps.startSlash(a.recno, act) // 0x501190 -> 0x687500 (render_actor_fx.go)
	}
	ps.mp.simRand, ps.mp.isMain = rt.Rand, ps.isMain
	rt.handModel = func(name string) *weaponModel { // shot arrow models (hero_shot_swap.go)
		if ps.pv == nil || ps.pv.stage == nil {
			return nil
		}
		return e.weaponsFor(ps.pv.stage).load(name)
	}
	rt.shotClips = shotClipIndex{}
	for _, a := range ps.mp.actors {
		rt.addActor(a)
		rt.shotClips.of(a)
	}
	rt.ents[rt.hero] = &aiEnt{rec: rt.hero, nation: ps.heroNation(), typeName: ps.hero.unit.Code,
		noAtkTrig: ps.hero.unit.TriggerMask&1 == 0, stoneTrig: ps.hero.unit.TriggerMask&0x40 != 0}
	sort.Ints(rt.order)
	return rt
}

func (rt *aiRuntime) addActor(a *missionActor) {
	en := &aiEnt{rec: int(a.recno), act: a, nation: a.nation, typeName: a.unit.Code,
		noAtkTrig: a.unit.TriggerMask&1 == 0, stoneTrig: a.unit.TriggerMask&0x40 != 0}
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
	for _, o := range rt.pendingOrders[en.rec] {
		en.queue.Add(o)
	}
	delete(rt.pendingOrders, en.rec)
	if en.hasRow && en.aiID != 0 {
		rt.order = append(rt.order, en.rec)
	}
}

// postOrder is 0x4BAC60 on unit u: queued now when the unit's actor is
// known, else when it joins (addActor).
func (rt *aiRuntime) postOrder(u int, o ai.Order) {
	rt.traceOrderPost(u, o)
	if en, ok := rt.ents[u]; ok {
		en.queue.Cur = en.cur
		en.queue.Add(o)
		return
	}
	if rt.pendingOrders == nil {
		rt.pendingOrders = map[int][]ai.Order{}
	}
	rt.pendingOrders[u] = append(rt.pendingOrders[u], o)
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
	if n <= 0 || rt.rng == nil {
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
	var o [2]float32
	if rt.ps.mp.stage != nil {
		o = rt.ps.mp.stage.Origin
	}
	return o[0] + p[0], o[1] + p[1], p[2]
}

func (rt *aiRuntime) Dist(a, b int) float32 {
	pa, pb := rt.stagePos(rt.get(a)), rt.stagePos(rt.get(b))
	return float32(math.Hypot(float64(pa[0]-pb[0]), float64(pa[1]-pb[1])))
}

func (rt *aiRuntime) Target(u int) int   { return rt.get(u).target }
func (rt *aiRuntime) SetTarget(u, t int) { rt.get(u).target = t }

func (rt *aiRuntime) hostile(a, b *aiEnt) bool {
	na, nb := rt.nation(a), rt.nation(b)
	// 0x5094D0(A,B): only B's nation must be non-zero [C i4 section 4].
	return nb != 0 && rt.ps.nationsHostile(na, nb)
}

func (rt *aiRuntime) nation(unit *aiEnt) int16 {
	return rt.ps.unitNation(int32(unit.rec), unit.nation)
}

// Search implements search_for_unit (0x54B480, i4 section 7) for the filters
// that need only positions: "T" (current target), "P" (main character),
// "E" (hostile non-siege living units in range with line of sight) and "S"
// (hostile siege units); "E" / "S" run through SearchEx (ai_search.go) with
// the extra arguments zero. The second letter 'P' restricts to a place; other
// second letters are ignored. Letters F, O and the catch-all are not
// implemented and find nothing.
//
// "E": range 0 means 1600. The search writes the unit's target itself
// (i44 Q2): a keep pre-pass returns the current target 96% of the time when
// it is alive, in range and in sight, and clears it otherwise; the scan then
// visits at most cap+1 accepted candidates (cap 2/5/10/20/100 by range) in
// recno order as a stand-in for the grid order [H] (i57 r52), and a final 51% roll
// writes the result (possibly 0) to the target. See searchEnemy.
func (rt *aiRuntime) Search(u int, filter string, r int) (res int) {
	if rt.tr != nil && filter != "" && filter[0] != 'E' && filter[0] != 'S' {
		defer func() { rt.traceSearch(u, filter, r, 0, 0, res) }()
	}
	me := rt.get(u)
	if filter == "" {
		return 0
	}
	switch filter[0] {
	case 'T':
		// 0x54B480: valid(+0x2D7) ? +0x2D7 : 0 -- existence only (0x428B70),
		// no dead and no hostility test (i44 Q1, i48 2). The port keeps a
		// dead unit's entry, so a corpse target is returned until a later 'E'
		// search clears it [H: the original deletes corpse records later].
		if t := rt.ents[me.target]; t != nil {
			return t.rec
		}
	case 'P':
		// The room rule of the common candidate loop applies to 'P' too.
		if h := rt.ents[rt.hero]; h != nil && !h.dead && rt.hero != u && rt.Dist(u, rt.hero) <= float32(searchRange(r)) && !rt.searchRoomSplit(me, h) {
			return rt.hero
		}
	case 'E', 'S':
		return rt.SearchEx(u, filter, r, 0, 0, 0, 0) // ai_search.go
	case 'L':
		// -1 when the unit has no leader or is the leader, else the leader when
		// alive and within range (search_unit.go, i4 section 7).
		return rt.SearchForUnitEx(u, "L", searchRange(r), 0, 0, 0, 0)
	}
	return 0
}

func searchRange(r int) int {
	if r <= 0 {
		return 1600
	}
	return r
}

// candidateCap is the candidate count limit by search range (i4 section 7).
func candidateCap(r int) int {
	switch {
	case r < 200:
		return 2
	case r < 1000:
		return 5
	case r < 2000:
		return 10
	case r < 3000:
		return 20
	}
	return 100
}

// Selection modes of the unit's +0x16B (set_unit_attack_behaviour).
const (
	selNearest = 1
	selWeakest = 2
	selTier    = 3
	selClass   = 4
	selRanking = 5
)

// behaviourMode maps the behaviour string to the +0x16B selection mode;
// NEAREST_ARCHER -> class priority and NEAREST_HIGH_PRIORITY -> ranking
// priority [C i52 0x651690].
func behaviourMode(b string) int {
	switch strings.ToUpper(b) {
	case ai.BehaviourWeakest:
		return selWeakest
	case ai.BehaviourNearestArcher:
		return selClass
	case ai.BehaviourNearestHigh:
		return selRanking
	}
	return selNearest
}

func isArcherClass(c int) bool { return c == rules.ClassArcher || c == rules.ClassCrossbow }

// onHit is the target part of the hit handler 0x75D540 (i44 Q1 W5-W9) plus
// the attack-chance bump (+0x2DF += bump: +10 melee, +5 arrow, only when the
// victim is AI-run, +0x102 != 0 [C i34 1.7]):
//   - melee / throw (events 1, 0x10): the victim takes the attacker only when
//     its own target record is gone (0x428B70; a dead but existing target
//     counts as valid) and its action is not one of 0x1C, 0x49, 0x30, 0x32,
//     0x36, 0x33, 0x39, 0x38;
//   - projectile / area (events 2, 0x40, 0x2000): the victim takes the
//     attacker when its target is gone or dead (0x42D0E0), no action gate;
//     then the victim's leader (0x4216D0, the victim itself when it leads)
//     takes the attacker when the leader's target record is gone;
//   - the attacker takes the victim when its own target is gone or dead.
//
// The hero is not excluded. A running APPROACH_ENEMY or FOLLOW_FORMATION is
// cancelled (0x75D540: both are always pre-emptible by 0x4BB3E0 [C i42 2.1]).
// It runs for every damaging hit, a killing blow included (0x75D540
// l.369-395 / l.511-540: no death test before the writes).
func (rt *aiRuntime) onHit(v, a *cunit, ranged bool, bump int) {
	ev, ea := rt.ents[v.rec], rt.ents[a.rec]
	if rt.tr != nil {
		defer rt.traceRestore(rt.traceCtx(fmt.Sprintf("on-hit 0x75D540 victim=%d attacker=%d ranged=%v", v.rec, a.rec, ranged)))
		for _, e := range []*aiEnt{ev, ea} {
			if e != nil && e.rec == rt.hero {
				old := e.target
				defer func() { rt.traceTarget(rt.hero, old, e.target, "on-hit 0x75D540") }()
			}
		}
	}
	gone := func(t int) bool { return rt.ents[t] == nil }
	goneOrDead := func(t int) bool { e := rt.ents[t]; return e == nil || e.dead }
	if ev != nil {
		if ranged {
			if goneOrDead(ev.target) {
				ev.target = a.rec
			}
		} else if gone(ev.target) && !noRetargetAction(v.action) {
			ev.target = a.rec
		}
	}
	if ea != nil && goneOrDead(ea.target) {
		ea.target = v.rec
	}
	if ranged && ev != nil {
		if le := rt.ents[rt.Leader(v.rec)]; le != nil && gone(le.target) {
			le.target = a.rec
		}
	}
	rt.bumpAtk(v, bump, true)
	if ev != nil && ev.cur != nil && (ev.cur.ID == ai.OrderApproachEnemy || ev.cur.ID == ai.OrderFollowFormation) &&
		ai.CanPreempt(ev.cur.ID, rt.preemptState(ev)) {
		rt.cancelRunning(ev)
	}
}

// aiRun is the unit's +0x102: 1 for every spawned unit, 0 for the hero
// unless the player is in RTS mode (FACTS i8, h4 2.3).
func (rt *aiRuntime) aiRun(rec int) bool {
	if rec != rt.hero {
		return true
	}
	return rt.ps != nil && rt.ps.rts != nil && rt.ps.rts.Active
}

// bumpAtk is the +0x2DF increment of 0x5048B0 / 0x5051E0 (gated on +0x102)
// and of the event-0x4000 path 0x505650 (gate false: no +0x102 test; the keg
// blast of destructible.go, combatSim.kegUnitBlast).
func (rt *aiRuntime) bumpAtk(v *cunit, bump int, gate bool) {
	ev := rt.ents[v.rec]
	if ev == nil || (gate && !rt.aiRun(v.rec)) {
		return
	}
	ev.seed = rules.BumpAtkSeed(ev.seed, bump)
}

// ScenarioIndex is DAT_00A58FA7, the campaign mission number [C i34 1.5].
func (rt *aiRuntime) ScenarioIndex() int {
	if rt.mission == nil {
		return 0
	}
	return rt.mission()
}

// scriptSearch answers the script's search_for_unit for 'E', 'S' and 'T' on
// a unit the runtime knows (SearchForUnitEx), so script and AI searches
// share the target +0x2D7.
func (rt *aiRuntime) scriptSearch(u int, filter string, r, fromLeader, place, a1, a2 int) (int, bool) {
	if rt.ents[u] == nil || filter == "" {
		return 0, false
	}
	switch filter[0] {
	case 'E', 'S', 'T':
		return rt.SearchForUnitEx(u, filter, r, fromLeader, place, a1, a2), true
	}
	return 0, false
}

// Queue hands out u's order queue with the running order marked, so the
// insert 0x4BAC60 can tell the current order from pending ones (ai.OrderQueue.Add).
func (rt *aiRuntime) Queue(u int) *ai.OrderQueue {
	en := rt.get(u)
	en.queue.Cur = en.cur
	return &en.queue
}

// CurrentOrder is the running order id (queue +0x1D), 0 none.
func (rt *aiRuntime) CurrentOrder(u int) int {
	if en := rt.get(u); en.cur != nil {
		return en.cur.ID
	}
	return 0
}

// StopUnit is 0x657610: a living unit stops walking and returns to idle.
func (rt *aiRuntime) StopUnit(u int) {
	en := rt.get(u)
	if en.dead || en.act == nil {
		return
	}
	rt.stopWalk(en)
	en.walking = false
	if a := en.act; a.idle != nil && !rt.idlePlaying(a) {
		rt.playIdle(en)
	}
}

// preemptState is what 0x4BB3E0 reads for the running order of en.
func (rt *aiRuntime) preemptState(en *aiEnt) ai.PreemptState {
	s := ai.PreemptState{Action: en.action, Now: rt.clock}
	if rt.cb != nil {
		if a := rt.cb.actionOf(en.rec); a != 0 {
			s.Action = a
		}
	}
	if en.cur != nil {
		s.Deadline = en.cur.Deadline
	}
	if a := en.act; a != nil {
		s.ClipDone = clipFinished(a)
	}
	s.Airborne = en.airborne // gate 3 of 0x4BB3E0: +0x213 != 1 || clip done [C: i53]
	return s
}

// cancelRunning is 0x4BB660: the running order's cancel body runs (nits.go
// cancelBody: 13, 0x16 and the full 0x4C1670 / 0x4C17A0 bodies of 7 / 8 /
// 9), the order is dropped and the unit stops; for 7 / 8 / 9 the stop is the
// body's own path clear 0x422F10, which 0x4C1670 may skip.
func (rt *aiRuntime) cancelRunning(en *aiEnt) {
	if en.cur == nil {
		return
	}
	rt.cancelBody(en)
	rt.cb.endAttack(en.rec)
	rt.cb.setGuard(en.rec, false)
	move := isMoveOrder(en.cur.ID)
	if !move {
		rt.stopWalk(en)
	}
	act := en.action
	en.queue.Remove(en.cur.ID)
	en.cur, en.started, en.attacking, en.action, en.walking = nil, false, false, aiActionIdle, false
	if move {
		en.action = act // the body's idle request stands
	}
}

// onKnockdown is 0x509000's "+0x2DF <<= 1".
func (rt *aiRuntime) onKnockdown(v *cunit) {
	if ev := rt.ents[v.rec]; ev != nil && !v.hero {
		ev.seed = rules.KnockdownAtkSeed(ev.seed)
	}
}

func (rt *aiRuntime) SetMode(u int, m ai.Mode)     { rt.get(u).mode = m }
func (rt *aiRuntime) Mode(u int) ai.Mode           { return rt.get(u).mode }
func (rt *aiRuntime) SetBehaviour(u int, b string) { rt.get(u).behaviour = b }
func (rt *aiRuntime) SetState(u int, s string)     { rt.get(u).state = s }
func (rt *aiRuntime) Range(u, kind int) int        { return rules.UnitRange(rt.get(u).class, kind) }
func (rt *aiRuntime) AtkChance(u int) int          { return rules.AtkChance(rt.get(u).seed, rt.cb.AIDifficul) }
func (rt *aiRuntime) AtkSeed(u int) int            { return rt.get(u).seed }
func (rt *aiRuntime) SetAtkSeed(u, v int)          { rt.get(u).seed = rules.AtkSeed16(v) }
func (rt *aiRuntime) DefChance(u int) int          { return rt.cb.DefChance }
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

// CanEnergyAttack is can_energy_attack 0x652C10: the hostile-to-hero
// shortcut, else the EP / HP costs and the ENGATK row and skill gate
// (playSession.energyGate, attack_gates.go).
func (rt *aiRuntime) CanEnergyAttack(u int) bool {
	if rt.cb.get(u) == nil {
		return false
	}
	return rt.HostileToHero(u) || rt.gateSession().energyGate(u)
}

// CanRush is 0x652B00: the hostile-to-hero shortcut, else the RUSH row and
// skill gate (playSession.rushGate).
func (rt *aiRuntime) CanRush(u int) bool {
	if rt.cb.get(u) == nil {
		return false
	}
	return rt.HostileToHero(u) || rt.gateSession().rushGate(u)
}

// gateSession is the session the attack gates read: the play session on the
// live path; an AI runtime without one (unit fixtures) reads the rows of its
// own combat units and has no skill tables (no mission script).
func (rt *aiRuntime) gateSession() *playSession {
	if rt.ps != nil {
		return rt.ps
	}
	return &playSession{cb: rt.cb, recno: -1}
}
func (rt *aiRuntime) RefillEnergy(u int) {
	if cu := rt.cb.get(u); cu != nil {
		cu.ep = rt.cb.effMaxE(cu) // 0x523700 getter, enhancers included
		rt.cb.syncRecord(cu)
	}
}

// PlaceReached is is_unit_inside_place 0x653F30 [C i59 Q1]: valid place, valid
// unit (dead ones still in the table count), position inside the inclusive
// 3-D box of place +0x3A.
func (rt *aiRuntime) PlaceReached(place, u int) bool {
	return rt.searchPlaceValid(place) && rt.searchInPlace(place, rt.get(u))
}

// SetUnitDead is 0x656410 (set_unit_dead) [C i59 Q2]: see combatSim.setUnitDead.
func (rt *aiRuntime) SetUnitDead(u int) {
	if rt.cb == nil || !rt.cb.setUnitDead(u) {
		return
	}
	if en := rt.ents[u]; en != nil && rt.cb.dead(u) {
		rt.stopWalk(en)
		en.walking = false
		en.dead = true
	}
}

// CutSceneActive is 0x4301C0: the cut-scene control byte ctl+0x744
// (WorldState.Cut.Active, set_cut_scene_flag / start_cut_scene) [C: h3 Type
// 12, FACTS i8].
func (rt *aiRuntime) CutSceneActive() bool {
	if rt.ps == nil || rt.ps.mp == nil || rt.ps.mp.script == nil {
		return false
	}
	return rt.ps.mp.script.State().Cut.Active
}

// CanProcessInCutScene is the unit's +0x2E byte (set_unit_can_process_in_cut_scene
// 0x653640) [C: h3 +0x02E].
func (rt *aiRuntime) CanProcessInCutScene(u int) bool {
	r := rt.rec(u)
	return r != nil && r.CanProcessInCutScene()
}

// EngineItemClass is the class test of the cannon dispatcher 0x543800 (l.41-45):
// unit +0x309 is the unit's own model instance (built by 0x52B970, whose only
// caller is the unit show 0x442820, and copied to the active model +0x2F5),
// model +0x5C its physics body handle and 0x6AF310(handle)+4 the body type.
// 0x543800 gives range 2500 for body type 0xB (CROSSBOW, unit kind 6), else
// 1600. So this is the unit's current body type (bodyTypeOf); 0 when the unit
// record is gone (no model, +0x309 == 0).
func (rt *aiRuntime) EngineItemClass(u int) int {
	r := rt.rec(u)
	if r == nil {
		return 0
	}
	special := ""
	if rt.ps.mp.script != nil {
		if d, ok := rt.engineDef(u); ok {
			special = d.Raw["special"]
		}
	}
	freed := false
	if a := rt.ps.mp.actorByRecno(int32(u)); a != nil {
		freed = a.cartFreed
	}
	return bodyTypeOf(special, u == rt.hero, rdI16(r.Raw[:], unitOffRider) != 0, freed)
}

func (rt *aiRuntime) HostileToHero(u int) bool { return rt.hostile(rt.get(u), rt.get(rt.hero)) }
func (rt *aiRuntime) HeroAlive(u int) bool     { return u != rt.hero && !rt.get(rt.hero).dead }
func (rt *aiRuntime) EnemyAttackingMe(u, e int) bool {
	return rt.get(e).attacking && rt.get(e).target == u
}

// TargetGone is the target test of the RTS attack tasks. For an item it is
// 0x425D50(item) = (0x41B3F0(item) == 0), the item record does not exist
// (0x544690 l.28, 0x5450B0 l.11, 0x535A20 l.26): the port's AI item ids are
// the structure set, so an item is gone when it has no live structure.
func (rt *aiRuntime) TargetGone(t int, item bool) bool {
	if item {
		return rt.structByID(t) == nil
	}
	en, ok := rt.ents[t]
	return !ok || en.dead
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

var comboNames = []string{ai.ComboA, ai.ComboAA, ai.ComboAAA, ai.ComboAAAA, ai.ComboAAAB, ai.ComboB, ai.ComboAAB}

// ComboID numbers the combo strings 1..7 (0x6511F0 returns the action-table
// combo id; the engine only needs a stable round trip).
func (rt *aiRuntime) ComboID(s string) int {
	for i, c := range comboNames {
		if c == s {
			return i + 1
		}
	}
	return 0
}

var _ ai.World = (*aiRuntime)(nil)

// ---- tick ------------------------------------------------------------------

// tick runs one logic tick: expire and execute queued orders, then let every
// idle unit think (ai.Update). Units with pending orders do not think.
func (rt *aiRuntime) tick(dtMs int) {
	rt.clock += uint32(dtMs)
	rt.dt = dtMs
	for rec, en := range rt.ents {
		en.dead = rt.cb.dead(rec)
	}
	rt.updateFormations()
	if rt.ps != nil {
		rt.ps.followRiders() // ridden horses follow their riders (ride_play.go)
	}
	for _, rec := range rt.order {
		en := rt.ents[rec]
		if en.dead {
			en.shot = shotChain{}
			continue
		}
		rt.stepShot(en) // the 0x7C7AB0 shot chain runs from the action state
		rt.landLatch(en)
		if rt.cb.busy(rec) {
			en.airborne = false // the hit/knock/die request clears +0x213 [C: i53]
		}
		if orderGateAction(rt.cb.actionOf(rec)) {
			// 0x4BAF80 (dis 0x4BAFE5-0x4BB02D): in 0x40-0x42, 0x3C, 0x29 or
			// 0x4E no executor runs; the running order is kept (its deadline
			// is its executor's, tested once the pause ends) and only the
			// pending queue entries expire (0x4BAEE0 loop).
			if en.cur != nil {
				en.queue.ExpireKeep(rt.clock, en.cur.ID)
			} else {
				en.queue.Expire(rt.clock)
			}
			// The think cadence 0x49D810 still runs: the melee preamble's
			// hit test (an IDLE task with p1 0 ends when hit) needs it [C].
			rt.traceThinkBegin(rec)
			thought := ai.Update(rt, rec, &en.think, en.hasRow, en.aiID, en.interval, nil)
			if thought {
				rt.Thinks++
				en.think.ForceThink = false
			}
			rt.traceThinkEnd(en, thought)
			continue
		}
		if en.cur != nil && en.cur.ID == ai.OrderBlock {
			en.queue.ExpireKeep(rt.clock, ai.OrderBlock) // the BLOCK executor ends itself
		} else if en.cur != nil && en.started && en.attacking && attackAction(rt.cb.actionOf(rec)) {
			// A running swing owns its clip through completion. Expiring
			// the executor early strands the swing and blocks approach.
			en.queue.ExpireKeep(rt.clock, en.cur.ID)
		} else if en.cur != nil && en.cur.ID == ai.OrderShoot && en.shot.move != "" {
			en.queue.ExpireKeep(rt.clock, ai.OrderShoot) // held while the shot chain runs [H] (i57 r53)
		} else {
			en.queue.Expire(rt.clock)
		}
		if a := en.act; a != nil && a.mover == nil && a.idle != nil && a.anim != nil && !en.attacking && en.shot.move == "" && !rt.reactionOwnsClip(a) {
			if en.cur == nil && a.anim.Finished() && rt.idlePlaying(a) {
				rt.playIdle(en) // a non-looping IDLE2/IDLE3 ended: pick the next idle
			} else if rt.locomotionPlaying(a) {
				rt.playIdle(en) // stationary with no mover: return to IDLE (0x508B90)
			}
		}
		rt.aiRootMotion(en)
		if rt.tr != nil {
			rt.tr.ctx = "exec"
		}
		rt.execute(en)
		rt.traceThinkBegin(rec)
		thought := ai.Update(rt, rec, &en.think, en.hasRow, en.aiID, en.interval, nil)
		if thought {
			rt.Thinks++
			en.think.ForceThink = false
		}
		rt.traceThinkEnd(en, thought)
	}
	rt.traceTick()
}

func (rt *aiRuntime) pop(en *aiEnt) {
	rt.Executed[en.cur.ID]++
	rt.cb.endAttack(en.rec)
	rt.cb.setGuard(en.rec, false)
	en.queue.Remove(en.cur.ID)
	en.cur, en.started, en.attacking, en.action, en.walking = nil, false, false, aiActionIdle, false
	if a := en.act; a != nil && a.mover == nil && a.idle != nil && !rt.idlePlaying(a) {
		rt.playIdle(en)
	}
}

func (rt *aiRuntime) locomotionPlaying(a *missionActor) bool {
	if a == nil || a.anim == nil {
		return false
	}
	_, c, ok := a.anim.Clip()
	if !ok {
		return false
	}
	if a.pathClip != nil && c.Name == a.pathClip.Clip.Name {
		return true
	}
	if a.run != nil && c.Name == a.run.Clip.Name {
		return true
	}
	if w := clipFor(a, animation.ActionKey{Position: "STAND", Movement: "WALK"}); w != nil && c.Name == w.Clip.Name {
		return true
	}
	return false
}

func (rt *aiRuntime) idlePlaying(a *missionActor) bool {
	_, c, ok := a.anim.Clip()
	if !ok || a.idle == nil {
		return false
	}
	if c.Name == a.idle.Clip.Name {
		return true
	}
	for _, m := range []string{"IDLE2", "IDLE3"} {
		if v := clipFor(a, animation.ActionKey{Position: "STAND", Movement: m}); v != nil && c.Name == v.Clip.Name {
			return true
		}
	}
	return false
}

// defIdle2Ch / defIdle3Ch are the shipped GAMEPLAY IDLE2_CH / IDLE3_CH, used
// when GAMEPLAY.RES is unavailable.
const defIdle2Ch, defIdle3Ch = 0.2, 0.4

// reactionOwnsClip implements the action refusal in 0x501190. The
// executor and path planner can still run during a flinch, but a looping
// locomotion clip must never replace the one-shot that releases combat.
func (rt *aiRuntime) reactionOwnsClip(a *missionActor) bool {
	if a == nil || rt.cb == nil {
		return false
	}
	u := rt.cb.units[int(a.recno)]
	if u == nil {
		return false
	}
	return orderGateAction(u.action) || u.action == rules.ActionDie ||
		(u.action >= 0x23 && u.action <= 0x28 && u.class != rules.ClassSiege)
}

// playIdle is the return-to-idle clip pick of 0x508B90 / 0x429EC0: IDLE2 /
// IDLE3 / IDLE at 20 / 20 / 60 %. IDLE2 and IDLE3 do not loop (action ids 2
// and 3 are in the default arm of 0x4FF9F0); tick restarts the pick when they
// end. A unit lacking the variant row plays plain IDLE [H] (i57 r54).
func (rt *aiRuntime) playIdle(en *aiEnt) {
	if rt.reactionOwnsClip(en.act) {
		return
	}
	a := en.act
	act := a.idle
	if rt.rng != nil {
		i2, i3 := rt.idle2Ch, rt.idle3Ch
		if i2 == 0 && i3 == 0 {
			i2, i3 = defIdle2Ch, defIdle3Ch
		}
		switch animation.IdleVariant(rt.rand01(), i2, i3) {
		case 2:
			if v := clipFor(a, animation.ActionKey{Position: "STAND", Movement: "IDLE2"}); v != nil {
				act = v
			}
		case 3:
			if v := clipFor(a, animation.ActionKey{Position: "STAND", Movement: "IDLE3"}); v != nil {
				act = v
			}
		}
	}
	id, _ := animation.ActionID(act.Row.Movement)
	a.anim.Play(act.Library, act.Clip, clipStart(a.anim, act, animation.LoopForAction(id), false, rt.Rand, rt.ps.isMain(a.recno)))
	rt.ps.mirrorAction(en.rec, act)
}

// mirrorAction is 0x459970 as the set-action 0x501190 runs it on every action
// start of every unit, the hero included: 0x501190 passes the address of its
// own first argument, the new ACTION id (dis 0x5011B4..0x5011C7), not an order
// id. When the unit has a valid linked unit (+0x1F9, the driver of a cart, set
// by set_unit_ride_cart 0x6559E0 -> 0x51A250), that unit is set to IDLE (1) ->
// CA_IDLE 0x68, WALK (0xA) -> CA_WALK 0x6A, RUN / T_LEFT / T_RIGHT (0xB..0xD)
// -> CA_RUN 0x69 (i48 3). The linked unit's actor plays the clip when it has
// the row [H: a unit lacking the row keeps its clip].
func (ps *playSession) mirrorAction(rec int, act *animation.Action) {
	if ps == nil || ps.cb == nil || act == nil {
		return
	}
	id, ok := animation.ActionID(act.Row.Movement)
	if !ok {
		return
	}
	cu := ps.cb.units[rec]
	if cu == nil || !ps.cb.mirrorLinked(cu, id) {
		return
	}
	r := ps.cb.record(cu)
	if r == nil || ps.mp == nil {
		return
	}
	mirrored, _ := linkedMirrorAction(id)
	la := ps.mp.actorByRecno(int32(rdI32(r.Raw[:], unitOffLinkTarget)))
	if la == nil {
		return
	}
	name := map[int]string{0x68: "CA_IDLE", 0x69: "CA_RUN", 0x6A: "CA_WALK"}[mirrored]
	if v := clipFor(la, animation.ActionKey{Movement: name}); v != nil && la.anim != nil {
		la.anim.Play(v.Library, v.Clip, clipStart(la.anim, v, animation.LoopForAction(mirrored), false, ps.simRand(), ps.isMain(la.recno)))
	}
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
//
// The loop flag comes from the 0x4FF9F0 action-id table (animation.LoopForAction).
// The caller's loop argument forces a loop for locomotion clips (WALK / RUN
// 0x0A / 0x0B are loop ids in that table anyway); GUARD 0x2B is started
// without it (0x4BF240 -> 0x501190 -> 0x4FF9F0: no loop; 0x7C7AB0 l.277-279
// holds the finished clip).
func (rt *aiRuntime) playClip(en *aiEnt, act *animation.Action, loop bool) {
	rt.playClipOpts(en, act, loop, false)
}

// playRootClip starts an attack clip whose root travel moves the unit
// (0x417F20 pins the clip, 0x52DAA0 applies the travel; aiRootMotion).
func (rt *aiRuntime) playRootClip(en *aiEnt, act *animation.Action) {
	rt.playClipOpts(en, act, false, true)
	en.rootMs = 0
}

func (rt *aiRuntime) playClipOpts(en *aiEnt, act *animation.Action, loop, pin bool) {
	id, _ := animation.ActionID(act.Row.Movement)
	loop = loop || animation.LoopForAction(id)
	// 0x501190 begins with 0x459970: the new action id is mirrored onto the
	// linked unit (mirrorAction).
	rt.ps.mirrorAction(en.rec, act)
	en.act.anim.Play(act.Library, act.Clip, clipStart(en.act.anim, act, loop, pin, rt.Rand, rt.ps.isMain(en.act.recno)))
	en.Effects = effectsOf(act)
	rt.ps.fx().clipEffects(en.act, en.Effects, loop) // 0x5ABE30 effect list (particles.go)
	rt.ps.startSlash(en.act.recno, act)              // 0x501190 -> 0x687500 (render_actor_fx.go)
	rt.ps.audio.actionSounds(en.rec, en.act.pos, act, false)
}

// effectsOf lists the AM2 effects a clip schedules when it starts
// (animation.EffectsForClip, 0x5ABE30); clipEffects (particles.go) spawns
// the emitters.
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
			id := en.cur.ID
			rt.orderEndBody(en, *en.cur) // the deadline end 0x4C1670 / 0x4C17A0
			act := en.action
			en.cur, en.started, en.attacking, en.action = nil, false, false, aiActionIdle
			if isMoveOrder(id) {
				en.action = act // the body's idle request stands
			}
			rt.expired(en, id)
		}
		return
	}
	if en.cur != nil && en.cur.ID != h.ID && en.queue.Has(en.cur.ID) && h.Prio > en.cur.Prio {
		// 0x4BAF80: a strictly higher-priority head replaces the running order
		// only when 0x4BB3E0 allows it, and the replaced order is cancelled
		// (0x4BB660) [C i42 2.1]; otherwise the running order goes on.
		if !ai.CanPreempt(en.cur.ID, rt.preemptState(en)) {
			h = *en.cur
		} else {
			rt.cancelRunning(en)
		}
	}
	if en.cur != nil && en.cur.ID != h.ID && !en.queue.Has(en.cur.ID) {
		// The running order left the queue by its deadline (Expire) while
		// another waits: run its deadline end (0x4C1670 for 7 / 8, 0x4C17A0
		// for 9) and stop any stale mover from an expired walk/approach order
		// (0x4378A0 / 0x4C1390 / 0x4C14E0) so moveReady (0x508AB0) does not
		// block the next order.
		rt.orderEndBody(en, *en.cur)
		if !isMoveOrder(en.cur.ID) {
			rt.stopWalk(en)
		}
	}
	if en.cur == nil || en.cur.ID != h.ID {
		o := h
		en.cur, en.started, en.attacking, en.action, en.walking = &o, false, false, aiActionIdle, false
	}
	o := en.cur
	if o.Restart {
		// 0x4BAC60 -> 0x4378A0: APPROACH_ENEMY re-issued with new params:
		// the unit stops, idles, and the executor starts over.
		o.Restart = false
		rt.stopWalk(en)
		en.started, en.attacking, en.action, en.walking = false, false, aiActionIdle, false
		if a.mover == nil && a.idle != nil && !rt.idlePlaying(a) {
			rt.playIdle(en)
		}
	}
	// These executors start an action and record that it started in
	// the same step. A refused start during a flinch (0x23..0x28) must not
	// overwrite the reaction clip or consume the order; set-H actions
	// (0x40..0x42, 0x3C, 0x29, 0x4E) are gated in tick (0x4BAF80) or ended
	// by the executors themselves when invoked directly.
	switch o.ID {
	case ai.OrderJump, ai.OrderMove, ai.OrderShift, ai.OrderSpecialMovement, ai.OrderBlock, ai.OrderDownAttack, ai.OrderEnergyAttack, ai.OrderRushAttack:
		if !rt.inH(en) && rt.reactionOwnsClip(a) {
			return
		}
	}
	switch o.ID {
	case ai.OrderShoot:
		rt.shootOrder(en, o) // 0x4BD090 (ai_shoot.go)
	case ai.OrderComboAttack:
		rt.comboChain(en, o)
	case ai.OrderDownAttack, ai.OrderEnergyAttack, ai.OrderRushAttack:
		if !en.started {
			en.started = true
			key, action := animation.ActionKey{Position: "STAND", Movement: "ATTACK", Combo: ai.ComboA}, 0x1C
			switch o.ID {
			case ai.OrderDownAttack:
				key, action = animation.ActionKey{Movement: "DOWNATK"}, 0x22
			case ai.OrderEnergyAttack:
				key, action = animation.ActionKey{Movement: "ENGATK"}, 0x1E
			case ai.OrderRushAttack:
				key, action = animation.ActionKey{Movement: "RUSH"}, 0x53
			}
			act := clipFor(a, key)
			if act == nil { // missing special row: plain strike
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
					ep, hp := rules.EnergyAttackCost(rt.cb.cc, rt.cb.effMaxE(cu), rt.cb.effMaxH(cu), rt.cb.epConsume(cu))
					if !rules.CanEnergyAttack(cu.ep, cu.hp, ep, hp) {
						rt.pop(en)
						return
					}
					cu.ep -= ep
					cu.hp -= hp
					rt.cb.syncRecord(cu)
				}
			}
			if o.ID == ai.OrderRushAttack && action == 0x53 {
				// 0x4BCDB0: cost = ENERGY_PT * epConsume / 100 for a unit with
				// equipment; fewer EP ends the order, else it is charged.
				if cu := rt.cb.get(en.rec); cu != nil {
					cost := rules.RushCost(act.Row.EnergyPt, rt.cb.epConsume(cu), rt.cb.equipment(cu) != nil)
					if cu.ep < cost {
						rt.pop(en)
						return
					}
					cu.ep -= cost
					rt.cb.syncRecord(cu)
				}
			}
			a.mover = nil
			rt.playRootClip(en, act)
			rt.cb.beginSwing(en.rec, action, act)
			en.attacking, en.action = true, aiActionAttack
			return
		}
		if a.anim.Finished() || (rt.cb != nil && rt.cb.get(en.rec) != nil && !attackAction(rt.cb.actionOf(en.rec))) {
			rt.pop(en)
		}
	case ai.OrderBlock:
		rt.block(en, o)
	case ai.OrderShift:
		rt.shift(en, o)
	case ai.OrderApproachEnemy:
		rt.approachEnemy(en, o)
	case ai.OrderMoveToTarget, ai.OrderMoveToRelative, ai.OrderApproachItem:
		rt.walk(en, o)
	case ai.OrderIdle:
		// Held until the deadline.
	case ai.OrderTurn:
		rt.turn(en, o)
	default:
		if !rt.execT3(en, o) {
			rt.pop(en) // no executor for this id: popped as a no-op
		}
	}
}

// turnStepDeg is TURN_ANG (6 degrees) per nominal 33 ms tick: the rate the
// original turns a unit toward its desired facing [H: the AI executor 0x49CEF0
// only sets the desired facing, the rate is the locomotion's].
const turnStepDeg = 6

// turnDoneDeg: 0x49CEF0 ends the order when the remaining angle is under 2
// degrees.
const turnDoneDeg = 2

// turn is TURN 0x49CEF0: P[0] is the signed rotation from the heading when the
// order was issued; the unit turns toward it at turnStepDeg per nominal tick
// until within 2 degrees. The queue deadline ends a turn that did not finish.
func (rt *aiRuntime) turn(en *aiEnt, o *ai.Order) {
	a := en.act
	if !en.started {
		en.started = true
		en.turnGoal = float32(math.Mod(float64(a.heading)+float64(o.P[0])+720, 360))
		a.mover = nil
	}
	diff := math.Abs(float64(wrap180(en.turnGoal - a.heading)))
	if diff < turnDoneDeg {
		rt.pop(en)
		return
	}
	a.heading = physics.TurnToward(a.heading, en.turnGoal, turnStepDeg*rt.step())
	a.place()
}

// lastDt is the dt of the tick being executed, in ms.
func (rt *aiRuntime) step() float32 { return physics.TickScale(rt.dt) }

// speed is the unit's per-33 ms-tick speed for gait g including the
// distance-class catch-up factor of 0x4F0B50 (1.4/1.8 for units far from the
// controlled hero; the hero itself is class 1) [C].
func (rt *aiRuntime) speed(en *aiEnt, g physics.Gait) float32 {
	a := en.act
	dx, dy := a.pos[0]-rt.ps.pos[0], a.pos[1]-rt.ps.pos[1]
	class := physics.DistanceClass(dx*dx+dy*dy, en.rec == rt.hero, true)
	return physics.SpeedClass(a.unit, g, class)
}

// landLatch is the 0x52DAA0 tail (l.520): a unit whose +0x213 latch is set
// and whose action is no longer JUMP 0x1A requests DOWN 0x18, which clears
// the latch [C]. The port has no IDLEUP 5 stage: the jump clip's end is the
// action leaving 0x1A, and the DOWN clip is not played [H] (i57 r55).
func (rt *aiRuntime) landLatch(en *aiEnt) {
	if !en.airborne {
		return
	}
	if en.action != 0x1A || en.act == nil || clipFinished(en.act) {
		en.airborne = false
	}
}

// shift is SHIFT 0x4BF780: P[0] 1..4 starts MOVE_L 0x0E / MOVE_R 0x0F / MOVE_B
// 0x10 / JUMP_B 0x15 (rules.ShiftAction); the order ends when the clip is done
// or the deadline passed (the original then returns to idle). The clips carry
// no root motion in this port, so the unit slides along the shift direction at
// the unit's shift speed (JUMP_B twice that [H] (i57 r56)).
func (rt *aiRuntime) shift(en *aiEnt, o *ai.Order) {
	a := en.act
	if !en.started {
		en.started = true
		en.airborne = false // 0x4BF780 @0x4BF8B7: 0x500D10(0)
		action, ok := rules.ShiftAction(o.P[0])
		var act *animation.Action
		if ok {
			act = clipFor(a, animation.ActionKey{Movement: shiftClip[action]})
		}
		if act == nil {
			rt.pop(en)
			return
		}
		a.mover = nil
		rt.playClip(en, act, false)
		en.action = action
		return
	}
	if a.anim.Finished() || a.anim.Looping() || o.Deadline < rt.clock {
		rt.pop(en)
		return
	}
	var gait physics.Gait
	var off float32
	switch en.action {
	case rules.ActionMoveL:
		gait, off = physics.ShiftLeft, 90
	case rules.ActionMoveR:
		gait, off = physics.ShiftRight, -90
	default:
		gait, off = physics.ShiftBack, 180
	}
	spd := rt.speed(en, gait) * rt.step()
	if en.action == rules.ActionJumpB {
		spd *= 2
	}
	rt.slide(en, a.heading+off, spd)
}

var shiftClip = map[int]string{rules.ActionMoveL: "MOVE_L", rules.ActionMoveR: "MOVE_R", rules.ActionMoveB: "MOVE_B", rules.ActionJumpB: "JUMP_B"}

// comboChain is COMBO_ATTACK 0x4BBF20 for a foot unit: the order's combo string
// (P[0] -> comboNames) is played one letter at a time. Step k plays the ATTACK
// row whose COMBO is the first k letters; the next step starts once the time
// since the step began reaches the row's END_TIME while the clip is still
// running, and the chain ends when a clip finishes first or the next row is
// missing. The p3 counter (+0x2A) belongs to the mounted branch (0x49) only.
func (rt *aiRuntime) comboChain(en *aiEnt, o *ai.Order) {
	a := en.act
	// 0x4BBF20 l.31-39 / l.130-141: a knock-down (0x40 / 0x41 / 0x42 / 0x3C
	// / 0x29 / 0x4E) or a special attack (0x22, 0x1E-0x21) ends the order
	// (+0x1D = 0, no idle request); a hit reaction 0x23-0x28 holds it until
	// its deadline (+0x3A < clock) ends it; 0x2A or a dead unit (0x42D0E0)
	// ends it.
	switch act := rt.unitAction(en); act {
	case 0x40, 0x41, 0x42, 0x3C, 0x29, 0x4E, 0x22, 0x1E, 0x1F, 0x20, 0x21, 0x2A:
		rt.clearOrder(en)
		return
	case 0x23, 0x24, 0x25, 0x26, 0x27, 0x28:
		en.started, en.attacking, en.action = false, false, aiActionIdle
		if o.Deadline < rt.clock {
			rt.clearOrder(en)
		}
		return
	}
	if en.dead {
		rt.clearOrder(en)
		return
	}
	if en.started && rt.cb != nil {
		if cu := rt.cb.get(en.rec); cu != nil && cu.action != 0x1C {
			// A reaction ended action 0x1C and returned to looping IDLE;
			// match 0x4BBF20 by checking deadline or restarting step 1.
			en.started, en.attacking, en.action = false, false, aiActionIdle
			if o.Deadline < rt.clock {
				rt.clearOrder(en)
				return
			}
		}
	}
	row := func(n int) *animation.Action {
		return clipFor(a, animation.ActionKey{Position: "STAND", Movement: "ATTACK", Combo: en.comboStr[:n]})
	}
	start := func(n int) bool {
		act := row(n)
		if act == nil {
			return false
		}
		a.mover = nil
		rt.playRootClip(en, act)
		rt.cb.beginSwing(en.rec, 0x1C, act)
		en.comboStep, en.comboStart = n, rt.clock
		en.attacking, en.action = true, aiActionAttack
		return true
	}
	if !en.started {
		en.started = true
		en.comboStr = ai.ComboA
		if o.P[0] >= 1 && o.P[0] <= len(comboNames) {
			en.comboStr = comboNames[o.P[0]-1]
		}
		if !start(1) {
			rt.pop(en)
		}
		return
	}
	if a.anim.Finished() {
		rt.pop(en)
		return
	}
	if en.comboStep < len(en.comboStr) {
		cur := row(en.comboStep)
		if cur != nil && rt.clock-en.comboStart >= uint32(cur.Row.EndTime) && row(en.comboStep+1) != nil {
			start(en.comboStep + 1)
		}
	}
}

// blockGraceMs bounds how long a BLOCK is held past its deadline while the
// enemy keeps winding up [H: the original has no bound].
const blockGraceMs = 3000

// windingUp is 0x651430: the target is in ATTACK 0x1C / an energy attack
// 0x1E-0x21 / RUSH 0x53 and I lie within +-90 degrees of its facing.
func (rt *aiRuntime) windingUp(me, t int) bool {
	ta := rt.cb.actionOf(t)
	if ta != 0x1C && !(ta >= 0x1E && ta <= 0x21) && ta != 0x53 {
		return false
	}
	tu, mu := rt.cb.get(t), rt.cb.get(me)
	if tu == nil || mu == nil {
		return false
	}
	a := rt.cb.relAngle(tu, mu)
	return a >= -90 && a <= 90
}

// block is BLOCK 0x4BF240: hold GUARD (0x2B). Once the deadline passed the
// guard drops unless the target is still winding up; the order also ends when
// the target is gone. Ending hands over to the AI at once (0x546970: forced
// think) so the unit follows the block with its attack decision.
func (rt *aiRuntime) block(en *aiEnt, o *ai.Order) {
	a := en.act
	if !en.started {
		en.started = true
		if act := clipFor(a, animation.ActionKey{Position: "STAND", Movement: "GUARD1"}); act != nil {
			a.mover = nil
			rt.playClip(en, act, false) // 0x2B plays once and holds (0x4FF9F0)
		}
		rt.cb.setGuard(en.rec, true)
		return
	}
	t := o.P[0]
	gone := t != 0 && rt.TargetGone(t, false)
	over := rt.clock > o.Deadline && (!rt.windingUp(en.rec, t) || rt.clock > o.Deadline+blockGraceMs)
	if gone || over {
		rt.pop(en)
		en.think.ForceThink = en.hasRow
	}
}

// walk path-finds toward the order's goal and completes on arrival.
func (rt *aiRuntime) walk(en *aiEnt, o *ai.Order) {
	a := en.act
	if o.ID == ai.OrderMoveToTarget || o.ID == ai.OrderMoveToRelative {
		rt.moveToTarget(en, o)
		return
	}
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
	// The goals of these orders do not move: the path is rebuilt only when
	// none runs (0x505DD0 rebuilds an empty path list) [C: i53]. A team copy
	// asks for share mode; the flag is kept by the strict rule of 0x4BFA10
	// (7/8) and 0x4BDBC0 (13) [C i65 1].
	first := !en.started
	if first || a.mover == nil {
		en.started = true
		en.goal = goal
	}
	gd := [3]float32{goal[0] - a.pos[0], goal[1] - a.pos[1], goal[2] - a.pos[2]}
	// 0x4BDBC0: budget 500, 1000 for ranking > 2 and 3-D d^2 >= 2250000.
	st := rt.pathRequest(en, o, goal, first, rankedBudget(en, gd[0]*gd[0]+gd[1]*gd[1]+gd[2]*gd[2]))
	if st == ai.PathNoRoute {
		rt.pop(en) // unreachable or already there
		return
	}
	rt.keepShare(en, o, st)
}

// moveToTarget is MOVE_TO_TARGET 7 / MOVE_TO_RELATIVE 8, 0x4BFA10 (goal =
// p1..p3, plus the unit position for 8, 0x4BAF80) [C dq 0x4BFA10, i67 Q3b].
// The deadline end (+0x3A < clock -> 0x4C1670) is the queue's (execute).
// Only while 0x508AB0 holds (moveReady):
//   - arrival: planar d² <= REACH_DT², (2·REACH_DT)² for a rider, a class-8
//     unit or distance class +0x22 >= 2 (reach) -> 0x4C1670 (orderEndBody);
//   - +0x3C9 = the 4th parameter (+0x2E) when non-zero, then 0x505DD0;
//     status 3 keeps the order (only the share flag rule applies).
//
// The hit / knock / die test at its top is unreachable: 0x4BAF80 runs no
// executor in those actions (tick, orderGateAction).
func (rt *aiRuntime) moveToTarget(en *aiEnt, o *ai.Order) {
	if !rt.moveReady(en) {
		return
	}
	a := en.act
	var goal [3]float32
	if o.ID == ai.OrderMoveToTarget {
		org := rt.ps.mp.stage.Origin
		goal = [3]float32{float32(o.P[0]) - org[0], float32(o.P[1]) - org[1], float32(o.P[2])}
	} else {
		goal = [3]float32{a.pos[0] + float32(o.P[0]), a.pos[1] + float32(o.P[1]), a.pos[2] + float32(o.P[2])}
	}
	// The radius test reads the stored distance class +0x22 (storeDistClasses,
	// dist_class.go): REACH_DT for a unit on foot, not class 8 and +0x22 < 2,
	// else 2·REACH_DT (dis 0x4BFA10 l.33-45).
	reach := float32(reachDT)
	if (rt.ps != nil && rt.ps.mountOf(en.rec) != 0) || en.class == rules.ClassSiege || rt.storedDistClass(en) >= 2 {
		reach = 2 * reachDT
	}
	if sqDist2(goal[0], goal[1], a.pos[0], a.pos[1]) <= reach*reach {
		rt.orderEndBody(en, *o) // 0x4C1670
		rt.clearOrder(en)
		return
	}
	if o.P[3] != 0 && rt.ps != nil {
		rt.ps.setUnitTrackID(en.rec, o.P[3]) // +0x3C9 = order +0x2E before 0x505DD0
	}
	first := !en.started
	if first || a.mover == nil {
		en.started = true
		en.goal = goal
	}
	// 0x4BFA10: budget 500, 1000 for ranking > 2 and planar d^2 >= 2250000.
	budget := rankedBudget(en, sqDist2(goal[0], goal[1], a.pos[0], a.pos[1]))
	rt.keepShare(en, o, rt.pathRequest(en, o, goal, first, budget))
	if a.mover != nil {
		en.action = aiActionIdle // the walk: the port has no walk action id (moveReady)
	}
}

// isMoveOrder: orders 7 / 8 / 9, whose ends are the full bodies 0x4C1670 /
// 0x4C17A0 (orderEndBody, idle request included).
func isMoveOrder(id int) bool {
	return id == ai.OrderMoveToTarget || id == ai.OrderMoveToRelative || id == ai.OrderMoveOnTrack
}

// clearOrder clears the running order (+0x1D = 0) and nothing else: no idle
// request, the unit's action and combat state (swing, guard) stay. Used after
// the end bodies of 7 / 8 / 9 and for the silent ends of 0x4BBF20.
func (rt *aiRuntime) clearOrder(en *aiEnt) {
	rt.Executed[en.cur.ID]++
	en.queue.Remove(en.cur.ID)
	en.cur, en.started, en.attacking, en.walking = nil, false, false, false
}

// approachEnemy is APPROACH_ENEMY 0x4BD420 [C: i53; dis 0x4BD5D2-0x4BD6A6].
// P = (target, p1, p2, slot flag +0x2E). Every tick:
//   - a unit in 8, 0x19, 0x1C-0x22, 0x46, 0x49 or 0x53 (0x510F80) waits;
//   - done when p1² < |u-t|² <= (p1+p2)² (3-D);
//   - two draws, always: r = rand(p2), then rand(270); the ring slot is
//     t + (p1+r)(cos θ, sin θ) at the target's z, with θ = target heading -
//     0x505960(target -> me) + rand(270) - 135 (degrees), i.e. the bearing
//     from the target to the unit +-135; it is cached (+0x3D9..) when the
//     flag is 0, else the cached slot is used;
//   - done when the unit is within the REACH radius (planar) of the slot;
//   - when |t-slot|² leaves (p1², (p1+p2)²] the path stops and the flag is
//     cleared (a new slot next tick);
//   - 0x505DD0 rebuilds the path only when none runs: there is no replan
//     throttle (the old 500 ms one was a guess);
//   - done when a path runs and the unit is within reach of its last node.
func (rt *aiRuntime) approachEnemy(en *aiEnt, o *ai.Order) {
	a := en.act
	t := rt.ents[o.P[0]]
	if t == nil || t.dead || a == nil {
		rt.stopWalk(en)
		rt.pop(en)
		return
	}
	switch rt.Action(en.rec) {
	case 8, 0x19, 0x1C, 0x1D, 0x1E, 0x1F, 0x20, 0x21, 0x22, 0x46, 0x49, 0x53:
		return // 0x510F80
	}
	p1, p2 := o.P[1], o.P[2]
	in, out := float32(p1*p1), float32((p1+p2)*(p1+p2))
	u, tp := a.pos, rt.stagePos(t)
	dx, dy, dz := u[0]-tp[0], u[1]-tp[1], u[2]-tp[2]
	if d2 := dx*dx + dy*dy + dz*dz; d2 <= out && in < d2 {
		rt.approachDone(en)
		return
	}
	r := int32(rt.rawRand(p2))
	jit := int32(rt.rawRand(270)) - 135
	rel := wrap180(rt.heading(t) - physics.HeadingTo(tp, u)) // 0x505960 on the target
	th := float32(float64(rt.heading(t))-float64(rel)) + float32(jit)
	rad := float64(th) * math.Pi / 180
	k := float32(int32(p1) + r)
	slot := [3]float32{float32(math.Cos(rad))*k + tp[0], float32(math.Sin(rad))*k + tp[1], tp[2]}
	if o.P[3] == 0 {
		en.slot, o.P[3] = slot, 1
	} else {
		slot = en.slot
	}
	reach := rt.reach(en)
	sx, sy := u[0]-slot[0], u[1]-slot[1]
	if sx*sx+sy*sy <= reach*reach {
		rt.approachDone(en)
		return
	}
	tx, ty, tz := tp[0]-slot[0], tp[1]-slot[1], tp[2]-slot[2]
	if d2 := tx*tx + ty*ty + tz*tz; out < d2 || d2 <= in {
		rt.stopWalk(en) // 0x422F10
		o.P[3] = 0
	}
	if a.mover == nil {
		en.started = true
		en.goal = slot
	}
	// 0x4BD420: budget 500, 1000 for ranking > 2 and 3-D |u - slot|^2 >= 2250000.
	sd := [3]float32{u[0] - slot[0], u[1] - slot[1], u[2] - slot[2]}
	budget := rankedBudget(en, sd[0]*sd[0]+sd[1]*sd[1]+sd[2]*sd[2])
	st := rt.pathRequest(en, o, slot, false, budget) // share mode for a team copy [C i65 1]
	if st == ai.PathNoRoute {
		rt.pop(en) // unreachable [H: the original keeps the order until its deadline]
		return
	}
	rt.keepShare(en, o, st) // 0x4BD420: strict rule
	if a.mover != nil {
		gx, gy := u[0]-en.goal[0], u[1]-en.goal[1]
		if gx*gx+gy*gy <= reach*reach {
			rt.approachDone(en)
		}
	}
}

// approachDone is 0x4378A0: stop the path, return to idle (0x508B90) and end
// the order.
func (rt *aiRuntime) approachDone(en *aiEnt) {
	rt.stopWalk(en)
	rt.pop(en)
}

// rawRand is 0x590540 on the AI stream: it steps the generator even for n <= 0
// (the Rand of the ai.World interface skips the draw then).
func (rt *aiRuntime) rawRand(n int) uint32 {
	if rt.rng == nil {
		return 0
	}
	return rt.rng.Intn(int32(n))
}

func (rt *aiRuntime) stopWalk(en *aiEnt) {
	a := en.act
	if a == nil {
		return
	}
	if a.mover != nil {
		a.mover = nil
		a.resumePath = false
		a.blockedIdle = false
		a.walkAct = 0
	}
	if a.mover == nil && a.idle != nil && a.anim != nil && !en.attacking && en.shot.move == "" &&
		!rt.reactionOwnsClip(a) && rt.locomotionPlaying(a) {
		rt.playIdle(en)
	}
}

// Describe summarises the AI state for logs.
func (rt *aiRuntime) Describe() string {
	return fmt.Sprintf("ai units=%d thinks=%d executed=%v", len(rt.order), rt.Thinks, rt.Executed)
}

// onTaskSet is the tail of 0x527FB0 after a task was stored: the order queue
// is dropped (0x528300) and LARGE_WEAPON_PUSH (15) sets +0x29D = 1 and runs
// the think cadence 0x49D810 synchronously (0x527FB0 l.65-67, i50): the
// think happens inside the give_task call once 1 + interval < clock. [PORT] A
// task given by the mission script reads the AI clock, which the world tick
// advances after the script VM, so it is one tick behind the script's clock.
func (rt *aiRuntime) onTaskSet(u, task int) {
	rt.cancelOrders(u)
	en, ok := rt.ents[u]
	if !ok || task != ai.TaskLargeWeaponPush {
		return
	}
	en.think.NextThink = 1
	if !en.dead && ai.Update(rt, u, &en.think, en.hasRow, en.aiID, en.interval, nil) {
		rt.Thinks++
		en.think.ForceThink = false
	}
}

// cancelOrders is 0x528300: the unit's order queue and running order are
// dropped. 0x528300 does not call 0x4BB660 (its callees are 0x428B70,
// 0x41B3C0 and 0x4E4520), so no cancel body runs; callers that also run
// 0x4BB660 use interruptOrders.
func (rt *aiRuntime) cancelOrders(rec int) {
	if en, ok := rt.ents[rec]; ok {
		if en.cur != nil && en.cur.ID == ai.OrderBlock && rt.cb != nil {
			rt.cb.setGuard(rec, false)
		}
		en.queue.Clear()
		en.cur, en.started, en.walking = nil, false, false
		if en.shot.move == "" {
			en.attacking = false
			if !readyAction(en.action) {
				en.action = aiActionIdle
			}
		}
	}
}

// scriptGiveOrder is give_order 0x661340 from a mission script: p is
// (priority, team flag, p1..p4, timeout ms). A unit whose actor is not known
// yet keeps the order until it joins (postOrder; no team propagation).
func (rt *aiRuntime) scriptGiveOrder(u, id int, p [7]int) {
	defer rt.traceRestore(rt.traceCtx("script give_order"))
	if _, ok := rt.ents[u]; !ok {
		rt.postOrder(u, ai.Order{ID: id, Prio: p[0], P: [4]int{p[2], p[3], p[4], p[5]}, Deadline: rt.clock + uint32(p[6])})
		return
	}
	ai.Issue(rt, u, id, p[0], p[1] != 0, p[2], p[3], p[4], p[5], p[6])
}

// interruptOrders is 0x528300 together with the order cancel 0x4BB660 of the
// running order (cancelBody), as 0x6618F0, 0x432300, 0x4404C0, 0x4E8500,
// 0x6B8AF0 and the crew release of 0x7C6240 (l.172-175, 254-257) do.
func (rt *aiRuntime) interruptOrders(rec int) {
	if en, ok := rt.ents[rec]; ok {
		rt.cancelBody(en)
	}
	rt.cancelOrders(rec)
}

// stopAllOrder is stop_all_order 0x6618F0: a running order is cancelled
// (0x4BB660: attack and guard end, cancel body), the queue freed and the unit
// stopped (0x422F10, no idle request) [C: dq 0x6618F0].
func (rt *aiRuntime) stopAllOrder(u int) {
	en, ok := rt.ents[u]
	if !ok {
		delete(rt.pendingOrders, u)
		return
	}
	if en.cur != nil && rt.cb != nil {
		rt.cb.endAttack(en.rec)
		rt.cb.setGuard(en.rec, false)
	}
	rt.interruptOrders(u) // 0x4BB660 (0x66194B)
	en.attacking, en.action, en.walking = false, aiActionIdle, false
	rt.stopWalk(en)
}

// orderPending is 0x4BB8D0: the order runs or is queued on u. [PORT] Units
// the tick does not execute (the controlled hero, units without an AI row)
// never run their orders; their queue expires here at the deadline so a
// WAIT on give_order ends.
func (rt *aiRuntime) orderPending(u, id int) bool {
	en, ok := rt.ents[u]
	if !ok {
		for _, o := range rt.pendingOrders[u] {
			if o.ID == id {
				return true
			}
		}
		return false
	}
	if en.act == nil || !slices.Contains(rt.order, u) {
		en.queue.Expire(rt.clock)
	}
	return (en.cur != nil && en.cur.ID == id) || en.queue.Has(id)
}
