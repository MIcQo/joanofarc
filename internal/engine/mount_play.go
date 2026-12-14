package engine

import (
	"math"

	"joanofarc/internal/animation"
	"joanofarc/internal/physics"
)

// Mount and dismount on INTERACT (docs/ghidra/i1 2.2, i40 3.2, i42 2;
// 0x43C7D0 / 0x43C920 controller steps, 0x4FC220 mount / dismount, 0x42A4D0
// gate, 0x482930 link).
//
// Mount: hero on foot, not airborne; 0x44F0B0(2) returns the first unit,
// scanning recno from the highest down, other than the hero whose type kind
// (+0x118) is 2 (HORSE) within a 3-D distance of 70 (150 for kind 3); the
// mount goes on only when that unit is valid and has no rider (+0x1E6 == 0)
// (0x43C7D0 l.16-20), no other unit is tried;
// 0x4FC220(mount) asks 0x42A4D0 with the MOUNT's kind (dis 0x4FC6CB..0x4FC6FF:
// the pushed argument is the mount type's +0x118, `this` the rider) [C]; then
// rider +0x1E2 = mount, mount +0x1E6 = rider, rider +0x1EA = 0xFF, and the
// side clip H_MNT_R (0x50) when the rider stands on the mount's right
// (0x505960 >= 0), else H_MNT_L (0x4F).
// Dismount: mounted hero idle on a standing horse; 0x4FC220(0) probes the
// spot 30 units (45 for LAHIRE and ALENCON) along the heading's left axis
// (row 1 of Rz(heading): (-sin, cos)), then the opposite side when that spot
// is blocked (refused when both are), leaves the rider on the horse's spot,
// starts clip H_DMNT_L (0x51, left free) / H_DMNT_R (0x52) and clears the
// links. The clip end moves the rider aside (dismountEnd) [C i57 D32].
//
// The gate's rider fields +0x173 / +0x17B are copied at unit creation from the
// type's +0x185 / +0x189 (0x4F8550 l.234/236), which are the unit.res columns
// HorseRiding / ElephantRiding (0x525080; JOAN_OF_ARC 10 / 0) [C i55 Q2]. The
// port reads the record field and, when the port never wrote it, the unit.res
// column. [PORT] the rider snaps onto the horse at once (the mounting clip
// plays over it); the side offset uses the mount heading's left/right vector
// and the stage nav mesh plus the structure blockers as the collision test
// 0x693170.

const (
	unitOffRider      = 0x1E6 // mount: rider recno
	unitOffMountFlag  = 0x1EA // rider: mounted flag (0xFF on, 0 off)
	unitOffHorseSet   = 0x173 // rider: horse animation set (gate kind 2)
	unitOffElephSet   = 0x17B // rider: elephant animation set (gate kind 3)
	mountReachHorse   = 70.0  // 0x44F0B0: local_c = 70.0 for kind 2
	actHMntL          = 0x4F
	actHMntR          = 0x50
	actHDmntL         = 0x51
	actHDmntR         = 0x52
	dismountSide      = 30.0 // 0x41F00000
	dismountSideWider = 45.0 // 0x42340000 (LAHIRE, ALENCON)
)

// mountStats counts mount / dismount results (tests).
type mountStats struct{ Mounts, Dismounts, Refused int }

// mountGateFor is 0x42A4D0 for a rider record and a mount kind.
func (ps *playSession) mountGateFor(rider int, mountKind int) bool {
	u, ok := ps.mp.ents.Units.Get(int32(rider))
	if !ok {
		return false
	}
	horse, eleph := int32(rdI32(u.Raw[:], unitOffHorseSet)), int32(rdI32(u.Raw[:], unitOffElephSet))
	if horse == 0 && eleph == 0 {
		d := ps.unitDefOf(rider)
		horse, eleph = int32(atoiC(d.Raw["horseriding"])), int32(atoiC(d.Raw["elephantriding"]))
	}
	return physics.MountAllowed(false, mountKind, horse, eleph)
}

// mountCandidate is 0x43C7D0's use of 0x44F0B0(2): records from the highest
// recno down, skipping the hero (and records with byte +0x3C0 == 0: set to 1
// at unit creation, 0x4F8550 l.309, and only cleared by a script built-in the
// port does not run [S]), the first one whose type kind is 2 within a 3-D
// distance of 70 is the answer; no alive or rider filter applies inside the
// search. 0x43C7D0 then refuses the mount when that unit has a rider
// (+0x1E6 != 0) instead of trying the next one. No test on the mount's HP
// exists on the path (0x42A4D0 tests the rider, 0x482930 only +0x1E6) [C i55
// Q2]: a dead horse is mountable while its corpse lasts (reapCorpses deletes
// it 10 s after death). [PORT] records without a combat unit (no type known
// to the port) are skipped.
func (ps *playSession) mountCandidate() int {
	if ps.cb == nil || ps.mp == nil || ps.mp.ents == nil {
		return 0
	}
	units := ps.mp.ents.Units
	for rec := units.Slots(); rec >= 1; rec-- {
		if rec == int(ps.recno) {
			continue
		}
		u, ok := units.Get(int32(rec))
		if !ok {
			continue
		}
		cu := ps.cb.units[rec]
		if cu == nil || specialKind(cu.special) != 2 {
			continue
		}
		p := ps.cb.pos(cu)
		dx, dy, dz := float64(p[0]-ps.pos[0]), float64(p[1]-ps.pos[1]), float64(p[2]-ps.pos[2])
		if float32(math.Sqrt(dx*dx+dy*dy+dz*dz)) > mountReachHorse {
			continue
		}
		if rdI16(u.Raw[:], unitOffRider) != 0 {
			return 0 // 0x43C7D0: the first hit decides
		}
		return rec
	}
	return 0
}

// mountInteract is the mount / dismount step of the INTERACT chain; true when
// it consumed the press.
func (ps *playSession) mountInteract() bool {
	if ps.mp == nil || ps.mp.ents == nil || ps.cb == nil || ps.jumpPhase || ps.climbing() {
		return false
	}
	if ps.mountOf(int(ps.recno)) != 0 {
		return ps.dismount()
	}
	m := ps.mountCandidate()
	if m == 0 {
		return false
	}
	mc := ps.cb.units[m]
	if !ps.mountGateFor(int(ps.recno), specialKind(mc.special)) {
		ps.mstats.Refused++
		return false
	}
	ps.bowLeave() // 0x43C7D0 -> 0x42A770: the range mode ends [H: 0x42A770 itself restores no camera slot]
	ps.linkMount(int(ps.recno), m)
	side := ps.cb.relAngle(mc, ps.cb.get(int(ps.recno)))
	ps.pos, ps.heading = ps.cb.pos(mc), ps.cb.heading(mc)
	act := actHMntL
	if side >= 0 {
		act = actHMntR
	}
	ps.mountClip(act)
	ps.ride = rideState{}
	ps.setCtlMounted(true)     // 0x43C7D0: ctl+0xC4 = 1
	ps.rideCtl.c9 = ps.heading // 0x43C480: ctl+0xC9 = hero +0x1A in degrees
	ps.mstats.Mounts++
	ps.placeHeroSafe()
	return true
}

// linkMount is 0x482930(mount, rider): rider 0 clears the link.
func (ps *playSession) linkMount(rider, mount int) {
	ents := ps.mp.ents
	if ru, ok := ents.Units.Get(int32(rider)); ok {
		putU16(ru.Raw[:], unitOffMount, uint16(mount))
		f := byte(0)
		if mount != 0 {
			f = 0xFF
		}
		ru.Raw[unitOffMountFlag] = f
	}
	if mount == 0 {
		return
	}
	if mu, ok := ents.Units.Get(int32(mount)); ok {
		putU16(mu.Raw[:], unitOffRider, uint16(rider))
	}
}

// dismount is 0x43C920 -> 0x4FC220(0).
func (ps *playSession) dismount() bool {
	horse := ps.mountOf(int(ps.recno))
	if ps.ride.horseMoving() || ps.ride.moving {
		return false // needs H_IDLE on a standing horse
	}
	w := float32(dismountSide)
	if c := ps.heroCode(); c == "LAHIRE" || c == "ALENCON" {
		w = dismountSideWider
	}
	act := actHDmntL
	if !ps.dismountSpotFree(1, w) { // 0x60CC20 add first: the left side, 0x51
		if !ps.dismountSpotFree(-1, w) { // then 0x60CC90 sub: 0x52
			ps.mstats.Refused++
			return false
		}
		act = actHDmntR
	}
	if mu, ok := ps.mp.ents.Units.Get(int32(horse)); ok {
		putU16(mu.Raw[:], unitOffRider, 0)
	}
	ps.linkMount(int(ps.recno), 0)
	ps.setCtlMounted(false) // 0x43C920: ctl+0xC4 = 0 once 0x4FC220(0) succeeds
	ps.ride = rideState{}   // the rider stays on the horse's spot (0x4FC220 l.171)
	if !ps.mountClip(act) {
		ps.dismountEnd(act) // no H_DMNT clip: the clip end comes at once [PORT]
		if cu := ps.cb.get(int(ps.recno)); cu != nil {
			cu.action = 0
		}
	}
	ps.mstats.Dismounts++
	ps.placeHeroSafe()
	return true
}

// dismountAxis is row 1 of Rz(heading) (0x60BC50 -> 0x767085): the heading's
// left vector (-sin, cos).
func dismountAxis(headingDeg float32) [2]float32 {
	r := float64(headingDeg) * math.Pi / 180
	return [2]float32{float32(-math.Sin(r)), float32(math.Cos(r))}
}

// dismountSpotFree is one side probe of 0x4FC220(0): the spot sgn*w along
// the left axis has a nav polygon and no structure blocker.
func (ps *playSession) dismountSpotFree(sgn, w float32) bool {
	return ps.dismountSpotAt(ps.pos, ps.heading, sgn, w, ps.heroRadius())
}

// dismountSpotAt is the side probe for a body at pos with heading (degrees)
// and radius r.
func (ps *playSession) dismountSpotAt(pos [3]float32, heading, sgn, w, r float32) bool {
	ax := dismountAxis(heading)
	p := [3]float32{pos[0] + sgn*ax[0]*w, pos[1] + sgn*ax[1]*w, pos[2]}
	if ps.mp == nil {
		return true
	}
	if ps.mp.stage != nil && ps.mp.stage.Nav != nil {
		if ps.mp.stage.Nav.FindPolygon(p[0], p[1], p[2], 0) == nil {
			return false
		}
		p[2] = ps.mp.stage.Nav.GroundHeight(p[0], p[1], p[2])
	}
	return !ps.structBlocks(p, r)
}

// dismountEnd is the clip-end step of 0x7C7AB0 case 0x51 / 0x52: the rider
// moves 30 units (never 45) along the body's row-1 axis (+ for 0x51 by
// 0x60CDC0, - for 0x52 by 0x60CE20) and the heading drops by pi/2 (0x51) or
// 3pi/2 (0x52) [C i57 D32]. The ground height under the new spot is the
// port's placement [PORT].
func (ps *playSession) dismountEnd(act int) {
	ps.pos, ps.heading = dismountShift(act, ps.pos, ps.heading)
	if ps.mp != nil && ps.mp.stage != nil && ps.mp.stage.Nav != nil {
		if ps.mp.stage.Nav.FindPolygon(ps.pos[0], ps.pos[1], ps.pos[2], 0) != nil {
			ps.pos[2] = ps.mp.stage.Nav.GroundHeight(ps.pos[0], ps.pos[1], ps.pos[2])
		}
	}
	ps.placeHeroSafe()
}

// dismountShift is the clip-end position and heading of dismountEnd for a
// body at pos with heading (degrees).
func dismountShift(act int, pos [3]float32, heading float32) ([3]float32, float32) {
	ax := dismountAxis(heading)
	sgn, turn := float32(1), float32(90)
	if act == actHDmntR {
		sgn, turn = -1, 270
	}
	return [3]float32{pos[0] + sgn*ax[0]*dismountSide, pos[1] + sgn*ax[1]*dismountSide, pos[2]}, wrap180(heading - turn)
}

// heroRadius is the hero's cylinder radius (15 without a hero preview).
func (ps *playSession) heroRadius() float32 {
	if ps.hero == nil {
		return 15
	}
	return radiusOf(ps.hero.unit)
}

// mountClip plays a mount / dismount side clip when the table has it and
// sets the action (0x4FC220 -> 0x501190(0x4F..0x52)) [C i56 row 18]; false
// when no clip was started.
func (ps *playSession) mountClip(act int) bool {
	names := map[int]string{actHMntL: "H_MNT_L", actHMntR: "H_MNT_R", actHDmntL: "H_DMNT_L", actHDmntR: "H_DMNT_R"}
	if ps.cb != nil {
		if cu := ps.cb.get(int(ps.recno)); cu != nil {
			cu.action = act
		}
	}
	if ps.actions == nil || ps.hero == nil || ps.hero.anim == nil {
		return false
	}
	if a, ok := ps.actions.Find(animation.ActionKey{Movement: names[act]}); ok && a.HasClip {
		ps.setAnim(a, false)
		return true
	}
	return false
}

// dismountHold is the foot side of the dismount action 0x51 / 0x52: while
// its clip runs the hero takes no movement; at the clip end 0x7C7AB0 idles
// the unit (0x508B90(0,1)) after the 30-unit side shift and the heading
// change of dismountEnd [C: dq 0x7C7AB0 case 0x51/0x52, i57 D32]. True while
// the clip holds.
func (ps *playSession) dismountHold() bool {
	cu := ps.cb.get(int(ps.recno))
	if cu == nil || cu.action != actHDmntL && cu.action != actHDmntR || ps.mountOf(int(ps.recno)) != 0 {
		return false
	}
	if ps.hero != nil && ps.hero.anim != nil {
		if _, _, playing := ps.hero.anim.Clip(); playing && !ps.hero.anim.Finished() {
			return true
		}
	}
	ps.dismountEnd(cu.action)
	cu.action = 0
	ps.current = nil
	return false
}

// rideClip is the mounted locomotion clip (H_IDLE, H_WALK, H_RUN, H_BACK),
// falling back to the foot clip of the same role.
func (ps *playSession) rideClip(mov, foot string) *animation.Action {
	if ps.actions != nil {
		if a, ok := ps.actions.Find(animation.ActionKey{Movement: mov}); ok && a.HasClip {
			return a
		}
	}
	return ps.anims[foot]
}

// oneShotMount reports whether a mount / dismount clip is still playing;
// when it ends the rider returns to the ride idle.
func (ps *playSession) oneShotMount() bool {
	if ps.hero != nil && ps.hero.anim != nil && !ps.hero.anim.Finished() {
		return true
	}
	if cu := ps.cb.get(int(ps.recno)); cu != nil {
		if cu.action == actHMntL || cu.action == actHMntR {
			// 0x7C7AB0 case 0x4F / 0x50: the rider takes the mount's heading
			// (0x4FF850 of +0xF1 -> 0x4FF870 / 0x50ABD0) [C i57 PORT r17].
			if m := ps.cb.get(ps.mountOf(int(ps.recno))); m != nil && (m.hero || m.act != nil) {
				ps.heading = ps.cb.heading(m)
			}
		}
		cu.action = 0
	}
	return false
}

// rideMovingEps is the servo's "moving" threshold (0x9D748C, 1.5e-4 m/s per
// component): below it the coasting horse counts as standing [H: the
// original tests the mount's action, idle once the clip settles].
const rideMovingEps = 1.5e-4

// horseMoving reports a horse velocity above the moving threshold.
func (st *rideState) horseMoving() bool {
	return abs32(st.vel[0]) > rideMovingEps || abs32(st.vel[1]) > rideMovingEps
}

func abs32(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}
