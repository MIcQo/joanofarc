// Package physics moves things through the world (S07 §4.1, doc 07 §3): unit
// movement along routes, the ballistic projectile solver and integrator, and
// knock-back.
package physics

import (
	"math"

	"joanofarc/internal/resources"
)

// World scale and gravity (S07 §4.1, constant 0x9CF780).
const (
	UnitsPerMetre = 46.1
	Gravity       = 9.81 // m/s²
)

// Minimum-elevation search (0x496D40).
const (
	lobStartTime  = 0.1 // s: the retry loop restarts the flight time here …
	lobTimeStep   = 0.2 // … and lengthens it by this much per retry
	lobFloorRange = 800 // horizontal units beyond which the family floor applies
	maxLobRetries = 1000
)

// Projectile families in THROWI file order [C: 0x5525B0, 0x498E90; Ghidra h2
// Q2.21]: the family index is ARW, PROJ, EXPL, STM, STC, CAN = 0..5.
const (
	FamARW = iota
	FamPROJ
	FamEXPL
	FamSTM
	FamSTC
	FamCAN
)

// FamilyNames lists the family prefixes by index.
var FamilyNames = [6]string{"ARW", "PROJ", "EXPL", "STM", "STC", "CAN"}

// FamilyIndex returns the index of a family prefix or -1.
func FamilyIndex(fam string) int {
	for i, n := range FamilyNames {
		if n == fam {
			return i
		}
	}
	return -1
}

// ElevationFloor is the per-family minimum normalised vertical launch
// component used beyond 800 units [C: live launcher 0x5133E0 passes 0.25 for
// families 1-2 and 0.1 (0x3dcccccd) for families 3-5; the arrow (0) never
// uses the solver, so its 0 is unused. This supersedes the floors read from
// the stale duplicate 0x4945C0; Ghidra h2 Q2.21].
var ElevationFloor = map[string]float32{
	"ARW": 0, "PROJ": 0.25, "EXPL": 0.25, "STM": 0.1, "STC": 0.1, "CAN": 0.1,
}

// Launch force durations in milliseconds [C: 0x5133E0]: arrows are pushed for
// 100 ms, every solver or fallback launch for 1 ms.
const (
	ArrowForceMs  = 100
	SolverForceMs = 1
)

// Aiming rules [C: 0x5133E0, Ghidra h2 Q2.21].
const (
	// AimNoiseDistance: PROJ/EXPL shots farther than this add a random x/y
	// offset (a random short per axis, 0x512130) to the target point.
	AimNoiseDistance = 300
	// AimHeightFactor raises the target z by unit height × 0.8.
	AimHeightFactor = 0.8
	// LeadDot: when dot(shot dir, target velocity dir) < 0.9 a lead step is added.
	LeadDot = 0.9
)

// ForceVelocity is the velocity (m/s) a launch force gives a body of mass m
// when applied for durMs milliseconds: dv = F/M × D/1000 [C: 0x6A45A0].
func ForceVelocity(force [3]float32, m float32, durMs int) [3]float32 {
	var v [3]float32
	if m <= 0 {
		return v
	}
	for k := range force {
		v[k] = force[k] / m * float32(durMs) / 1000
	}
	return v
}

// ArrowLaunch is the family-0 launch [C: 0x5133E0]: no solver; force =
// unit(dir) × ARW_FC applied for 100 ms, then free flight under gravity
// GL × 9.81. Impulse holds the force vector.
func ArrowLaunch(p resources.ProjectileParams, from, to [3]float32) Launch {
	d := sub3(to, from)
	dist := len3(d)
	l := Launch{Target: to}
	if dist == 0 || p.FC <= 0 {
		return l
	}
	for k := range d {
		l.Impulse[k] = d[k] / dist * p.FC
	}
	l.Velocity = ForceVelocity(l.Impulse, p.M, ArrowForceMs)
	if v := len3(l.Velocity); v > 0 {
		l.FlightTime = dist / UnitsPerMetre / v
	}
	return l
}

// HitIgnoredAction lists the unit actions a projectile passes through
// (knocked down and similar) [C: 0x6A8060].
var HitIgnoredAction = map[int]bool{0x40: true, 0x41: true, 0x42: true, 0x3C: true, 0x29: true, 0x4E: true}

// HitBodyTypeIgnored is the body type a projectile never hits [C: 0x6A8060].
const HitBodyTypeIgnored = 9

// CanHitUnit reports whether a projectile hit on a unit counts [C: 0x6A8060
// step 1, 0x514C40]: not the shooter, alive, body type not 9, action not
// knocked down, and the projectile z below unit z + height. The hit order
// (units first, wall only if nearer) is UnitHitFirst.
func CanHitUnit(isShooter, alive bool, bodyType, action int, projZ, unitZ, unitHeight float32) bool {
	if isShooter || !alive || bodyType == HitBodyTypeIgnored || HitIgnoredAction[action] {
		return false
	}
	return projZ < unitZ+unitHeight
}

// UnitHitFirst reports whether the unit hit takes precedence over the wall
// hit along the segment: unit != nil && (no wall || tUnit < tWall).
func UnitHitFirst(unitHit bool, tUnit float32, wallHit bool, tWall float32) bool {
	return unitHit && (!wallHit || tUnit < tWall)
}

// BodyType is the physics body type per family index [C: 0x507FC0]; the step
// substep cap is 2.0 for type 2, else 5.0 (0x6AD660).
var BodyType = map[string]int{"ARW": 2, "PROJ": 3, "EXPL": 4, "STM": 5, "STC": 5, "CAN": 0x12}

// Launch is a solved projectile launch.
type Launch struct {
	// Target is the aim point after clamping to the family's MXD.
	Target [3]float32
	// Velocity is the launch velocity in metres per second.
	Velocity [3]float32
	// FlightTime is the time in seconds the velocity was solved for.
	FlightTime float32
	// Impulse is Velocity × M × 1000, the value the original stores (0x496D40).
	Impulse [3]float32
	// Lobbed is true when the minimum-elevation loop raised the arc.
	Lobbed bool
}

func sub3(a, b [3]float32) [3]float32 { return [3]float32{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func len3(v [3]float32) float32 {
	return float32(math.Sqrt(float64(v[0])*float64(v[0]) + float64(v[1])*float64(v[1]) + float64(v[2])*float64(v[2])))
}

// SolveLaunch is the ballistic launch solver (0x496D40) for families with
// gravity (GL > 0 and AV > 0):
//
//  1. If the 3D distance exceeds MXD, the target moves to MXD along the line.
//  2. t = distance / AV.
//  3. v = Δ / 46.1 / t, plus GL·9.81·t²/2 / t on the vertical (m/s).
//  4. If v's normalised vertical component is below the floor (the family
//     floor beyond 800 horizontal units, −1.5 + 1.5·d/800 closer in), t
//     restarts at 0.1 s and grows by 0.2 s until it is not.
//  5. Impulse = v · M · 1000.
//
// Families without gravity use SolveStraight.
func SolveLaunch(p resources.ProjectileParams, floor float32, from, to [3]float32) Launch {
	d := sub3(to, from)
	dist := len3(d)
	if p.MXD < dist && dist > 0 {
		s := p.MXD / dist
		to = [3]float32{from[0] + d[0]*s, from[1] + d[1]*s, from[2] + d[2]*s}
		dist = p.MXD
		d = sub3(to, from)
	}
	l := Launch{Target: to}
	velocity := func(t float32) [3]float32 {
		return [3]float32{
			d[0] * 1 / UnitsPerMetre / t,
			d[1] * 1 / UnitsPerMetre / t,
			(p.GL*Gravity*t*t/2 + d[2]*1/UnitsPerMetre) / t,
		}
	}
	norm := func(v [3]float32) float32 {
		if n := len3(v); n > 0 {
			return v[2] / n
		}
		return 0
	}
	t := dist / p.AV
	v := velocity(t)
	hd := float32(math.Hypot(float64(d[0]), float64(d[1])))
	lim := floor
	if hd < lobFloorRange {
		lim = hd*1.5/lobFloorRange - 1.5
	}
	if norm(v) < lim {
		l.Lobbed = true
		t = lobStartTime
		for i := 0; norm(v) < lim && i < maxLobRetries; i++ {
			t += lobTimeStep
			v = velocity(t)
		}
	}
	l.Velocity, l.FlightTime = v, t
	for k := range v {
		l.Impulse[k] = v[k] * p.M * 1000
	}
	return l
}

// SolveStraight launches a gravity-free projectile along the straight line to
// the target [H: speed = FC read as m/s]. Only a fallback for non-arrow
// families without GL/AV; arrows use ArrowLaunch.
func SolveStraight(p resources.ProjectileParams, from, to [3]float32) Launch {
	d := sub3(to, from)
	dist := len3(d)
	l := Launch{Target: to}
	if dist == 0 || p.FC <= 0 {
		return l
	}
	speed := p.FC
	for k := range d {
		l.Velocity[k] = d[k] / dist * speed
		l.Impulse[k] = l.Velocity[k] * p.M * 1000
	}
	l.FlightTime = dist / UnitsPerMetre / speed
	return l
}

// Solve picks ArrowLaunch (family ARW), SolveLaunch or SolveStraight.
// TODO(ghidra h2 Q2.21): aim noise, target z raise and the lead re-solve are
// the caller's (constants above); dirVec normalisation (0x431480) is unread.
func Solve(fam string, p resources.ProjectileParams, from, to [3]float32) Launch {
	if fam == "ARW" {
		return ArrowLaunch(p, from, to)
	}
	if p.GL == 0 || p.AV == 0 {
		return SolveStraight(p, from, to)
	}
	return SolveLaunch(p, ElevationFloor[fam], from, to)
}

// Projectile is a flying projectile.
type Projectile struct {
	Family   string
	Params   resources.ProjectileParams
	Pos      [3]float32 // world units
	Velocity [3]float32 // m/s
	AgeMs    int32
	Landed   bool
	// Launch is the planar launch position (rec+0x18; 0x5133E0 stores z = 0).
	Launch [3]float32
	// Removed: the sweep 0x4913C0 deleted the projectile without a hit
	// (beyond DL or older than TL). Landed is set too.
	Removed bool
	// ExactDL applies DL even when it is 0 (0x4913C0 removes a record whose
	// planar distance exceeds DL, so an arrow with a range fold of 0 dies on
	// the first sweep that sees it move [C i33 1.4]). Without it a DL of 0
	// means no limit (hand-built params).
	ExactDL bool
}

// LaunchHeight raises the shooter position to the launch point [H: stand-in
// for the weapon socket the original spawns at (h2); it is not THROWI ZE,
// which only feeds the loader's look-ahead pair (i33 1.5)].
const LaunchHeight float32 = 20

// LaunchPoint is the launch point of a shot from a shooter at from (raised by
// LaunchHeight); solve and launch from this point. ZE is not used (i33 1).
func LaunchPoint(_ resources.ProjectileParams, from [3]float32) [3]float32 {
	from[2] += LaunchHeight
	return from
}

// NewProjectile creates a projectile at from with a solved launch velocity.
func NewProjectile(fam string, p resources.ProjectileParams, from [3]float32, l Launch) *Projectile {
	return &Projectile{Family: fam, Params: p, Pos: from, Velocity: l.Velocity, Launch: [3]float32{from[0], from[1], 0}}
}

// Swept is the removal test of the per-frame projectile sweep 0x4913C0, run
// before the step: the planar distance from the launch point beyond DL (world
// units; the launch z is stored as 0 and the current z is forced to 0), or the
// lifetime TL (ms) passed. DL or TL of 0 is treated as no limit [H: guards
// hand-built params; every shipped family sets both].
func (pr *Projectile) Swept() bool {
	if pr.Params.DL > 0 || pr.ExactDL {
		dx := float64(pr.Pos[0] - pr.Launch[0])
		dy := float64(pr.Pos[1] - pr.Launch[1])
		if float32(math.Hypot(dx, dy)) > float32(pr.Params.DL) {
			return true
		}
	}
	return pr.Params.TL > 0 && pr.AgeMs > int32(pr.Params.TL)
}

// Step advances the projectile by dtMs with constant gravity GL·9.81 and no
// drag [C: 0x6A8060 integrates v += F·dt, pos += ½(v_old+v_new)·dt in
// substeps, which is exact for constant acceleration, so positions at tick
// boundaries lie on the solver's parabola; types 2..5 and 0x12 have no drag]. ground returns the ground height at (x, y); the
// projectile lands when it reaches it. It returns the segment travelled.
func (pr *Projectile) Step(dtMs int32, ground func(x, y float32) (float32, bool)) (from, to [3]float32) {
	from = pr.Pos
	if pr.Landed {
		return from, from
	}
	if pr.Swept() {
		pr.Removed, pr.Landed = true, true
		return from, from
	}
	if pr.ExactDL && dtMs > ExactSweepMs {
		return pr.stepSwept(from, dtMs, ground)
	}
	pr.stepMicro(dtMs * 1000)
	pr.AgeMs += dtMs
	if ground != nil {
		if gz, ok := ground(pr.Pos[0], pr.Pos[1]); ok && pr.Pos[2] <= gz {
			pr.Pos[2] = gz
			pr.Landed = true
		}
	}
	return from, pr.Pos
}

// ExactSweepMs is the sweep period of an ExactDL projectile inside a longer
// step [H: one original frame (the 2 ms limiter period); the sweep 0x4913C0
// runs once per rendered frame, so a DL-limited arrow flies the same distance
// whatever the tick length].
const ExactSweepMs = 2

// stepSwept advances an ExactDL projectile in ExactSweepMs pieces with the
// sweep before each; a removal mid-step keeps Removed set and returns the
// segment flown before it.
func (pr *Projectile) stepSwept(from [3]float32, dtMs int32, ground func(x, y float32) (float32, bool)) ([3]float32, [3]float32) {
	for left := dtMs; left > 0; {
		if pr.Swept() {
			pr.Removed, pr.Landed = true, true
			return from, pr.Pos
		}
		c := min(left, int32(ExactSweepMs))
		left -= c
		pr.stepMicro(c * 1000)
		pr.AgeMs += c
		if ground != nil {
			if gz, ok := ground(pr.Pos[0], pr.Pos[1]); ok && pr.Pos[2] <= gz {
				pr.Pos[2] = gz
				pr.Landed = true
				return from, pr.Pos
			}
		}
	}
	return from, pr.Pos
}

// stepMicro advances position and velocity by us microseconds.
func (pr *Projectile) stepMicro(us int32) {
	dt := float32(us) / 1e6
	g := pr.Params.GL * Gravity
	for k := 0; k < 2; k++ {
		pr.Pos[k] += pr.Velocity[k] * dt * UnitsPerMetre
	}
	pr.Pos[2] += (pr.Velocity[2]*dt - g*dt*dt/2) * UnitsPerMetre
	pr.Velocity[2] -= g * dt
}
