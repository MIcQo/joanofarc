package input

import "math"

// Mounted FPS controller pieces: the mounted branch of the FPS controller
// 0x430480 (taken while ctl+0xC4 != 0), its mouse look 0x43F000, the steering
// 0x43DAB0 for scheme 3 and the horse-locked camera of 0x4384E0. CONFIG +0x74
// (riding mode, DAT_00A5802C) and +0x76 (riding camera angle, DAT_00A5802E)
// are read only by these functions, all of them in scheme 3.

// RideTurnAngDeg is TURN_ANG (DAT_00A33740, CHARMOVE 6.0): the most the
// mounted steering 0x43DAB0 moves the desired heading per call.
const RideTurnAngDeg float32 = 6

// RideLockHalfDeg is _DAT_009CFC54 = 15.0 (with 0x9CFC74 = 345.0): the
// horse-locked turn on a standing horse stays within 15 degrees of the
// heading stored at the last ride issue (ctl+0xC9) [C 0x43DAB0, i64 B1].
const RideLockHalfDeg float32 = 15

// MountedKeys is one call of 0x430480's mounted branch: the key angle a
// (0x431570 table or the horse-locked rebuild, -1 none), the move code g
// (0x431680), whether any movement key is held (local_58 = 3, the moving
// argument of 0x43DAB0) and the walk key (id 10, 0x43D7A0's second argument;
// for K / J the centre-camera key, MountedKJKeys).
type MountedKeys struct {
	Angle  float32
	Code   int
	Moving bool
	Walk   bool
}

// MoveCode is 0x431680(p1, p2, p3, p4): the strafe-task code of the four
// direction keys (p3 and p4 together cancel). 0x430480 passes (fwd, back,
// left, right) on foot and with the free riding camera, and (fwd, back,
// right, left) with the horse-locked camera.
func MoveCode(p1, p2, p3, p4 bool) int {
	if p3 && p4 {
		p3, p4 = false, false
	}
	switch {
	case p3 && p1:
		return 0x0A
	case p4 && p1:
		return 0x0B
	case p1:
		return 0x25
	case p3 && p2:
		return 0x0C
	case p4 && p2:
		return 0x0D
	case p3:
		return 0x1C
	case p4:
		return 0x22
	case p2:
		return 0x14
	}
	return 0
}

// MountedFPSKeys is the mounted branch of 0x430480 (dis 0x430B28..0x430C0A).
// lock is CONFIG +0x74 != 0 (0x430B4B tests the byte against zero). With the
// free camera the key angle is the 0x431570 table (forward 90, back 270,
// left 180, right 360); with the horse-locked camera it is rebuilt: D -> 0,
// A -> 180, else the sign of the mouse x (> 0 -> 0, < 0 -> 180), else W ->
// 270, S -> 90, else -1, and the move code takes left and right swapped.
// mouseDX is the poll's mouse x motion (the original reads the last event's
// dx, DAT_00A516DC; the platform reports one total per poll).
func MountedFPSKeys(f *Frame, lock bool, mouseDX float32) MountedKeys {
	fwd, back := f.IsDown(ActMoveForward), f.IsDown(ActMoveBack)
	left, right := f.IsDown(ActStrafeLeft), f.IsDown(ActStrafeRight)
	k := MountedKeys{Moving: fwd || back || left || right, Walk: f.IsDown(ActWalk)}
	if !lock {
		k.Angle = ScreenAngle(fwd, back, left, right)
		k.Code = MoveCode(fwd, back, left, right)
		return k
	}
	switch {
	case right:
		k.Angle = 0
	case left:
		k.Angle = 180
	case mouseDX > 0:
		k.Angle = 0
	case mouseDX < 0:
		k.Angle = 180
	case fwd:
		k.Angle = 270
	case back:
		k.Angle = 90
	default:
		k.Angle = -1
	}
	k.Code = MoveCode(fwd, back, right, left)
	return k
}

// RideMove is the scheme 3 issue of 0x43D7A0(g, walk) for a mounted hero (the
// task 0x4350F0 is H_RUN 0x46 for K and FPS): forward +1 runs (0x466D50,
// gallop after 1000 ms); the back codes 0x14 / 0x0C / 0x0D give -1 (H_BACK,
// 0x470430(0)); with the walk key held the other codes give +1 at the walk
// cap (0x470430(1), walkCap) and the pure strafe codes 0x1C / 0x22 issue
// nothing (0, the stop test). Code 0 is 0 (the stop 0x4533E0).
func RideMove(g int, walk bool) (fwd int, walkCap bool) {
	if g == 0 {
		return 0, false
	}
	back := g == 0x14 || g == 0x0C || g == 0x0D
	switch {
	case !walk && !back:
		return 1, false
	case g == 0x1C || g == 0x22:
		return 0, false
	case back:
		return -1, false
	}
	return 1, true
}

// frac360 is the angle helpers 0x5773E0 / 0x5775B0 / 0x577450 on a degree
// difference: frac(d/360)*360 in [0, 360).
func frac360(d float32) float32 {
	r := float32(math.Mod(float64(d), 360))
	if r < 0 {
		r += 360
	}
	return r
}

// rideTurnToward moves heading h (degrees) toward target t by at most
// RideTurnAngDeg, the shorter way: d = frac((h-t)/360)*360; d < 180 turns
// down by min(d, TURN_ANG), else up by min(360-d, TURN_ANG) [C 0x43DAB0, i64
// B1].
func rideTurnToward(h, t float32) float32 {
	d := frac360(h - t)
	if d <= 0 || d >= 360 {
		return h
	}
	if d < 180 {
		return h - min(d, RideTurnAngDeg)
	}
	return h + min(360-d, RideTurnAngDeg)
}

// RideSteer is the input to one scheme 3 call of 0x43DAB0.
type RideSteer struct {
	Heading   float32 // hero body heading +0x1A, degrees
	CamHDir   float32 // current camera slot yaw, degrees
	Angle     float32 // key angle a (-1 none)
	Moving    bool    // a movement key is held (0x43DAB0 param_2 != 0)
	HorseIdle bool    // the mount's action is 1, 2 or 3 (idle)
	LockEq1   bool    // CONFIG +0x74 == 1 (0x43DBF5)
	LockNZ    bool    // CONFIG +0x74 != 0 (0x43E46D tests it against zero)
	C9        float32 // ctl+0xC9: the heading stored at the last ride issue
}

// SteerFPS is one scheme 3 call of 0x43DAB0 (the caller has already left
// out a mount in the stop clips 0x3E / 0x3F and a rider in 0x4F..0x52). It
// returns the new desired heading and whether the call wrote it, and the
// camera yaw term in degrees of the moving branch (applied only when the
// desired heading changed, 0x43EF30; the caller compares).
//
//   - Standing horse (action 1/2/3): only the horse-locked turn (LockEq1, no
//     movement key, a != -1): T = 0x42FE30(camera, a), the heading moves by
//     at most TURN_ANG toward T and is kept within 15 degrees of C9.
//   - Moving horse, a movement key held, a != -1: a == 270 returns; with the
//     free camera (!LockNZ) a is taken mod 360 and T = H + a - 90 (a <= 180)
//     or H + a - 270; with the lock T = 0x42FE30(camera, a). The heading
//     moves by at most TURN_ANG toward T. The camera term is (a - 90) or
//     (a - 270) for a > 180, clamped to +-TURN_ANG*pi/180 and added to the
//     camera yaw in radians (so +-TURN_ANG degrees for every key angle the
//     controller produces).
func SteerFPS(s RideSteer) (desired float32, wrote bool, camDeg float32) {
	h, a := s.Heading, s.Angle
	if s.HorseIdle {
		if !s.LockEq1 || s.Moving || a == -1 {
			return h, false, 0
		}
		n := rideTurnToward(h, CamHeadingFor(s.CamHDir, a))
		d2 := frac360(s.C9 - n)
		switch {
		case d2 > RideLockHalfDeg && d2 < 180:
			n = s.C9 - RideLockHalfDeg
		case d2 > 180 && d2 < 360-RideLockHalfDeg:
			n = s.C9 + RideLockHalfDeg
		}
		return wrap360(n), true, 0
	}
	if !s.Moving || a == -1 || a == 270 {
		return h, false, 0
	}
	var t float32
	if !s.LockNZ {
		a = float32(math.Mod(float64(a), 360)) // FUN_007b2920 = fmod(a, 360.0)
		if a <= 180 {
			t = h + a - 90
		} else {
			t = h + a - 270
		}
	} else {
		t = CamHeadingFor(s.CamHDir, a)
	}
	n := wrap360(rideTurnToward(h, t))
	base := float32(90)
	if a > 180 {
		base = 270
	}
	lim := RideTurnAngDeg * math.Pi / 180
	r := max(-lim, min(lim, a-base))
	return n, true, r * 180 / math.Pi
}

func wrap360(d float32) float32 { return frac360(d) }

// Hero tasks of 0x4350F0 for a mounted hero.
const (
	RideTaskIdle = 0x43 // J, stick class 0
	RideTaskWalk = 0x44 // J, stick class 1 or 2
	RideTaskRun  = 0x46 // K and FPS always; J, stick class 3
)

// MountedKJKeys is the argument set the K controller 0x4343E0 and the J
// controller 0x432D30 pass to the mounted step 0x43C5C0, and the task of
// 0x4350F0. In the returned keys Walk is the step's fifth argument: the
// centre-camera key held (K: 0x4CB6D0(0, 3); J: 0x4CB6D0(1, 2)), which the
// step hands to the Shift-centre 0x436190, to 0x43DAB0 as its skip flag and
// to 0x43D7A0 as its second argument.
//
//   - K: the key angle is 0x431570(forward, back, left, right); the move code
//     is 0x25 when forward, left or right is held, else 0x14 for back, else
//     0; moving = any of the four; the task is H_RUN.
//   - J (stick outside its dead zone): the angle is the stick angle 0x433AF0,
//     the code the 8-way digital code 0x598040 (the 0x431680 table on the
//     digital direction), moving = the stick class 0x433930, and the task
//     H_WALK for classes 1 and 2, H_RUN for class 3.
func MountedKJKeys(f *Frame, s Scheme) (k MountedKeys, task int) {
	k.Walk = f.IsDown(ActCenterCamera)
	if s == SchemeJ {
		if c := f.PadClass(); c > 0 {
			dx, dy := f.PadDigital()
			k.Angle, k.Moving = f.PadAngle(), true
			k.Code = MoveCode(dy < 0, dy > 0, dx < 0, dx > 0)
			if c < 3 {
				return k, RideTaskWalk
			}
			return k, RideTaskRun
		}
	}
	fwd, back := f.IsDown(ActMoveForward), f.IsDown(ActMoveBack)
	left, right := f.IsDown(ActTurnLeft), f.IsDown(ActTurnRight)
	k.Angle = ScreenAngle(fwd, back, left, right)
	k.Moving = fwd || back || left || right
	switch {
	case fwd || left || right:
		k.Code = 0x25
	case back:
		k.Code = 0x14
	}
	return k, RideTaskRun
}

// RideMoveKJ is the K / J issue of 0x43D7A0(g, hold) for a mounted hero
// (ctl+0x10 != 3). Code 0 or the task H_IDLE issue nothing (0, the stop
// test). Without the centre key every code runs the task forward: H_WALK is
// 0x470430(1) (walkCap), H_RUN is 0x466D50, so the K back key (code 0x14,
// key angle 270) rides forward while 0x43DAB0 turns the horse towards the
// camera. With the centre key held the back codes 0x14 / 0x0C / 0x0D give -1
// (H_BACK, 0x470430(0)), the pure side codes 0x1C / 0x22 issue nothing and
// every other code walks forward at the walk cap (0x470430(1)).
func RideMoveKJ(task, g int, hold bool) (fwd int, walkCap bool) {
	if g == 0 || task == RideTaskIdle {
		return 0, false
	}
	if !hold {
		return 1, task == RideTaskWalk
	}
	switch g {
	case 0x1C, 0x22:
		return 0, false
	case 0x14, 0x0C, 0x0D:
		return -1, false
	}
	return 1, true
}

// SteerKJ is one K / J call of 0x43DAB0 (ctl+0x10 != 3; the caller has left
// out the call with the centre key held, a mount in the stop clips 0x3E /
// 0x3F and a rider in 0x4F..0x52). On a standing horse (action 1 / 2 / 3)
// these schemes do nothing. On a moving horse with a movement input and
// a != -1 the target is T = 0x42FE30(camera, a) and the desired heading moves
// from the body heading by min(|gap|, TURN_ANG) toward it (dis
// 0x43E4DB..0x43E685). The camera term (dis 0x43E6F0..0x43E78A) is
// dtMs * 3.4906585e-5 * (a - 90 for a < 180, else 270 - a) radians, clamped
// to +-TURN_ANG * 0.017453292 by 0x590B00; it is returned in degrees and is
// applied by the caller only when the desired heading changed (0x43EF30).
func SteerKJ(heading, camHDir, a float32, moving, horseIdle bool, dtMs int) (desired float32, wrote bool, camDeg float32) {
	if horseIdle || !moving || a == -1 {
		return heading, false, 0
	}
	n := wrap360(rideTurnToward(heading, CamHeadingFor(camHDir, a)))
	d := 270 - a
	if a < 180 {
		d = a - 90
	}
	r := float64(float32(dtMs) * FollowStrafeYawPerMs * d)
	lim := float64(RideTurnAngDeg * 0.017453292)
	r = max(-lim, min(lim, r))
	return n, true, float32(r * 180 / math.Pi)
}

// MountedLookDeg is the per-call look of 0x43F000: k = ((sens+1)*0.7 + 0.2)
// * 0.005 * dtMs (floats 0x9CFC7C, 0x9CFBB4, 0x9CFC78; dt = DAT_00A500B6, the
// frame time; k is stored as a float), yaw = ftol(dx * k) and pitch =
// ftol(dy * k / 2.0) (dis 0x43F226..0x43F235: fdivs 0x9CF794 = 2.0), both
// truncated toward zero; invert (+0x73) flips the pitch. The original reads
// the last mouse event's dx / dy (DAT_00A516DC / DAT_00A516E0); the port has
// one total per poll and passes that.
func MountedLookDeg(dx, dy, sens float32, invert bool, dtMs int) (yaw, pitch int) {
	s := (sens+1)*0.7 + 0.2
	k := s * 0.005 * float32(dtMs)
	yaw = int(dx * k)
	pitch = int(dy * k / 2)
	if invert {
		pitch = -pitch
	}
	return yaw, pitch
}

// MountedLook applies one call of 0x43F000 to the follow camera: with the
// horse-locked camera (+0x74 == 1, 0x43F0FE) the yaw is the horse heading
// (offset 0); otherwise a non-zero yaw turns the camera by -yaw and, when the
// camera then lies more than limitDeg (+0x76) from the horse heading on
// either side (limit < d < 360 - limit, d = frac((cam - horse)/360)*360), it
// is re-pinned to horse + limit (yaw < 0) or horse - limit. A non-zero dy
// moves the pitch by pitch degrees within [-20, +35]; with dy < 0 the change
// is reverted when the eye would end below the terrain (0x4C7B70 test).
func (c *Camera) MountedLook(yaw, pitch int, dy float32, lockEq1 bool, limitDeg float32, hero [3]float32, heading float32) {
	switch {
	case lockEq1:
		c.YawOffset = 0
	case yaw != 0:
		off := c.YawOffset - float32(yaw)
		if d := frac360(off); limitDeg < d && d < 360-limitDeg {
			if yaw < 0 {
				off = limitDeg
			} else {
				off = -limitDeg
			}
		}
		c.YawOffset = wrap180(off)
	}
	if dy == 0 {
		return
	}
	base := c.basePitch()
	old := base + c.pitchAdj
	np := clamp(old+float32(pitch), AimPitchMinDeg, AimPitchMaxDeg)
	if dy < 0 && c.eyeBelowGround(hero[0], hero[1], hero[2]+c.Follow.PivotHeight, heading+c.YawOffset, np, c.Follow.Dist) {
		return
	}
	c.pitchAdj = np - base
}

// LockToHero is the horse-locked branch of 0x4384E0 (scheme 3, ctl+0xC4 and
// CONFIG +0x74 == 1, 0x438557): the camera yaw is set to the hero heading
// every frame and a returning Shift-centre state (1) is cleared.
func (c *Camera) LockToHero() {
	c.YawOffset = 0
	if c.centre == centreReturning {
		c.centre = centreFree
	}
}
