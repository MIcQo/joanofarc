package engine

import (
	"math"

	"joanofarc/internal/input"
	"joanofarc/internal/physics"
)

// Mounted movement and heading links (docs/ghidra/i34 2, i40 3.2; 0x6A45A0
// capped servo, 0x4533E0 stop skid, 0x5174E0 horse follows rider) plus the
// hero's drive fix-ups (structure blockers, wall-slide turn).
//
// A hero whose record has a mount link (+0x1E2, set by set_unit_ride_horse)
// rides: the forward key runs the horse's capped walk slot (walk 5 m/s cap,
// 40 m/s^2; gallop after 1000 ms held, 10 m/s cap, 55 m/s^2) through
// physics.HorseServo, whose friction settles the speed at 4.53 / 6.23 m/s;
// releasing it runs the stop skid (walk: instant stop; gallop: the horse
// coasts on friction). The ridden horse copies the rider's position and
// heading every tick. The back key runs the walk slot backwards (H_BACK),
// the strafe keys turn the horse, and the mounted clips H_IDLE / H_WALK /
// H_RUN / H_BACK replace the foot clips; INTERACT mounts and dismounts
// (mount_play.go).

// rideSubMs is the port's servo step. The original's character integrator
// 0x6A45A0 (once per frame from the physics driver 0x6AD660, dt = game
// clock - body +0x586) splits a frame with local_c4 = 0.001 s (l.408) and,
// for the hero's body or a type 7 mount whose rider has +0x102 == 0
// (0x6B1DD0, which 0x42F9C0 writes for the controlled hero outside RTS), a
// step limit local_188 = 20.0 (l.489-500): up to 20 ms it runs dtMs steps
// of 1 ms, above it 20 steps of dtMs/20 ms (param_5 -= 1.0 per step,
// l.1172). [PORT] The port integrates the frame in fixed 2 ms steps with the
// remainder carried to the next frame, so the travel does not depend on the
// frame length (the original's 1.65 ms steps at 33 ms frames travel 0.2 %
// less than its 1 ms steps). The scheme-3 steering, the issue and its body
// turner run once per frame (rideLocomote); the K/J strafe turn below is
// still stepped with the integration.
const rideSubMs = 2

// stopCC is STOP_CC (DAT_00A3CCE4, 0.3 in gameplay.res) [C: i34 2.2].
const stopCC float32 = 0.3

// Mount actions of the stop skid (0x4533E0).
const (
	mountActGallop = 0x09
	mountActWalk   = 0x0A
	mountActBack   = 0x10
)

// rideState is the mounted hero's servo state.
type rideState struct {
	move    physics.HorseMove
	vel     [3]float32 // horse body velocity, m/s
	carryMs int        // integration time not yet stepped (rideSubMs)
	moving  bool
	back    bool
	gallop  bool
	// Stops counts stop skids (tests).
	Stops int
}

// heroMounted is the controlled hero's mount link (+0x1E2 != 0), the test
// 0x430190 the follow camera 0x563A20 makes for its 15 deg pitch
// (Camera.Mounted). The controller's own MOUNTED flag ctl+0xC4 is a separate
// byte (playSession.ctlMounted, ride_fps.go): Sampler.Scoped and the mounted
// controller branch of 0x430480 follow it. Mount 0x43C7D0 and dismount
// 0x43C920 / 0x43C500 write both, the switch 0x432300 copies +0x1E2 != 0 into
// ctl+0xC4, and H_DROP (0x48B460, action 0x4E, and its clip end in 0x7C7AB0,
// which stands the rider up with 0x501190(0x3C)) clears neither. The script
// built-in set_unit_ride_horse (0x655930 -> 0x4FC220, sets +0x1E2) and the
// deletion of the ridden horse (0x461F10 -> rider 0x4FC220(0), clears
// +0x1E2) change the link without the controller; the one shipped
// set_unit_ride_horse call (S6L1_tactic.sce, Charles VII) is on a unit the
// switch refuses (0x42FF90). A load (0x41EA60) restores the two from
// separate sections: the reset 0x42DE70 -> 0x42DF50(0) -> 0x43C500 acts on
// the pre-load hero before the read 0x477E80, the unit section (13, reader
// 0x47DE30, which keeps +0x1E2) brings back the link and the controller
// block of section 15 (0x485930; 0x485990 leaves +0xC4/+0xC5/+0xC9 alone)
// brings back ctl+0xC4, and 0x42F9C0 does not touch either, so after a load
// they agree exactly when they agreed at the save (savegame.go).
func (ps *playSession) heroMounted() bool { return ps.mountOf(int(ps.recno)) != 0 }

// rideLocomote moves a mounted hero; false when the hero is on foot.
func (ps *playSession) rideLocomote(in input.Intent, dtMs int) bool {
	horse := ps.mountOf(int(ps.recno))
	if horse == 0 || ps.mp == nil {
		ps.ride = rideState{}
		return false
	}
	st := &ps.ride
	issued := st.moving // the mount's action is the previous issue's
	back := in.Forward < 0
	moving := in.Forward > 0 || back
	if st.moving && !moving {
		act := mountActWalk
		switch {
		case st.back:
			act = mountActBack
		case st.gallop:
			act = mountActGallop
		}
		rand01 := func() float32 { return 0 }
		if ps.cb != nil && ps.cb.rng != nil {
			rand01 = ps.cb.rng.Float32
		}
		if res, ok := physics.HorseStop(act, stopCC, rand01); ok {
			st.Stops++
			if res.ClearVelocity {
				st.vel = [3]float32{}
			}
		}
	}
	if back != st.back && moving {
		st.move = physics.HorseMove{} // the walk slot restarts in the new direction (+0x1F1 cleared) [S i56 row 21]
	}
	st.moving, st.back = moving, back
	// One original frame per call (the port tick: one rendered frame of the
	// loop 0x499960, or its deterministic 33 ms frame, DAT_00A3A30C): the
	// controller 0x42E1A0 runs once per frame (h1 0.5) and the unit loop
	// 0x51E280 turns the body once per frame before the physics driver
	// 0x6AD660 integrates it (update order 0x4E5FC0).
	if ps.rideCtl.call != nil {
		// The FPS mounted step 0x43C5C0: the steering 0x43DAB0 sees the
		// mount's action of the previous issue, then 0x43D7A0 issues the
		// ride and stores the desired heading in ctl+0xC9.
		ps.rideSteerFPS(st, !issued, dtMs)
		if moving {
			ps.rideCtl.c9 = ps.rideCtl.want
		}
	}
	if in.Walk && in.Forward > 0 {
		// 0x470430(1) (walk key held in K/FPS, stick class 1-2 in J): the
		// walk cap, and the gallop stamp +0x1F1 is cleared on every issue
		// (once per frame), so the gallop never starts.
		st.move = physics.HorseMove{}
	}
	var disp [2]float32
	st.carryMs += dtMs
	for st.carryMs >= rideSubMs {
		st.carryMs -= rideSubMs
		// K/J strafe keys on the horse turn the rider's desired heading to
		// that side (0x43DAB0 key angle 0 / 180 -> heading -+ 90) and the
		// body turner 0x4F2190 follows at the rider's rate [H: the horse
		// turns at the default shape rate, 20 deg per 33 ms, stepped with
		// the servo].
		if in.Strafe != 0 {
			h, _ := physics.BodyTurn(ps.heading, ps.heading-float32(in.Strafe)*90, rideSubMs, physics.TurnRateForShape(0), physics.TurnCap(0))
			ps.setBodyHeading(int(ps.recno), h, func(d float32) { ps.heading = d })
		}
		rad := float64(ps.heading) * math.Pi / 180
		dir := [2]float32{float32(math.Cos(rad)), float32(math.Sin(rad))}
		if back {
			dir = [2]float32{-dir[0], -dir[1]}
		}
		// 0x43D7A0 -> 0x470430 -> 0x6B1D80 sets the slot once per frame and
		// the gallop compares the time since the +0x1F1 stamp; [PORT] the
		// port advances the stamp per rideSubMs step with the servo so the
		// gallop starts at the same held time at any frame length.
		capMS, accel, ok := st.move.Step(moving, rideSubMs)
		if !ok {
			capMS, accel = 0, 0 // no slot push: the horse coasts on friction
		}
		if back && ok {
			capMS, accel = physics.HorseWalkCap, physics.HorseWalkAccel // 0x470430(0): H_BACK always walk cap 5 / accel 40 [C i56 row 20]
		}
		st.gallop = ok && capMS == physics.HorseGallopCap
		var d [3]float32
		st.vel, d = physics.HorseServo(st.vel, dir, capMS, accel, rideSubMs/1000.0, [3]float32{0, 0, 1})
		disp[0] += d[0] * physics.UnitsPerMetre
		disp[1] += d[1] * physics.UnitsPerMetre
	}
	if disp[0] != 0 || disp[1] != 0 {
		r := ps.blockedMove(nil, ps.pos, disp)
		ps.pos = r.Pos
	}
	ps.body = physics.Body{Z: ps.pos[2] / physics.UnitsPerMetre, OnGround: true}
	ps.bodyStepped = true
	ps.followRider(int(ps.recno), horse)
	ps.placeHeroSafe()
	if a := ps.cb.actionOf(int(ps.recno)); a >= actHMntL && a <= actHDmntR && ps.oneShotMount() {
		return true // the mounting clip plays (no movement clips, 0x43C5C0)
	}
	switch {
	case !st.horseMoving():
		ps.setAnim(ps.rideClip("H_IDLE", "IDLE"), true)
	case back:
		ps.setAnim(ps.rideClip("H_BACK", "BACK"), true)
	case st.gallop:
		ps.setAnim(ps.rideClip("H_RUN", "RUN"), true)
	default:
		ps.setAnim(ps.rideClip("H_WALK", "WALK"), true)
	}
	return true
}

// setBodyHeading is the body-heading setter 0x4FF870 [S i65 7] for unit rec:
// a mounted unit whose action is not 0x4F..0x52 rotates its mount first and
// only then itself (physics.SetRiderHeading); setSelf writes the unit's own
// heading. It reports whether the heading changed. The port's bodies never
// refuse a rotation [H], so the refusal branch does not occur; the per-tick
// followRider stays in the horse tick. The mounted hero's strafe turn and the
// AI heading snap (aiRuntime.SetHeading) go through here; the other heading
// writes of the port are not routed (the script set_unit_dir, the mover's
// path heading of an AI rider, spawn placement) [H].
func (ps *playSession) setBodyHeading(rec int, deg float32, setSelf func(float32)) bool {
	self := func(d float32) bool { setSelf(d); return true }
	horse := ps.mountOf(rec)
	if horse == 0 || ps.mp == nil {
		return self(deg)
	}
	act := 0
	if ps.cb != nil {
		act = ps.cb.actionOf(rec)
	}
	var mount func(float32) bool
	if ha := ps.mp.actorByRecno(int32(horse)); ha != nil {
		mount = func(d float32) bool {
			ha.heading = d
			ha.place()
			return true
		}
	}
	return physics.SetRiderHeading(deg, act, mount, self)
}

// followRider is the horse tick 0x5174E0: the ridden horse takes the rider's
// position and body heading (the horse body always rotates here [H: no
// rotation refusal is modelled]) and drops any route of its own.
func (ps *playSession) followRider(rider, horse int) {
	ha := ps.mp.actorByRecno(int32(horse))
	if ha == nil {
		return
	}
	var pos [3]float32
	var heading float32
	if rider == int(ps.recno) {
		pos, heading = ps.pos, ps.heading
	} else if ra := ps.mp.actorByRecno(int32(rider)); ra != nil {
		pos, heading = ra.pos, ra.heading
	} else {
		return
	}
	act := 0
	if ps.cb != nil {
		act = ps.cb.actionOf(rider)
	}
	shared, _, ok := physics.FollowRider(heading, ha.heading, act, func(float32) bool { return true })
	if !ok {
		return
	}
	ha.mover = nil
	ha.pos, ha.heading = pos, shared
	ha.place()
}

// followRiders runs the horse link for every mounted AI unit.
func (ps *playSession) followRiders() {
	if ps.mp == nil {
		return
	}
	for _, a := range ps.mp.actors {
		if h := ps.mountOf(int(a.recno)); h != 0 {
			ps.followRider(int(a.recno), h)
		}
	}
}

// driveFixups applies the structure blockers and the wall-slide turn to a
// hero drive step: a step into a closed gate or a standing obstacle is
// dropped; a slide along a wall edge at |cos| > 0.707 turns the hero to the
// slide direction and the follow camera with it [C: 0x6A9570 writes the
// desired heading +0x1E; H: the port's hero has no body turner, the heading
// snaps].
func (ps *playSession) driveFixups(r physics.DriveResult) physics.DriveResult {
	rad := radiusOf(ps.hero.unit)
	if r.Moving && ps.structBlocks(r.Pos, rad) && !ps.structBlocks(ps.pos, rad) {
		r.Pos, r.Moving, r.Blocked, r.SlideTurn = ps.pos, false, true, false
	}
	if r.SlideTurn {
		r.Heading = r.SlideHeading
	}
	return r
}

// placeHeroSafe is placeHero for sessions with a stage (tests run without).
func (ps *playSession) placeHeroSafe() {
	if ps.hero != nil && ps.mp != nil && ps.mp.stage != nil && ps.mp.ents != nil {
		ps.placeHero()
	}
}
