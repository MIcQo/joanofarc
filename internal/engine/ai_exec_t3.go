package engine

import (
	"fmt"
	"math"

	"joanofarc/internal/ai"
	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	"joanofarc/internal/physics"
	"joanofarc/internal/rules"
)

// M9 tranche T3 executors: JUMP 3, MOVE 5, MOVE_ON_TRACK 9, APPROACH_PLACE 14,
// FOLLOW_FORMATION 15, FOLLOW_UNIT 16, GATE_OPEN 17, RECRUIT 18 and
// SPECIAL_MOVEMENT 22 [C docs/ghidra/i16-teams-hero-items.md Q3.7]. The queue
// entry is the authoritative copy of the order: executors that rewrite a param
// go through OrderQueue.SetParam.

// reachDT is REACH_DT (DAT_A3CC28 = 15, gameplay.res).
const reachDT = physics.ReachDT

// reach is the last-node arrival radius of the path executors, from the
// 0x52DAA0 table (physics.ReachRadii) [C: i34 1.8]: REACH_DT 15 on foot near
// the hero, 30 for class-8 units or distance class >= 2; FOLLOW_FORMATION
// (task 15) uses reachTask15. M is "mounted (0x430190) or class 8".
func (rt *aiRuntime) reach(en *aiEnt) float32 {
	_, last := physics.ReachRadii(physics.ReachDT, rt.reachM(en.rec, en.class), rt.storedDistClass(en), false)
	return last
}

// reachM is the M flag of the 0x52DAA0 radius table: the unit rides
// (+0x1E2 != 0, 0x430190) or is class 8 [C: i34 1.8].
func (rt *aiRuntime) reachM(rec, class int) bool {
	if class == rules.ClassSiege {
		return true
	}
	return rt.cb != nil && rt.cb.mounted(rt.cb.get(rec))
}

// reachTask15 is reach for a unit running FOLLOW_FORMATION: the last radius
// is REACH_DT whatever the class [C: 0x52DAA0 +0x2A5 == 15].
func (rt *aiRuntime) reachTask15(en *aiEnt) float32 {
	_, last := physics.ReachRadii(physics.ReachDT, rt.reachM(en.rec, en.class), rt.storedDistClass(en), true)
	return last
}

// storedDistClass is unit +0x22 as the executors (0x4BFA10, 0x4BFD70) and
// the walker 0x52DAA0 read it: the class storeDistClasses wrote this tick
// (dist_class.go); a unit without a record falls back to the live class.
func (rt *aiRuntime) storedDistClass(en *aiEnt) int {
	if raw := rt.recRaw(en.rec); raw != nil {
		return rdI32(raw, unitOffDistClass)
	}
	return rt.distClass(en.act, en.rec == rt.hero)
}

// distClass is unit+0x22 for actor a (physics.DistanceClass to the hero).
func (rt *aiRuntime) distClass(a *missionActor, isHero bool) int {
	if a == nil || rt.ps == nil {
		return 1
	}
	dx, dy := a.pos[0]-rt.ps.pos[0], a.pos[1]-rt.ps.pos[1]
	return physics.DistanceClass(dx*dx+dy*dy, isHero, true)
}

// tuneMover applies the original's path-step rules to a freshly planned AI
// walk [C: i30b G2, i34 1.8]: the body turns at the 0x4F2190 rate of the
// type's Special kind (+0x118) with the 25 / 90 degree cap, the AI skips its
// path step while turning, and intermediate nodes are passed at the 0x52DAA0
// radii. The last node keeps the exact landing (ReachLast 0) because callers
// such as MOVE_TO_TARGET end on their own stop distance; walkTo sets the
// table radius. The distance class is the one at planning time [H: the
// original re-reads it every tick].
func (rt *aiRuntime) tuneMover(a *missionActor) {
	if a == nil || a.mover == nil {
		return
	}
	class := unitClassID(a.unit.Raw["unitclass"])
	dc := rt.distClass(a, int(a.recno) == rt.hero)
	m := a.mover
	m.ShapeRate = physics.TurnRateForShape(specialKind(a.unit.Raw["special"]))
	m.TurnCapDeg = physics.TurnCap(dc)
	m.StallWhileTurning = true
	m.ReachMid, _ = physics.ReachRadii(physics.ReachDT, rt.reachM(int(a.recno), class), dc, false)
	m.ReachLast = 0
	if rt.ps != nil && rt.ps.mp != nil && rt.ps.hero != nil {
		m.Move = rt.moveFor(a) // walls, units and blockers (path_block.go)
	}
}

// hitSetH is the set H of the executors {0x40-0x42, 0x3C, 0x29, 0x4E}: every
// executor ends when the unit is knocked, stunned or dropped.
func hitSetH(a int) bool {
	return (a >= 0x40 && a <= 0x42) || a == 0x3C || a == 0x29 || a == 0x4E
}

func (rt *aiRuntime) inH(en *aiEnt) bool {
	return rt.cb != nil && hitSetH(rt.cb.actionOf(en.rec))
}

// clipFinished is the animator's Finished, true for an actor without one.
func clipFinished(a *missionActor) bool { return a.anim == nil || a.anim.Finished() }

// moveTo starts a path-found walk of actor a to the stage-local goal with
// the planner expansion cap budget (0x505DD0 param_5); tests replace it.
func (rt *aiRuntime) moveTo(a *missionActor, goal [3]float32, budget int) bool {
	if rt.moveFn != nil {
		if !rt.moveFn(a, goal) {
			return false
		}
	} else {
		if !rt.ps.mp.orderMoveBudget(a, goal, budget) {
			return false
		}
		rt.tuneMover(a)
		rt.moveRequested(a, true) // 0x505DD0 after a path clear (path_block.go)
	}
	rt.walkStarted(a)
	return true
}

// walkStarted is the action side of a started walk: the walker 0x52DAA0 puts
// a unit on a path into WALK 0x0A / RUN 0x0B (WK_DIST, i52 2); the port's
// walk is action 0 with a mover, so an idle request's action (setIdle) gives
// way and 0x508AB0 reads "not ready".
func (rt *aiRuntime) walkStarted(a *missionActor) {
	if en := rt.ents[int(a.recno)]; en != nil && en.action != aiActionAttack && readyAction(en.action) {
		en.action = aiActionIdle
	}
}

// local converts a world position to the stage-local frame.
func (rt *aiRuntime) local(p [3]float32) [3]float32 {
	if rt.ps == nil || rt.ps.mp == nil || rt.ps.mp.stage == nil {
		return p
	}
	o := rt.ps.mp.stage.Origin
	return [3]float32{p[0] - o[0], p[1] - o[1], p[2]}
}

// walkResult of walkTo.
type walkResult int

const (
	walkMoving walkResult = iota
	walkArrived
	walkFailed
)

// walkToOrder drives the path-follow primitive 0x505DD0: arrive when within reach
// of the stage-local goal, else request a path. The request plans only when
// the unit's own path list (+0x432) is empty (pathRequest; status 0 without
// planning otherwise) or at the first request of the order; there is no
// time interval and no goal-moved replan [C i72 7c-7d]. budget is the
// planner's node-expansion cap for the call (0x505DD0 param_5 -> 0x66CE30),
// 100 / 500 / 1000 / 2000 by caller.
//
// For the executor of order o a team copy requests share mode (pathRequest),
// and the 0x505DD0 status is returned for the executor's keep rule. An
// arrival makes no request (status 0, unused).
func (rt *aiRuntime) walkToOrder(en *aiEnt, o *ai.Order, goal [3]float32, reach float32, budget int) (walkResult, ai.PathStatus) {
	a := en.act
	if float32(math.Hypot(float64(goal[0]-a.pos[0]), float64(goal[1]-a.pos[1]))) <= reach {
		rt.stopWalk(en)
		return walkArrived, ai.PathPending
	}
	first := !en.walking
	if first || pathListEmpty(a) {
		en.walking = true
		en.goal = goal
	}
	st := rt.pathRequest(en, o, goal, first, budget)
	switch st {
	case ai.PathNoRoute:
		return walkFailed, st
	case ai.PathReady:
		if a.mover != nil && rt.moveFn == nil {
			a.mover.ReachLast = reach // the executor's own last radius (task 15: 15)
		}
	}
	return walkMoving, st
}

// slide moves the actor along heading deg by spd units. The step is not
// mesh-checked: an AI body on foot (type 1) skips the substep check 0x6AE610
// of 0x6A45A0 unless knocked back, and its polygon is re-derived at frame end
// (relocateBody) [C i69 Q1].
func (rt *aiRuntime) slide(en *aiEnt, deg, spd float32) {
	a := en.act
	rad := float64(deg) * math.Pi / 180
	np := a.pos
	np[0] += float32(math.Cos(rad)) * spd
	np[1] += float32(math.Sin(rad)) * spd
	if rt.ps != nil && rt.ps.mp != nil && rt.ps.mp.stage != nil {
		if nav, st := rt.ps.mp.navAt(np); nav != nil {
			rt.ShiftSteps++
			lx, ly := st.ToLocal(np[0], np[1])
			np[2] = nav.GroundHeight(lx, ly, np[2])
		}
	}
	a.pos = np
	a.place()
}

// endOrder is the "stop" of 0x4C1480 / 0x4C14E0 / 0x43DA10: the walk stops,
// the unit goes idle and the order ends.
func (rt *aiRuntime) endOrder(en *aiEnt) {
	rt.stopWalk(en)
	en.walking = false
	rt.pop(en)
}

// expired is the stop of an order whose deadline ran out (the queue dropped
// it): the T3 executors all stop the unit and return it to idle. MOVE_ON_TRACK
// 9 ends through its body 0x4C17A0 in execute (orderEndBody) instead.
func (rt *aiRuntime) expired(en *aiEnt, id int) {
	switch id {
	case ai.OrderJump, ai.OrderMove, ai.OrderApproachPlace,
		ai.OrderFollowFormation, ai.OrderFollowUnit, ai.OrderSpecialMovement:
		if en.act == nil {
			return
		}
		rt.stopWalk(en)
		en.walking = false
		if a := en.act; a.mover == nil && a.idle != nil && !rt.idlePlaying(a) {
			a.anim.Play(a.idle.Library, a.idle.Clip, clipStart(a.anim, a.idle, true, false, rt.Rand, rt.ps.isMain(a.recno)))
		}
		en.action = aiActionIdle
	}
}

// execT3 runs the head order when it is one of the T3 executors.
func (rt *aiRuntime) execT3(en *aiEnt, o *ai.Order) bool {
	switch o.ID {
	case ai.OrderJump:
		rt.jump(en)
	case ai.OrderMove:
		rt.moveForward(en, o)
	case ai.OrderMoveOnTrack:
		rt.moveOnTrack(en, o)
	case ai.OrderApproachPlace:
		rt.approachPlace(en, o)
	case ai.OrderFollowFormation:
		rt.followFormation(en, o)
	case ai.OrderFollowUnit:
		rt.followUnit(en, o)
	case ai.OrderGateOpen:
		rt.gateOpen(en, o)
	case ai.OrderRecruit:
		rt.recruit(en)
	case ai.OrderSpecialMovement:
		rt.specialMovement(en, o)
	default:
		return false
	}
	return true
}

// ---- JUMP 3 (0x4BF510) ----------------------------------------------------------

// jump: H ends it; while the jump clip runs (airborne) it waits; a grounded
// unit starts the jump again every tick until the deadline (no landing check).
func (rt *aiRuntime) jump(en *aiEnt) {
	if rt.inH(en) {
		rt.endOrder(en)
		return
	}
	a := en.act
	if en.airborne { // 0x4BF510: +0x213 == 1 waits (the deadline ends it)
		return
	}
	act := clipFor(a, animation.ActionKey{Movement: "UP"})
	if act == nil {
		rt.endOrder(en)
		return
	}
	en.started = true
	a.mover = nil
	rt.playClip(en, act, false)
	en.action = 0x1A
	en.airborne = true // 0x501190 @0x501FFA: JUMP requested with +0x213 == 0
}

// ---- MOVE 5 (0x4BF5F0) ----------------------------------------------------------

// moveForward: p1 0/1 walks (action 0x0A), 2 runs (0x0B), anything else does
// nothing; the unit moves along its heading until the deadline. The original
// has no target: it only restarts the walk/run clip when it finished.
func (rt *aiRuntime) moveForward(en *aiEnt, o *ai.Order) {
	if rt.inH(en) {
		rt.endOrder(en)
		return
	}
	a := en.act
	en.airborne = false // 0x4BF5F0 @0x4BF697: 0x500D10(0)
	var want int
	var clip string
	var gait physics.Gait
	switch {
	case o.P[0] == 0 || o.P[0] == 1:
		want, clip, gait = 0x0A, "WALK", physics.Walk
	case o.P[0] == 2:
		want, clip, gait = 0x0B, "RUN", physics.Run
	default:
		rt.endOrder(en)
		return
	}
	if !en.started || en.action != want || clipFinished(a) {
		act := clipFor(a, animation.ActionKey{Movement: clip})
		if act == nil && want == 0x0B {
			act = a.run
		}
		if act == nil {
			act = a.idle
		}
		en.started = true
		a.mover = nil
		if act != nil {
			rt.playClip(en, act, true)
		}
		en.action = want
	}
	rt.slide(en, a.heading, rt.speed(en, gait)*rt.step())
}

// ---- MOVE_ON_TRACK 9 (0x4BFD70) -----------------------------------------------------

// trackNodes returns the node positions (world coordinates) of a track id from
// the stage .trk set (unit_tracks.go; 9 of the 33 shipped files hold tracks,
// i53).
func (rt *aiRuntime) trackNodes(id int) [][3]float32 {
	if rt.tracks != nil {
		return rt.tracks(id)
	}
	return nil
}

// moveOnTrack walks to the first (p2 = 0) or last (p2 = 1) node of track p1;
// with p3 != 0 arrival flips p2, a ping-pong; without it the order only ends by
// its deadline. Ends without a track or with fewer than two nodes.
func (rt *aiRuntime) moveOnTrack(en *aiEnt, o *ai.Order) {
	nodes := rt.trackNodes(o.P[0])
	if o.P[0] == 0 || len(nodes) < 2 {
		rt.orderEndBody(en, *o) // 0x4C17A0 (dis 0x4BFDA7 / 0x4BFE03)
		rt.clearOrder(en)
		return
	}
	if rt.ps != nil {
		rt.ps.setUnitTrackID(en.rec, o.P[0]) // unit +0x3C9 = p1 (0x4BFD70)
	}
	end := 0
	if o.P[1] != 0 {
		end = len(nodes) - 1
	}
	goal := rt.local(nodes[end])
	a := en.act
	d2 := sqDist2(goal[0], goal[1], a.pos[0], a.pos[1])
	reach := rt.reach(en)
	if o.P[2] != 0 && d2 <= reach*reach {
		v := 1 - min(o.P[1], 1)
		rt.setOrderParam(en, 1, v) // 0 <-> 1
		return
	}
	budget := 500
	if en.ranking > 2 && d2 >= 2250000 {
		budget = 1000
	}
	res, st := rt.walkToOrder(en, o, goal, reach, budget)
	if res == walkFailed {
		en.walking = false // no route (status 2): the list stays empty, the next tick plans again
	}
	if res != walkArrived {
		rt.keepShare(en, o, st) // 0x4BFD70: strict rule [C i65 1]
	}
	en.started = true
}

// setOrderParam rewrites param i of the running order (queue entry and copy).
func (rt *aiRuntime) setOrderParam(en *aiEnt, i, v int) {
	if en.cur != nil {
		en.cur.P[i] = v
		en.queue.SetParam(en.cur.ID, i, v)
	}
}

// ---- APPROACH_PLACE 14 (0x4BDF90) --------------------------------------------------

// placeBox is the inclusive AABB of a place at +0x3A (world coordinates).
func (rt *aiRuntime) placeBox(id int) (lo, hi [3]float32, ok bool) {
	if rt.ps == nil || rt.ps.mp == nil || rt.ps.mp.ents == nil || id <= 0 {
		return
	}
	p, found := rt.ps.mp.ents.Places.Get(int32(id))
	if !found {
		return
	}
	for i := 0; i < 3; i++ {
		lo[i] = rdF32(p.Raw[:], 0x3A+4*i)
		hi[i] = rdF32(p.Raw[:], 0x3A+12+4*i)
	}
	return lo, hi, true
}

// approachPlace is 0x4BDF90 (p1 = place id; the optional region p2, order
// +0x26 through 0x41B3F0, is 0 in task 14 and every shipped give_order, so
// the place branch always runs):
//   - inside the place box (0x60D5F0) with a team object (+0x33, 0x44A660):
//     take a slot (0x45E620: the unit's own, else the nearest free one by 3-D
//     distance), reserve it (0x4C2540: occupant +0x192 + 4*i, unit +4 =
//     place, +6 = slot; a newly taken slot re-deals the formation,
//     0x4FA0F0(1, 1)) and walk to it; within REACH_DT planar (doubled for a
//     mounted / class-8 / +0x22 > 1 unit) stop (0x43DA10) facing the slot
//     heading (0x4C24B0). No free slot: stop;
//   - inside without a team object: walk to the leader's slot point
//     (0x448870) when the leader record holds a slot (+6) of this place
//     (+4); otherwise a random point of the place, the order going on;
//   - outside: a random point lo + rand(w), lo + rand(h) (x drawn first).
//
// A random point is re-rolled when no walk is running [H: the original runs
// the branch every frame the unit is ready and lets 0x505DD0 keep the path];
// the stop of the "no free slot" case ends the order without the move
// 0x505DD0 the original still issues after it [PORT].
func (rt *aiRuntime) approachPlace(en *aiEnt, o *ai.Order) {
	lo, hi, ok := rt.placeBox(o.P[0])
	if !ok || rt.inH(en) {
		rt.endOrder(en)
		return
	}
	a := en.act
	pos := rt.worldPos(en.rec)
	inside := pos[0] >= lo[0] && pos[0] <= hi[0] && pos[1] >= lo[1] && pos[1] <= hi[1] && pos[2] >= lo[2] && pos[2] <= hi[2]
	r := rt.rec(en.rec)
	team := r != nil && teamLeader(r)
	var goal [3]float32
	slot := 0
	switch {
	case inside && team:
		if slot = rt.placeSlot(o.P[0], en.rec); slot == 0 {
			rt.endOrder(en)
			return
		}
		goal = rt.placeSlotPos(o.P[0], slot)
		lim := float32(reachDT)
		if rt.reachM(en.rec, en.class) || rt.bigUnit(en.rec) {
			lim *= 2
		}
		if sqDist2(goal[0], goal[1], pos[0], pos[1]) <= lim*lim {
			rt.endOrder(en)
			a.heading = rt.placeSlotHeading(o.P[0], slot)
			a.place()
			return
		}
	case inside:
		if l := rt.Leader(en.rec); l != 0 {
			if lr := rt.rec(l); lr != nil && rdI16(lr.Raw[:], unitOffPlaceSlot) != 0 && rdI16(lr.Raw[:], unitOffPlace) == o.P[0] {
				slot = rdI16(lr.Raw[:], unitOffPlaceSlot)
				goal = rt.slotWorldPos(en.rec)
			}
		}
	}
	if slot != 0 {
		if !en.started || en.placeGoal != goal {
			en.placeGoal, en.started, en.walking = goal, true, false
		}
	} else if !en.started || a.mover == nil {
		w, h := int(hi[0]-lo[0]), int(hi[1]-lo[1])
		gx := lo[0] + float32(rt.Rand(max(w, 1)))
		gy := lo[1] + float32(rt.Rand(max(h, 1)))
		en.placeGoal = [3]float32{gx, gy, pos[2]}
		en.started = true
		en.walking = false
	}
	d2 := sqDist2(en.placeGoal[0], en.placeGoal[1], pos[0], pos[1])
	budget := 500
	switch {
	case d2 > 12250000:
		budget = 2000
	case d2 > 6250000:
		budget = 1500
	case d2 > 2250000:
		budget = 1000
	case d2 > 250000:
		budget = 800
	}
	reach := rt.reach(en)
	if inside && team {
		reach = min(reach, float32(reachDT)) // stop inside the slot radius above
	}
	res, st := rt.walkToOrder(en, o, rt.local(en.placeGoal), reach, budget)
	if res != walkArrived {
		rt.keepShare(en, o, st) // 0x4BDF90: strict rule [C i65 1]
	}
	if res == walkFailed {
		rt.endOrder(en)
	}
	// An arrival does not end the order: the next run is inside the place
	// (slot stop, or a new random point until the deadline).
}

// Unit record fields of a place slot (0x4C2540).
const (
	unitOffPlace     = 4 // i16 place recno
	unitOffPlaceSlot = 6 // i16 slot (1-based)
)

// bigUnit is unit +0x22 > 1 (the doubled arrival radius of 0x4BDF90).
func (rt *aiRuntime) bigUnit(u int) bool {
	r := rt.rec(u)
	return r != nil && rdI32(r.Raw[:], 0x22) > 1
}

// placeSlot is 0x45E620 then 0x4C2540: the slot u already holds in the
// place, else the nearest free one (3-D length_sq from the slot point to the
// unit, the first of equal ones), reserved for u; a newly taken slot
// re-deals u's formation (0x4FA0F0(1, 1)). 0 when the place has no free slot.
func (rt *aiRuntime) placeSlot(place, u int) int {
	p, ok := rt.ps.mp.ents.Places.Get(int32(place))
	if !ok {
		return 0
	}
	b := p.Raw[:]
	n := min(rdI32(b, placeOffSlotCount), placeMaxSlots)
	pos := rt.worldPos(u)
	best, bestD := 0, float32(0)
	for i := 1; i <= n; i++ {
		occ := rdI32(b, placeOffSlots+4*i)
		if occ == u {
			best = i
			bestD = -1
			break
		}
		if occ != 0 {
			continue
		}
		d := searchD2(rt.placeSlotPos(place, i), pos)
		if bestD == 0 || d < bestD {
			best, bestD = i, d
		}
	}
	if best == 0 {
		return 0
	}
	fresh := rdI32(b, placeOffSlots+4*best) != u
	wrI32(b, placeOffSlots+4*best, u)
	if r := rt.rec(u); r != nil {
		putU16(r.Raw[:], unitOffPlace, uint16(place))
		putU16(r.Raw[:], unitOffPlaceSlot, uint16(best))
	}
	if fresh {
		rt.updateFormation(u, true)
	}
	return best
}

// placeSlotPos is 0x4C2470: the world point of slot i (1-based).
func (rt *aiRuntime) placeSlotPos(place, i int) [3]float32 {
	p, ok := rt.ps.mp.ents.Places.Get(int32(place))
	if !ok || i < 1 {
		return [3]float32{}
	}
	off := placeOffSlotPos + 12*(i-1)
	return [3]float32{rdF32(p.Raw[:], off), rdF32(p.Raw[:], off+4), rdF32(p.Raw[:], off+8)}
}

// placeSlotHeading is 0x4C24B0 in degrees (0x50ABD0(dir / pi * 180)).
func (rt *aiRuntime) placeSlotHeading(place, i int) float32 {
	p, ok := rt.ps.mp.ents.Places.Get(int32(place))
	if !ok || i < 1 {
		return 0
	}
	return float32(float64(rdF32(p.Raw[:], placeOffSlotDir+4*(i-1))) * 180 / math.Pi)
}

// ---- FOLLOW_FORMATION 15 (0x4BE770) ----------------------------------------------

// followFormation walks to leaderAnchor + the member's slot offset. The first
// run freezes the target in the order params (p1, p2, p3 = 1) and copies the
// leader's anchor into its "previous" fields. Arrival, a nearer enemy, or the
// deadline ends it; the AI re-issues it.
func (rt *aiRuntime) followFormation(en *aiEnt, o *ai.Order) {
	if rt.inH(en) {
		rt.endOrder(en)
		return
	}
	a := en.act
	l := rt.Leader(en.rec)
	var target [3]float32
	if o.P[2] == 1 {
		target = rt.local([3]float32{float32(o.P[0]), float32(o.P[1]), 0})
		target[2] = a.pos[2]
	} else {
		w := rt.slotWorldPos(en.rec)
		rt.setOrderParam(en, 0, int(w[0]))
		rt.setOrderParam(en, 1, int(w[1]))
		rt.setOrderParam(en, 2, 1)
		if l != 0 && l != en.rec {
			rt.freezePrevAnchor(l)
		}
		target = rt.local(w)
		target[2] = a.pos[2]
	}
	d2 := sqDist2(target[0], target[1], a.pos[0], a.pos[1])
	reach := rt.reachTask15(en)
	if d2 <= reach*reach {
		rt.stopWalk(en)
		if lr := rt.rec(l); l != 0 && l != en.rec && lr != nil && lr.Sub33 != nil {
			// AI units face the formation heading (degrees).
			a.heading = float32(float64(rdF32(lr.Sub33[:], teamOffAngle)) * 180 / math.Pi)
			a.place()
		}
		rt.endOrder(en)
		return
	}
	if t := rt.ents[en.target]; t != nil && !t.dead {
		tp := rt.stagePos(t)
		if sqDist2(tp[0], tp[1], a.pos[0], a.pos[1]) < d2 {
			rt.endOrder(en) // an enemy is nearer than the formation point
			return
		}
	}
	if o.Team && !rt.formationIssuerOK(o.Issuer, a.pos) {
		rt.clearShare(en, o) // 0x4BE770 clears +0x32 before the request [C i65 1]
	}
	budget := 500
	if d2 >= 2250000 {
		budget = 1000
	}
	res, st := rt.walkToOrder(en, o, target, reach, budget)
	if res != walkArrived {
		rt.keepShare(en, o, st) // KeepShare: 0 or 3 keep the flag
	}
	if res == walkFailed {
		rt.endOrder(en)
	}
	en.started = true
}

// formationIssuerOK is the pre-request issuer test of 0x4BE770 [C i65 1]:
// the issuer is valid and alive, its queue holds the order (current or
// pending, 0x4BB8D0 with id 15), and its planar squared distance to the unit
// (p, stage-local) is below LD_FM_DT (0xA3CC74, 160000).
func (rt *aiRuntime) formationIssuerOK(issuer int, p [3]float32) bool {
	g, ok := rt.ents[issuer]
	if !ok || g.dead {
		return false
	}
	if (g.cur == nil || g.cur.ID != ai.OrderFollowFormation) && !g.queue.Has(ai.OrderFollowFormation) {
		return false
	}
	gp := rt.stagePos(g)
	return sqDist2(p[0], p[1], gp[0], gp[1]) < ai.LDFmDT
}

// ---- FOLLOW_UNIT 16 (0x4BED40) -------------------------------------------------------

// followUnit keeps p3 units away from unit p1 at bearing p2 degrees from its
// heading: goal = target + p3 * (cos, sin)(heading + p2).
func (rt *aiRuntime) followUnit(en *aiEnt, o *ai.Order) {
	t := rt.ents[o.P[0]]
	// i60 Q2 2 (0x4BED40): record gone ends it, a dead followed unit does not.
	// Then, on the executing unit (dis 0x4BEDFD-0x4BEE1D) [C i72 7a]: an
	// attack action (0x510F80) returns with the order kept, and so does any
	// action outside the idle family (0x508AB0 == 0, moveReady): a walking
	// follower (the port's walk is action 0 with a mover) is left alone until
	// its walk ends.
	if rt.inH(en) || t == nil {
		rt.endOrder(en)
		return
	}
	if rt.cb != nil && attackAction(rt.cb.actionOf(en.rec)) {
		return
	}
	if !rt.moveReady(en) {
		return
	}
	a := en.act
	tp := rt.stagePos(t)
	ang := float64(rt.heading(t)+float32(o.P[1])) * math.Pi / 180
	goal := [3]float32{tp[0] + float32(o.P[2])*float32(math.Cos(ang)), tp[1] + float32(o.P[2])*float32(math.Sin(ang)), tp[2]}
	d2 := sqDist2(goal[0], goal[1], a.pos[0], a.pos[1])
	reach := rt.reach(en)
	dt := float32(math.Hypot(float64(tp[0]-a.pos[0]), float64(tp[1]-a.pos[1])))
	switch {
	case d2 <= reach*reach:
		rt.stopWalk(en)
		if rt.Leader(en.rec) != 0 {
			a.heading = rt.heading(t)
			a.place()
		}
		rt.endOrder(en)
		return
	case dt < float32(o.P[2]):
		rt.endOrder(en) // already closer than the follow distance
		return
	}
	if et := rt.ents[en.target]; et != nil && !et.dead {
		ep := rt.stagePos(et)
		if sqDist2(ep[0], ep[1], a.pos[0], a.pos[1]) < d2 {
			rt.endOrder(en) // my target is nearer than the goal
			return
		}
	}
	budget := 500
	if dt >= 1500 {
		budget = 1000
	}
	// A failed move keeps the order (it ends at its 5000 ms deadline, i60 Q2 2).
	if res, st := rt.walkToOrder(en, o, goal, reach, budget); res != walkArrived {
		rt.keepShare(en, o, st) // 0x4BED40: KeepShare [C i65 1]
	}
	en.started = true
}

// ---- GATE_OPEN 17 (0x4A71F0) ---------------------------------------------------------

// GateEvent is the item event 0x20 an order posted at a gate.
type GateEvent struct {
	Gate int
	At   uint32
}

// gateState is the state byte (+0xD1) of a gate (side state of the script
// host); 1 and 0 are the two toggle positions.
func (rt *aiRuntime) gateState(id int) int {
	if rt.gates != nil {
		return rt.gates(id)
	}
	if sc := rt.ps.scriptHost(); sc != nil {
		return sc.Side().Get(fmt.Sprintf("gate:%d:state", id))
	}
	return 0
}

// gateOpen: p1 = gate item, p2 = 0 open / 1 close. Always ends at once; posts
// the toggle event 0x20 when the gate is not yet in the wanted state. The gate
// animation consuming the event is facility_play.go:579; the events are recorded.
func (rt *aiRuntime) gateOpen(en *aiEnt, o *ai.Order) {
	st := rt.gateState(o.P[0])
	if (o.P[1] == 0 && st == 1) || (o.P[1] != 0 && st == 0) {
		rt.GateEvents = append(rt.GateEvents, GateEvent{Gate: o.P[0], At: rt.clock})
	}
	rt.pop(en)
}

// ---- RECRUIT 18 (0x4C09A0) -------------------------------------------------------------

// Nation fields the recruit executor pays from [C offsets, H meaning]: money
// +0x1371 (f32), supply +0x14A5 (f32), population +0x1385 (i32), plus the
// spent counters +0x138D / +0x1475 (f32).
const (
	natOffMoney   = 0x1371
	natOffSpentA  = 0x138D
	natOffSpentB  = 0x1475
	natOffSupply  = 0x14A5
	natOffPopCnt  = 0x1385
	recruitCost   = 2.0
	recruitSupply = 1.0
)

// recruitPays is 0x4B5BF0 / 0x4B5010: one soldier costs 2.0 money, 1.0 supply
// and 1 population.
func recruitPays(n *entities.Nation) bool {
	if rdF32(n.Raw[:], natOffMoney) < recruitCost || rdF32(n.Raw[:], natOffSupply) < recruitSupply || rdI32(n.Raw[:], natOffPopCnt) < 1 {
		return false
	}
	wrF32(n.Raw[:], natOffMoney, rdF32(n.Raw[:], natOffMoney)-recruitCost)
	wrF32(n.Raw[:], natOffSpentA, rdF32(n.Raw[:], natOffSpentA)-recruitCost)
	wrF32(n.Raw[:], natOffSpentB, rdF32(n.Raw[:], natOffSpentB)+recruitCost)
	wrF32(n.Raw[:], natOffSupply, rdF32(n.Raw[:], natOffSupply)-recruitSupply)
	wrI32(n.Raw[:], natOffPopCnt, rdI32(n.Raw[:], natOffPopCnt)-1)
	return true
}

// recruit runs once: a leader buys infantry (ranking 0) of its own race, as
// many as it can pay for up to the team cap of 20, and each joins its team at
// the leader's position plus its slot offset. Spawning goes through
// RecruitHook (the play session creates the unit, the actor and the team
// join); without it nothing is bought.
func (rt *aiRuntime) recruit(en *aiEnt) {
	defer rt.pop(en)
	r := rt.rec(en.rec)
	if r == nil || r.Sub33 == nil || rt.RecruitHook == nil || rt.ps == nil {
		return
	}
	nat, ok := rt.ps.mp.ents.Nations.Get(int32(r.NationID))
	if !ok {
		return
	}
	if id, known := rt.recruitType(en.rec); known && id == 0 {
		return // no rank-0 type of the race: end before paying [C i16 Q3.3]
	}
	for int(int8(r.Sub33[teamOffCount])) < ai.FormationMax && recruitPays(nat) {
		if rt.RecruitHook(en.rec) == 0 {
			break
		}
	}
	rt.updateFormation(en.rec, true)
}

// ---- SPECIAL_MOVEMENT 22 (0x4C2680) ---------------------------------------------------

// specialClip finds the EXTRA clip of special movement index idx: action
// 0x6B + idx is the EXTRA(idx+1) row of the action table [H on the +1].
func specialClip(a *missionActor, idx int) *animation.Action {
	return clipFor(a, animation.ActionKey{Position: "STAND", Movement: fmt.Sprintf("EXTRA%d", idx+1)})
}

// specialMovement plays clip p1 (EXTRA row) p3 times: it starts the clip while
// the count p3 is above zero (each start decrements it); when the clip has
// finished it ends if none are left, else it restarts. The deadline ends it
// (the queue expiry).
func (rt *aiRuntime) specialMovement(en *aiEnt, o *ai.Order) {
	a := en.act
	want := 0x6B + o.P[0]
	if en.started && en.action == want {
		if !clipFinished(a) {
			return
		}
		if o.P[2] < 1 {
			rt.endOrder(en)
			return
		}
	} else if o.P[2] <= 0 {
		return // nothing to play: only the deadline ends it
	}
	act := specialClip(a, o.P[0])
	if act == nil {
		rt.endOrder(en)
		return
	}
	a.mover = nil
	rt.playClip(en, act, false)
	en.started, en.action = true, want
	rt.setOrderParam(en, 2, o.P[2]-1)
}
