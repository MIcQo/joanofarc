package engine

import (
	"math"
	"testing"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// pathWorld is the synthetic combat world with its two actors registered as
// mission actors and an AI runtime that owns the path rules.
func pathWorld(t *testing.T) (*combatSim, *cunit, *cunit, *aiRuntime) {
	t.Helper()
	cb, a, v := synthetic(t)
	ps := cb.ps
	ps.cb = cb
	ps.mp.actors = []*missionActor{a.act, v.act}
	rt := &aiRuntime{ps: ps, cb: cb, rng: rng.New(5), ents: map[int]*aiEnt{}, Executed: map[int]int{}}
	ps.ai = rt
	rt.attachPaths(&resources.GameplayConfig{InitWC: 5, MaxWC: 30})
	return cb, a, v, rt
}

// TestBlockedMoveUnitAhead: a step that runs into a unit ahead reports
// contact; a step away from it does not.
func TestBlockedMoveUnitAhead(t *testing.T) {
	cb, a, _, _ := pathWorld(t)
	r := cb.ps.blockedMove(a.act, a.act.pos, [2]float32{5, 0}) // v is 30 units ahead
	if !r.Blocked {
		t.Fatalf("no contact with the unit ahead: %+v", r)
	}
	r = cb.ps.blockedMove(a.act, a.act.pos, [2]float32{-5, 0})
	if r.Blocked || r.Pos[0] != 45 {
		t.Fatalf("moving away: %+v", r)
	}
}

// TestBlockedMoveClosedGate: the walk polygon under a closed gate (0x48D4B0
// -> 0x6AF710) stops the step; freed by the open gate it lets it through.
func TestBlockedMoveClosedGate(t *testing.T) {
	cb, a, v, _ := pathWorld(t)
	nav := groundRig(cb)
	a.act.pos, v.act.pos = [3]float32{97, 50, 0}, [3]float32{500, 350, 0}
	g := structGate(1, 150) // on the cell x 100..200, y 0..100
	g.Pos[1] = 50
	cb.structs = structure.NewSet()
	cb.structs.Add(g)
	cb.attachStructNav(cb.structs) // show path: closed gate inserts its blocker
	if !g.Blockers || nav.Poly(cellID(150, 50)).State != world.PolyBlocked {
		t.Fatal("closed gate without blockers")
	}
	r := cb.ps.blockedMove(a.act, a.act.pos, [2]float32{5, 0})
	if !r.Blocked || r.Pos[0] >= 100 { // refused; the slide stays off the polygon
		t.Fatalf("closed gate passed: %+v", r)
	}
	cb.structs.Order(g) // open: the clip end removes the blocker
	cb.tick(33)
	if g.Blockers || nav.Poly(cellID(150, 50)).State != world.PolyOpen {
		t.Fatalf("open gate keeps its blocker: state %d", g.State)
	}
	if r = cb.ps.blockedMove(a.act, a.act.pos, [2]float32{5, 0}); r.Blocked || r.Pos[0] != 102 {
		t.Fatalf("open gate blocked: %+v", r)
	}
}

// runBlockedWalk walks actor a into a wall of units for d ms in dt frames
// through the mission mover loop and returns the time the wait started and
// whether a detour was tried.
func runBlockedWalk(t *testing.T, d, dt int) (waitAt int, tried bool, pos [3]float32) {
	cb, a, v, rt := pathWorld(t)
	_ = cb
	v.act.pos = [3]float32{75, 0, 0}
	a.act.mover = &physics.Mover{Pos: a.act.pos, Heading: 0, Speed: 5}
	a.act.mover.Follow([][3]float32{a.act.pos, {400, 0, 0}})
	rt.tuneMover(a.act)
	rt.moveRequested(a.act, true)
	waitAt = -1
	for ms := 0; ms < d; ms += dt {
		rt.clock += uint32(dt)
		cb.ps.mp.stepOrders(dt)
		if waitAt < 0 && rt.pathOf(a.act).d.Waiting() {
			waitAt = ms + dt
		}
	}
	return waitAt, rt.pathOf(a.act).d.Tried, a.act.pos
}

// TestBlockedPathWaitLive: a mover pushing into a unit ahead counts as
// blocked; after the 500 ms window the wait starts, and its end tries the
// detour. 2 ms and 33 ms frames agree on the trigger time (within a frame).
func TestBlockedPathWaitLive(t *testing.T) {
	w2, tried2, _ := runBlockedWalk(t, 3000, 2)
	w33, tried33, _ := runBlockedWalk(t, 3000, 33)
	if w2 < 500 || w2 > 700 {
		t.Fatalf("2 ms: wait started at %d ms", w2)
	}
	if math.Abs(float64(w2-w33)) > 2*33 { // the block stamp and the test each land on a frame end
		t.Fatalf("wait start 2 ms %d vs 33 ms %d", w2, w33)
	}
	if !tried2 || !tried33 {
		t.Fatalf("no detour tried: 2 ms %v, 33 ms %v", tried2, tried33)
	}
}

// TestTuneMoverMountedReach: a mounted AI unit uses the M column of the
// 0x52DAA0 radius table (intermediate 75 near the hero instead of 15).
func TestTuneMoverMountedReach(t *testing.T) {
	cb, a, v, rt := pathWorld(t)
	a.act.mover = &physics.Mover{Pos: a.act.pos, Speed: 5}
	rt.tuneMover(a.act)
	if a.act.mover.ReachMid != 15 || a.act.mover.Move == nil || !a.act.mover.StallWhileTurning {
		t.Fatalf("foot: mid %v move %v", a.act.mover.ReachMid, a.act.mover.Move != nil)
	}
	r, _ := cb.ps.mp.ents.Units.Get(int32(a.rec))
	r.Raw[unitOffMount] = byte(v.rec)
	rt.tuneMover(a.act)
	if a.act.mover.ReachMid != 75 {
		t.Fatalf("mounted mid %v", a.act.mover.ReachMid)
	}
}

// TestRTSMoverGetsAIRules: a mover no executor tuned (an RTS order) gets the
// turn stall and the blocking move on its first step.
func TestRTSMoverGetsAIRules(t *testing.T) {
	cb, a, _, _ := pathWorld(t)
	a.act.mover = &physics.Mover{Pos: a.act.pos, Speed: 5}
	a.act.mover.Follow([][3]float32{a.act.pos, {50, 300, 0}})
	cb.ps.mp.stepOrders(33)
	if a.act.mover == nil || a.act.mover.Move == nil || a.act.mover.ShapeRate == 0 {
		t.Fatal("RTS mover not tuned")
	}
}
