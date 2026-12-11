package physics

// Ground behaviour of characters [C: 0x6A45A0, 0x6ADFD0; Ghidra h2 Q2.22].
// The terrain normal is forced to (0,0,1) whenever nz > 0, so there is no
// slope limit, no slope slowdown and no step-up limit.

const (
	// GroundEpsilon is the on-ground tolerance in metres (0x9DD760 = 0.0015).
	GroundEpsilon = 0.0015
	// GravityAccel is the per-substep vertical acceleration base (0x9DD75C).
	GravityAccel = -9.81
	// GroundNormalZ is the forced terrain normal z.
	GroundNormalZ = 1
)

// GroundNormal returns the normal a body sees: up whenever the computed normal
// points up (nz > 0), otherwise the computed one.
func GroundNormal(n [3]float32) [3]float32 {
	if n[2] > 0 {
		return [3]float32{0, 0, GroundNormalZ}
	}
	return n
}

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
	b.Z += b.VZ*dt + g*dt*dt/2
	b.VZ += g * dt
	b.Z, b.VZ, b.OnGround = GroundSnap(b.Z, b.VZ, gh)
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
