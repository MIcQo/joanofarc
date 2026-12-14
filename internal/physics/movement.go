package physics

import (
	"math"

	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// Gait selects which unit.res speed applies.
type Gait int

const (
	Walk Gait = iota
	Run
	ShiftLeft
	ShiftRight
	ShiftBack
	// Diagonal is a forward/back + left/right move (tasks 0x11-0x14); it uses
	// the ShiftLeft speed [C: 0x4F0B50].
	Diagonal
)

// Character movement constants [C: 0x52DAA0, GAMEPLAY.RES].
const (
	// SpeedMultiplier is the global walk-speed factor (0x9D51E8 = 1.3).
	SpeedMultiplier = 1.3
	// DefaultTickMs is the nominal real tick length; the original reads the
	// real game clock (33/33/34 ms ticks), so this is the 30 Hz average.
	DefaultTickMs = 33
)

// DexSpeedFactor is the dexterity speed bonus [C: 0x52DAA0 step 1]:
// 1 + (min(dex, maxDex) − minDex)/(maxDex − minDex) when dex > minDex (MINDEXS
// / MAXDEXS), else 1. The bonus does not apply to the shift gaits.
func DexSpeedFactor(dex, minDex, maxDex int) float32 {
	if dex <= minDex || maxDex <= minDex {
		return 1
	}
	return 1 + float32(min(dex, maxDex)-minDex)/float32(maxDex-minDex)
}

// SpeedMS is a character's speed in metres per second [C: 0x52DAA0]:
// base(action) × dexFactor (not for shift gaits) × AI_MOVE (AI-driven moves)
// × 1.3. dexFactor and aiMove are 1 when they do not apply.
// The distance-class factor of 0x4F0B50 is ClassSpeedFactor.
func SpeedMS(def resources.UnitDef, g Gait, dexFactor, aiMove float32) float32 {
	v := BaseSpeed(def, g)
	if g != ShiftLeft && g != ShiftRight && g != ShiftBack {
		v *= dexFactor
	}
	return v * aiMove * SpeedMultiplier
}

// BaseSpeed returns the unit.res base speed in m/s for gait g (raw values).
func BaseSpeed(def resources.UnitDef, g Gait) float32 {
	switch g {
	case Run:
		return def.RunSpeed
	case ShiftLeft, Diagonal:
		return def.ShiftLeftSpeed
	case ShiftRight:
		return def.ShiftRightSpeed
	case ShiftBack:
		return def.ShiftBackSpeed
	}
	return def.WalkSpeed
}

// UnitsPerTick converts a speed in m/s to world units per tick of tickMs
// milliseconds (×46.1 units per metre).
func UnitsPerTick(ms float32, tickMs float32) float32 {
	return ms * UnitsPerMetre * tickMs / 1000
}

// Speed returns the unit's speed for gait g in world units per 33 ms tick
// [C: walk 3 → 3 × 1.3 × 46.1 u/s ≈ 5.93 u/tick, run 5 ≈ 9.88]. It applies
// the global 1.3 factor but neither the dexterity bonus nor AI_MOVE; use
// SpeedMS and UnitsPerTick for those.
func Speed(def resources.UnitDef, g Gait) float32 {
	return UnitsPerTick(SpeedMS(def, g, 1, 1), DefaultTickMs)
}

// ReachDT is GAMEPLAY.RES REACH_DT (DAT_00A3CC28 = 15 shipped): the unit of
// the waypoint arrival radii.
const ReachDT = 15

// ReachRadii is the waypoint arrival radius table of 0x52DAA0 [C: i34 1.8,
// re-read at 0x52DAA0:403-432] in world units: m is "mounted (0x430190) or
// UnitClass 8", distClass is unit+0x22 (DistanceClass), task15 is a running
// order 15 (+0x2A5 == 15, FOLLOW_FORMATION). Intermediate nodes: 15 (on foot,
// class <= 1), 75 (on foot class >= 2, or m class <= 1), 150 (m, class >= 2);
// the last node: 15 on foot class <= 1, else 30; task 15 forces 15 on the
// last node. A node is passed when the planar dist2 <= float(r*r).
func ReachRadii(reachDT int, m bool, distClass int, task15 bool) (mid, last float32) {
	r := reachDT
	switch {
	case !m && distClass > 1, m && distClass < 2:
		r = reachDT * 5
	case m:
		r = reachDT * 10
	}
	var l int
	if m || distClass > 1 {
		l = reachDT * 2
	} else {
		l = reachDT
	}
	if task15 {
		l = reachDT
	}
	return float32(r), float32(l)
}

// reached is the 0x52DAA0 node test: planar dist2 <= float(r*r).
func reached(p, wp [3]float32, r float32) bool {
	dx, dy := p[0]-wp[0], p[1]-wp[1]
	return float32(dx*dx)+float32(dy*dy) <= r*r
}

// ChooseGait is the 0x52DAA0 gait choice: the unit walks when the path
// length +0x40E is at most WK_DIST and runs when (float)WK_DIST < length
// [C: loader 0x51C680 stores atoi after "[WK_DIST]", i.e. 50 with no scale;
// dis 0x52EAB5-0x52EAE4; i52].
func ChooseGait(pathLength float32, wkDist int) Gait {
	if float32(wkDist) < pathLength {
		return Run
	}
	return Walk
}

// PathLength3D is the 0x505DD0 path length +0x40E: the sum of
// sqrt(dx²+dy²+dz²) over consecutive nodes [C: dis 0x506112-0x5061D8]
// (float accumulation). The node list starts at the unit, as the original's:
// accessor 0x66E8D0 index 0 is the stored start +0x1D (0x66E640, the unit
// position), the nodes follow in reverse storage [S i56 D30].
func PathLength3D(pts [][3]float32) float32 {
	var l float32
	for i := 1; i < len(pts); i++ {
		dx, dy, dz := pts[i][0]-pts[i-1][0], pts[i][1]-pts[i-1][1], pts[i][2]-pts[i-1][2]
		l += float32(math.Sqrt(float64(float32(dx*dx) + float32(dy*dy) + float32(dz*dz))))
	}
	return l
}

// PathLength sums the 2D lengths of a travel-order point list.
func PathLength(pts [][3]float32) float32 {
	var l float64
	for i := 1; i < len(pts); i++ {
		l += math.Hypot(float64(pts[i][0]-pts[i-1][0]), float64(pts[i][1]-pts[i-1][1]))
	}
	return float32(l)
}

// HeadingTo returns the heading in degrees (0 = +X, counter-clockwise, in
// [0, 360)) from a to b [S: matches the model rotation about +Z used to draw
// units].
func HeadingTo(a, b [3]float32) float32 {
	h := float32(math.Atan2(float64(b[1]-a[1]), float64(b[0]-a[0])) * 180 / math.Pi)
	if h < 0 {
		h += 360
	}
	return h
}

// TurnToward rotates heading cur toward target by at most maxStep degrees
// (maxStep ≤ 0 turns instantly) along the shorter way.
func TurnToward(cur, target, maxStep float32) float32 {
	diff := float32(math.Mod(float64(target-cur)+540, 360) - 180)
	if maxStep > 0 && float32(math.Abs(float64(diff))) > maxStep {
		if diff < 0 {
			diff = -maxStep
		} else {
			diff = maxStep
		}
	}
	h := float32(math.Mod(float64(cur+diff)+360, 360))
	return h
}

// Turn limits [C: Ghidra h2 Q2.23]. Path-following and AI units turn
// instantly but stall one tick when the heading error exceeds PathSnapDeg
// (0x9D0758, a double 3.0). The hero turns gradually: HeroCameraTurnDeg per
// call in camera-relative direct control (0x4352F0), HeroTurnAngDeg (TURN_ANG)
// per call in 0x43DAB0. They are for the controller (drive.go).
const (
	PathSnapDeg       = 3.0
	HeroCameraTurnDeg = 30.0
	HeroTurnAngDeg    = 6.0
)

// SnapTurn is the path-following turn rule [C: 0x52DAA0]: with the plain
// difference |cur − target| (no wrap handling) above PathSnapDeg the heading
// snaps to target and the unit skips the tick (snapped = true).
func SnapTurn(cur, target float32) (heading float32, snapped bool) {
	if math.Abs(float64(cur-target)) > PathSnapDeg {
		return target, true
	}
	return cur, false
}

// GroundFunc returns the ground height at (x, y) for something at height z.
type GroundFunc func(x, y, z float32) (float32, bool)

// Mover walks a unit along a route, turning toward each waypoint and
// following the ground height. The original sets a velocity servo, so there is
// no acceleration phase [C: 0x6B10A0, 0x6A45A0]; each tick moves Speed units
// and never overshoots the next waypoint (arrival clamp, 0x52DAA0).
type Mover struct {
	Pos [3]float32
	// Heading is the body heading in degrees (+0x1A).
	Heading float32
	// Speed is units per tick (see Speed / UnitsPerTick); TurnRate degrees per
	// tick. 0 is the on-foot path-following rule (SnapTurn: instant turn, one
	// stalled tick when the error exceeds 3 degrees); > 0 turns gradually.
	Speed    float32
	TurnRate float32
	// ShapeRate > 0 switches on the original's two-heading model: the path
	// step snaps the desired heading (Desired, +0x1E) and the body heading
	// follows it through the 0x4F2190 turner (BodyTurn) at ShapeRate
	// (TurnRateForShape) degrees per 33 ms, capped at TurnCapDeg per call
	// (TurnCap; 0 = no cap). StallWhileTurning is the AI rule of 0x52C490:
	// no path step while the turner reports turning [C: i30b G2].
	ShapeRate         float32
	TurnCapDeg        float32
	StallWhileTurning bool
	Desired           float32
	// ReachMid or ReachLast > 0 switch on the 0x52DAA0 node radii
	// (ReachRadii): every node within its radius is passed at the start of
	// the step (several per call), the last one ends the route (ReachLast 0:
	// only when landed on it); both 0 keep the exact landing on every
	// waypoint.
	ReachMid, ReachLast float32
	// Stalled is true when the last Step was spent snapping or turning.
	Stalled bool
	// Turning is true when the last Step's body turner reported turning
	// (0x52C490 does not run 0x52DAA0 for such an AI unit).
	Turning bool
	// Move, when set, performs the planar displacement of a path step (the
	// physics body move of 0x52DAA0: walls, other units, blockers) instead of
	// the free move; nil keeps the free move. Blocked is the contact flag of
	// the last step (body+0x298 == 1), false when the step did not move.
	Move    func(from [3]float32, step [2]float32) MoveResult
	Blocked bool
	path    [][3]float32
	next    int
	// start is the list header +0x1D of the original's path list (unit
	// +0x432): the start point recorded when the list was built [C i68 Q1].
	start [3]float32
	// first is the index of the first planned node in path (1 when Follow
	// skipped the unit's own position, else 0).
	first int
}

// MoveResult is what a Mover.Move callback did with a step.
type MoveResult struct {
	Pos     [3]float32
	Blocked bool
	// SlideTurn / SlideHeading are DriveResult's: the wall slide turns the
	// unit's desired heading (+0x1E) to SlideHeading [C: 0x6A9570, i34 3.1].
	SlideTurn    bool
	SlideHeading float32
}

// Append adds waypoints after the current route (the second leg of the
// blocked-path detour, 0x66FA00).
func (m *Mover) Append(points [][3]float32) { m.path = append(m.path, points...) }

// Follow starts a new route (travel order, start first). The first point is
// the unit's own position and is skipped. The desired heading starts at the
// body heading.
func (m *Mover) Follow(points [][3]float32) {
	m.path = points
	m.next = 0
	m.first = 0
	m.start = m.Pos
	m.Desired = m.Heading
	if len(points) > 0 && math.Hypot(float64(points[0][0]-m.Pos[0]), float64(points[0][1]-m.Pos[1])) < 0.5 {
		m.next = 1
		m.first = 1
		m.start = points[0]
	}
}

// SetPlanStart replaces the recorded list start (header +0x1D). The planner
// writes it through 0x66E640 with int arguments, so a planned list starts at
// the truncated plan-time position; a share copy keeps the exact float
// position (0x6AC050 l.80-91) [C i68 Q1].
func (m *Mover) SetPlanStart(p [3]float32) { m.start = p }

// PlanList is the whole planned list of the original (unit +0x432): start is
// index 0 (header +0x1D), nodes are indices 1..count in walk order, including
// the ones already passed; the walker 0x52DAA0 only advances an index and
// clears the list at the end, so an arrived mover returns nil nodes [C i68 Q1].
func (m *Mover) PlanList() (start [3]float32, nodes [][3]float32) {
	if m.Arrived() {
		return m.start, nil
	}
	return m.start, m.path[m.first:]
}

// FollowRoute starts a world route (goal-first, as returned by FindPath).
func (m *Mover) FollowRoute(r *world.Route) { m.Follow(r.Walk()) }

// PlanCount is the planned node count of the list (0x66E8A0 on unit +0x432):
// every planned node, passed ones included; 0 once arrived (the walker
// clears the list at its end) [C i68 Q1].
func (m *Mover) PlanCount() int {
	if m.Arrived() {
		return 0
	}
	return len(m.path) - m.first
}

// Passed is the walker node index unit +0x3E6: the planned nodes reached so
// far (0x52DAA0 l.417-482 increments it per node reached and zeroes it at
// the list end) [C i68 Q1, i69 Q6].
func (m *Mover) Passed() int { return m.next - m.first }

// Arrived reports whether the route is finished.
func (m *Mover) Arrived() bool { return m.next >= len(m.path) }

// Remaining returns the waypoints still ahead.
func (m *Mover) Remaining() [][3]float32 {
	if m.Arrived() {
		return nil
	}
	return m.path[m.next:]
}

// Step advances one nominal 33 ms tick (StepDT with DefaultTickMs).
func (m *Mover) Step(ground GroundFunc) bool { return m.StepDT(ground, DefaultTickMs) }

// TickScale returns dtMs relative to the nominal tick (DefaultTickMs): the
// factor that turns a per-tick speed or turn rate into a per-frame one.
func TickScale(dtMs int) float32 { return float32(dtMs) / DefaultTickMs }

// StepDT advances dtMs of game time: the unit moves toward the next waypoint
// by at most Speed*dtMs/33 units and lands exactly on it when it is closer than
// that (arrival clamp, no chaining through waypoints), faces its direction of
// travel and snaps to the ground. Speed and TurnRate are per nominal 33 ms
// tick, so any frame time (2 ms at the original's 500 fps, or 33/34 ms) covers
// the same distance per second. The heading snap/stall of SnapTurn costs one
// call, as in the original's per-frame mover. It returns true when the route
// is finished.
//
// With ShapeRate > 0 the call is 0x52C490's order: the body turner first,
// then (unless StallWhileTurning and still turning) the path step, whose
// 3-degree snap acts on Desired, not on the body.
func (m *Mover) StepDT(ground GroundFunc, dtMs int) bool {
	if dtMs < 0 {
		dtMs = 0
	}
	k := float64(TickScale(dtMs))
	speed := float64(m.Speed) * k
	m.Stalled, m.Blocked, m.Turning = false, false, false
	turning := false
	if m.ShapeRate > 0 {
		m.Heading, turning = BodyTurn(m.Heading, m.Desired, dtMs, m.ShapeRate, m.TurnCapDeg)
	}
	m.Turning = turning && m.StallWhileTurning
	if turning && m.StallWhileTurning {
		m.Stalled = true
	} else if !m.Arrived() {
		m.pathStep(speed, k)
	}
	if ground != nil {
		if z, ok := ground(m.Pos[0], m.Pos[1], m.Pos[2]); ok {
			m.Pos[2] = z
		}
	}
	return m.Arrived()
}

// pathStep is the movement part of 0x52DAA0 for one call.
func (m *Mover) pathStep(speed, k float64) {
	radii := m.ReachMid > 0 || m.ReachLast > 0
	if radii {
		for !m.Arrived() {
			r := m.ReachMid
			if m.next == len(m.path)-1 {
				r = m.ReachLast
			}
			if !reached(m.Pos, m.path[m.next], r) {
				break
			}
			m.next++
		}
		if m.Arrived() {
			return
		}
	}
	wp := m.path[m.next]
	dx, dy := float64(wp[0]-m.Pos[0]), float64(wp[1]-m.Pos[1])
	d := math.Hypot(dx, dy)
	if d > 0 {
		target := HeadingTo(m.Pos, wp)
		switch {
		case m.ShapeRate > 0:
			if h, snapped := SnapTurn(m.Desired, target); snapped {
				// [C: 0x52DAA0] desired heading snaps, the walk velocity is
				// zeroed and the unit does not move; the body follows
				// through the turner.
				m.Desired, m.Stalled = h, true
				return
			}
		case m.TurnRate > 0:
			m.Heading = TurnToward(m.Heading, target, m.TurnRate*float32(k))
		default:
			if h, snapped := SnapTurn(m.Heading, target); snapped {
				// [C: 0x52DAA0] heading snaps, walk velocity is zeroed and
				// the unit does not move this tick.
				m.Heading, m.Stalled = h, true
				m.Desired = h
				return
			}
		}
	}
	step := [2]float32{float32(dx / d * speed), float32(dy / d * speed)}
	if d <= speed {
		step = [2]float32{wp[0] - m.Pos[0], wp[1] - m.Pos[1]}
	}
	if m.Move != nil {
		m.moveBy(step, d <= speed, wp, radii)
		return
	}
	if d <= speed {
		m.Pos[0], m.Pos[1] = wp[0], wp[1]
		if !radii {
			m.next++
		}
	} else {
		m.Pos[0] += step[0]
		m.Pos[1] += step[1]
	}
}

// moveBy runs the Move callback for a path step. A landing step that the
// callback cut short does not pass the waypoint. A wall slide that turns the
// unit sets the desired heading (ShapeRate > 0; the body turner follows) or
// the heading itself [C: 0x6A9570 writes +0x1E].
func (m *Mover) moveBy(step [2]float32, landing bool, wp [3]float32, radii bool) {
	r := m.Move(m.Pos, step)
	m.Pos[0], m.Pos[1] = r.Pos[0], r.Pos[1]
	m.Blocked = r.Blocked
	if r.SlideTurn {
		if m.ShapeRate > 0 {
			m.Desired = r.SlideHeading
		} else {
			m.Heading, m.Desired = r.SlideHeading, r.SlideHeading
		}
	}
	if landing && !radii && math.Abs(float64(m.Pos[0]-wp[0])) < landEps && math.Abs(float64(m.Pos[1]-wp[1])) < landEps {
		m.Pos[0], m.Pos[1] = wp[0], wp[1]
		m.next++
	}
}

// landEps is the float32 rounding slack of a landing step through Move.
const landEps = 0.01

// Distance-class thresholds (squared world units) of FUN_00508880, the value
// the per-frame loop 0x51E280 stores in unit+0x22 [C].
const (
	classDist2Mid  = 4000000  // 0x9D751C: > this is class 2 (beyond 2000 units)
	classDist2Far  = 16000000 // 0x9D7518: > this is class 3 (beyond 4000 units)
	classDist2Away = 64000000 // 0x9D7514: > this is class 4 (beyond 8000 units)
)

// DistanceClass is unit+0x22 [C: 0x508880]: 1 for the controlled hero itself
// and for units within 2000 units of it, 2 up to 4000, 3 up to 8000, else 4.
// No controlled hero gives 4 (heroPresent false).
func DistanceClass(d2 float32, isHero, heroPresent bool) int {
	switch {
	case !heroPresent:
		return 4
	case isHero || d2 <= classDist2Mid:
		return 1
	case d2 <= classDist2Far:
		return 2
	case d2 <= classDist2Away:
		return 3
	}
	return 4
}

// ClassSpeedFactor is the catch-up factor applied by 0x4F0B50 after the 1.3
// multiplier to a unit that carries no rider (+0x1E6 absent) [C: asm 0x4F0FEE
// to 0x4F104B]: class >= 3 multiplies by 1.8 (0x9D7498); class 2 multiplies by
// 1.4 (0x9D7494) only while the speed (m/s, after x1.3) is below 20.0
// (0x9D5334). This is not a "player-side" test: the hero is class 1 and never
// gets it; far-away units hurry to the hero.
func ClassSpeedFactor(class int, speedMS float32) float32 {
	switch {
	case class >= 3:
		return 1.8
	case class == 2 && speedMS < 20:
		return 1.4
	}
	return 1
}

// SpeedClass is Speed with the distance-class factor of the unit.
func SpeedClass(def resources.UnitDef, g Gait, class int) float32 {
	ms := SpeedMS(def, g, 1, 1)
	return UnitsPerTick(ms*ClassSpeedFactor(class, ms), DefaultTickMs)
}
