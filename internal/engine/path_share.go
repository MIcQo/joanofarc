package engine

import (
	"joanofarc/internal/ai"
	"joanofarc/internal/world"
)

// Path share mode of the path request 0x505DD0 [C i23 1, i65 1].
//
// An order copied onto a team member (ai.Order.Team, order +0x32, issuer
// +0x36) asks 0x505DD0 for share mode. When the guide (the issuer) is valid,
// alive and within 320 units (length_sq <= 102400.0, 3-D), the request does
// not plan toward the executor's goal:
//   - the guide has no path (standing): status 3, nothing issued;
//   - else the goal is the guide's last path node plus the unit's current
//     offset to the guide (z of the node); a unit already exactly there gets
//     status 0; otherwise a path is planned there: 1 with nodes, 2 without.
//
// Outside those conditions the request is a normal one. The executors then
// keep or clear the flag (ai.PathStatus.KeepShare / KeepShareStrict).
//
// Extra gate [C i66 Q2]: the unit's own body must stand on a walk-mesh polygon
// (0x50AC20 = body +0x20E != 0), else the request is normal. The port keeps
// the body polygon per actor (missionPreview.bodyPolygon, 0x6AE8E0) [C i68
// Q3]. Unloading a node clears the polygons of its bodies (0x42AC40 ->
// 0x449780 -> 0x6AD450), so a unit of an unloaded node makes a normal
// request, not a share one [C i68 Q2]. There is no self test, but a unit
// guided by itself never occurs: share-flagged orders come only from ORDER
// 0x661340, which queues the unit's own flag-0 copy first, so 0x4BAC60's
// same-kind dedupe drops the self-copy [C i69 Q3]. The path is kept as the
// faithful fallback (share mode with offset 0).
//
// The guide-route copy of 0x6AC050 (copyGuidePath) runs when the goal is
// inside the box of the unit's world node, that node is loaded (node byte
// +0x43 = stream state, 0 unloaded / 1 loaded) and no track route runs
// (unit +0x3C9 == 0); status is then `list non-empty ? 1 : 3` [C i67 Q1].
// The gate is aiRuntime.shareOwnMesh. The port loads only mp.stage, so
// "loaded" is stage == mp.stage [S i67 Q1]. [C divergence, i69 Q7] Scenarios
// 2-7 have 2 to 10 nodes, and the original loads and simulates every
// neighbour node within 8000 of the camera pivot (kept within 16000); the
// port simulates mp.stage only ([PORT] until neighbour stages are streamed).

// shareGoal is the share branch of 0x505DD0 for en guided by guide. ok is
// false when share mode does not apply (normal request). Otherwise st is
// PathFollowing (guide standing), PathPending (already on the goal) or
// PathReady, meaning "plan to goal".
func (rt *aiRuntime) shareGoal(en *aiEnt, guide int) (goal [3]float32, st ai.PathStatus, ok bool) {
	g := rt.ents[guide]
	if g == nil || g.dead || en.act == nil {
		return goal, 0, false
	}
	if !rt.onMesh(en) {
		return goal, 0, false
	}
	u, gp := en.act.pos, rt.stagePos(g)
	off := [3]float32{u[0] - gp[0], u[1] - gp[1], u[2] - gp[2]}
	if off[0]*off[0]+off[1]*off[1]+off[2]*off[2] > ai.ShareGuideRange2 {
		return goal, 0, false
	}
	var rest [][3]float32 // the steered hero has no path list: standing [S]
	if g.act != nil && g.act.mover != nil {
		_, rest = g.act.mover.PlanList() // goal = the list's last node (0x66E940) [C i68 Q1]
	}
	if len(rest) == 0 {
		return goal, ai.PathFollowing, true
	}
	last := rest[len(rest)-1]
	goal = [3]float32{last[0] + off[0], last[1] + off[1], last[2]}
	if u[0] == goal[0] && u[1] == goal[1] {
		return goal, ai.PathPending, true
	}
	if rt.stageLoaded() && rt.sectorOf(en) == nil { // i66 step 4: no sector -> 3 [C i67 Q1]
		return goal, ai.PathFollowing, true
	}
	return goal, ai.PathReady, true
}

// stageLoaded reports whether the port has a stage at all.
func (rt *aiRuntime) stageLoaded() bool {
	return rt.ps != nil && rt.ps.mp != nil && rt.ps.mp.stage != nil
}

// sectorOf is the world node of a unit (unit +0x339) [C i67 Q1]: the node
// lookup 0x54A2C0 of the position commit 0x4FEE60 at the unit's world point
// (nodeStream.nodeAt; the commit itself is nodeStream.link in streamFrame). The original keeps the last node of a unit that leaves
// every node box (sticky), so it is nil only for a unit never linked. Without
// a node stream (no play session world) every unit with a body is on the
// stage in play.
func (rt *aiRuntime) sectorOf(en *aiEnt) *world.Stage {
	if !rt.stageLoaded() || en.act == nil {
		return nil
	}
	mp := rt.ps.mp
	if mp.stream == nil {
		return mp.stage
	}
	// A read of +0x339: the lookup without the relink, which only the
	// position commit (streamFrame) performs.
	if n := mp.stream.nodeAt(en.act.recno, mp.worldPoint(en.act.pos)); n != nil {
		return n.stage
	}
	return nil
}

// shareOwnMesh is the sector gate of the 0x6AC050 branch [C i67 Q1]: the
// unit's node is loaded (stream state +0x43 == 1, nodeLoaded) and the goal
// lies inside its box, inclusive on both ends and 3-D (z fixed at
// -5000..+5000, 0x60D5F0, nodeBoxHas). Without a stage (tests, no mission)
// there is no node and the gate is false.
func (rt *aiRuntime) shareOwnMesh(en *aiEnt, goal [3]float32) bool {
	n := rt.sectorOf(en)
	if !rt.nodeLoaded(n) {
		return false
	}
	return nodeBoxHas(n, rt.ps.mp.worldPoint(goal))
}

// pathRequest is 0x505DD0 for the executor of order o: in share mode toward
// the shared goal, else toward goal. It returns the status the executor
// tests [C i72 7c]:
//   - 0 (PathPending) without planning when the unit's own path list +0x432
//     is non-empty, or when its position equals goal exactly (0x60CED0,
//     x, y and z);
//   - 1 / 2 for a planned path with / without nodes; 2 also for a unit
//     without a world node (+0x339 == 0, plan -> no mesh);
//   - 3 for the share failures (standing guide, no node, empty copy).
//
// first is the port's order-start request: the executor's first call plans
// even while a path of an earlier order runs. budget is param_5, the A*
// expansion cap of every planner call (0x66CB40 -> 0x66CE30) [C i72 7d]. A
// body without physics (+0x3B8) takes the l.661-670 branch before any of
// these tests (orderMove, body_off.go); its request keeps the list gate.
// Share mode has no list gate: every share request clears the path and
// copies or plans again [C i72 7c]; the callers stop asking once the share
// flag is cleared on status 1 / 2 (keepShare).
func (rt *aiRuntime) pathRequest(en *aiEnt, o *ai.Order, goal [3]float32, first bool, budget int) ai.PathStatus {
	if o != nil && o.Team {
		if sg, st, ok := rt.shareGoal(en, o.Issuer); ok {
			if st != ai.PathReady {
				return st
			}
			// Step 5: 0x422F10 clears the unit's path (+0x432, +0x473) before
			// the copy or the plan, unless a track route runs [C i68 Q4]. An
			// empty copy then leaves the unit standing with status 3 (a
			// guide == unit, which never occurs [C i69 Q3], would have its
			// own list emptied here). 0x422F10 zeroes the walker node index
			// +0x3E6, +0x3EA and the detour-active flag +0x3F2, not the
			// detour phase +0x3EE or waitInit +0x3FA [C i69 Q6].
			dropped := false
			if !rt.trackRouteRuns(en) {
				dropped = en.act.mover != nil
				rt.stopWalk(en)
				rt.moveRequested(en.act, true) // the +0x3F2 detour flag reset; wait +0x3F6 = +0x3FA (l.453)
			}
			var st ai.PathStatus
			switch {
			case rt.shareOwnMesh(en, sg) && !rt.onTrack(en):
				st = rt.copyShare(en, o.Issuer)
			case rt.sectorOf(en) != nil && !rt.ps.mp.bodyOff(en.act):
				// Step 7: the coarse plan, status 2 - (n != 0) (path_coarse.go).
				st = rt.coarsePlan(en, sg, true, budget)
			default:
				st = rt.plan(en, sg, budget) // no stage (tests) or body off (+0x3B8)
			}
			rt.standAfterClear(en, dropped)
			return st
		}
	}
	if !first && !pathListEmpty(en.act) {
		return ai.PathPending // own list non-empty: no re-plan (0x66E8A0 != 0)
	}
	if !rt.bodyOff(en) && en.act != nil && en.act.pos == goal {
		return ai.PathPending // 0x60CED0: already exactly on the goal
	}
	return rt.plan(en, goal, budget)
}

// farPlanD2 is 0x9D565C (2250000.0 = 1500^2): beyond it the executors 7/8
// (0x4BFA10), 12 (0x4BD420) and 13 (0x4BDBC0) double the planner budget for
// a unit of ranking > 2.
const farPlanD2 = 2250000

// rankedBudget is the budget pick of 0x4BFA10 / 0x4BD420 / 0x4BDBC0: 500,
// 1000 when ranking +0x104 > 2 and the squared distance d2 to the goal is
// >= 2250000 [C dq 0x4BFA10 l.39-64, 0x4BD420 l.125-133, 0x4BDBC0 l.66-75].
func rankedBudget(en *aiEnt, d2 float32) int {
	if en.ranking > 2 && d2 >= farPlanD2 {
		return 1000
	}
	return 500
}

// pathListEmpty is the 0x66E8A0 == 0 test of 0x505DD0 on the unit's own list
// +0x432: no walk, or a walk at its end (the walker clears the list there).
func pathListEmpty(a *missionActor) bool {
	return a == nil || a.mover == nil || a.mover.PlanCount() == 0
}

// bodyOff is the +0x3B8 test of 0x505DD0 for en (false without a stage).
func (rt *aiRuntime) bodyOff(en *aiEnt) bool {
	return rt.ps != nil && rt.ps.mp != nil && en.act != nil && rt.ps.mp.bodyOff(en.act)
}

// plan issues the walk to goal: PathReady when a route runs, PathNoRoute when
// the planner found none. A goal outside the unit's node box or on an
// unloaded node takes the coarse plan (wantsCoarse, path_coarse.go). budget
// is the planner expansion cap (0x505DD0 param_5).
func (rt *aiRuntime) plan(en *aiEnt, goal [3]float32, budget int) ai.PathStatus {
	if rt.wantsCoarse(en, goal) {
		return rt.coarsePlan(en, goal, false, budget)
	}
	if !rt.moveTo(en.act, goal, budget) {
		return ai.PathNoRoute
	}
	return ai.PlanStatus(1)
}

// shareIssuerOK is the issuer test of the strict keep rule (orders 7/8, 9,
// 12, 13, 14): the issuer is valid and alive and either has no queue or runs
// order 15 [C i65 1]. Every port unit has a queue [S: the original's +0x2A1
// is allocated for AI units; the "no queue" case does not occur here].
func (rt *aiRuntime) shareIssuerOK(issuer int) bool {
	g, ok := rt.ents[issuer]
	if !ok || g.dead {
		return false
	}
	return g.cur != nil && g.cur.ID == ai.OrderFollowFormation
}

// keepShare applies an executor's keep rule to the share flag: strict for
// orders 7/8, 9, 12, 13 and 14, KeepShare for 15 and 16. A cleared flag stays
// cleared for the rest of the order (running copy and queue entry).
func (rt *aiRuntime) keepShare(en *aiEnt, o *ai.Order, st ai.PathStatus) {
	if o == nil || !o.Team {
		return
	}
	keep := false
	switch o.ID {
	case ai.OrderFollowFormation, ai.OrderFollowUnit:
		keep = st.KeepShare()
	default:
		keep = st.KeepShareStrict(rt.shareIssuerOK(o.Issuer))
	}
	if !keep {
		rt.clearShare(en, o)
	}
}

// clearShare clears order +0x32 for the rest of the order.
func (rt *aiRuntime) clearShare(en *aiEnt, o *ai.Order) {
	o.Team = false
	en.queue.ClearTeam(o.ID)
}

// onMesh is the 0x50AC20 gate: the stored body polygon (+0x20E) is set [C i68
// Q2/Q3]. A unit whose node is not loaded has lost it (0x6AD450). Without a
// nav object (tests, no stage) the unit counts as on-mesh [S i68 Q2: every
// shipped node has a PFD, so this case is test-only].
func (rt *aiRuntime) onMesh(en *aiEnt) bool {
	if rt.ps == nil || rt.ps.mp == nil || rt.ps.mp.stage == nil || rt.ps.mp.stage.Nav == nil {
		return true
	}
	if !rt.nodeLoaded(rt.sectorOf(en)) { // node unloaded: polygon cleared
		return false
	}
	return rt.ps.mp.bodyPolygon(en.act) != nil
}

// standAfterClear returns a unit whose walk the step-5 clear dropped, and
// that got no new path, to its idle clip, as the arrival branch of stepOrders
// does; the clip pick draws from the AI stream. [H i69 Q6] Neither 0x422F10,
// the share branch nor the executors' status-3 handling sets an action, and
// the walker's end-of-path idle (0x52DAA0 l.479-491) does not run on an
// emptied list, so the original seems to leave the walk action [S]; the
// visible result is open. [PORT] idle avoids "walking in place" with no
// mover. Watchpoint that settles it: break at 0x4BEBE9 (return of the 0x505DD0
// call in 0x4BE770) with AL == 3 for a walking follower whose guide has a
// non-empty list, then watch for 60 frames unit +0x215 (action), the +0x432
// count, body (+0x2F5 -> +0x5C -> 0x6AF310) +0x22C / +0x260 (walk slot speed)
// and unit +0xE / +0x12 (position).
func (rt *aiRuntime) standAfterClear(en *aiEnt, dropped bool) {
	a := en.act
	if !dropped || a == nil || a.mover != nil || a.idle == nil || a.anim == nil || rt.ps == nil || rt.idlePlaying(a) {
		return
	}
	rt.playIdle(en)
}

// trackRouteRuns is the exception of the step-5 clear: a running track route
// (+0x3C9 != 0, task 14, list non-empty, node +0x5C != 0) keeps its path [C
// i68 Q4]. Node +0x5C is the node's track-set object, allocated on every node
// load (0x4F2F80, with or without a .trk) and freed and zeroed on unload
// (0x449780), so non-zero means "node loaded" [C i69 Q4]; the port's one
// stage is always loaded, so the term is always true here.
func (rt *aiRuntime) trackRouteRuns(en *aiEnt) bool {
	return rt.onTrack(en) && rt.RawTask(en.rec) == 14 && en.act != nil && en.act.mover != nil && !en.act.mover.Arrived()
}

// leggedPlanStart is src[0] of a legged plan (normal branch of 0x505DD0 when
// the goal is outside the node box or the node is unloaded): the coarse plan
// 0x66CB40 runs on (x/32, y/32, 0), its header is the truncated start, and
// 0x66FAA0(32, 1) / 0x66FA00(16, 16, 0) scale and shift it, so the list
// start is (32*trunc(x/32)+16, 32*trunc(y/32)+16, 0) in world coordinates
// for the unit position at plan time [C i69 Q4]. It is the header of the
// coarse list (coarseList, path_coarse.go); the mover keeps it stage-local.
func leggedPlanStart(wx, wy float32) [3]float32 {
	return [3]float32{float32(32*int32(wx/32) + 16), float32(32*int32(wy/32) + 16), 0}
}

// onTrack is the +0x3C9 test of step 6: exactly unit +0x3C9 != 0 (track id),
// no task or node +0x5C test [C i67 Q3b]. Writers: the script built-ins
// (set_unit_track, the curr_task leader copy), MOVE_ON_TRACK (p1) and orders
// 7 / 8 (the 4th parameter, ai_play.go walk); clears: the 7 / 8 / 9 end and
// cancel bodies 0x4C1670 / 0x4C17A0 (nits.go orderEndBody).
func (rt *aiRuntime) onTrack(en *aiEnt) bool {
	return rt.ps != nil && rt.ps.unitTrackID(en.rec) != 0
}

// copyShare is the 0x6AC050 branch: rebuild the unit's own path from the
// guide's planned list and return 1 with nodes, else 3 [C i66 Q2, i67 Q3a].
// The unit's path was cleared before (step 5), so an empty copy leaves it
// standing [C i68 Q4].
func (rt *aiRuntime) copyShare(en *aiEnt, guide int) ai.PathStatus {
	g := rt.ents[guide]
	if g == nil || g.act == nil || g.act.mover == nil || en.act == nil {
		return ai.PathFollowing
	}
	u, gp := en.act.pos, rt.stagePos(g)
	// src = the guide's whole planned list (+0x432): [0] = the list start
	// (header +0x1D), then every node including the passed ones [C i68 Q1].
	start, plan := g.act.mover.PlanList()
	if len(plan) == 0 {
		return ai.PathFollowing
	}
	nodes := append([][3]float32{start}, plan...)
	var nav *world.NavMesh
	var poly *world.NavPoly
	var nd *world.Stage
	if rt.stageLoaded() {
		// The copy walks the unit's node mesh in that node's frame (the gate
		// shareOwnMesh holds: the node is loaded and the goal inside it).
		if nav, nd = rt.ps.mp.unitNav(en.act.recno, u); nav != nil {
			if poly = rt.ps.mp.bodyPolygon(en.act); poly != nil && en.act.bodyNav != nav {
				poly = nil // the body stands on another node's mesh
			}
		}
	}
	if nd != nil {
		u, gp = nodeFrame(nd, u, -1), nodeFrame(nd, gp, -1)
		for i := range nodes {
			nodes[i] = nodeFrame(nd, nodes[i], -1)
		}
	}
	pts := copyGuidePath(nav, poly, u, gp, nodes)
	if nd != nil {
		for i := range pts {
			pts[i] = nodeFrame(nd, pts[i], 1)
		}
	}
	if len(pts) < 2 || rt.ps == nil || rt.ps.mp == nil || !rt.ps.mp.orderPath(en.act, pts[1:]) {
		return ai.PathFollowing
	}
	rt.tuneMover(en.act) // the AI path rules, as after moveTo
	rt.moveRequested(en.act, true)
	return ai.PathReady
}

// nodeFrame moves the play-frame point p into the frame of node nd (sign
// -1) or back (sign 1); nd's origin is relative to the play frame.
func nodeFrame(nd *world.Stage, p [3]float32, sign float32) [3]float32 {
	return [3]float32{p[0] + sign*nd.Origin[0], p[1] + sign*nd.Origin[1], p[2]}
}

// shareAttachDist2 is the 0x9D56C8 constant (9.0): the unit attaches to the
// guide's path at the first segment whose infinite line passes within 3 units.
const shareAttachDist2 = 9

// copyGuidePath is the share-mode path copy 0x6AC050 [C i66 Q2, i67 Q3a, i68].
// nodes is the guide's planned list (index 0 = its start); the guide is at gp.
// Work is in ints of the stage-local frame (port positions are stage-local, so
// the record origin shift is 0 [S]). The offset is truncated first: offX =
// int32(u.x - gp.x), A = int32(node.x + float32(offX)), the same for y and B
// (i67: trunc(a + trunc(d))). Segment k is attached when len2 = dx^2+dy^2 > 0
// and cross^2/len2 < 9 with (dx,dy) = B-A, cross = dx*(P.y-A.y) - dy*(P.x-A.x)
// (i32 products, float division); P is the unit's own position. On attach A
// and last become P (0x66A380 int2 copy, l.188-192) for that segment only;
// later segments start at the shifted src[k-1] [C i68 #1]. The result starts
// with the unit.
//
// With a mesh each attached segment A->B is cast through the polygons with
// NavMesh.Walk starting at the body polygon poly (+0x20E); A never moves inside
// a segment, each pass recasts A->B in the next polygon with last = C:
//   - inside (0): append B (z = PolyHeight), next segment;
//   - exit (1): a wall or a blocked (state 1) neighbour appends C and stops;
//     else poly = next, last = C; C == A stops;
//   - miss (2): append last when last != A, then stop [C i68 Q4].
//
// The walk stays on nav: guide points outside it are clipped at its edge [C
// i68 Q2]. Without a mesh (nav == nil: tests, no stage) every shifted node
// from the attach segment on is copied with the guide node's z.
func copyGuidePath(nav *world.NavMesh, poly *world.NavPoly, u, gp [3]float32, nodes [][3]float32) [][3]float32 {
	offX, offY := int32(u[0]-gp[0]), int32(u[1]-gp[1])
	px, py := int32(u[0]), int32(u[1])
	out := [][3]float32{u}
	if nav != nil && poly == nil {
		return nil // off-mesh: the 0x50AC20 gate fails first
	}
	add := func(p *world.NavPoly, x, y int32, z float32) {
		if nav != nil {
			z = nav.PolyHeight(p, float32(x), float32(y))
		}
		out = append(out, [3]float32{float32(x), float32(y), z})
	}
	attached := false
segments:
	for k := 1; k < len(nodes); k++ {
		ax, ay := int32(nodes[k-1][0]+float32(offX)), int32(nodes[k-1][1]+float32(offY))
		bx, by := int32(nodes[k][0]+float32(offX)), int32(nodes[k][1]+float32(offY))
		if !attached {
			dx, dy := bx-ax, by-ay
			len2 := dx*dx + dy*dy
			cross := dx*(py-ay) - dy*(px-ax)
			if len2 <= 0 || float32(cross)*float32(cross)/float32(len2) >= shareAttachDist2 {
				continue
			}
			attached = true
			ax, ay = px, py // A = P on the attach segment (test above used the shifted A)
		}
		if nav == nil {
			add(nil, bx, by, nodes[k][2])
			continue
		}
		if ax == bx && ay == by {
			continue
		}
		lastX, lastY := ax, ay
		// The original's loop has no counter (0x6AC050 l.117-184, 0x6736E0);
		// it is bounded by the polygon count: the exit t is an exact i32
		// ratio, identical on the shared side and strictly increasing, so no
		// polygon repeats [C i69 Q5]. The cap is exact; on hitting it
		// (unreachable) the copy stops and keeps the appended nodes.
		for pass := 0; pass < len(nav.Polys); pass++ {
			r, next, cx, cy := nav.Walk(poly, ax, ay, bx, by)
			switch r {
			case world.WalkInside:
				add(poly, bx, by, 0)
				continue segments
			case world.WalkExit:
				nb := nav.Poly(next)
				if nb == nil || nb.State == world.PolyBlocked {
					add(poly, cx, cy, 0)
					break segments
				}
				poly, lastX, lastY = nb, cx, cy
				if cx == ax && cy == ay {
					break segments
				}
			default:
				if lastX != ax || lastY != ay {
					add(poly, lastX, lastY, 0)
				}
				break segments
			}
		}
		break
	}
	if len(out) == 1 {
		return nil
	}
	return out
}
