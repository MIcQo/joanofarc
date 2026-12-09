package input

import "math"

// J (joypad) stick mapping [C: docs/ghidra/i1-hero-states.md sec 5; 0x433AF0
// angle, 0x433930 class, 0x597F70/0x598040 digital code, 0x597C80 hat, the
// tap recogniser in 0x432D30]. Pure functions over calibrated integer axes;
// no device backend is needed.

// PadAxis is a calibrated axis range (0x597E00); centre = (Min+Max)/2.
type PadAxis struct{ Min, Max int }

func (a PadAxis) centre() int { return (a.Min + a.Max) / 2 }

// StickAngle is 0x433AF0: degrees in [0,360) with 90 = up (forward), 0 =
// right, 180 = left, 270 = down; -1 when centred exactly. Note y grows
// downward on the device, so up is dy < 0.
func StickAngle(x, y int, ax, ay PadAxis) float32 {
	dx, dy := x-ax.centre(), y-ay.centre()
	switch {
	case dx == 0 && dy < 0:
		return 90
	case dx == 0 && dy > 0:
		return 270
	case dx == 0 && dy == 0:
		return -1
	}
	a := math.Atan2(float64(-dy), float64(dx)) * 180 / math.Pi
	if a < 0 {
		a += 360
	}
	return float32(a)
}

// StickClass is 0x433930: m = max(|dx|*16/rangeX, |dy|*16/rangeY) in integer
// math; 0 if m < 2 (dead zone), 1 if m == 2, 2 if m is 3 or 4, 3 if m >= 5.
// Class 1/2 walk, class 3 runs, class 0 stops.
func StickClass(x, y int, ax, ay PadAxis) int {
	m := 0
	if r := ax.Max - ax.Min; r > 0 {
		m = max(m, abs(x-ax.centre())*16/r)
	}
	if r := ay.Max - ay.Min; r > 0 {
		m = max(m, abs(y-ay.centre())*16/r)
	}
	switch {
	case m < 2:
		return 0
	case m == 2:
		return 1
	case m <= 4:
		return 2
	}
	return 3
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// PadDeadzonePct is the digital dead zone of 0x597F70: 13% of the half range.
const PadDeadzonePct = 13

// DigitalAxis is 0x597F70: -1 below centre+lo, +1 above centre+hi, else 0,
// with lo = (Min-c)*13/100 and hi = (Max-c)*13/100 (64-bit, truncating).
func DigitalAxis(raw int, a PadAxis) int {
	c := a.centre()
	lo := int(int64(a.Min-c) * PadDeadzonePct / 100)
	hi := int(int64(a.Max-c) * PadDeadzonePct / 100)
	switch {
	case raw < c+lo:
		return -1
	case raw > c+hi:
		return 1
	}
	return 0
}

// PadHatAxis is the fixed range of the hat's emulated axes 4/5.
var PadHatAxis = PadAxis{-127, 127}

// HatAsStick converts a POV hat value (hundredths of a degree, -1 centred) to
// the emulated axes 4/5 in -127..127 (0x597C80): 45/90/135 deg -> X +127;
// 225/270/315 -> X -127; 315/0/45 -> Y -127; 135/180/225 -> Y +127.
func HatAsStick(hat int) (x, y int) {
	if hat < 0 {
		return 0, 0
	}
	switch hat {
	case 4500, 9000, 13500:
		x = 127
	case 22500, 27000, 31500:
		x = -127
	}
	switch hat {
	case 31500, 0, 4500:
		y = -127
	case 13500, 18000, 22500:
		y = 127
	}
	return x, y
}

// DigitalCode is the 8-way gait/direction code of 0x598040 for digital
// directions (dx, dy in -1/0/1; y = +1 is back): (-1,-1) 0x0A, (-1,+1) 0x0C,
// (-1,0) 0x1C, (+1,-1) 0x0B, (+1,+1) 0x0D, (+1,0) 0x22, (0,-1) 0x25,
// (0,+1) 0x14, (0,0) 0.
func DigitalCode(dx, dy int) int {
	switch [2]int{dx, dy} {
	case [2]int{-1, -1}:
		return 0x0A
	case [2]int{-1, 1}:
		return 0x0C
	case [2]int{-1, 0}:
		return 0x1C
	case [2]int{1, -1}:
		return 0x0B
	case [2]int{1, 1}:
		return 0x0D
	case [2]int{1, 0}:
		return 0x22
	case [2]int{0, -1}:
		return 0x25
	case [2]int{0, 1}:
		return 0x14
	}
	return 0
}

// PadDigitalCode is 0x598040: the digital direction of the stick, falling back
// to the hat (axes 4/5, itself a +-127 stick) when the stick is inside its
// dead zone on both axes.
func PadDigitalCode(x, y int, ax, ay PadAxis, hat int) int {
	dx, dy := DigitalAxis(x, ax), DigitalAxis(y, ay)
	if dx == 0 && dy == 0 {
		hx, hy := HatAsStick(hat)
		dx, dy = DigitalAxis(hx, PadHatAxis), DigitalAxis(hy, PadHatAxis)
	}
	return DigitalCode(dx, dy)
}

// Flick codes recognised by 0x432D30 (the double-tap dodge/dash).
const (
	FlickNone  = 0
	FlickFwd   = 4 // up, class 3, no button needed: dash/charge
	FlickBack  = 5 // down, class 3 + button A: JUMP_B 0x15
	FlickLeft  = 6 // left, class 3 + button A: JUMP_L 0x17
	FlickRight = 7 // right, class 3 + button A: JUMP_R 0x16
)

// FlickDoubleMs is the window of the second tap (now - ctl+0x86 < 300).
const FlickDoubleMs = 300

// FlickCode classifies one stick sample: 85..95 deg class 3 -> 4; 265..275,
// 175..185 and (<= 5 or >= 355) class 3 with button A held -> 5/6/7.
func FlickCode(angle float32, class int, buttonA bool) int {
	if class != 3 {
		return FlickNone
	}
	switch {
	case angle >= 85 && angle <= 95:
		return FlickFwd
	case angle >= 265 && angle <= 275 && buttonA:
		return FlickBack
	case angle >= 175 && angle <= 185 && buttonA:
		return FlickLeft
	case (angle >= 0 && angle <= 5 || angle >= 355) && buttonA:
		return FlickRight
	}
	return FlickNone
}

// FlickDetector is the double-flick recogniser state (ctl+0x82 pending code,
// +0x86 stamp, +0x8A "stick returned to class < 2" flag).
type FlickDetector struct {
	pending  int
	stamp    int
	returned bool
}

// Update feeds one frame (nowMs monotonic ms). It returns the flick code and
// whether this frame completed a double flick: the same code seen again within
// FlickDoubleMs after the stick returned to class < 2 in between. A held
// flick does not re-arm; an expired or different code starts a new first tap.
func (d *FlickDetector) Update(nowMs int, angle float32, class int, buttonA bool) (code int, double bool) {
	if class < 2 && d.pending != 0 {
		d.returned = true
	}
	code = FlickCode(angle, class, buttonA)
	if code == FlickNone {
		return FlickNone, false
	}
	if d.pending == code && d.returned && nowMs-d.stamp < FlickDoubleMs {
		d.pending, d.returned = 0, false
		return code, true
	}
	if d.pending != code || d.returned {
		d.pending, d.stamp, d.returned = code, nowMs, false
	}
	return code, false
}
