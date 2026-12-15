package engine

import (
	"joanofarc/internal/ai"
	"joanofarc/internal/rules"
	"joanofarc/internal/world"
)

// The coarse planning branch of the path request 0x505DD0 [C i67 Q1, i68 Q2,
// i69 Q4; dis 0x5073D5..0x507E7E (normal branch), 0x506206..0x5069B7 (share
// step 7)].
//
// A goal outside the box of the unit's world node (+0x339 +8, inclusive and
// 3-D, 0x60D5F0) or a node that is not loaded (+0x43 == 0) is planned on the
// world's coarse mesh (world element +0x6A, loaded by 0x442D30 from
// MAP\<world>.PFD, i.e. world.World.MapNav) in 1/32 units, then cut to the
// part inside the loaded node and refined there:
//
//  1. 0x66CB40 on the coarse mesh from (x/32, y/32, 0) to (gx/32, gy/32, 0)
//     into the list +0x473, radius BODY_R / 32, no start polygon (0x66C020,
//     then 0x66C710). The list header is the truncated start.
//  2. 0x66FAA0(32, 1) scales every entry (x, y by 32, z by 1) and
//     0x66FA00(16, 16, 0) moves it to the cell centre, so the header is
//     (32*trunc(x/32)+16, 32*trunc(y/32)+16, 0) (leggedPlanStart).
//  3. Empty coarse list: +0x432 = a copy of +0x473 (0x66E5B0), no nodes.
//  4. Cut: c0 / c4 = the first / last index i = 0..count of the leading run of
//     entries inside the node box on a loaded node (the loop breaks at the
//     first entry that is not). When only c0 qualified and c0+1 <= count,
//     c4 = c0+1. No entry or c4 <= c0: +0x432 = a copy of +0x473.
//  5. Otherwise a fine leg is planned with 0x66CB40 on the node mesh
//     (0x5600C0) from entry c0 to entry c4 in the node frame (minus the node
//     origin +0x44 / +0x48), start polygon 0, into the temporary list
//     0xA3CAE0 / 0xA3CB28, then shifted back by the origin (0x66FA00).
//  6. +0x432 = header ftol(+0x473[0]) and goal ftol(+0x473[count]), or the
//     fine leg's last node when c4 == count (0x66E640); then 0x66E840 pushes
//     +0x473[count-1 .. c4+1], the fine nodes [n .. 1] and +0x473[c0 .. 1],
//     each to the front, so the walk order is coarse 1..c0, the fine leg,
//     coarse c4+1..count-1, the goal. +0x473 is cleared (0x4EECA0).
//  7. The status is 2 - (count(+0x432) != 0).
//
// In the normal branch the coarse plan runs only when no track route is
// taken (+0x3C9 == 0 or node +0x5C == 0, i.e. not loaded); before it the path
// was cleared (0x422F10) and the wait reset (+0x3F6 = +0x3FA). Share step 7
// has no fine branch: a share goal that is not copied always takes the coarse
// plan (its "track" exit needs +0x339 == 0, which step 4 already returned).

// coarseCell is the 0x9D0764 divisor (32.0) of the coarse plan and
// coarseCentre the 0x66FA00 shift (0x41800000 = 16.0) back to the cell centre.
const (
	coarseCell   = 32
	coarseCentre = 16
)

// nodeLoaded is the stream state test of a world node, node byte +0x43 != 0
// (equivalently node +0x5C != 0) [C i67 Q1, i69 Q4], read from the node
// stream (node_stream.go: 0x547630 hysteresis). Without a stream (no play
// session world) the stage in play is the only loaded node.
func (rt *aiRuntime) nodeLoaded(n *world.Stage) bool {
	if n == nil || !rt.stageLoaded() {
		return false
	}
	if s := rt.ps.mp.stream; s != nil {
		return s.loaded(n)
	}
	return n == rt.ps.mp.stage
}

// nodeBoxHas is 0x60D5F0 on the node box +8 for the world point p: inclusive
// on both ends and 3-D, the box z fixed at -5000..+5000 [C i67 Q1]. The box is
// Origin .. Origin+Size.
func nodeBoxHas(n *world.Stage, p [3]float32) bool {
	return p[0] >= n.Origin[0] && p[0] <= n.Origin[0]+n.Size[0] &&
		p[1] >= n.Origin[1] && p[1] <= n.Origin[1]+n.Size[1] &&
		p[2] >= -5000 && p[2] <= 5000
}

// wantsCoarse is the branch choice of the normal request for en toward the
// stage-local goal: the goal lies outside the unit's node box or the node is
// not loaded, and no track route is taken (+0x3C9 != 0 on a loaded node
// routes through the track graph in mp.orderMove). A unit whose body is
// switched off (+0x3B8) never plans (0x505DD0 l.661-670, mp.orderMove).
func (rt *aiRuntime) wantsCoarse(en *aiEnt, goal [3]float32) bool {
	n := rt.sectorOf(en)
	if n == nil || rt.ps.mp.bodyOff(en.act) {
		return false
	}
	loaded := rt.nodeLoaded(n)
	if nodeBoxHas(n, rt.ps.mp.worldPoint(goal)) && loaded {
		return false
	}
	return !(rt.onTrack(en) && loaded)
}

// toWorld and toNode convert between the frame of node n (its mesh) and
// world coordinates (z is shared). Unit positions and goals are in the frame
// of the stage in play (missionPreview.worldPoint).
func (rt *aiRuntime) toWorld(n *world.Stage, p [3]float32) [3]float32 {
	return [3]float32{p[0] + n.Origin[0], p[1] + n.Origin[1], p[2]}
}

func (rt *aiRuntime) toNode(n *world.Stage, p [3]float32) [3]float32 {
	return [3]float32{p[0] - n.Origin[0], p[1] - n.Origin[1], p[2]}
}

// coarsePlan is the coarse branch (steps 1-7 above) for en toward the
// stage-local goal. It replaces the unit's path and returns PathReady with
// nodes, PathNoRoute without.
//
// share selects the fine-leg radius of share step 7 (fineLegRadius). budget
// is 0x505DD0's param_5, passed to every 0x66CB40 call of the branch (coarse
// and fine leg) as the A* expansion cap [C i72 7d, dq 0x505DD0 l.116-118,
// 207-224].
func (rt *aiRuntime) coarsePlan(en *aiEnt, goal [3]float32, share bool, budget int) ai.PathStatus {
	a := en.act
	n := rt.sectorOf(en)
	rt.stopWalk(en)
	rt.moveRequested(a, true)
	var mesh *world.NavMesh
	if w := rt.ps.mp.world; w != nil {
		mesh = w.MapNav
	}
	bodyR := float32(rt.bodyR())
	mp := rt.ps.mp
	offset, width := rt.slotShape(a)
	list := coarseList(mesh, mp.worldPoint(a.pos), mp.worldPoint(goal), bodyR, offset, width, budget)
	if len(list) <= 1 {
		return ai.PathNoRoute // step 3: no coarse nodes
	}
	count := len(list) - 1
	c0, c4 := -1, 0
	for i := 0; i <= count; i++ {
		if !nodeBoxHas(n, list[i]) || !rt.nodeLoaded(n) {
			break
		}
		if c0 == -1 {
			c0 = i
		}
		c4 = i
	}
	if c4 <= c0 && c0 != -1 && c0+1 <= count {
		c4 = c0 + 1
	}
	header, nodes := list[0], list[1:]
	if c0 != -1 && c4 > c0 {
		nav := n.Nav
		if nav == nil {
			return ai.PathNoRoute // every shipped node has a .pfd (i67 Q1); test stages only
		}
		r := rt.fineLegRadius(a, share)
		fine := planNodes(nav, rt.toNode(n, list[c0]), rt.toNode(n, list[c4]), r, offset, width, budget)
		if len(fine) == 0 {
			// [PORT] the original reads the fine list's last node through a
			// null pointer here (0x66E940 on an empty list); the port leaves
			// the unit standing.
			return ai.PathNoRoute
		}
		for i := range fine {
			fine[i] = rt.toWorld(n, fine[i])
		}
		last := list[count]
		if c4 == count {
			last = fine[len(fine)-1]
		}
		nodes = make([][3]float32, 0, c0+len(fine)+count-c4)
		nodes = append(nodes, list[1:c0+1]...)
		nodes = append(nodes, fine...)
		if c4+1 <= count-1 {
			nodes = append(nodes, list[c4+1:count]...)
		}
		nodes = append(nodes, truncPoint(last))
		header = truncPoint(header)
	}
	local := make([][3]float32, len(nodes))
	for i, p := range nodes {
		local[i] = rt.toNode(mp.stage, p)
	}
	if mp.orderList(a, rt.toNode(mp.stage, header), local) {
		rt.tuneMover(a)
		rt.walkStarted(a)
	}
	return ai.PlanStatus(len(local))
}

// coarseList is steps 1-2: the 0x66CB40 plan on the world's coarse mesh from
// the world point u to g, scaled back to world units (index 0 = the header,
// 1..count the nodes in walk order). nil when the mesh is missing or empty
// (0x66CB40 returns with the list cleared when the mesh has no polygons) or
// no start polygon is found. Radius, offset and width are BODY_R and the
// unit's +0x426 / +0x41E, each / 32 (dis 0x5075B5..0x507649).
func coarseList(mesh *world.NavMesh, u, g [3]float32, bodyR, offset, width float32, budget int) [][3]float32 {
	if mesh == nil || len(mesh.Polys) == 0 {
		return nil
	}
	s := [3]float32{u[0] / coarseCell, u[1] / coarseCell, 0}
	t := [3]float32{g[0] / coarseCell, g[1] / coarseCell, 0}
	nodes := planNodes(mesh, s, t, bodyR/coarseCell, offset/coarseCell, width/coarseCell, budget)
	if nodes == nil {
		return nil
	}
	out := make([][3]float32, 0, len(nodes)+1)
	out = append(out, leggedPlanStart(u[0], u[1]))
	for _, p := range nodes {
		out = append(out, [3]float32{p[0]*coarseCell + coarseCentre, p[1]*coarseCell + coarseCentre, p[2]})
	}
	return out
}

// planNodes is 0x66CB40 on nav from s to g with the search radius r: the
// start polygon is looked up with 0x66C020 (FindPolygon, radius r), else
// 0x66C710 (NearestPolygon); the route is smoothed (0x66ECE0, Route.Smooth
// with r, offset and width) and returned as the list nodes 1..count in walk
// order (the header, index 0, is the truncated start and is not part of the
// result). nil without a start polygon. budget caps the polygons expanded
// (0x66CE30 arg 12); an exhausted search keeps the partial route toward the
// node of minimum h + g/16 (world.NavMesh.FindPath) [C i72 7d].
func planNodes(nav *world.NavMesh, s, g [3]float32, r, offset, width float32, budget int) [][3]float32 {
	start := nav.FindPolygon(s[0], s[1], s[2], r)
	if start == nil {
		start = nav.NearestPolygon(s[0], s[1])
	}
	if start == nil {
		return nil
	}
	route := nav.FindPath(start, s[0], s[1], s[2], g[0], g[1], g[2], world.SearchOptions{Radius: r, MaxIterations: budget, Lane: -1})
	route.Smooth(r, offset, width)
	pts := route.Points // goal first; a reached route ends with the start
	if route.Reached && len(pts) > 0 {
		pts = pts[:len(pts)-1]
	}
	out := make([][3]float32, len(pts))
	for i, p := range pts {
		out[len(pts)-1-i] = p.Pos
	}
	return out
}

// truncPoint is the ftol of each coordinate (0x66E640 takes ints).
func truncPoint(p [3]float32) [3]float32 {
	return [3]float32{float32(int32(p[0])), float32(int32(p[1])), float32(int32(p[2]))}
}

// bodyR is GAMEPLAY BODY_R (DAT_00A3CC9C).
func (rt *aiRuntime) bodyR() int {
	if rt.paths != nil && rt.paths.bodyR > 0 {
		return rt.paths.bodyR
	}
	return defaultBodyR
}

// fineLegRadius is the search radius of a fine plan on the node mesh: 10 *
// the type's bounding extent (+0x1C3: sphere +0x1D3, box max |+0x1D7|,
// |+0x1E3|, |+0x1DB|, |+0x1E7|, cylinder +0x1FB, else 2 * BODY_R) for a
// UnitClass 8 type, a HORSE type (+0x118 == 2) or a unit that rides
// (0x430190), else 2 * BODY_R. The normal branch (the node plan
// 0x505DD0 l.313-360 and the coarse fine leg, dis 0x507888..0x507B96) tests
// all three; the coarse fine leg of share step 7 (dis 0x5064C5..0x5064BF,
// l.525) tests only UnitClass 8 and riding (share). The search drops radii
// below MinSearchRadius (0x66CE30).
func (rt *aiRuntime) fineLegRadius(a *missionActor, share bool) float32 {
	bodyR := float32(rt.bodyR())
	def := a.unit
	big := unitClassID(def.Raw["unitclass"]) == rules.ClassSiege || rt.ps.mountOf(int(a.recno)) != 0
	if !share && specialKind(def.Raw["special"]) == 2 {
		big = true
	}
	if !big {
		return 2 * bodyR
	}
	e := typeExtent(def)
	if e == 0 {
		e = 2 * bodyR
	}
	return 10 * e
}

// slotShape is the smoothing pair 0x505DD0 passes to 0x66CB40 (arguments 11
// and 12, read by 0x66ECE0): the unit's formation lateral offset +0x426 and
// grid depth +0x41E (written by the team slot update, ai_teams.go); 0, 0
// without a unit record.
func (rt *aiRuntime) slotShape(a *missionActor) (offset, width float32) {
	r := rt.rec(int(a.recno))
	if r == nil {
		return 0, 0
	}
	return rdF32(r.Raw[:], unitOffSlotLat), rdF32(r.Raw[:], unitOffSlotDepth)
}

// planShape is the search radius and smoothing pair of the node plan of
// 0x505DD0 (l.313-373) for a (mp.orderMove).
func (rt *aiRuntime) planShape(a *missionActor) (radius, offset, width float32) {
	offset, width = rt.slotShape(a)
	return rt.fineLegRadius(a, false), offset, width
}
