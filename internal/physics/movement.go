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
// TODO(ghidra g3 Q2.11c): the player-side ×1.4/×1.8 tweaks (unit+0x22 ≥ 2)
// are partly lost in the decompile and not applied [S].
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

// ArrivalSpeed is the one-tick arrival clamp [C: 0x52DAA0 step 5]: when the
// distance to the next waypoint (world units) can be covered within one tick
// at speed ms (m/s), the speed drops so the unit lands exactly on it.
func ArrivalSpeed(ms, distUnits, tickMs float32) float32 {
	if need := distUnits / UnitsPerMetre * 1000 / tickMs; need <= ms {
		return need
	}
	return ms
}

// Waypoint arrival radius multipliers on REACH_DT (world units) [S: 0x52DAA0;
// which applies depends on 0x430190 and the unit type].
const (
	ReachMidFactor    = 5  // intermediate waypoint of a long path
	ReachLastFactor   = 2  // last waypoint
	ReachPlayerFactor = 10 // player-side variant
)

// ReachRadius returns the waypoint switch radius REACH_DT × factor.
func ReachRadius(reachDt, factor int) float32 { return float32(reachDt * factor) }

// WalkDistanceScale converts GAMEPLAY.RES WK_DIST to units: its comment says
// a unit walks paths shorter than 500 while the stored value is 50 [H].
const WalkDistanceScale = 10

// ChooseGait picks Walk for paths shorter than WK_DIST × 10 units, else Run.
func ChooseGait(pathLength float32, wkDist int) Gait {
	if pathLength < float32(wkDist*WalkDistanceScale) {
		return Walk
	}
	return Run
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
	headingWrapHalf   = 180.0
	headingFullCircle = 360.0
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

// HeroCameraTurn steps a hero heading toward target by at most
// HeroCameraTurnDeg the shortest way (snapping when within it) [C: 0x4352F0].
func HeroCameraTurn(cur, target float32) float32 {
	return TurnToward(cur, target, HeroCameraTurnDeg)
}

// GroundFunc returns the ground height at (x, y) for something at height z.
type GroundFunc func(x, y, z float32) (float32, bool)

// WorldGround adapts a world for movers.
func WorldGround(w *world.World) GroundFunc {
	return func(x, y, z float32) (float32, bool) { return w.GroundHeight(x, y, z) }
}

// Mover walks a unit along a route, turning toward each waypoint and
// following the ground height. The original sets a velocity servo, so there is
// no acceleration phase [C: 0x6B10A0, 0x6A45A0]; each tick moves Speed units
// and never overshoots the next waypoint (arrival clamp, 0x52DAA0).
type Mover struct {
	Pos     [3]float32
	Heading float32 // degrees
	// Speed is units per tick (see Speed / UnitsPerTick); TurnRate degrees per
	// tick. 0 is the on-foot path-following rule (SnapTurn: instant turn, one
	// stalled tick when the error exceeds 3 degrees); > 0 turns gradually.
	Speed    float32
	TurnRate float32
	// Stalled is true when the last Step was spent snapping the heading.
	Stalled bool
	path    [][3]float32
	next    int
}

// Follow starts a new route (travel order, start first). The first point is
// the unit's own position and is skipped.
func (m *Mover) Follow(points [][3]float32) {
	m.path = points
	m.next = 0
	if len(points) > 0 && math.Hypot(float64(points[0][0]-m.Pos[0]), float64(points[0][1]-m.Pos[1])) < 0.5 {
		m.next = 1
	}
}

// FollowRoute starts a world route (goal-first, as returned by FindPath).
func (m *Mover) FollowRoute(r *world.Route) { m.Follow(r.Walk()) }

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
func (m *Mover) StepDT(ground GroundFunc, dtMs int) bool {
	if dtMs < 0 {
		dtMs = 0
	}
	k := float64(TickScale(dtMs))
	speed := float64(m.Speed) * k
	if !m.Arrived() {
		wp := m.path[m.next]
		dx, dy := float64(wp[0]-m.Pos[0]), float64(wp[1]-m.Pos[1])
		d := math.Hypot(dx, dy)
		m.Stalled = false
		if d > 0 {
			target := HeadingTo(m.Pos, wp)
			if m.TurnRate > 0 {
				m.Heading = TurnToward(m.Heading, target, m.TurnRate*float32(k))
			} else if h, snapped := SnapTurn(m.Heading, target); snapped {
				// [C: 0x52DAA0] heading snaps, walk velocity is zeroed and the
				// unit does not move this tick.
				m.Heading, m.Stalled = h, true
			}
		}
		if m.Stalled {
			// no movement this tick
		} else if d <= speed {
			m.Pos[0], m.Pos[1] = wp[0], wp[1]
			m.next++
		} else {
			m.Pos[0] += float32(dx / d * speed)
			m.Pos[1] += float32(dy / d * speed)
		}
	}
	if ground != nil {
		if z, ok := ground(m.Pos[0], m.Pos[1], m.Pos[2]); ok {
			m.Pos[2] = z
		}
	}
	return m.Arrived()
}
