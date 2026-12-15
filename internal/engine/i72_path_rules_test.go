package engine

import (
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/physics"
	"joanofarc/internal/world"
)

// countMoves wraps the t3 rig's fake mover and counts the 0x505DD0 plans.
func countMoves(w *t3World) *int {
	n := new(int)
	inner := w.rt.moveFn
	w.rt.moveFn = func(a *missionActor, goal [3]float32) bool {
		*n++
		return inner(a, goal)
	}
	return n
}

// i72 7a: FOLLOW_UNIT 0x4BED40 returns with the order kept while the
// executing unit is outside the idle family (0x508AB0 == 0), and it does not
// re-request while its own walk runs; a new request comes only once the walk
// ended.
func TestFollowUnitWaitsOutsideIdleFamily(t *testing.T) {
	w := newT3(t)
	plans := countMoves(w)
	w.cb.units[2].act.pos = [3]float32{0, 0, 0}
	w.cb.units[3].act.pos = [3]float32{600, 0, 0}
	w.cb.units[3].act.heading = 0
	en := queueOrder(w, 2, ai.Order{ID: ai.OrderFollowUnit, P: [4]int{3, 180, 100, 0}, Deadline: 60000})

	w.cb.units[2].action = 0x0C // not in 0x508AB0's set, not in 0x510F80's
	w.step(500, 33)
	if *plans != 0 || w.cb.units[2].act.pos != ([3]float32{}) {
		t.Fatalf("follower outside the idle family planned %d times, pos %v", *plans, w.cb.units[2].act.pos)
	}
	if !en.queue.Has(ai.OrderFollowUnit) {
		t.Fatal("the wait dropped the order")
	}

	w.cb.units[2].action = 0 // idle: the request runs
	w.rt.tick(33)
	if *plans != 1 || w.cb.units[2].act.mover == nil {
		t.Fatalf("idle follower: %d plans, mover %v", *plans, w.cb.units[2].act.mover)
	}
	// The followed unit moves far away while the walk runs: no new request.
	w.cb.units[3].act.pos = [3]float32{3000, 0, 0}
	for i := 0; i < 5; i++ {
		w.rt.tick(33)
	}
	if *plans != 1 {
		t.Fatalf("walking follower re-planned: %d plans", *plans)
	}
	// The walk ends: the next tick requests again.
	w.cb.units[2].act.mover = nil
	w.rt.tick(33)
	if *plans != 2 {
		t.Fatalf("after the walk: %d plans, want 2", *plans)
	}
}

// i72 7c-7d: walkToOrder has no time interval and no goal-moved re-plan; the
// unit's own non-empty path list returns 0 without planning, an empty one
// (walk at its end) plans again.
func TestWalkToOrderReplansOnlyOnEmptyList(t *testing.T) {
	w := newT3(t)
	plans := countMoves(w)
	en := w.rt.ents[2]
	en.act.pos = [3]float32{0, 0, 0}
	o := &ai.Order{ID: ai.OrderMoveOnTrack}
	if res, st := w.rt.walkToOrder(en, o, [3]float32{500, 0, 0}, 15, 500); res != walkMoving || st != ai.PathReady || *plans != 1 {
		t.Fatalf("first request: %v %v, %d plans", res, st, *plans)
	}
	w.rt.clock += 5000 // far beyond any former budget interval
	if _, st := w.rt.walkToOrder(en, o, [3]float32{500, 2000, 0}, 15, 500); st != ai.PathPending || *plans != 1 {
		t.Fatalf("moved goal with a running path: status %v, %d plans", st, *plans)
	}
	// Walk at its end (list empty, mover kept): plan again.
	en.act.mover.Follow([][3]float32{en.act.pos})
	if en.act.mover.PlanCount() != 0 {
		t.Fatal("rig: the finished mover still has nodes")
	}
	if _, st := w.rt.walkToOrder(en, o, [3]float32{500, 2000, 0}, 15, 500); st != ai.PathReady || *plans != 2 {
		t.Fatalf("empty list: status %v, %d plans", st, *plans)
	}
}

// i72 7c: the non-share request returns 0 without planning while the own
// list is non-empty or when the unit stands exactly on the goal; the
// order-start request (first) plans even over a running path.
func TestPathRequestListAndGoalGate(t *testing.T) {
	rt, en := coarseRig(coarseMesh(0, 100), [3]float32{50, 50, 0})
	running := &physics.Mover{Pos: en.act.pos, Speed: 5}
	running.Follow([][3]float32{en.act.pos, {400, 50, 0}})
	en.act.mover = running
	if st := rt.pathRequest(en, nil, [3]float32{900, 50, 0}, false, 500); st != ai.PathPending || en.act.mover != running {
		t.Fatalf("non-empty list: status %v, mover replaced %v", st, en.act.mover != running)
	}
	en.act.mover = nil
	if st := rt.pathRequest(en, nil, en.act.pos, false, 500); st != ai.PathPending || en.act.mover != nil {
		t.Fatalf("on the goal: status %v, mover %v", st, en.act.mover)
	}
	// A goal off the node takes the coarse plan, which needs no actor rig.
	en.act.mover = running
	if st := rt.pathRequest(en, nil, [3]float32{2000, 50, 0}, true, 500); st != ai.PathReady || en.act.mover == running {
		t.Fatalf("order start: status %v, mover replaced %v", st, en.act.mover != running)
	}
}

// i72 7d: the budget is the A* expansion cap of the call. A cap too small to
// reach the goal polygon keeps the partial route toward the node of minimum
// h + g/16: its portals stop short of the far polygons, which a sufficient
// cap crosses.
func TestPlanNodesBudgetCapsExpansion(t *testing.T) {
	nav := stripMesh(10)
	s, g := [3]float32{50, 50, 0}, [3]float32{950, 50, 0}
	far := func(nodes [][3]float32) int {
		n := 0
		for _, p := range nodes {
			if p[0] >= 500 && p[0] <= 900 {
				n++
			}
		}
		return n
	}
	full := planNodes(nav, s, g, 0, 0, 0, 500)
	if len(full) == 0 || full[len(full)-1][0] != 950 || far(full) == 0 {
		t.Fatalf("budget 500 did not cross to the goal: %v", full)
	}
	part := planNodes(nav, s, g, 0, 0, 0, 3)
	if len(part) == 0 || far(part) != 0 {
		t.Fatalf("budget 3 crossed the far polygons: %v", part)
	}
}

// The executor budget picks of 0x4BFA10 / 0x4BD420 / 0x4BDBC0.
func TestRankedBudget(t *testing.T) {
	for _, c := range []struct {
		rank int
		d2   float32
		want int
	}{{2, 9e6, 500}, {3, 2249999, 500}, {3, 2250000, 1000}, {0, 0, 500}} {
		if got := rankedBudget(&aiEnt{ranking: c.rank}, c.d2); got != c.want {
			t.Errorf("rank %d d2 %v: %d, want %d", c.rank, c.d2, got, c.want)
		}
	}
}

// i72 7c: a share-mode request has no own-list gate and no distance
// throttle: a second call while the copied walk runs copies the guide's
// path again, even when the shared goal moved only a few units.
func TestShareRequestRecopiesEveryCall(t *testing.T) {
	nav := stripMesh(3)
	stage := &world.Stage{Size: [2]float32{300, 100}, Nav: nav}
	lead := &aiEnt{rec: 1, act: &missionActor{recno: 1, pos: [3]float32{20, 40, 0}}}
	mem := &aiEnt{rec: 2, act: &missionActor{recno: 2, pos: [3]float32{20, 60, 0}}}
	rt := &aiRuntime{ents: map[int]*aiEnt{1: lead, 2: mem}}
	rt.ps = &playSession{mp: &missionPreview{stage: stage}}
	lead.act.mover = &physics.Mover{Pos: lead.act.pos}
	lead.act.mover.Follow([][3]float32{{150, 40, 0}, {250, 70, 0}})
	o := &ai.Order{ID: ai.OrderFollowFormation, Team: true, Issuer: 1}
	if st := rt.pathRequest(mem, o, [3]float32{999, 0, 0}, true, 500); st != ai.PathReady {
		t.Fatalf("first request %v", st)
	}
	first := mem.act.mover
	lead.act.mover.Follow([][3]float32{{150, 40, 0}, {255, 70, 0}}) // goal moved 5 units
	if st := rt.pathRequest(mem, o, [3]float32{999, 0, 0}, false, 500); st != ai.PathReady {
		t.Fatalf("second request %v", st)
	}
	rem := mem.act.mover.Remaining()
	if mem.act.mover == first || len(rem) == 0 || rem[len(rem)-1] != ([3]float32{255, 90, 0}) {
		t.Fatalf("not re-copied: same mover %v, path %v", mem.act.mover == first, rem)
	}
}
