package engine

import (
	"strings"

	"joanofarc/internal/animation"
	"joanofarc/internal/input"
	"joanofarc/internal/physics"
	"joanofarc/internal/rules"
)

// Tranche 5 hero leftovers: the jump key (0x437B60), the defend-key down
// attack (0x4363A0), the mounted attacks (0x43CA90) and the character switch
// resolution (0x432300).

const (
	// jumpForceMs is the duration of the launch force slot (push 0x50 at
	// 0x503133 / 0x5031B1) [C i18 Q2.22].
	jumpForceMs = 80
	// jumpStartMs is START_TIME of the JOAN UP (0x1A) row: the force starts
	// that long after the action begins (STD.SET JOAN = 50 ms) [C i18]. A row
	// found in the table overrides it.
	jumpStartMs = 50
	// downAttackReach2 is the squared reach of the down attack scan (3600 =
	// 60 units, 0x9CFC28) [C 0x4363A0].
	downAttackReach2 = 3600
)

// heroJump is the jump key state (ctl+0x9E hold) and the delayed launch force
// slot of 0x505CC0: vertical force fz applied for jumpForceMs from clock +
// START_TIME. Everything counts in ms of the frame dt so the arc does not
// depend on the frame length.
type heroJump struct {
	holdMs   int     // ctl+0x9E: ms the key has been held
	held     bool    // the key was down last frame
	pending  bool    // launched, waiting for START_TIME
	delayMs  int     // ms until the force starts
	forceMs  int     // ms of force left
	fz       float32 // vertical launch force (engine force units)
	gLevel   float32 // unit+0x243: integer GravityLevel from animscr.res (0x504010)
	airborne bool    // jumpPhase was set by this state
	// steer is the air-steer handshake ctl+0xA6 of 0x4352F0: 1 while rising,
	// 2 once descending (vz <= 0) with the hero able to act, 0 after the one
	// eased turn (airSteer).
	steer int
}

// actionGravityLevel mirrors 0x504010 (dis 0x504110..0x504133): reads
// animscr+0x48 (GravityLevel, default 3.0 from 0x419320) and truncates with
// __ftol into unit+0x243.
func actionGravityLevel(a *animation.Action) float32 {
	if a != nil && a.Hit != nil && a.Hit.GravityLevel > 0 {
		return float32(int(a.Hit.GravityLevel))
	}
	return physics.DefaultGravityLevel
}

// active reports a launch in progress (the body must be stepped).
func (j *heroJump) active() bool { return j.airborne }

// jumpImpulseOf is the vertical force for a hold: 5000 + 5000 *
// min(hold, JUMPMAXD) / JUMPMAXD [C 0x437B60].
func (ps *playSession) jumpImpulseOf(holdMs int) float32 {
	return physics.JumpImpulse(holdMs, ps.cb.jumpMaxD)
}

// heroJumpKey accumulates the hold while the jump key is down and launches on
// release with hold > 0, or once the hold reaches JUMPMAXD. A launch that fails
// its gates resets the hold [C h1 2.1, 0x437B60 tail].
func (ps *playSession) heroJumpKey(f *input.Frame, dtMs int) bool {
	j := &ps.jump
	down := f.IsDown(input.ActJump)
	if down {
		j.holdMs += max(dtMs, 1)
		j.held = true
		if j.holdMs < ps.cb.jumpMaxD {
			return false
		}
	} else if !j.held || j.holdMs == 0 {
		j.held = false
		return false
	}
	hold := j.holdMs
	j.holdMs, j.held = 0, false
	if ps.ctlMounted {
		// The hold ctl+0x9E counts in every branch, but the launch 0x437B60
		// is called only on the ctl+0xC4 == 0 side of 0x4343E0 / 0x432D30 /
		// 0x430480: a mounted hero never jumps.
		return false
	}
	return ps.heroJumpStart(hold)
}

// heroJumpStart is the launch of 0x437B60 (jumpNow): needs 0x500BA0 (can act),
// not already airborne (+0x213 != 1) and no IDLEUP/IDLEDN action. In the air
// the heading turns only through airSteer (0x4352F0, physics.AirSteer) and
// mouse look is off (0x431790 gate); the horizontal travel follows the Drive
// intent along that heading rather than a ballistic body velocity [H: the walk
// servo's 0x578 * g force is not split out of the locomotion].
func (ps *playSession) heroJumpStart(holdMs int) bool {
	if !ps.heroCanAct() || ps.jumpPhase || ps.bow.phase != bowOff {
		return false
	}
	ps.jump.fz = ps.jumpImpulseOf(holdMs)
	ps.jump.pending, ps.jump.delayMs, ps.jump.forceMs = true, jumpStartMs, jumpForceMs
	up := ps.heroRow(animation.ActionKey{Movement: "UP"})
	ps.jump.gLevel = actionGravityLevel(up)
	if up != nil {
		ps.jump.delayMs = up.Row.StartTime
		ps.current = nil
		ps.setAnim(up, false)
	}
	ps.jump.airborne, ps.jumpPhase, ps.airMs = true, true, 0
	ps.queued, ps.combo = 0, ""
	ps.cb.setGuard(int(ps.recno), false)
	return true
}

// stepBody advances the hero's vertical body over ground height gh (metres):
// gravity (-9.81 * gLevel), air drag (-0.3 * vz), and the jump force slot
// (F / mass for 80 ms) in 1 ms substeps matching 0x6A45A0 [C 0x6A45A0].
func (ps *playSession) stepBody(gh float32, dtMs int) {
	j := &ps.jump
	gLevel := j.gLevel
	if gLevel <= 0 {
		gLevel = physics.DefaultGravityLevel
	}
	rem := dtMs
	for rem > 0 {
		seg, extra := rem, float32(0)
		switch {
		case j.pending:
			seg = min(rem, max(j.delayMs, 0))
			j.delayMs -= seg
			if j.delayMs <= 0 {
				j.pending = false
			}
		case j.forceMs > 0:
			seg = min(rem, j.forceMs)
			j.forceMs -= seg
			extra = j.fz / rules.KnockMass
		}
		if seg > 0 {
			ps.body.StepJump(gh, gLevel, extra, seg)
		}
		rem -= seg
		if rem <= 0 {
			break
		}
	}
	if j.airborne && !j.pending && j.forceMs == 0 && ps.body.OnGround && ps.body.VZ == 0 {
		j.airborne, ps.jumpPhase, j.gLevel = false, false, physics.DefaultGravityLevel // landed: +0x213 returns to 0
		if ps.cb != nil {
			if act := ps.cb.actionOf(int(ps.recno)); act == 0x1D || act == 0x08 {
				// 0x501190 lines 469-477: landing from JATTACKB (0x1D) or
				// JATTBI (0x08) rewrites DOWN (0x18) to JATTBD (0x19).
				ps.heroJumpAttackLand()
			}
		}
	}
	if ps.jumpPhase {
		ps.airSteerPhase()
	}
	if ps.jumpPhase {
		ps.airMs += dtMs
	} else {
		ps.airMs = 0
	}
}

// airSteerPhase is the +0x213 == 1 block of 0x4352F0: rising sets ctl+0xA6 =
// 1; descending (vz <= 0) from 1 with the hero able to act (0x500BA0) requests
// IDLEDN (action 6, updating unit+0x243 GravityLevel) and sets ctl+0xA6 = 2
// [C: dq 0x4352F0].
func (ps *playSession) airSteerPhase() {
	j := &ps.jump
	if ps.body.VZ > 0 {
		j.steer = 1
	} else if j.steer == 1 && ps.heroCanAct() {
		j.steer = 2
		j.gLevel = actionGravityLevel(ps.heroRow(animation.ActionKey{Position: "JUMP", Movement: "IDLEDN"}))
	}
}

// airSteer is the eased turn of 0x4352F0 in the air: with ctl+0xA6 == 2 and a
// move direction, the heading moves toward the camera-relative target by at
// most 30 deg (_DAT_009CFC04) once, the horizontal velocity is re-pointed
// along it and ctl+0xA6 returns to 0. True when it turned.
func (ps *playSession) airSteer(target float32) bool {
	j := &ps.jump
	if j.steer != 2 {
		return false
	}
	steered := false
	ps.heading = physics.AirSteer(ps.heading, target, min(ps.body.VZ, 0), &steered)
	j.steer = 0
	return true
}

// ---- down attack (defend key) ---------------------------------------------

// downAttackRow is the DOWNATK row of the hero when it carries a hit script.
func (ps *playSession) downAttackRow() *animation.Action {
	row := ps.heroRow(animation.ActionKey{Position: "STAND", Movement: "DOWNATK"})
	if row == nil || row.Hit == nil {
		return nil
	}
	// 0x500D40(0x22): a player unit needs COMBOAVAIL 'Y' or the DOWN_ATTACK
	// skill taken (0x50D320(0xB)).
	if !rowAvailable(row) && !ps.skillTakenAny(skillDownAttack) {
		return nil
	}
	return row
}

// downedTargetNear is the scan of 0x4363A0: a hostile unit in 0x40-0x42 or
// 0x29 that has not been down-hit yet, whose bearing lies in the action's hit
// script angle span (+0x40..+0x44, wrap-aware) within 60 units.
func (cb *combatSim) downedTargetNear(me *cunit, hs *animation.HitScript) bool {
	lo, hi := float32(hs.StartHorizontalAngle), float32(hs.EndHorizontalAngle)
	if hi < lo {
		lo, hi = hi, lo
	}
	for _, rec := range cb.order {
		o := cb.units[rec]
		if o == me || o.downHit || !cb.alive(o) {
			continue
		}
		if a := o.action; a != 0x40 && a != 0x41 && a != 0x42 && a != 0x29 {
			continue
		}
		if !cb.hostile(me, o) {
			continue
		}
		a, b := cb.pos(me), cb.pos(o)
		dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
		if dx*dx+dy*dy+dz*dz > downAttackReach2 {
			continue
		}
		ang := cb.relAngle(me, o)
		if (ang >= lo && ang <= hi) || (ang-360 >= lo && ang-360 <= hi) || (ang+360 >= lo && ang+360 <= hi) {
			return true
		}
	}
	return false
}

// heroDownAttackAvailable is the whole gate of 0x4363A0 plus 0x500D40(0x22).
func (ps *playSession) heroDownAttackAvailable() bool {
	cu := ps.heroCU()
	if cu == nil || !ps.heroCanAct() || ps.jumpPhase || ps.bow.phase != bowOff {
		return false
	}
	switch cu.action {
	case 0x2B, 0x2D, 0x3A: // guard / guard / reeling: no down attack
		return false
	}
	row := ps.downAttackRow()
	return row != nil && ps.cb.downedTargetNear(cu, row.Hit)
}

// heroDownAttackKey starts the down attack from the defend key.
func (ps *playSession) heroDownAttackKey() bool {
	if !ps.heroDownAttackAvailable() {
		return false
	}
	return ps.heroDownAttack()
}

// ---- mounted attacks (0x43CA90) ---------------------------------------------

// heroMountedAttack is 0x43CA90: action 0x49 H_ATTACK, 'A' (0x41) light and 'B'
// (0x42) heavy. Light needs no row check; heavy needs the row, the requirement
// gate (0x416ED0 COMBOAVAIL 'Y' or the HORSE_ATTACK_B skill 0x50D3D0(0x10,0)) and pays
// ENERGY_PT * epConsume / 100 for a unit with equipment, EP >= cost. Neither
// starts while airborne (+0x213 == 1).
func (ps *playSession) heroMountedAttack(heavy bool) bool {
	cb, cu := ps.cb, ps.heroCU()
	if cu == nil || !cb.alive(cu) || cb.heroLocked() || !cb.mounted(cu) || ps.jumpPhase {
		return false
	}
	if cb.heroSwing() != nil && !cb.clipDone(cu) {
		return false
	}
	key := animation.ActionKey{Movement: "H_ATTACK", Combo: "A"}
	if heavy {
		key.Combo = "B"
	}
	row := ps.heroRow(key)
	if heavy {
		if row == nil || !rowAvailable(row) && ps.skillValue(skillHorseAttackB) == 0 {
			return false
		}
		cost := rules.RushCost(row.Row.EnergyPt, cb.epConsume(cu), cb.equipment(cu) != nil)
		if cost > cu.ep {
			return false
		}
		cu.ep -= cost
		cb.syncRecord(cu)
	} else if row == nil {
		return false
	}
	ps.queued, ps.combo = 0, key.Combo
	ps.heroStart(row, 0x49)
	return true
}

// ---- character switch (0x432300) --------------------------------------------

// heroTypeCodes are the four controllable hero types in the switch order
// (s_JOAN_OF_ARC table at 0x9F8B10, stride 0x104; static, i56 r3) [C].
var heroTypeCodes = [4]string{"JOAN_OF_ARC", "JEAN_DE_METZ", "LAHIRE", "ALENCON"}

// heroTypeIndex is the index of a unit type code in heroTypeCodes, -1 if it is
// none of the four (the switch then does nothing).
func heroTypeIndex(code string) int {
	for i, c := range heroTypeCodes {
		if strings.EqualFold(code, c) {
			return i
		}
	}
	return -1
}

// switchTarget resolves switch_controllable_unit(arg) (0x432300): 0 cycles to
// the next hero type (wrapping, the current one last) whose unit exists and is
// eligible; n > 0 picks the n-th type directly (one-based), refusing the
// current type and the current unit. It returns the recno or 0. Both need the
// unit alive, byte +0x2F == 0 and +0x114 != -1; the cycle also needs the
// prisoner byte +0x2E1 == 0 (dis 0x43244B) and onMap(pos) (0x717A90, nil:
// true) (0x432300 l.38-58, l.130-140).
func (cb *combatSim) switchTarget(arg int, find func(typeCode string) int, onMap func(p [3]float32) bool) int {
	cur := cb.units[cb.hero]
	if cur == nil {
		return 0
	}
	ci := heroTypeIndex(cur.code)
	if ci < 0 {
		return 0
	}
	ok := func(code string) int {
		rec := find(code)
		if rec == 0 || rec == cb.hero {
			return 0
		}
		u := cb.units[rec]
		if u != nil && !cb.alive(u) {
			return 0
		}
		if r := cb.record(&cunit{rec: rec}); r != nil && (r.Raw[0x2F] != 0 || rdI32(r.Raw[:], unitOffNoDelete) == -1) {
			return 0
		}
		return rec
	}
	if arg == 0 {
		for i := (ci + 1) & 3; i != ci; i = (i + 1) & 3 {
			rec := ok(heroTypeCodes[i])
			if rec == 0 {
				continue
			}
			if r := cb.record(&cunit{rec: rec}); r != nil && r.Raw[unitOffPrisoner] != 0 {
				continue
			}
			if u := cb.units[rec]; u != nil && onMap != nil && !onMap(cb.pos(u)) {
				continue
			}
			return rec
		}
		return 0
	}
	if arg < 1 || arg > 4 || arg-1 == ci {
		return 0
	}
	return ok(heroTypeCodes[arg-1])
}
