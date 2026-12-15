package engine

import (
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// coarseMesh is a world coarse mesh (1/32 units) of rectangles side by side
// along x, 0..10 high; xs are the rectangle borders.
func coarseMesh(xs ...int32) *world.NavMesh {
	pfd := &resources.PFD{}
	for _, x := range xs {
		pfd.Points = append(pfd.Points, [3]int32{x, 0, 0}, [3]int32{x, 10, 0})
	}
	for i := 0; i+1 < len(xs); i++ {
		a, b := int32(2*i+1), int32(2*i+3)
		pfd.Polys = append(pfd.Polys, resources.PFDPoly{
			Flag: 1, BBox: [6]int32{xs[i], 0, 0, xs[i+1], 10, 0},
			Verts: []int32{a, b, b + 1, a + 1},
		})
		if i > 0 {
			pfd.Edges = append(pfd.Edges, resources.PFDEdge{PolyA: int32(i + 1), SideA: 4, PolyB: int32(i), SideB: 2})
		}
	}
	return world.NewNavMesh(pfd)
}

// coarseRig is a 1000 x 100 stage (stripMesh(10)) of a world whose coarse
// mesh is coarse, with one unit (rec 2) at the stage-local pos.
func coarseRig(coarse *world.NavMesh, pos [3]float32) (*aiRuntime, *aiEnt) {
	stage := &world.Stage{Size: [2]float32{1000, 100}, Nav: stripMesh(10)}
	w := &world.World{Stages: []*world.Stage{stage}, MapNav: coarse}
	en := &aiEnt{rec: 2, act: &missionActor{recno: 2, pos: pos}}
	rt := &aiRuntime{ents: map[int]*aiEnt{2: en}}
	rt.ps = &playSession{mp: &missionPreview{stage: stage, world: w}}
	return rt, en
}

// A goal outside the node box takes the coarse plan: the coarse goal cell
// lies off the node, so the cut keeps the header only, extends to the next
// entry (c4 = c0 + 1 = count) and the fine leg runs from the header cell
// centre toward it; the list goal is the fine leg's last node, truncated (the
// fine list always ends on its goal, 0x66E640 in 0x66CB40, here the coarse
// goal cell centre off the mesh), and the list start the legged header [C
// 0x505DD0 dis 0x5073D5..0x507E7E].
func TestCoarsePlanGoalOffNode(t *testing.T) {
	rt, en := coarseRig(coarseMesh(0, 100), [3]float32{50, 50, 0})
	goal := [3]float32{2000, 50, 0}
	if !rt.wantsCoarse(en, goal) {
		t.Fatal("goal off the node box did not select the coarse plan")
	}
	if st := rt.plan(en, goal, 0); st != ai.PathReady {
		t.Fatalf("status %v", st)
	}
	start, nodes := en.act.mover.PlanList()
	if start != leggedPlanStart(50, 50) || start != ([3]float32{48, 48, 0}) {
		t.Fatalf("list start %v", start)
	}
	if last := nodes[len(nodes)-1]; last != ([3]float32{62*32 + 16, 1*32 + 16, 0}) {
		t.Fatalf("goal %v: want the fine leg's goal, the coarse goal cell centre", last)
	}
}

// A coarse portal inside the node: the fine leg runs to it (c4), then the
// remaining coarse entries off the node follow, ending on the coarse goal
// cell centre.
func TestCoarsePlanSplice(t *testing.T) {
	rt, en := coarseRig(coarseMesh(0, 20, 100), [3]float32{50, 50, 0})
	if st := rt.plan(en, [3]float32{2000, 50, 0}, 0); st != ai.PathReady {
		t.Fatalf("status %v", st)
	}
	_, nodes := en.act.mover.PlanList()
	if got := nodes[len(nodes)-1]; got != ([3]float32{62*32 + 16, 1*32 + 16, 0}) {
		t.Fatalf("goal %v, want the coarse goal cell centre", got)
	}
	for _, p := range nodes[:len(nodes)-1] {
		if p[0] > 1000 {
			t.Fatalf("fine leg %v leaves the node", nodes)
		}
	}
	if len(nodes) < 2 {
		t.Fatalf("no fine leg before the coarse goal: %v", nodes)
	}
}

// No coarse mesh (scenario 1 ships no S1L1w.pfd): 0x66CB40 leaves the list
// empty, the cleared path stays cleared and the status is 2.
func TestCoarsePlanNoMesh(t *testing.T) {
	rt, en := coarseRig(nil, [3]float32{50, 50, 0})
	if st := rt.plan(en, [3]float32{2000, 50, 0}, 0); st != ai.PathNoRoute {
		t.Fatalf("status %v", st)
	}
	if en.act.mover != nil {
		t.Fatal("unit walks without a coarse plan")
	}
}

// A goal inside the loaded node keeps the fine plan.
func TestCoarsePlanNotForGoalOnNode(t *testing.T) {
	rt, en := coarseRig(coarseMesh(0, 100), [3]float32{50, 50, 0})
	if rt.wantsCoarse(en, [3]float32{1000, 100, 0}) { // inclusive box
		t.Fatal("goal on the node box edge selected the coarse plan")
	}
}

// Share step 7 returns 2 - (n != 0): a shared goal off the node is not
// copied but planned with the coarse plan.
func TestShareStep7Coarse(t *testing.T) {
	for _, c := range []struct {
		coarse *world.NavMesh
		want   ai.PathStatus
	}{{coarseMesh(0, 100), ai.PathReady}, {nil, ai.PathNoRoute}} {
		rt, en := coarseRig(c.coarse, [3]float32{50, 50, 0})
		g := &aiEnt{rec: 1, act: &missionActor{recno: 1, pos: [3]float32{60, 50, 0}}}
		rt.ents[1] = g
		g.act.mover = &physics.Mover{Pos: g.act.pos, Speed: 5}
		g.act.mover.Follow([][3]float32{{60, 50, 0}, {1500, 50, 0}})
		o := &ai.Order{ID: ai.OrderFollowFormation, Team: true, Issuer: 1}
		if st := rt.pathRequest(en, o, [3]float32{999, 0, 0}, true, 500); st != c.want {
			t.Fatalf("status %v, want %v", st, c.want)
		}
		if c.want == ai.PathReady {
			if start, _ := en.act.mover.PlanList(); start != leggedPlanStart(50, 50) {
				t.Fatalf("list start %v", start)
			}
		}
	}
}
