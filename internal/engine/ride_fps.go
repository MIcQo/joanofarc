package engine

import (
	"joanofarc/internal/input"
	"joanofarc/internal/physics"
	"joanofarc/internal/savecompat"
)

// The mounted branch of the FPS controller 0x430480 (ctl+0xC4 != 0, dis
// 0x430B28): the mounted mouse look 0x43F000, the zoom, the key angle and
// move code, then the mounted step 0x43C5C0 -> 0x43DAB0 (steering) and
// 0x43D7A0 (ride issue). Every reader of CONFIG +0x74 (riding mode,
// DAT_00A5802C) and +0x76 (riding camera angle, DAT_00A5802E) is here:
//
//   - 0x43F000 (0x43F0FE: +0x74 == 1 pins the camera yaw to the horse; else
//     0x43F179..0x43F1C9: the camera stays within +-(+0x76) of the horse);
//   - 0x430480 (0x430B4B: +0x74 != 0 rebuilds the key angle and swaps left
//     and right in the move code, input.MountedFPSKeys);
//   - 0x43DAB0 (0x43DBF5: +0x74 == 1 horse-locked turn on a standing horse;
//     0x43E46D: +0x74 == 0 hero-relative target on a moving horse);
//   - 0x4384E0 (0x438557: scheme 3, ctl+0xC4 and +0x74 == 1 set the camera
//     yaw to the hero heading every frame, Camera.LockToHero);
//   - 0x43C5C0 (0x43C6B8: scheme 3 with +0x74 != 0 skips the Shift-centre
//     0x436190; in scheme 3 the port's camera has ShiftCentre off and the
//     FPS chain passes 0x436190(0) anyway, so both values leave the centre
//     state free).
//
// The bytes are read from the shared options object at every use, as the
// original reads the globals every frame, so an options change needs no
// apply step.

// rideCtl is the controller state of the mounted step.
type rideCtl struct {
	// c9 is ctl+0xC9: the hero heading at mount (0x43C480, hero +0x1A in
	// degrees) and the desired heading after each ride issue (0x43D7A0).
	c9 float32
	// c5 is ctl+0xC5: the desired heading at the end of the last moving-horse
	// call of 0x43DAB0 in radians (+0x1E * 0.017453292, l.437), the
	// reference of 0x43EF30 ("heading changed", the same product compared).
	c5 float32
	// want is the hero's desired heading +0x1E that 0x43DAB0 writes and the
	// unit turner 0x4F2190 turns the body heading (ps.heading, +0x1A) toward;
	// wantOK is false until the first mounted call seeds it from the body.
	want   float32
	wantOK bool
	// call is this tick's mounted FPS controller call (nil outside it).
	call *input.MountedKeys
}

// degToRad32 is _DAT_009CF884 (0x3C8EFA35), the float degree-to-radian
// factor of 0x43DAB0 and 0x43EF30.
const degToRad32 float32 = 0.017453292

// ridingMode returns CONFIG +0x74 == 1 and +0x74 != 0 (the original tests
// the byte both ways, see above).
func (ps *playSession) ridingMode() (eq1, nz bool) {
	if ps.inputCfg == nil {
		return false, false
	}
	m := ps.inputCfg.RidingMode()
	return m == 1, m != 0
}

// ridingAngle is CONFIG +0x76 (degrees, options default 90.0, 0x45A010).
func (ps *playSession) ridingAngle() float32 {
	if ps.inputCfg == nil {
		return 90
	}
	return ps.inputCfg.RidingCameraAngle()
}

// setCtlMounted writes ctl+0xC4. Writers in the original: the mount
// 0x43C7D0 (1), the dismount 0x43C920 and the forced dismount 0x43C500 (0),
// the hero switch 0x432300 (the new hero's +0x1E2 != 0, 0x430190) and the
// controller constructor 0x42D810 (0). A mission starts with 0: the reset
// 0x42DE70 -> 0x42DF50(0) -> 0x43C500 clears it.
func (ps *playSession) setCtlMounted(v bool) {
	ps.ctlMounted = v
	ps.rideCtl.wantOK = false // the next mounted call starts from the body heading
	if ps.sampler != nil {
		ps.sampler.Scoped = v
	}
}

// ctlRideView is the controller's mounted bytes for section 15.
func (ps *playSession) ctlRideView() savecompat.ControllerView {
	v := savecompat.ControllerView{RideDesired: ps.rideCtl.c5, RideHeading: ps.rideCtl.c9}
	if ps.ctlMounted {
		v.Mounted = 1
	}
	return v
}

// restoreCtlRide is the load's copy of the saved controller block (0x41EA60
// -> 0x485930) for the mounted bytes: ctl+0xC4 as saved, whatever the loaded
// hero's +0x1E2 (restored by the unit section), and +0xC5 / +0xC9.
func (ps *playSession) restoreCtlRide(v savecompat.ControllerView) {
	ps.setCtlMounted(v.Mounted != 0)
	ps.rideCtl.c5, ps.rideCtl.c9 = v.RideDesired, v.RideHeading
}

// riderCanSteer is the shared gate of 0x43F000 and 0x43DAB0: the hero acts
// (the port's 0x500BA0 for the rider: not reacting, down or dead) and is not
// in a mount or dismount action 0x4F..0x52.
func (ps *playSession) riderCanSteer() bool {
	if ps.cb == nil || ps.cb.heroLocked() || ps.cb.dead(int(ps.recno)) {
		return false
	}
	a := ps.cb.actionOf(int(ps.recno))
	return a < actHMntL || a > actHDmntR
}

// mountedFPS runs the mounted branch of 0x430480 for one call and returns
// the movement intent for the ride (0x43D7A0's issue). The on-foot look
// 0x431790 is on the ctl+0xC4 == 0 side only (its one call, 0x43118D), so
// the sampler's look of this tick is dropped. 0x43F000 multiplies the
// frame's mouse motion by the frame time, so it depends on the frame rate in
// the original; the port calls it once per tick with the tick's summed
// motion and the tick length. With the original loop (one tick per rendered
// frame) that is the original's call; with fixed 33 ms ticks it is the
// original's deterministic 33 ms frame (DAT_00A3A30C, h1 0.4) fed with every
// poll since the previous tick.
func (ps *playSession) mountedFPS(f *input.Frame, dtMs int) input.Intent {
	dx, dy := f.MouseDX, f.MouseDY
	f.LookDeg, f.LookPitchDeg = 0, 0
	eq1, nz := ps.ridingMode()
	if ps.riderCanSteer() && ps.cam != nil && ps.cam.Mode == input.CameraFollow {
		yaw, pitch := input.MountedLookDeg(dx, dy, ps.sampler.Sens, ps.sampler.InvertPitch, dtMs)
		ps.cam.MountedLook(yaw, pitch, dy, eq1, ps.ridingAngle(), ps.pos, ps.heading)
	}
	k := input.MountedFPSKeys(f, nz, dx)
	ps.rideCtl.call = &k
	if ps.mountOf(int(ps.recno)) == 0 {
		// 0x43DAB0 and 0x43D7A0 both need the mount (0x428B70 on +0x1E2):
		// with ctl+0xC4 set and no mount nothing moves the hero.
		return input.Intent{MoveAngle: -1}
	}
	fwd, walk := input.RideMove(k.Code, k.Walk)
	return input.Intent{Forward: fwd, Walk: walk, MoveAngle: -1}
}

// rideSteerFPS is the scheme 3 mounted steering of one original frame:
// 0x43DAB0 with the mount's action of the previous issue (idle: the horse
// stands, action 1/2/3; a standing horse above the moving threshold is in
// the stop clips 0x3E / 0x3F and is skipped), then the frame's unit turner
// 0x4F2190 moves the body heading toward the desired heading by dtMs/33 of
// the rider's rate (TurnRateForShape of the hero's body shape, 20 for MAIN;
// cap 25 for the hero's distance class 1, 0x508880) through the setter
// 0x4FF870, which turns the mount first (setBodyHeading). The follow camera
// keeps its absolute yaw across the call except for the moving branch's
// camera term: +-TURN_ANG degrees whenever the desired heading differs from
// ctl+0xC5 (0x43EF30), with the Shift-centre state free and slot 0. The term
// has no dt in the original, so it is 6 degrees per frame at any frame
// length; the desired heading is at most TURN_ANG from the body, so at
// frames of 10 ms or more the body turns those 6 degrees with the camera,
// and under 10 ms (20 degrees per 33 ms) the camera leads.
func (ps *playSession) rideSteerFPS(st *rideState, idle bool, dtMs int) {
	c := ps.rideCtl.call
	if c == nil || ps.cam == nil {
		return
	}
	if !ps.rideCtl.wantOK {
		ps.rideCtl.want, ps.rideCtl.wantOK = ps.heading, true
	}
	var dCam float32
	if !ps.jumpPhase && ps.riderCanSteer() && !(idle && st.horseMoving()) {
		eq1, nz := ps.ridingMode()
		// The camera slot's yaw (0x42FE30 reads pose[4]): the follow
		// camera's heading + offset, which the installed pose takes.
		desired, wrote, camDeg := input.SteerFPS(input.RideSteer{
			Heading: ps.heading, CamHDir: ps.heading + ps.cam.YawOffset, Angle: c.Angle, Moving: c.Moving,
			HorseIdle: idle, LockEq1: eq1, LockNZ: nz, C9: ps.rideCtl.c9,
		})
		if wrote {
			ps.rideCtl.want = desired
		}
		// The idle branch neither moves the camera nor writes ctl+0xC5;
		// a == 270 returns before both.
		if !idle && !(c.Moving && c.Angle == 270) {
			if wrote && desired*degToRad32 != ps.rideCtl.c5 && ps.cam.CentreState() == 0 && ps.cam.Mode == input.CameraFollow {
				dCam = camDeg
			}
			ps.rideCtl.c5 = ps.rideCtl.want * degToRad32
		}
	}
	old := ps.heading
	rate := physics.TurnRateForShape(1)
	if cu := ps.cb.get(int(ps.recno)); cu != nil {
		rate = physics.TurnRateForShape(specialKind(cu.special))
	}
	if h, _ := physics.BodyTurn(ps.heading, ps.rideCtl.want, dtMs, rate, physics.TurnCap(1)); h != ps.heading {
		ps.setBodyHeading(int(ps.recno), h, func(d float32) { ps.heading = d })
	}
	if ps.cam.Mode == input.CameraFollow {
		ps.cam.YawOffset = wrap180(ps.cam.YawOffset + dCam - wrap180(ps.heading-old))
	}
}
