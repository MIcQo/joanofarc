package engine

import (
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// stripMesh is a row of n 100-wide squares linked side to side (stage-local).
func stripMesh(n int) *world.NavMesh {
	pfd := &resources.PFD{}
	for i := 0; i <= n; i++ {
		pfd.Points = append(pfd.Points, [3]int32{int32(i * 100), 0, 0}, [3]int32{int32(i * 100), 100, 0})
	}
	for i := 0; i < n; i++ {
		a, b := int32(2*i+1), int32(2*i+3)
		pfd.Polys = append(pfd.Polys, resources.PFDPoly{
			Flag: 1, BBox: [6]int32{int32(i * 100), 0, 0, int32(i*100 + 100), 100, 0},
			Verts: []int32{a, b, b + 1, a + 1},
		})
		if i > 0 {
			pfd.Edges = append(pfd.Edges, resources.PFDEdge{PolyA: int32(i + 1), SideA: 4, PolyB: int32(i), SideB: 2})
		}
	}
	return world.NewNavMesh(pfd)
}

// copyGuidePath walks the attached segments through the polygons [C i67 Q3a].
func TestCopyGuidePathWalk(t *testing.T) {
	nav := stripMesh(3)
	gp := [3]float32{20, 40, 0}
	nodes := [][3]float32{gp, {250, 40, 0}}
	u := [3]float32{20, 60, 0} // offset (0, +20)
	body := nav.FindPolygon(u[0], u[1], u[2], 0)
	got := copyGuidePath(nav, body, u, gp, nodes)
	if len(got) != 2 || got[1] != ([3]float32{250, 60, 0}) {
		t.Fatalf("free walk %v", got)
	}
	// Past the mesh end (x = 300): the wall appends the crossing point and stops.
	got = copyGuidePath(nav, body, u, gp, [][3]float32{gp, {450, 40, 0}, {450, 80, 0}})
	if len(got) != 2 || got[1] != ([3]float32{300, 60, 0}) {
		t.Fatalf("wall %v", got)
	}
	// A blocked neighbour stops at the shared edge.
	nav.SetBlocked(2, true)
	got = copyGuidePath(nav, body, u, gp, nodes)
	if len(got) != 2 || got[1] != ([3]float32{100, 60, 0}) {
		t.Fatalf("blocked %v", got)
	}
	// Unit off the mesh (no body polygon): nothing to copy.
	if got = copyGuidePath(nav, nil, [3]float32{-500, 60, 0}, gp, nodes); got != nil {
		t.Fatalf("off mesh %v", got)
	}
}

// A team member in share mode ends with the guide's path copied: the stage is
// the loaded node of the unit, the goal is inside its box and no track runs
// [C i67 Q1]. No time enters the copy, so 2 ms and 33 ms frames cannot differ;
// the test runs the request on a fresh rig per frame length anyway.
func TestShareCopiesGuidePath(t *testing.T) {
	for _, dt := range []int{2, 33} {
		nav := stripMesh(3)
		stage := &world.Stage{Size: [2]float32{300, 100}, Nav: nav}
		lead := &aiEnt{rec: 1, act: &missionActor{recno: 1, pos: [3]float32{20, 40, 0}}}
		mem := &aiEnt{rec: 2, act: &missionActor{recno: 2, pos: [3]float32{20, 60, 0}}}
		rt := &aiRuntime{ents: map[int]*aiEnt{1: lead, 2: mem}}
		rt.ps = &playSession{mp: &missionPreview{stage: stage}}
		lead.act.mover = &physics.Mover{Pos: lead.act.pos}
		lead.act.mover.Follow([][3]float32{{150, 40, 0}, {150, 70, 0}, {250, 70, 0}})
		o := &ai.Order{ID: ai.OrderFollowFormation, Team: true, Issuer: 1}
		if !rt.shareOwnMesh(mem, [3]float32{250, 60, 0}) || rt.shareOwnMesh(mem, [3]float32{350, 60, 0}) {
			t.Fatal("own-mesh gate")
		}
		if st := rt.pathRequest(mem, o, [3]float32{999, 0, 0}, true, 500); st != ai.PathReady {
			t.Fatalf("dt %d: status %v, want 1", dt, st)
		}
		rem := mem.act.mover.Remaining()
		if len(rem) == 0 || rem[len(rem)-1] != ([3]float32{250, 90, 0}) || len(rem) != 3 || rem[1] != ([3]float32{150, 90, 0}) { // the guide's bends, shifted by (0, 20)
			t.Fatalf("dt %d: copied path %v", dt, rem)
		}
		if rt.onTrack(mem) {
			t.Fatal("onTrack without a track id")
		}
	}
}
