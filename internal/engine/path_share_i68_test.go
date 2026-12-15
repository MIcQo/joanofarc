package engine

import (
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/physics"
	"joanofarc/internal/world"
)

// On attach the original sets A and last to the unit point P (0x6AC050
// l.188-192) [C i68 #1]. Here the shifted guide node A = (300,50) lies outside
// the unit's polygon: a cast from A misses (r == 2 with last == A), which gave
// the port an empty copy; from P it leaves through the wall at x = 100.
func TestCopyGuidePathAttachFromUnitPoint(t *testing.T) {
	nav := stripMesh(1)
	u := [3]float32{50, 50, 0}
	gp := [3]float32{250, 50, 0} // offset (-200, 0)
	nodes := [][3]float32{{500, 50, 0}, {600, 50, 0}}
	body := nav.FindPolygon(u[0], u[1], u[2], 0)
	if r, _, _, _ := nav.Walk(body, 300, 50, 400, 50); r != world.WalkMiss {
		t.Fatalf("setup: the cast from the shifted A should miss, got %d", r)
	}
	got := copyGuidePath(nav, body, u, gp, nodes)
	if len(got) != 2 || got[1] != ([3]float32{100, 50, 0}) {
		t.Fatalf("attach copy %v, want the wall crossing (100,50)", got)
	}
}

// shareI68Rig is a stage with the given mesh, a guide (rec 1) and a member
// (rec 2) at the given stage-local positions.
func shareI68Rig(nav *world.NavMesh, size [2]float32, lp, mp [3]float32) (*aiRuntime, *aiEnt, *aiEnt) {
	stage := &world.Stage{Size: size, Nav: nav}
	lead := &aiEnt{rec: 1, act: &missionActor{recno: 1, pos: lp}}
	mem := &aiEnt{rec: 2, act: &missionActor{recno: 2, pos: mp}}
	rt := &aiRuntime{ents: map[int]*aiEnt{1: lead, 2: mem}}
	rt.ps = &playSession{mp: &missionPreview{stage: stage}}
	return rt, lead, mem
}

// src is the guide's whole planned list: [0] = its start, then every node,
// including the passed ones [C i68 Q1]. The member lies on the shifted line of
// the guide's first, already passed segment, so the copy attaches there and
// copies the whole route; the old [guide] + Remaining() source attached to the
// current segment and copied one node.
func TestShareCopiesFullGuideList(t *testing.T) {
	for _, dt := range []int{2, 33} {
		rt, lead, mem := shareI68Rig(nil, [2]float32{1000, 1000}, [3]float32{20, 50, 0}, [3]float32{200, 20, 0})
		mv := &physics.Mover{Pos: lead.act.pos, Speed: 1000}
		mv.Follow([][3]float32{{20, 50, 0}, {60, 50, 0}, {60, 20, 0}, {200, 20, 0}, {200, 80, 0}})
		lead.act.mover = mv
		for i := 0; i < 2000 && len(mv.Remaining()) > 1; i++ {
			mv.StepDT(nil, dt)
		}
		if len(mv.Remaining()) != 1 {
			t.Fatalf("dt %d: guide did not pass its nodes: %v", dt, mv.Remaining())
		}
		start, plan := mv.PlanList()
		if start != ([3]float32{20, 50, 0}) || len(plan) != 4 {
			t.Fatalf("dt %d: plan list %v %v", dt, start, plan)
		}
		lead.act.pos = [3]float32{200, 50, 0} // offset of the member (0, -30)
		o := &ai.Order{ID: ai.OrderFollowFormation, Team: true, Issuer: 1}
		if st := rt.pathRequest(mem, o, [3]float32{999, 0, 0}, true, 500); st != ai.PathReady {
			t.Fatalf("dt %d: status %v", dt, st)
		}
		want := [][3]float32{{60, 20, 0}, {60, -10, 0}, {200, -10, 0}, {200, 50, 0}}
		rem := mem.act.mover.Remaining()
		if len(rem) != len(want) {
			t.Fatalf("dt %d: copied %v, want %v", dt, rem, want)
		}
		for i := range want {
			if rem[i] != want[i] {
				t.Fatalf("dt %d: copied %v, want %v", dt, rem, want)
			}
		}
	}
}

// Guide == unit is not excluded: the step-5 clear empties the unit's own list,
// which is src, so the copy is empty: status 3 and the unit stands [C i68 Q1].
func TestShareSelfGuideEmptyCopy(t *testing.T) {
	rt, lead, _ := shareI68Rig(stripMesh(3), [2]float32{300, 100}, [3]float32{20, 40, 0}, [3]float32{20, 60, 0})
	lead.act.mover = &physics.Mover{Pos: lead.act.pos, Speed: 5}
	lead.act.mover.Follow([][3]float32{{150, 40, 0}, {250, 40, 0}})
	o := &ai.Order{ID: ai.OrderFollowFormation, Team: true, Issuer: 1}
	if _, _, ok := rt.shareGoal(lead, 1); !ok {
		t.Fatal("self guide fell back to a normal request")
	}
	if st := rt.pathRequest(lead, o, [3]float32{999, 0, 0}, true, 500); st != ai.PathFollowing {
		t.Fatalf("status %v, want 3", st)
	}
	if lead.act.mover != nil {
		t.Fatal("the unit kept a path")
	}
}

// The original clears the unit's path before copying (0x422F10, step 5): a
// copy that never attaches leaves the unit standing with status 3 instead of
// keeping its old walk [C i68 Q4].
func TestShareClearsPathBeforeCopy(t *testing.T) {
	rt, lead, mem := shareI68Rig(stripMesh(3), [2]float32{300, 100}, [3]float32{20, 40, 0}, [3]float32{20, 60, 0})
	// The guide was pushed off its list: every shifted line is y = 30, 30
	// from the member, so nothing attaches.
	lead.act.mover = &physics.Mover{Pos: [3]float32{20, 10, 0}, Speed: 5}
	lead.act.mover.Follow([][3]float32{{150, 10, 0}, {250, 10, 0}})
	mem.act.mover = &physics.Mover{Pos: mem.act.pos, Speed: 5}
	mem.act.mover.Follow([][3]float32{{280, 90, 0}})
	o := &ai.Order{ID: ai.OrderFollowFormation, Team: true, Issuer: 1}
	if st := rt.pathRequest(mem, o, [3]float32{999, 0, 0}, true, 500); st != ai.PathFollowing {
		t.Fatalf("status %v, want 3", st)
	}
	if mem.act.mover != nil {
		t.Fatalf("old walk kept: %v", mem.act.mover.Remaining())
	}
}

// The body polygon follows a walking body (0x6AE8E0 per physics step, here per
// frame): 2 ms and 33 ms frames end on the same polygon [S i68 Q3].
func TestBodyPolygonFollowsWalkFrameLength(t *testing.T) {
	var ids [2]int32
	for k, dt := range []int{2, 33} {
		mp := &missionPreview{stage: &world.Stage{Size: [2]float32{500, 100}, Nav: stripMesh(5)}}
		a := &missionActor{recno: 1, pos: [3]float32{10, 50, 0}}
		mp.actors = []*missionActor{a}
		if p := mp.bodyPolygon(a); p == nil || p.ID != 1 {
			t.Fatalf("dt %d: seed %v", dt, p)
		}
		a.mover = &physics.Mover{Pos: a.pos, Speed: 30}
		a.mover.Follow([][3]float32{{490, 50, 0}})
		for ms := 0; ms < 330; ms += dt {
			mp.stepOrders(dt)
		}
		if a.bodyPoly == nil || a.bodyAt != a.pos {
			t.Fatalf("dt %d: body polygon not kept current (%v at %v, pos %v)", dt, a.bodyPoly, a.bodyAt, a.pos)
		}
		if want := mp.stage.Nav.FindPolygon(a.pos[0], a.pos[1], a.pos[2], 0); a.bodyPoly != want {
			t.Fatalf("dt %d: body polygon %d at %v", dt, a.bodyPoly.ID, a.pos)
		}
		ids[k] = a.bodyPoly.ID
	}
	if ids[0] != ids[1] {
		t.Fatalf("2 ms ends on polygon %d, 33 ms on %d", ids[0], ids[1])
	}
}

// A planned list starts at the truncated plan-time position (0x66E640, int
// arguments) [C i68 Q1].
func TestPlanListStartIntegral(t *testing.T) {
	m := &physics.Mover{Pos: [3]float32{10.75, 20.5, 3.25}}
	m.Follow([][3]float32{{10.75, 20.5, 3.25}, {50, 20, 0}})
	if s, n := m.PlanList(); s != m.Pos || len(n) != 1 {
		t.Fatalf("follow start %v %v", s, n)
	}
	m.SetPlanStart([3]float32{10, 20, 3})
	if s, _ := m.PlanList(); s != ([3]float32{10, 20, 3}) {
		t.Fatalf("plan start %v", s)
	}
}
