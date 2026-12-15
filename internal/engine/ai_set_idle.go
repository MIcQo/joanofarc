package engine

import (
	"math"

	"joanofarc/internal/animation"
)

// The idle request 0x508B90(0, 1), its variant pick 0x429EC0, the stop skid
// 0x4533E0 and the action start 0x501190 for AI units, with the original's
// draw counts on the gameplay generator (0xA45FA8).

// Unit record fields read by 0x508B90.
const (
	unitOffRidden     = 0x1E6 // i32 rider recno of a horse (0x482930)
	unitOffLinkUnit   = 0x1F9 // i32 linked unit (0x508F80)
	unitOffLadder     = 0x1FD // i32 ladder link
	unitOffBatMode    = 0x167 // i32 is_idle_mode / is_attack_mode (i23 A4)
	unitOffSkidFlag   = 0x356 // u8 set by 0x4533E0 on rider and mount
	unitOffRideFlag   = 0x1F1 // i32 cleared by 0x4533E0
	rand01Scale       = 0x38000100
	actIdle, actIdle6 = 1, 6
)

// rand01 is 0x590660: one 0x5905A0 step (the 15-bit LCG value) times the
// float at 0x9D8C10 (0x38000100, 1/32767), on the x87 then stored as a
// float. Without a generator (test rigs) it returns 1.
func (rt *aiRuntime) rand01() float32 {
	if rt.rng == nil {
		return 1
	}
	return float32(float64(rt.rng.Next15()) * float64(math.Float32frombits(rand01Scale)))
}

// unitAction is unit +0x215 for the port: the combat sim's action when it
// runs one, else the order runner's.
func (rt *aiRuntime) unitAction(en *aiEnt) int {
	if rt.cb != nil {
		if c := rt.cb.actionOf(en.rec); c != 0 {
			return c
		}
	}
	return en.action
}

// actionName is the MOVEMENT name of an action id (the 0x415820 table).
func actionName(id int) string {
	for n, v := range animation.ActionNames() {
		if v == id {
			return n
		}
	}
	return ""
}

// startAction is 0x501190(id, 0, 1) on an AI unit: the action is stored and
// its clip starts through 0x4FF9F0, which restarts only a clip that differs
// from the running one or has ended, so the idle start draw rand(5) (ids 1 /
// 4 / 7, clipStart) happens only then. A unit without a row for the action
// keeps its clip; ids 1 / 4 / 7 still draw. The linked unit mirrors it (0x459970).
func (rt *aiRuntime) startAction(en *aiEnt, id int) {
	if rt.reactionOwnsClip(en.act) {
		return
	}
	en.action = id
	// The port keeps +0x215 in two places: a combat action (swing, reaction)
	// on the combat unit, the rest here. The new action replaces the combat
	// one, as 0x501190 overwrites +0x215.
	if rt.cb != nil {
		if cu := rt.cb.units[en.rec]; cu != nil && cu.action != 0 {
			cu.sw, cu.action = nil, 0
		}
	}
	a := en.act
	if a == nil || a.anim == nil {
		return
	}
	var act *animation.Action
	if id == actIdle {
		act = a.idle
	} else if n := actionName(id); n != "" {
		act = clipFor(a, animation.ActionKey{Movement: n})
		if act == nil {
			act = clipFor(a, animation.ActionKey{Position: "STAND", Movement: n})
		}
	}
	if act == nil {
		// 0x4FF9F0 switches on the action id, not the row: IDLE / IDLE_BAT /
		// IDLE_T draw their start offset even when the type has no row.
		if id == 1 || id == 4 || id == 7 {
			rt.Rand(5)
		}
		return
	}
	if _, c, ok := a.anim.Clip(); ok && c.Name == act.Clip.Name && !a.anim.Finished() {
		return
	}
	a.anim.Play(act.Library, act.Clip, clipStart(a.anim, act, animation.LoopForAction(id), false, rt.Rand, rt.ps != nil && rt.ps.isMain(a.recno)))
	if rt.ps != nil {
		rt.ps.mirrorAction(en.rec, act)
	}
}

// idleVariant is 0x429EC0 on unit en: r = 0x590660(); r <= IDLE2_CH ->
// IDLE2 (2); else r <= IDLE3_CH -> IDLE3 (3); else IDLE (1); then 0x501190.
func (rt *aiRuntime) idleVariant(en *aiEnt) {
	i2, i3 := rt.idle2Ch, rt.idle3Ch
	if i2 == 0 && i3 == 0 {
		i2, i3 = defIdle2Ch, defIdle3Ch
	}
	r := rt.rand01()
	switch {
	case !(i2 < r):
		rt.startAction(en, 2)
	case !(i3 < r):
		rt.startAction(en, 3)
	default:
		rt.startAction(en, actIdle)
	}
}

// recRaw is the unit record of rec (nil when the slot is empty).
func (rt *aiRuntime) recRaw(rec int) []byte {
	if rt.ps == nil || rt.ps.mp == nil || rt.ps.mp.ents == nil {
		return nil
	}
	if u, ok := rt.ps.mp.ents.Units.Get(int32(rec)); ok {
		return u.Raw[:]
	}
	return nil
}

// setIdle is 0x508B90(0, 1) [C dq 0x508B90]: nothing when 0x508AB0 holds
// (moveReady); a rider (+0x1E2) takes H_IDLE 0x43 and its mount runs
// 0x429EC0; a ridden horse (+0x1E6) runs 0x429EC0; a unit with a linked unit
// (+0x1F9) takes 6 from 5 / 0x1A, then IDLE_BAT 4 (+0x167 in {1, 2}) or IDLE
// 1, and the linked unit CA_IDLE 0x68; a linked unit (+0x1F5) takes 0x68 and
// its host IDLE 1; on a ladder (+0x1FD) 0x59 / 0x5D / 0x5E / 0x63 / 0x66 ->
// C_IDLE_A 0x59 and 0x5A / 0x5B / 0x5F / 0x61 -> C_IDLE_B 0x5A; otherwise 5 /
// 0x1A -> IDLEDN 6, 8 / 0x1D / 6 unchanged, +0x167 in {1, 2} -> IDLE_BAT 4,
// prisoner (+0x2E1, 0x432B90) with +0x2E2 -> IDLE_T 7, else IDLE 1.
func (rt *aiRuntime) setIdle(en *aiEnt) {
	if rt.moveReady(en) {
		return
	}
	raw := rt.recRaw(en.rec)
	if raw == nil {
		return
	}
	act := rt.unitAction(en)
	mode := rdI32(raw, unitOffBatMode)
	if m := rdI16(raw, unitOffMount); m != 0 {
		rt.startAction(en, 0x43)
		if me := rt.ents[m]; me != nil && rt.recRaw(m) != nil {
			rt.idleVariant(me)
		}
		return
	}
	if rdI32(raw, unitOffRidden) != 0 {
		rt.idleVariant(en)
		return
	}
	if l := rdI32(raw, unitOffLinkUnit); l != 0 {
		if act == 5 || act == 0x1A {
			rt.startAction(en, actIdle6)
		}
		if mode == 1 || mode == 2 {
			rt.startAction(en, 4)
		} else {
			rt.startAction(en, actIdle)
		}
		if le := rt.ents[l]; le != nil && rt.recRaw(l) != nil {
			rt.startAction(le, 0x68)
		}
		return
	}
	if host := rdI32(raw, unitOffLinkHost); host != 0 {
		rt.startAction(en, 0x68)
		if he := rt.ents[host]; he != nil && rt.recRaw(host) != nil {
			rt.startAction(he, actIdle)
		}
		return
	}
	if rdI32(raw, unitOffLadder) != 0 {
		switch act {
		case 0x59, 0x5D, 0x5E, 0x63, 0x66:
			rt.startAction(en, 0x59)
		case 0x5A, 0x5B, 0x5F, 0x61:
			rt.startAction(en, 0x5A)
		}
		return
	}
	switch {
	case act == 5 || act == 0x1A:
		rt.startAction(en, actIdle6)
	case act == 8 || act == 0x1D || act == 6:
	case mode == 1 || mode == 2:
		rt.startAction(en, 4)
	case raw[unitOffPrisoner] != 0 && raw[unitOffPrisoner2] != 0:
		rt.startAction(en, 7)
	default:
		rt.startAction(en, actIdle)
	}
}

// stopSkid is 0x4533E0 on the rider en [C dq 0x4533E0]: with a valid mount
// (+0x1E2) r = 0x590660() is drawn and +0x1F1 = 0; a mount in WALK 0x0A /
// MOVE_B 0x10 takes IDLE 1 and the rider H_IDLE 0x43 (the horse body
// velocity +0x142.. zeroing and walk slot +0x260 = -1.0 have no port state:
// port AI bodies carry no velocity); a mount in RUN 0x0B
// / TIPTOE 9 takes STOP_B 0x3F with the rider H_STOP_B 0x47 when STOP_CC < r,
// else STOP 0x3E with H_STOP 0x48; in those four actions both units get
// +0x356 = 1. The 0x501190 calls run on the rider first, then the mount
// (ECX order of dis 0x4533E0).
func (rt *aiRuntime) stopSkid(en *aiEnt) {
	raw := rt.recRaw(en.rec)
	if raw == nil {
		return
	}
	m := rdI16(raw, unitOffMount)
	mraw := rt.recRaw(m)
	if m == 0 || mraw == nil {
		return
	}
	me := rt.ents[m]
	r := rt.rand01()
	wrI32(raw, unitOffRideFlag, 0)
	mact := 0
	if me != nil {
		mact = rt.unitAction(me)
	}
	switch mact {
	case 0x0A, 0x10:
		rt.startAction(en, 0x43)
		if me != nil {
			rt.startAction(me, actIdle)
		}
	case 0x0B, 9:
		if stopCC < r {
			rt.startAction(en, 0x47)
			if me != nil {
				rt.startAction(me, 0x3F)
			}
		} else {
			rt.startAction(en, 0x48)
			if me != nil {
				rt.startAction(me, 0x3E)
			}
		}
	default:
		return
	}
	raw[unitOffSkidFlag] = 1
	mraw[unitOffSkidFlag] = 1
}
