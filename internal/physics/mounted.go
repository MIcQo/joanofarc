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
