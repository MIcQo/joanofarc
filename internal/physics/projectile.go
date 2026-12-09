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

// ElevationFloor is the per-family minimum normalised vertical launch
// component used beyond 800 units [S: 0.25 for the siege and explosive
// families, 0 for arrows; the caller passes it to the solver].
var ElevationFloor = map[string]float32{
	"ARW": 0, "PROJ": 0.25, "EXPL": 0.25, "STM": 0.25, "STC": 0.25, "CAN": 0.25,
}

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

// SolveStraight launches a gravity-free projectile (arrows: GL = 0, AV = 0)
// along the straight line to the target [H: speed = FC read as m/s; the
// original's arrow path was not decoded].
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

// Solve picks SolveLaunch or SolveStraight for family fam.
func Solve(fam string, p resources.ProjectileParams, from, to [3]float32) Launch {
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
}

// LaunchPoint raises a shooter position by the family's ZE launch-height
// offset (20 for every family); solve and launch from this point.
func LaunchPoint(p resources.ProjectileParams, from [3]float32) [3]float32 {
	from[2] += p.ZE
	return from
}

// NewProjectile creates a projectile at from with a solved launch velocity.
func NewProjectile(fam string, p resources.ProjectileParams, from [3]float32, l Launch) *Projectile {
	return &Projectile{Family: fam, Params: p, Pos: from, Velocity: l.Velocity}
}

// Step advances the projectile by dtMs with constant gravity GL·9.81 and no
// drag [S: the per-tick integrator (~0x553AA0) was not read line by line; the
// step is exact for constant acceleration, so positions at tick boundaries lie
// on the solver's parabola]. ground returns the ground height at (x, y); the
// projectile lands when it reaches it. It returns the segment travelled.
func (pr *Projectile) Step(dtMs int32, ground func(x, y float32) (float32, bool)) (from, to [3]float32) {
	from = pr.Pos
	if pr.Landed {
		return from, from
	}
	pr.stepMicro(dtMs * 1000)
	pr.AgeMs += dtMs
	if ground != nil {
		if gz, ok := ground(pr.Pos[0], pr.Pos[1]); ok && pr.Pos[2] <= gz {
			pr.Pos[2] = gz
			pr.Landed = true
		}
	}
	if pr.Params.TL > 0 && pr.AgeMs >= int32(pr.Params.TL) {
		pr.Landed = true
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
