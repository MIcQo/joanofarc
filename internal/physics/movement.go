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
)

// Speed returns the unit's speed for gait g in world units per simulation tick
// [S: WalkSpeed 3 / RunSpeed 5 at 30 ticks/s are 1.95 and 3.25 m/s at 46.1
// units/m, a walking and a running pace].
func Speed(def resources.UnitDef, g Gait) float32 {
	switch g {
	case Run:
		return def.RunSpeed
	case ShiftLeft:
		return def.ShiftLeftSpeed
	case ShiftRight:
		return def.ShiftRightSpeed
	case ShiftBack:
		return def.ShiftBackSpeed
	}
	return def.WalkSpeed
}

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

// GroundFunc returns the ground height at (x, y) for something at height z.
type GroundFunc func(x, y, z float32) (float32, bool)

// WorldGround adapts a world for movers.
func WorldGround(w *world.World) GroundFunc {
	return func(x, y, z float32) (float32, bool) { return w.GroundHeight(x, y, z) }
}

// Mover walks a unit along a route at a constant per-tick speed, turning
// toward each waypoint and following the ground height [H: the original
// movement integrator (acceleration, slope handling) is not decoded, Q2.11].
type Mover struct {
	Pos     [3]float32
	Heading float32 // degrees
	// Speed is units per tick; TurnRate degrees per tick (0 = instant; horses
	// use GAMEPLAY.RES TURN_ANG 6).
	Speed    float32
	TurnRate float32
	path     [][3]float32
	next     int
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

// Step advances one tick: the unit covers Speed units along the route
// (passing through as many waypoints as that reaches), faces its direction of
// travel and snaps to the ground. It returns true when the route is finished.
func (m *Mover) Step(ground GroundFunc) bool {
	budget := float64(m.Speed)
	for budget > 0 && !m.Arrived() {
		wp := m.path[m.next]
		dx, dy := float64(wp[0]-m.Pos[0]), float64(wp[1]-m.Pos[1])
		d := math.Hypot(dx, dy)
		if d > 0 {
			m.Heading = TurnToward(m.Heading, HeadingTo(m.Pos, wp), m.TurnRate)
		}
		if d <= budget {
			m.Pos[0], m.Pos[1] = wp[0], wp[1]
			budget -= d
			m.next++
			continue
		}
		m.Pos[0] += float32(dx / d * budget)
		m.Pos[1] += float32(dy / d * budget)
		budget = 0
	}
	if ground != nil {
		if z, ok := ground(m.Pos[0], m.Pos[1], m.Pos[2]); ok {
			m.Pos[2] = z
		}
	}
	return m.Arrived()
}
