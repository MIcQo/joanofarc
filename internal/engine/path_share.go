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
// keep or clear the flag (ai.PathStatus.KeepShare / KeepShareStrict). The
// guide-route copy branch of 0x505DD0 (0x6AC050, gated by 0x60D5F0 and nav
// +0x43, returning 1 / 3) is not ported: its gate is not settled, so a share
// request always plans [H].

// shareGoal is the share branch of 0x505DD0 for en guided by guide. ok is
// false when share mode does not apply (normal request). Otherwise st is
// PathFollowing (guide standing), PathPending (already on the goal) or
// PathReady, meaning "plan to goal".
func (rt *aiRuntime) shareGoal(en *aiEnt, guide int) (goal [3]float32, st ai.PathStatus, ok bool) {
	g := rt.ents[guide]
	if g == nil || g.dead || en.act == nil || guide == en.rec {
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
