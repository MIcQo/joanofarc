package engine

import "joanofarc/internal/ai"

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
// (0x50AC20 = body +0x20E != 0), else the request is normal. The port has no
// per-body polygon id; "stands on a nav polygon" is nav.FindPolygon != nil
// [H: the port treats a unit with no nav object as on-mesh]. In shipped
// stages the stage PFD is itself a mesh record, so this only drops
// off-mesh units [S].
//
// The guide-route copy of 0x6AC050 (copyGuidePath) runs when the goal is
// inside the unit's sector box, no track route runs and sector byte +0x43 is
// set; status is then `list non-empty ? 1 : 3`. The port has no sector
// records and the writer of +0x43 was not located (open point, i66), so the
// gate is the hook aiRuntime.shareOwnMesh, nil = false: without it a share
// request plans to the goal [H].

// shareGoal is the share branch of 0x505DD0 for en guided by guide. ok is
// false when share mode does not apply (normal request). Otherwise st is
// PathFollowing (guide standing), PathPending (already on the goal) or
// PathReady, meaning "plan to goal".
func (rt *aiRuntime) shareGoal(en *aiEnt, guide int) (goal [3]float32, st ai.PathStatus, ok bool) {
	g := rt.ents[guide]
	if g == nil || g.dead || en.act == nil || guide == en.rec {
		return goal, 0, false
	}
	if !rt.onMesh(en.act) {
		return goal, 0, false
	}
	u, gp := en.act.pos, rt.stagePos(g)
	off := [3]float32{u[0] - gp[0], u[1] - gp[1], u[2] - gp[2]}
	if off[0]*off[0]+off[1]*off[1]+off[2]*off[2] > ai.ShareGuideRange2 {
		return goal, 0, false
	}
	var rest [][3]float32 // the steered hero has no path list: standing [S]
	if g.act != nil && g.act.mover != nil {
		rest = g.act.mover.Remaining()
	}
	if len(rest) == 0 {
		return goal, ai.PathFollowing, true
	}
	last := rest[len(rest)-1]
	goal = [3]float32{last[0] + off[0], last[1] + off[1], last[2]}
	if u[0] == goal[0] && u[1] == goal[1] {
		return goal, ai.PathPending, true
	}
	return goal, ai.PathReady, true
}

// pathRequest is 0x505DD0 for the executor of order o: in share mode toward
// the shared goal, else toward goal when replan is set (the executor's own
// rebuild rule). It returns the status the executor tests: 0 when nothing was
// issued, 1 / 2 for a planned path with / without nodes, 3 for a standing
// guide. A share-mode plan is rebuilt only when no walk runs or the shared
// goal moved more than 150 units [H: 0x505DD0 replans on every call; the
// port keeps the walkTo throttle].
func (rt *aiRuntime) pathRequest(en *aiEnt, o *ai.Order, goal [3]float32, replan bool) ai.PathStatus {
	if o != nil && o.Team {
		if sg, st, ok := rt.shareGoal(en, o.Issuer); ok {
			if st != ai.PathReady {
				return st
			}
			moved := sqDist2(sg[0], sg[1], en.shareGoal[0], en.shareGoal[1]) > 150*150
			if en.act.mover != nil && !moved {
				return ai.PathPending
			}
			en.shareGoal = sg
			if rt.shareOwnMesh != nil && rt.shareOwnMesh(en, sg) && !rt.onTrack(en) {
				return rt.copyShare(en, o.Issuer)
			}
			return rt.plan(en, sg)
		}
	}
	if !replan {
		return ai.PathPending
	}
	return rt.plan(en, goal)
}

// plan issues the walk to goal: PathReady when a route runs, PathNoRoute when
// the planner found none.
func (rt *aiRuntime) plan(en *aiEnt, goal [3]float32) ai.PathStatus {
	if !rt.moveTo(en.act, goal) {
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

// onMesh is the 0x50AC20 gate: the body stands on a nav polygon. Without a nav
// object (tests, no stage) the unit counts as on-mesh [H].
func (rt *aiRuntime) onMesh(a *missionActor) bool {
	if rt.ps == nil || rt.ps.mp == nil || rt.ps.mp.stage == nil || rt.ps.mp.stage.Nav == nil {
		return true
	}
	return rt.ps.mp.stage.Nav.FindPolygon(a.pos[0], a.pos[1], a.pos[2], 0) != nil
}

// onTrack is the +0x3C9 test of step 6 (a running track route). The track
// router is mp.trackRoute; a unit with a mover issued by it is not tracked
// here [H: no flag kept], so it counts false.
func (rt *aiRuntime) onTrack(*aiEnt) bool { return false }

// copyShare is the 0x6AC050 branch: rebuild the unit's own path from the
// guide's remaining path and return 1 with nodes, else 3 [C i66 Q2].
func (rt *aiRuntime) copyShare(en *aiEnt, guide int) ai.PathStatus {
	g := rt.ents[guide]
	if g == nil || g.act == nil || g.act.mover == nil || en.act == nil {
		return ai.PathFollowing
	}
	u, gp := en.act.pos, rt.stagePos(g)
	nodes := append([][3]float32{gp}, g.act.mover.Remaining()...)
	var inMesh func(x, y, z float32) bool
	if rt.ps != nil && rt.ps.mp != nil && rt.ps.mp.stage != nil && rt.ps.mp.stage.Nav != nil {
		nav := rt.ps.mp.stage.Nav
		inMesh = func(x, y, z float32) bool { return nav.FindPolygon(x, y, z, 0) != nil }
	}
	pts := copyGuidePath(u, gp, nodes, inMesh)
	if len(pts) < 2 || rt.ps == nil || rt.ps.mp == nil || !rt.ps.mp.orderPath(en.act, pts[1:]) {
		return ai.PathFollowing
	}
	rt.moveRequested(en.act, true)
	return ai.PathReady
}

// shareAttachDist2 is the 0x9D56C8 constant (9.0): the unit attaches to the
// guide's path at the first segment whose infinite line passes within 3 units.
const shareAttachDist2 = 9

// copyGuidePath is the share-mode path copy 0x6AC050 [C i66 Q2]. nodes is the
// guide's path, its current position first; the guide is at gp. All
// coordinates are truncated to integers (the original works in record-local
// ints; the stage-local frame is used here [H: origin shift is a constant
// that cancels in the tests]). Segment k is attached when
// len2 = dx^2+dy^2 > 0 and cross^2/len2 < 9 with (dx,dy) = B-A,
// cross = dx*(P.y-A.y) - dy*(P.x-A.x) (i32 products, float division); the
// unit is P = its own position. The result starts from the unit; every
// further node is the guide node shifted by the unit's offset to the guide
// (z of the node).
//
// The original walks the segments through the nav polygons (0x6736E0), stops
// at the first wall, edge or blocked neighbour with the crossing point
// appended, and never switches mesh. The port has no polygon edge walker;
// approximation [H, spec fallback]: copy the shifted nodes from the attach
// segment on and stop at the first node that inMesh rejects (nil = all pass),
// without the crossing point.
func copyGuidePath(u, gp [3]float32, nodes [][3]float32, inMesh func(x, y, z float32) bool) [][3]float32 {
	off := [2]float32{u[0] - gp[0], u[1] - gp[1]}
	ti := func(f float32) int32 { return int32(f) } // truncating ftol
	px, py := ti(u[0]), ti(u[1])
	out := [][3]float32{u}
	attached := false
	for k := 1; k < len(nodes); k++ {
		ax, ay := ti(nodes[k-1][0]+off[0]), ti(nodes[k-1][1]+off[1])
		bx, by := ti(nodes[k][0]+off[0]), ti(nodes[k][1]+off[1])
		if !attached {
			dx, dy := bx-ax, by-ay
			len2 := dx*dx + dy*dy
			cross := dx*(py-ay) - dy*(px-ax)
			if len2 <= 0 || float32(cross)*float32(cross)/float32(len2) >= shareAttachDist2 {
				continue
			}
			attached = true
		}
		n := [3]float32{nodes[k][0] + off[0], nodes[k][1] + off[1], nodes[k][2]}
		if inMesh != nil && !inMesh(n[0], n[1], n[2]) {
			break
		}
		out = append(out, n)
	}
	if len(out) == 1 {
		return nil
	}
	return out
}
