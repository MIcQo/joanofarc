package physics

// Ground behaviour of characters [C: 0x6A45A0, 0x6ADFD0; Ghidra h2 Q2.22].
// The terrain normal is forced to (0,0,1) whenever nz > 0, so there is no
// slope limit, no slope slowdown and no step-up limit.

const (
	// GroundEpsilon is the on-ground tolerance in metres (0x9DD760 = 0.0015).
	GroundEpsilon = 0.0015
	// GravityAccel is the per-substep vertical acceleration base (0x9DD75C).
	GravityAccel = -9.81
	// DefaultGravityLevel is the integer gravity level from animscr.res when
	// GravityLevel is omitted: 0x419320 defaults +0x48 to 3.0f and 0x504010
	// stores __ftol(animscr+0x48) into unit+0x243 [C].
	DefaultGravityLevel float32 = 3
	// AirDrag is the per-substep linear velocity damping coefficient in
	// 0x6A45A0 (-0x158(%ebp) = 0x3E99999A = 0.3f) [C].
	AirDrag float32 = 0.3
)

// GroundSnap applies the vertical ground rule for a body at height z (m) with
// ground height gh (m): below ground it hard-snaps up with vz = 0; within
// GroundEpsilon above it is on the ground; otherwise airborne.
func GroundSnap(z, vz, gh float32) (nz, nvz float32, onGround bool) {
	switch {
	case gh > z:
		return gh, 0, true
	case z <= gh+GroundEpsilon:
		return z, vz, true
	}
	return z, vz, false
}

// GravityForce is the per-substep vertical force, always applied: -9.81 ×
// the world gravity level (unit+0x243 via 0x505CC0).
func GravityForce(gLevel float32) float32 { return GravityAccel * gLevel }

// Body is a character's vertical state in metres.
type Body struct {
	Z, VZ    float32
	OnGround bool
}

// Step advances the vertical state by dt seconds over ground height gh. The
// integration is exact for constant gravity (z += vz*dt + g*dt^2/2), like the
// original's substep integrator [C 0x6A8060], so a fall covers the same
// height in the same time at any frame length.
func (b *Body) Step(gh, gLevel, dt float32) { b.StepAccel(gh, gLevel, dt, 0) }

// StepAccel is Step with an extra constant vertical acceleration (m/s^2) over
// the step, the launch force slot of a jump (force / mass) [C 0x6A45A0]. A
// caller splits a frame at the slot edges so the result does not depend on the
// frame length.
func (b *Body) StepAccel(gh, gLevel, dt, extra float32) {
	g := GravityForce(gLevel) + extra
	b.Z += float32(b.VZ*dt) + g*dt*dt/2
	b.VZ += float32(g * dt)
	b.Z, b.VZ, b.OnGround = GroundSnap(b.Z, b.VZ, gh)
}

// StepJump advances the vertical state by dtMs whole milliseconds using the
// exact 1 ms substep loop of 0x6A45A0 (dis 0x6A5AE7..0x6A5FF7): gravity
// (-9.81 * gLevel), launch force acceleration extra (F/mass), and air drag
// (-0.3 * vz), with trapezoidal position integration and GroundSnap per substep.
// Because it always integrates in 1 ms substeps, the jump arc is independent of
// frame length [C 0x6A45A0].
func (b *Body) StepJump(gh, gLevel, extra float32, dtMs int) {
	const dt float32 = 0.001
	grav := GravityForce(gLevel)
	for i := 0; i < dtMs; i++ {
		a := extra + grav - float32(AirDrag*b.VZ)
		nvz := b.VZ + float32(a*dt)
		b.Z += float32(0.5 * (b.VZ + nvz) * dt)
		b.VZ = nvz
		b.Z, b.VZ, b.OnGround = GroundSnap(b.Z, b.VZ, gh)
	}
}

// KnockSlot is the knock-back slot [C: 0x6B12A0]: a target horizontal velocity
// (m/s, not an impulse) held for Duration ms; it overrides the walk servo and
// is not gated on the ground normal. Vertical motion is unaffected.
// TODO(ghidra h2 Q2.22): the hidden servo scale argument is unresolved; the
// servo is modelled as reaching the target velocity within one step.
type KnockSlot struct {
	Vel         [2]float32
	RemainingMs float32
}

// NewKnockSlot starts a knock-back of target velocity vel for durMs.
func NewKnockSlot(vel [2]float32, durMs float32) KnockSlot {
	return KnockSlot{Vel: vel, RemainingMs: durMs}
}

// Active reports whether the slot still applies.
func (k *KnockSlot) Active() bool { return k.RemainingMs > 0 }

// Step returns the horizontal velocity override for this substep (cur when
// inactive) and consumes dtMs.
func (k *KnockSlot) Step(cur [2]float32, dtMs float32) [2]float32 {
	if !k.Active() {
		return cur
	}
	k.RemainingMs -= dtMs
	return k.Vel
}
