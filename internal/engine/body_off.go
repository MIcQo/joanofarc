package engine

import (
	"math"

	"joanofarc/internal/physics"
)

// The script physics switch of enable_unit_physic 0x65D070 -> 0x5102A0:
// flag 0 sets unit +0x3B8 = 1, puts the body to sleep (0x6AD980(body, 0))
// and saves the position at +0x3CD; flag 1 clears +0x3B8 and wakes (or
// makes) the body. While +0x3B8 is set the unit has no physics:
//   - the per-unit update 0x52C490 and the walk start 0x5124B0 do not wake
//     the body (stepBodies, struct_nav.go), so it is not relocated either;
//   - the move request 0x505DD0 (l.661-670) plans no path: it stores the
//     goal at +0x3CD and turns the unit toward it (0x50ABD0), status 1;
//   - the walk step 0x4F0B50 (dis 0x4F1595-0x4F16CD) gives the body no
//     velocity (0x6B10A0): within 5.0 (0x9CF878) of +0x3CD (3-D length) the
//     unit is put on it (0x406A91) and idles (0x508B90(0, 1)); else it moves
//     by the walk step in the plane, z by step * (goal z - z) / length, with
//     no ground, wall or unit test, and turns toward the goal.
//
// So switching the physics off stops a walking unit where it stands (the
// goal is the saved position) until a new move request.
const (
	unitOffBodyGoal = 0x3CD // f32 x, y, z world goal of the body-less walk
	bodyOffReach    = 5.0   // 0x9CF878
)

// bodyOff reports the +0x3B8 switch of actor a's unit.
func (mp *missionPreview) bodyOff(a *missionActor) bool { return mp.recBodyOff(a.recno) }

// recBodyOff reports the +0x3B8 switch of unit rec.
func (mp *missionPreview) recBodyOff(rec int32) bool {
	if mp == nil || mp.ents == nil {
		return false
	}
	r, ok := mp.ents.Units.Get(rec)
	return ok && rdI32(r.Raw[:], unitOffBodyOff) != 0
}

// bodyGoal is +0x3CD of actor a's unit in the stage-local frame.
func (mp *missionPreview) bodyGoal(a *missionActor) [3]float32 {
	if g, ok := mp.recBodyGoal(a.recno); ok {
		return g
	}
	return a.pos
}

// recBodyGoal is +0x3CD of unit rec in the stage-local frame.
func (mp *missionPreview) recBodyGoal(rec int32) ([3]float32, bool) {
	r, ok := mp.ents.Units.Get(rec)
	if !ok {
		return [3]float32{}, false
	}
	g := [3]float32{rdF32(r.Raw[:], unitOffBodyGoal), rdF32(r.Raw[:], unitOffBodyGoal+4), rdF32(r.Raw[:], unitOffBodyGoal+8)}
	if mp.stage != nil {
		g[0] -= mp.stage.Origin[0]
		g[1] -= mp.stage.Origin[1]
	}
	return g, true
}

// setBodyGoal stores the stage-local goal at +0x3CD (world frame).
func (mp *missionPreview) setBodyGoal(a *missionActor, goal [3]float32) {
	mp.setRecBodyGoal(a.recno, goal)
}

func (mp *missionPreview) setRecBodyGoal(rec int32, goal [3]float32) {
	r, ok := mp.ents.Units.Get(rec)
	if !ok {
		return
	}
	if mp.stage != nil {
		goal[0] += mp.stage.Origin[0]
		goal[1] += mp.stage.Origin[1]
	}
	for k, v := range goal {
		wrF32(r.Raw[:], unitOffBodyGoal+4*k, v)
	}
}

// bodyOffStep is the walk step of 0x4F0B50 for a unit without physics. It
// reports true when the unit reached the goal and idles.
func (mp *missionPreview) bodyOffStep(a *missionActor, dtMs int) bool {
	g := mp.bodyGoal(a)
	if bodyLessStep(a.mover, g, dtMs) {
		a.pos = g
		return true
	}
	a.pos, a.heading = a.mover.Pos, a.mover.Heading
	return false
}

// bodyLessStep moves m by one 0x4F0B50 step toward the +0x3CD goal g (stage
// frame): within 5.0 (3-D) it reports arrival and the caller puts the unit
// on g; else m walks straight at g in the plane (no ground, wall or unit
// test) with z by step * (goal z - z) / length.
func bodyLessStep(m *physics.Mover, g [3]float32, dtMs int) bool {
	dx, dy, dz := float64(g[0]-m.Pos[0]), float64(g[1]-m.Pos[1]), float64(g[2]-m.Pos[2])
	d := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if d <= bodyOffReach {
		m.Pos = g
		return true
	}
	if rest := m.Remaining(); len(rest) != 1 || rest[0] != g {
		m.Follow([][3]float32{g})
	}
	m.Move = nil // no body: walls, units and blockers are not tested
	z := m.Pos[2]
	m.StepDT(nil, dtMs)
	if !m.Stalled {
		step := float64(m.Speed) * float64(physics.TickScale(dtMs))
		m.Pos[2] = z + float32(step*dz/d)
	}
	return false
}

// heroBodyOffWalk is the controlled hero's path walk (the walker, 0x52DAA0
// -> 0x4F0B50) while its unit has +0x3B8 set: it walks body-less to +0x3CD
// like any unit and idles there. It reports false when the switch is off
// (the planner's walk runs).
func (ps *playSession) heroBodyOffWalk(wk *walker, dtMs int) bool {
	if !ps.mp.recBodyOff(ps.recno) {
		return false
	}
	g, ok := ps.mp.recBodyGoal(ps.recno)
	if !ok {
		return false
	}
	if bodyLessStep(&wk.mover, g, dtMs) {
		wk.moving = false
	}
	return true
}
