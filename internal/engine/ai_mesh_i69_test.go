package engine

import (
	"testing"
)

// TestAIStaysOnWalkMesh is the real-data regression test for dropping the
// AI mesh-edge block (i69 Q1: type-1 bodies are not mesh-checked while they
// move): in mission 1 (S1L1) AI units walk planned routes and run their own
// orders (combat shifts, slides) for 900 ticks, and no unit that stood on a
// walkable polygon (2-D containment, blocked polygons excluded: the global
// search 0x6AAE70) leaves the walk mesh.
func TestAIStaysOnWalkMesh(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	nav := ps.mp.stage.Nav
	if nav == nil {
		t.Skip("no walk mesh")
	}
	on := func(a *missionActor) bool { return nav.GlobalPolygon(a.pos[0], a.pos[1], a.pos[2]) != nil }
	prev := map[*missionActor]bool{}
	for _, a := range ps.mp.actors {
		prev[a] = on(a)
	}
	planned, moving, left := 0, 0, 0
	for tick := 0; tick < 900; tick++ {
		if tick%150 == 0 { // send idle units along planned routes to each other
			n := len(ps.mp.actors)
			for i, a := range ps.mp.actors {
				b := ps.mp.actors[(i+7)%n]
				if a.mover == nil && a != b && prev[a] && on(b) && ps.mp.orderMove(a, b.pos) {
					planned++
				}
			}
		}
		runTicks(ps, 1)
		for _, a := range ps.mp.actors {
			if a.mover != nil {
				moving++
			}
			now := on(a)
			if was, seen := prev[a]; seen && was && !now {
				left++
				if left <= 10 {
					t.Errorf("tick %d: unit %d left the walk mesh at %v", tick, a.recno, a.pos)
				}
			}
			prev[a] = now
		}
	}
	t.Logf("planned %d, mover steps %d, shift/slide steps %d, left %d", planned, moving, ps.ai.ShiftSteps, left)
	if planned == 0 || moving == 0 {
		t.Fatal("no unit walked a planned route")
	}
}
