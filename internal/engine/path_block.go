package engine

import (
	"strings"

	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
	"joanofarc/internal/world"
)

// Path following with blocking and the blocked-path detour (docs/ghidra/i31
// 5.2, i30b G3; 0x52DAA0, 0x4F7BF0).
//
// AI movers move through moveFor: the step goes through the same nav-mesh
// wall slide and cylinder push-out as the hero (physics.Displace), a closed
// gate or a standing obstacle stops it, and the contact flag (body+0x298 in
// the original) is set when the step hit a wall, touched a unit ahead of it
// or ran into a structure blocker [H: the original body collision is not
// ported; contact = the unpushed step end overlaps a unit cylinder ahead].
// A wall slide that runs along the edge turns the desired heading
// (physics.MoveResult.SlideTurn, i34 3.1). The detour counters
// (physics.Detour) run around each mover step: blocked for more than 500 ms
// starts a wait of waitInit ticks without path following; when it ends and
// no detour was tried since the last path clear, the unit side-steps
// (Detour.Plan) and then walks on along its old travel heading
// (SecondLeg). The executors (walkTo) replan to their goal once the detour
// route ends.

// aiPaths is the per-unit blocked-path state of the AI runtime.
type aiPaths struct {
	initWC, maxWC int
	bodyR         int // GAMEPLAY BODY_R (DAT_A3CC9C), the detour search radius
	units         map[int32]*pathState
	nav           *world.World // the stage in stage-local coordinates
	// Holds / Steps count mover steps spent waiting / following (tests).
	Holds, Steps int
	// Skids counts the stop skids of blocked mounted movers (0x4533E0 from
	// 0x52DAA0), SkidStops those that cleared the horse velocity.
	Skids, SkidStops int
}

type pathState struct {
	d physics.Detour
	// travel is the travel heading +0x40A (degrees) recorded when the block
	// triggered (0x4360D0).
	travel float32
}

// INIT_W_C / MAX_W_C fallbacks (gameplay.res ships 5 and 30).
const (
	defaultInitWC = 5
	defaultMaxWC  = 30
	defaultBodyR  = 32 // BODY_R as shipped
)

// attachPaths wires the path rules into the mission's mover loop.
func (rt *aiRuntime) attachPaths(gp *resources.GameplayConfig) {
	p := &aiPaths{initWC: defaultInitWC, maxWC: defaultMaxWC, bodyR: defaultBodyR, units: map[int32]*pathState{}}
	if gp != nil && gp.InitWC > 0 && gp.MaxWC > 0 {
		p.initWC, p.maxWC = gp.InitWC, gp.MaxWC
	}
	if gp != nil && gp.BodyR > 0 {
		p.bodyR = gp.BodyR
	}
	rt.paths = p
	if rt.ps != nil && rt.ps.mp != nil {
		rt.ps.mp.paths = rt
		if gp != nil {
			wk := gp.WkDist
			// 0x52DAA0 gait: gated on +0x1E2 == 0 (not riding, 0x52EAAC)
			// and the airborne latch +0x213 == 0 (0x52EB88) [C: i52].
			// The same test sets the unit action +0x215 (0x0A / 0x0B via
			// 0x501190); a rider goes to 0x466D50 instead and an airborne
			// unit keeps its action, so walkAct is cleared / left as is.
			rt.ps.mp.walkGait = func(a *missionActor, l float32) bool {
				if rt.ps.mountOf(int(a.recno)) != 0 {
					a.walkAct = 0
					return false
				}
				if en := rt.ents[int(a.recno)]; en != nil && en.airborne {
					return false
				}
				if physics.ChooseGait(l, wk) == physics.Walk {
					a.walkAct = 0x0A
					return true
				}
				a.walkAct = 0x0B
				return false
			}
		}
	}
}

func (rt *aiRuntime) pathOf(a *missionActor) *pathState {
	if rt.paths == nil {
		rt.attachPaths(nil)
	}
	st := rt.paths.units[a.recno]
	if st == nil {
		st = &pathState{d: physics.NewDetour(rt.paths.initWC)}
		rt.paths.units[a.recno] = st
	}
	return st
}

// moveRequested is the reset of a new move request 0x505DD0 (wait =
// waitInit); clear also runs the path clear 0x422F10 (detour tried flag off),
// which every executor replan does and the detour's own request does not.
func (rt *aiRuntime) moveRequested(a *missionActor, clear bool) {
	st := rt.pathOf(a)
	st.d.MoveRequested()
	if clear {
		st.d.PathCleared()
	}
}

// beforeStep runs ahead of a mover step: a mover that no AI executor tuned
// (an RTS order) gets the AI path rules; a waiting unit counts down instead of
// following its path (hold), and the end of the wait may start a detour.
func (rt *aiRuntime) beforeStep(a *missionActor, dtMs int) bool {
	if a.mover == nil {
		return false
	}
	// Ground snapping a walker in mid-hop discards its height while
	// stepHops still subtracts that height on the next physics step.
	if rt.cb != nil {
		if u := rt.cb.get(int(a.recno)); u != nil && (u.hopping || u.knock.Active()) {
			return true
		}
	}
	if a.mover.Move == nil {
		rt.tuneMover(a)
		rt.moveRequested(a, true) // an untuned mover is a fresh request (0x505DD0)
	}
	st := rt.pathOf(a)
	if !st.d.Waiting() {
		rt.paths.Steps++
		return false
	}
	expired, detour := st.d.Countdown(dtMs, rt.paths.initWC, rt.paths.maxWC)
	if !expired {
		rt.paths.Holds++
		if !a.blockedIdle && a.idle != nil && a.anim != nil && !rt.idlePlaying(a) && !rt.reactionOwnsClip(a) {
			if en := rt.ents[int(a.recno)]; en != nil {
				rt.playIdle(en)
				a.blockedIdle = true
			}
		}
		return true
	}
	rt.paths.Steps++
	if detour {
		a.mover = nil
		a.resumePath = false
		a.blockedIdle = false
		a.walkAct = 0
		st.d.PathCleared()
		rt.detour(a, st)
	} else if en := rt.ents[int(a.recno)]; en == nil || !rt.onTrack(en) || !rt.nodeLoaded(rt.sectorOf(en)) {
		// 0x52DAA0 (lines 296-302): after a tried detour blocks again,
		// 0x422F10 clears the path and resets +0x3F2 unless a track route runs.
		a.mover = nil
		a.resumePath = false
		a.blockedIdle = false
		a.walkAct = 0
		st.d.PathCleared()
	}
	if a.mover == nil && a.idle != nil && a.anim != nil && !rt.idlePlaying(a) && !rt.reactionOwnsClip(a) {
		if en := rt.ents[int(a.recno)]; en != nil {
			rt.playIdle(en)
		}
	}
	return false
}

// afterStep feeds the step's contact flag to the block counter. A unit that
// spent the step turning or snapping does not run the block test (0x52DAA0
// skips the path step).
func (rt *aiRuntime) afterStep(a *missionActor, dtMs int) {
	if a.mover == nil || a.mover.Stalled {
		return
	}
	st := rt.pathOf(a)
	if st.d.Waiting() {
		return
	}
	if st.d.Observe(a.mover.Blocked, int(rt.clock), dtMs) {
		// 0x4360D0: the travel heading follows the body velocity, which is
		// the path direction (the desired heading) [S].
		st.travel = a.mover.Desired
		rt.mountedBlockSkid(a)
	}
}

// detour is 0x4F7BF0 for actor a: the caller (0x52DAA0) has already cleared
// the old path via 0x422F10, so a failed detour leaves a.mover nil for the
// order executor to replan on the next tick. The side-step target must lie on
// the navigation mesh and give a path; the second leg then runs from its last
// node along the travel heading.
func (rt *aiRuntime) detour(a *missionActor, st *pathState) {
	plan := st.d.Plan(rt.Rand, a.pos, st.travel, a.heading)
	mp := rt.ps.mp
	nav, nd := mp.unitNav(a.recno, a.pos) // the unit's node mesh, node frame (0x4F7BF0 subtracts +0x44 / +0x48)
	if nav == nil {
		return
	}
	tx, ty := nd.ToLocal(plan.Target[0], plan.Target[1])
	if nav.FindPolygon(tx, ty, plan.Target[2], 0) == nil {
		return
	}
	if !mp.orderMove(a, plan.Target) {
		return
	}
	rt.tuneMover(a)
	st.d.MoveRequested()
	rest := a.mover.Remaining()
	if len(rest) == 0 {
		return
	}
	last := rest[len(rest)-1]
	to := physics.SecondLeg(rt.Rand, last, st.travel)
	// 0x4F7BF0 passes start polygon 0, so 0x66CB40 looks it up with 0x66C020
	// (FindPolygon) and falls back to 0x66C710 (NearestPolygon) [C i69 Q2].
	lx, ly := nd.ToLocal(last[0], last[1])
	gx, gy := nd.ToLocal(to[0], to[1])
	start := nav.FindPolygon(lx, ly, last[2], 0)
	if start == nil {
		start = nav.NearestPolygon(lx, ly)
	}
	if start == nil {
		return
	}
	opt := rt.secondLegSearch(a)
	r := nav.FindPath(start, lx, ly, last[2], gx, gy, to[2], opt)
	if !r.Reached {
		return
	}
	r.Smooth(opt.Radius, 0, 0) // 0x4F7BF0 passes offset 0, width 0 (dis 0x4F8091..0x4F8093)
	if pts := r.Walk(); len(pts) > 1 {
		for i := range pts { // back from the node frame (0x66FA00 with +0x44 / +0x48)
			pts[i][0] += nd.Origin[0]
			pts[i][1] += nd.Origin[1]
		}
		a.mover.Append(pts[1:])
	}
}

// secondLegSearch is the 0x66CB40 search of the detour's second leg (0x4F7BF0)
// [C i65 7]: maxIter 100 [S: the argument is the 0x66CE30 iteration cap], radius
// BODY_R, or 3 * the type extent for a UnitClass 8 engine that is not a
// BATTERING_RAM (+0x118 0xB). The search drops radii below 200 (0x66CE30), so
// only engines with 3 * extent >= 200 search with a radius. The smoothing
// 0x66ECE0 gets the same radius with offset and width 0 (detour).
func (rt *aiRuntime) secondLegSearch(a *missionActor) world.SearchOptions {
	bodyR := defaultBodyR
	if rt.paths != nil && rt.paths.bodyR > 0 {
		bodyR = rt.paths.bodyR
	}
	engine := unitClassID(a.unit.Raw["unitclass"]) == rules.ClassSiege &&
		!strings.EqualFold(strings.TrimSpace(a.unit.Raw["special"]), "BATTERING_RAM")
	r, _ := physics.SecondLegRadius(bodyR, engine, typeExtent(a.unit))
	return world.SearchOptions{Radius: r, MaxIterations: 100, Lane: -1}
}

// typeExtent is the type's bounding extent of 0x4F7BF0 by CollisionType
// (+0x1C3): Sphere -> SphereRadius (+0x1D3); Box3d -> max |inf x|, |sup x|,
// |inf y|, |sup y| (+0x1D7, +0x1E3, +0x1DB, +0x1E7); Cylinder ->
// CylinderRadius (+0x1FB); else 0 (SecondLegRadius then uses 2 * BODY_R).
func typeExtent(def resources.UnitDef) float32 {
	ex, ey := bodyExtents(def) // sphere / cylinder give ex == ey
	return max(ex, ey)
}

// moveFor is the Mover.Move callback of AI actor a.
func (rt *aiRuntime) moveFor(a *missionActor) func(from [3]float32, step [2]float32) physics.MoveResult {
	return func(from [3]float32, step [2]float32) physics.MoveResult {
		return rt.ps.blockedMove(a, from, step)
	}
}

// navWorld is the walk world of physics.Displace in the play frame: the
// loaded nodes' meshes (missionPreview.playWorld).
func (ps *playSession) navWorld() *world.World {
	if ps.mp == nil || ps.mp.stage == nil {
		return nil
	}
	return ps.mp.playWorld()
}

// blockedMove moves actor a (nil = the hero) from by step with the wall
// slide, the unit push-out and the structure blockers, and reports contact.
func (ps *playSession) blockedMove(a *missionActor, from [3]float32, step [2]float32) physics.MoveResult {
	rec, radius := int(ps.recno), radiusOf(ps.hero.unit)
	if a != nil {
		rec, radius = int(a.recno), radiusOf(a.unit)
	}
	others := ps.cylindersNear(rec, from)
	var w *world.World
	if a != nil && ps.ai != nil && ps.ai.paths != nil {
		if ps.ai.paths.nav == nil {
			ps.ai.paths.nav = ps.navWorld()
		}
		w = ps.ai.paths.nav
	} else {
		w = ps.navWorld()
	}
	self := world.Cylinder{Radius: radius, Height: 78}
	if a != nil {
		self.WallRadius = ps.bodyWallRadius(a) // body type by unit kind [C i65 6]
	}
	d := physics.Displace(w, from, step, self, others)
	res := physics.MoveResult{Pos: d.Pos, Blocked: d.Blocked, SlideTurn: d.SlideTurn, SlideHeading: d.SlideHeading}
	tgt := world.Cylinder{X: from[0] + step[0], Y: from[1] + step[1], Z: from[2], Radius: radius, Height: 78}
	for _, o := range others {
		if tgt.Overlaps(o) && (o.X-from[0])*step[0]+(o.Y-from[1])*step[1] > 0 {
			res.Blocked = true
			break
		}
	}
	if wr := ps.bodyWallRadius(a); ps.structBlocks(res.Pos, wr) && !ps.structBlocks(from, wr) {
		res = physics.MoveResult{Pos: from, Blocked: true}
	}
	return res
}

// structBlocks reports that a body of wall clearance r at the stage-local
// point p is refused by a walk polygon a structure holds blocked (closed
// gate, standing obstacle, wall with its navigation box applied;
// structure.BlocksMoveAt). r is the body's wall clearance (bodyWallRadius:
// 0 on foot), not its CollisionType radius [C: 0x6718C0 step 4, 0x6B08E0].
func (ps *playSession) structBlocks(p [3]float32, r float32) bool {
	cb := ps.cb
	if cb == nil || cb.structs == nil {
		return false
	}
	nav, st := cb.navAt(p) // the mesh under p, in its node frame
	lp := p
	if st != nil {
		lp[0], lp[1] = st.ToLocal(p[0], p[1])
	}
	for _, s := range cb.structs.All() {
		// The structure's polygon ids belong to the mesh of its node.
		if sn, _ := cb.navAt(cb.structLocal(s.Pos)); sn != nav {
			continue
		}
		if structure.BlocksMoveAt(s, nav, lp, r) {
			return true
		}
	}
	return false
}

// cylindersNear are the living unit cylinders within 200 units of p, without
// unit rec and the unit it rides or is ridden by.
func (ps *playSession) cylindersNear(rec int, p [3]float32) []world.Cylinder {
	var out []world.Cylinder
	add := func(r int, q [3]float32, radius float32) {
		if dx, dy := q[0]-p[0], q[1]-p[1]; r == rec || dx*dx+dy*dy >= 200*200 {
			return
		}
		if ps.cb != nil && ps.cb.dead(r) || ps.mountLinked(rec, r) {
			return
		}
		out = append(out, world.Cylinder{X: q[0], Y: q[1], Z: q[2], Radius: radius, Height: 78})
	}
	for _, o := range ps.mp.actors {
		add(int(o.recno), o.pos, radiusOf(o.unit))
	}
	if ps.hero != nil {
		add(int(ps.recno), ps.pos, radiusOf(ps.hero.unit))
	}
	return out
}

// mountOf is the mount link +0x1E2 of unit rec (0 = on foot).
func (ps *playSession) mountOf(rec int) int {
	if ps.mp == nil || ps.mp.ents == nil {
		return 0
	}
	u, ok := ps.mp.ents.Units.Get(int32(rec))
	if !ok || u == nil {
		return 0
	}
	return rdI16(u.Raw[:], unitOffMount)
}

// mountLinked: a rides b or b rides a.
func (ps *playSession) mountLinked(a, b int) bool {
	return a != 0 && b != 0 && (ps.mountOf(a) == b || ps.mountOf(b) == a)
}

// mountedBlockSkid is the mounted branch of the 0x52DAA0 block event: a
// blocked unit that rides (0x430190) runs the stop skid 0x4533E0 instead of
// the idle reset; STOP_CC (DAT_00A3CCE4) picks the gallop skid variant.
// [H] (i57 r40) AI movers carry no horse velocity: the walk branch's velocity clear
// is counted only; the mount action is taken as walk (0x0A: the mover has
// no gait); the roll uses the AI stream.
func (rt *aiRuntime) mountedBlockSkid(a *missionActor) {
	if rt.ps == nil || rt.ps.mountOf(int(a.recno)) == 0 {
		return
	}
	res, ok := physics.HorseStop(mountActWalk, stopCC, func() float32 { return float32(rt.Rand(1<<15)) / (1 << 15) })
	if !ok {
		return
	}
	rt.paths.Skids++
	if res.ClearVelocity {
		rt.paths.SkidStops++
	}
}
