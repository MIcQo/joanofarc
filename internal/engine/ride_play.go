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

// rideSubMs is the servo substep [H: the original integrates once per frame;
// a fixed 2 ms step (the original's limiter period) keeps the friction decay
// independent of the frame length].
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
	carryMs int
	moving  bool
	back    bool
	gallop  bool
	// Stops counts stop skids (tests).
	Stops int
}

// heroMounted is the controlled hero's mount link (+0x1E2 != 0). It stands for
// both the controller's MOUNTED flag ctl+0xC4 (Sampler.Scoped, the doubled
// mouse look of 0x431790) and the follow camera's 0x430190 test
// (Camera.Mounted, 15 deg pitch in 0x563A20), as in auto_target.go [H: ctl+0xC4
// and +0x1E2 differ only after H_DROP, which leaves the rider's +0x1E2 set].
func (ps *playSession) heroMounted() bool { return ps.mountOf(int(ps.recno)) != 0 }

// rideLocomote moves a mounted hero; false when the hero is on foot.
func (ps *playSession) rideLocomote(in input.Intent, dtMs int) bool {
	horse := ps.mountOf(int(ps.recno))
	if horse == 0 || ps.mp == nil {
		ps.ride = rideState{}
		return false
	}
	st := &ps.ride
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
	var disp [2]float32
	st.carryMs += dtMs
	for st.carryMs >= rideSubMs {
		st.carryMs -= rideSubMs
		// Strafe keys on the horse turn the rider's desired heading to that
		// side (0x43DAB0 key angle 0 / 180 -> heading -+ 90) and the body
		// turner 0x4F2190 follows at the rider's rate [H: the horse turns at
		// the default shape rate, 20 deg per 33 ms].
		if in.Strafe != 0 {
			h, _ := physics.BodyTurn(ps.heading, ps.heading-float32(in.Strafe)*90, rideSubMs, physics.TurnRateForShape(0), physics.TurnCap(0))
			ps.setBodyHeading(int(ps.recno), h, func(d float32) { ps.heading = d })
		}
		rad := float64(ps.heading) * math.Pi / 180
		dir := [2]float32{float32(math.Cos(rad)), float32(math.Sin(rad))}
		if back {
			dir = [2]float32{-dir[0], -dir[1]}
		}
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
