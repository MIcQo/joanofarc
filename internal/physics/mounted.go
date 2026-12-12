package physics

import "math"

// Mounted horse movement and the hero jump phase [C: docs/ghidra/i1-hero-states.md
// sec 2.3 and 3, 0x6B1D80, 0x466D50, 0x470430, 0x501190]. Pure steps; the
// engine has no mounted hero yet, so nothing wires them.

// Horse walk/gallop parameters passed to 0x6B1D80(forward, cap m/s, accel).
const (
	HorseWalkCap     float32 = 5.0  // 0x40A00000
	HorseWalkAccel   float32 = 40.0 // 0x42200000
	HorseGallopCap   float32 = 10.0 // 0x41200000
	HorseGallopAccel float32 = 55.0 // 0x425C0000
	// HorseGallopAfterMs: a held move switches to gallop once held this long
	// (hero+0x1F1 stamp, cleared by every stop).
	HorseGallopAfterMs = 1000
)

// HorseMove tracks how long the mounted move has been held.
type HorseMove struct{ HeldMs int }

// Step advances one frame. moving is the move intent (walk key held);
// dtMs the frame time. It returns the (cap, accel) to hand to the walk servo;
// ok is false when not moving (the stop path 0x4533E0 applies and the stamp
// is cleared). Gallop needs the move held for HorseGallopAfterMs: the
// original compares elapsed time since the first call, so the frame that
// crosses 1000 ms is already gallop.
func (h *HorseMove) Step(moving bool, dtMs int) (capMS, accel float32, ok bool) {
	if !moving {
		h.HeldMs = 0
		return 0, 0, false
	}
	if h.HeldMs > 0 {
		h.HeldMs += dtMs
	} else {
		h.HeldMs = 1 // first call stamps "now"; elapsed is measured from it
	}
	if h.HeldMs-1 >= HorseGallopAfterMs {
		return HorseGallopCap, HorseGallopAccel, true
	}
	return HorseWalkCap, HorseWalkAccel, true
}

// Air is hero/unit +0x213, the action-table state column 0: 0 on the ground,
// 1 exactly while in a jump.
type Air int16

const (
	AirGround Air = 0
	AirJump   Air = 1
)

// Action ids that write +0x213 in 0x501190.
const (
	actionDown = 0x18 // landing
	actionUp   = 0x1A // jump start
)

// OnRequest applies the 0x501190 writes for a requested action: UP with
// +0x213 == 0 sets 1; DOWN with +0x213 in {0,1} sets 0; every hit, knock or
// die request (0x23-0x2A, 0x3D, 0x40-0x42, 0x4A-0x4D) resets to 0.
func (a *Air) OnRequest(action int) {
	switch {
	case action == actionUp && *a == AirGround:
		*a = AirJump
	case action == actionDown && (*a == AirGround || *a == AirJump):
		*a = AirGround
	case action >= 0x23 && action <= 0x2A, action == 0x3D, action >= 0x40 && action <= 0x42, action >= 0x4A && action <= 0x4D:
		*a = AirGround
	}
}

// InJump reports +0x213 == 1: the hero cannot start moves, attacks, dodges,
// interact, mount or climb, and mouse look is off.
func (a Air) InJump() bool { return a == AirJump }

// AirSteerMaxDeg is _DAT_009CFC04: the heading change per steer call.
const AirSteerMaxDeg float32 = 30

// AirSteer moves the heading toward target by at most AirSteerMaxDeg
// (shorter way round), as 0x4352F0/0x43DAB0 do in the air. It only steers
// while descending (vz <= 0) and only once per jump: steered is the
// per-controller handshake and is set on the call that steered.
func AirSteer(heading, target, vz float32, steered *bool) float32 {
	if vz > 0 || *steered {
		return heading
	}
	*steered = true
	d := float32(math.Mod(float64(target-heading)+540, 360) - 180)
	if d > AirSteerMaxDeg {
		d = AirSteerMaxDeg
	} else if d < -AirSteerMaxDeg {
		d = -AirSteerMaxDeg
	}
	return float32(math.Mod(float64(heading+d)+360, 360))
}

// Horse servo constants [C: 0x6A45A0, 0x6AA9E0, i34 2.1].
const (
	servoGravity     float32 = 9.81
	servoMinNormalZ  float32 = 0.9    // the walk slot only pushes on ground with n.z > 0.9
	servoMovingEps   float32 = 1.5e-4 // 0x9D748C: "moving" for the friction choice
	servoMuMoving    float32 = 0.9
	servoMuResting   float32 = 1.0
	servoFrictionCap float32 = 1.0
)

// HorseServo is one physics substep of a ridden horse's capped walk slot
// (anim+0x2A2 != 0) plus the common integration of 0x6A45A0 [C: i34 2.1]:
// vel is the body velocity (m/s), dir the walk-slot direction (x, y), capMS
// and accel the 0x6B1D80 arguments (HorseMove.Step), dtS the substep in
// seconds and n the ground normal (unit length, on the ground, surface kind
// 1/2 with friction, gravity level 1). While the speed |vel| is below the cap
// the velocity is re-aimed along dir (keeping its magnitude and its own z
// slope) and accelerated by accel along dir; at or above the cap there is no
// push. Gravity minus its ground component and the friction
// d = min(0.5 * mu * |n.z * 9.81| * dt, 1) (mu 0.9 while moving, else 1.0)
// give vel' = ((1-d) vel + A) / (1+d). It returns vel' and the displacement
// (vel + vel')/2 * dt in metres. On flat ground the speed settles at
// accel / (0.9 * 9.81): 4.53 m/s walking, 6.23 m/s galloping [S: i34 2.1].
// There is no servo push when n.z <= 0.9 (the slot does nothing on steep
// ground); the friction and gravity still apply.
func HorseServo(vel [3]float32, dir [2]float32, capMS, accel, dtS float32, n [3]float32) (newVel, disp [3]float32) {
	var acc [3]float32
	if n[2] > servoMinNormalZ {
		s := norm3(vel)
		d := [3]float32{dir[0], dir[1], 0}
		if l := norm3(d); l > 0 {
			d[0], d[1] = d[0]/l, d[1]/l
		}
		if s > 0 {
			d[2] = vel[2] / s
		}
		if l := norm3(d); l > 0 {
			d = [3]float32{d[0] / l, d[1] / l, d[2] / l}
		}
		if capMS-s > 0 {
			vel = [3]float32{d[0] * s, d[1] * s, d[2] * s}
			acc = [3]float32{d[0] * accel, d[1] * accel, d[2] * accel}
		}
	}
	acc[2] -= servoGravity
	mu := servoMuResting
	// [C: 0x6A45A0 decompile l.1001-1011, 0x427D60] "any component exceeds 1.5e-4" is read as an absolute value.
	if abs32(vel[0]) > servoMovingEps || abs32(vel[1]) > servoMovingEps || abs32(vel[2]) > servoMovingEps {
		mu = servoMuMoving
	}
	fr := min(0.5*mu*abs32(n[2]*servoGravity)*dtS, servoFrictionCap)
	gn := -servoGravity * n[2] // g . n with g = (0, 0, -9.81)
	for i := range 3 {
		a := acc[i]*dtS - n[i]*gn*dtS
		newVel[i] = ((1-fr)*vel[i] + a) / (1 + fr)
		disp[i] = (vel[i] + newVel[i]) * 0.5 * dtS
	}
	return newVel, disp
}

func norm3(v [3]float32) float32 {
	return float32(math.Sqrt(float64(v[0])*float64(v[0]) + float64(v[1])*float64(v[1]) + float64(v[2])*float64(v[2])))
}

func abs32(f float32) float32 { return float32(math.Abs(float64(f))) }

// Mount actions and the stop-skid results of 0x4533E0 [C: i34 2.2].
const (
	mountActBack    = 0x10
	mountActWalk    = 0x0A
	mountActRun     = 0x0B
	mountActGallop  = 0x09
	heroActStopWalk = 0x43
	horseActStand   = 0x01
	heroActSkidA    = 0x47
	horseActSkidA   = 0x3F
	heroActSkidB    = 0x48
	horseActSkidB   = 0x3E
)

// HorseStopResult is what the stop skid asks for.
type HorseStopResult struct {
	HeroAction, HorseAction int
	// ClearVelocity: the horse body velocity is zeroed and the walk slot
	// ends (remaining = -1): the instant stop of walk / back.
	ClearVelocity bool
}

// HorseStop is the stop skid 0x4533E0 for a hero whose mount runs
// mountAction. r = rand01() is drawn first, whatever the action (the RNG
// advances on every call with a valid mount); ok is false for actions other
// than gallop 9, run 0x0B, walk 0x0A and back 0x10 (nothing happens). Walk and
// back stop at once (hero 0x43, horse 1, velocity cleared); run and gallop
// skid: stopCC (STOP_CC, 0.3) < r gives hero 0x47 + horse 0x3F, else 0x48 +
// 0x3E, and the horse keeps its velocity and coasts on friction (HorseServo
// without a slot). The caller also clears the gallop stamp (HorseMove) and
// sets +0x356 on both units [C].
func HorseStop(mountAction int, stopCC float32, rand01 func() float32) (HorseStopResult, bool) {
	r := rand01()
	switch mountAction {
	case mountActWalk, mountActBack:
		return HorseStopResult{HeroAction: heroActStopWalk, HorseAction: horseActStand, ClearVelocity: true}, true
	case mountActRun, mountActGallop:
		if stopCC < r {
			return HorseStopResult{HeroAction: heroActSkidA, HorseAction: horseActSkidA}, true
		}
		return HorseStopResult{HeroAction: heroActSkidB, HorseAction: horseActSkidB}, true
	}
	return HorseStopResult{}, false
}

// riderActionFree reports a rider action outside 0x4F..0x52, the actions in
// which neither heading link runs [C: 0x4FF870, 0x5174E0].
func riderActionFree(action int) bool { return action < 0x4F || action > 0x52 }

// SetRiderHeading is the body-heading setter 0x4FF870 for a mounted unit
// [C: i40 3.2]: unless the rider's action is 0x4F..0x52 the mount's body is
// rotated first and a refused rotation refuses the rider's too; then the
// rider's own body. rotateMount / rotateSelf rotate a physics body to deg and
// report success. It returns whether the rider's heading changed.
func SetRiderHeading(deg float32, riderAction int, rotateMount, rotateSelf func(deg float32) bool) bool {
	if riderActionFree(riderAction) && rotateMount != nil && !rotateMount(deg) {
		return false
	}
	return rotateSelf == nil || rotateSelf(deg)
}

// FollowRider is the per-tick link 0x5174E0 of a ridden horse [C: i40 3.2]:
// the horse has no turner of its own. Its body is set to the rider's body
// heading (setHorse reports whether the body could rotate); when it could
// not, the shared heading is the horse's own and the rider snaps back to it
// (reverted: the caller sets the rider's body and desired heading to shared).
// The horse's body and desired heading become shared. ok is false when the
// link does not run (rider action 0x4F..0x52): nothing changes.
func FollowRider(riderBody, horseBody float32, riderAction int, setHorse func(deg float32) bool) (shared float32, reverted, ok bool) {
	if !riderActionFree(riderAction) {
		return horseBody, false, false
	}
	if setHorse == nil || setHorse(riderBody) {
		return riderBody, false, true
	}
	return horseBody, true, true
}

// Mount gate kinds (+0x118) of 0x42A4D0.
const (
	mountKindHorse    = 2
	mountKindElephant = 3
)

// MountAllowed is the mount gate 0x42A4D0 called by 0x4FC220 [C: i42 2]:
// the argument is the Special kind (+0x118) of the unit to be mounted (0x4FC220
// passes the type of its param_2 unit, the mount: 2 HORSE, 3 ELEPHANT), the
// fields are on the gate's own record (the rider side): hidden (0x42D0E0)
// never mounts, kind 2 needs +0x173 (horseSet) non-zero, kind 3 needs +0x17B
// (elephantSet); every other kind is refused [S: the fields are per-kind
// rider animation sets; i42 calls the argument the rider class].
func MountAllowed(hidden bool, mountKind int, horseSet, elephantSet int32) bool {
	if hidden {
		return false
	}
	switch mountKind {
	case mountKindHorse:
		return horseSet != 0
	case mountKindElephant:
		return elephantSet != 0
	}
	return false
}
