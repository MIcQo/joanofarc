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
// Mount: hero on foot, not airborne; the nearest unit of Special kind 2
// (HORSE) within mountReach that is alive and has no rider (+0x1E6 == 0);
// 0x4FC220(mount) asks 0x42A4D0 with the MOUNT's kind (dis 0x4FC6CB..0x4FC6FF:
// the pushed argument is the mount type's +0x118, `this` the rider) [C]; then
// rider +0x1E2 = mount, mount +0x1E6 = rider, rider +0x1EA = 0xFF, and the
// side clip H_MNT_R (0x50) when the rider stands on the mount's right
// (0x505960 >= 0), else H_MNT_L (0x4F).
// Dismount: mounted hero idle on a standing horse; 0x4FC220(0) puts the rider
// 30 units (45 for LAHIRE and ALENCON) to the mount's side, the other side
// when that spot is blocked (refused when both are), clip H_DMNT_L (0x51) /
// H_DMNT_R (0x52), and clears the links.
//
// [H] 0x44F0B0's search radius is not read (mountReach); the gate's rider
// fields +0x173 / +0x17B are never written by the port, so a rider whose
// action table has an H_IDLE row counts as having the horse set; the rider
// snaps onto the horse at once (the mounting clip plays over it); the side
// offset uses the mount heading's left/right vector and the stage nav mesh
// plus the structure blockers as the collision test 0x693170.

const (
	unitOffRider      = 0x1E6 // mount: rider recno
	unitOffMountFlag  = 0x1EA // rider: mounted flag (0xFF on, 0 off)
	unitOffHorseSet   = 0x173 // rider: horse animation set (gate kind 2)
	unitOffElephSet   = 0x17B // rider: elephant animation set (gate kind 3)
	mountReach        = 100   // [H] 0x43C210(100)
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
	if horse == 0 && rider == int(ps.recno) && ps.actions != nil {
		if a, ok := ps.actions.Find(animation.ActionKey{Movement: "H_IDLE"}); ok && a.HasClip {
			horse = 1 // [H] see the file comment
		}
	}
	return physics.MountAllowed(false, mountKind, horse, eleph)
}

// mountCandidate is 0x44F0B0(2): the nearest free, live HORSE unit.
func (ps *playSession) mountCandidate() int {
	if ps.cb == nil {
		return 0
	}
	best, bestD := 0, float32(mountReach)
	for _, rec := range ps.cb.order {
		cu := ps.cb.units[rec]
		if cu == nil || cu.hero || specialKind(cu.special) != 2 || !ps.cb.alive(cu) {
			continue
		}
		if u, ok := ps.mp.ents.Units.Get(int32(rec)); !ok || rdI16(u.Raw[:], unitOffRider) != 0 {
			continue
		}
		p := ps.cb.pos(cu)
		d := float32(math.Hypot(float64(p[0]-ps.pos[0]), float64(p[1]-ps.pos[1])))
		if d <= bestD {
			best, bestD = rec, d
		}
	}
	return best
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
	ps.linkMount(int(ps.recno), m)
	side := ps.cb.relAngle(mc, ps.cb.get(int(ps.recno)))
	ps.pos, ps.heading = ps.cb.pos(mc), ps.cb.heading(mc)
	act := actHMntL
	if side >= 0 {
		act = actHMntR
	}
	ps.mountClip(act)
	ps.ride = rideState{}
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
	r := float64(ps.heading) * math.Pi / 180
	side := [2]float32{float32(-math.Sin(r)), float32(math.Cos(r))} // the mount's left
	try := func(sgn float32) ([3]float32, bool) {
		p := [3]float32{ps.pos[0] + sgn*side[0]*w, ps.pos[1] + sgn*side[1]*w, ps.pos[2]}
		if ps.mp.stage != nil && ps.mp.stage.Nav != nil {
			if ps.mp.stage.Nav.FindPolygon(p[0], p[1], p[2], 0) == nil {
				return p, false
			}
			p[2] = ps.mp.stage.Nav.GroundHeight(p[0], p[1], p[2])
		}
		if ps.structBlocks(p, ps.heroRadius()) {
			return p, false
		}
		return p, true
	}
	act := actHDmntL
	p, ok := try(-1) // right side first [H: the sign of the model axis]
	if !ok {
		if p, ok = try(1); !ok {
			ps.mstats.Refused++
			return false
		}
		act = actHDmntR
	}
	if mu, ok := ps.mp.ents.Units.Get(int32(horse)); ok {
		putU16(mu.Raw[:], unitOffRider, 0)
	}
	ps.linkMount(int(ps.recno), 0)
	ps.pos = p
	ps.ride = rideState{}
	ps.mountClip(act)
	if cu := ps.cb.get(int(ps.recno)); cu != nil {
		cu.action = 0 // [H] on foot the clip plays without the action lock
	}
	ps.mstats.Dismounts++
	ps.placeHeroSafe()
	return true
}

// heroRadius is the hero's cylinder radius (15 without a hero preview).
func (ps *playSession) heroRadius() float32 {
	if ps.hero == nil {
		return 15
	}
	return radiusOf(ps.hero.unit)
}

// mountClip plays a mount / dismount side clip when the table has it.
func (ps *playSession) mountClip(act int) {
	names := map[int]string{actHMntL: "H_MNT_L", actHMntR: "H_MNT_R", actHDmntL: "H_DMNT_L", actHDmntR: "H_DMNT_R"}
	if ps.cb != nil {
		if cu := ps.cb.get(int(ps.recno)); cu != nil {
			cu.action = act
		}
	}
	if ps.actions == nil || ps.hero == nil || ps.hero.anim == nil {
		return
	}
	if a, ok := ps.actions.Find(animation.ActionKey{Movement: names[act]}); ok && a.HasClip {
		ps.setAnim(a, false)
	}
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
