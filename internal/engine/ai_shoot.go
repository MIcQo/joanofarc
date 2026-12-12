package engine

import (
	"math"
	"strings"

	"joanofarc/internal/ai"
	"joanofarc/internal/animation"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/physics"
	"joanofarc/internal/rules"
)

// AI SHOOT order and shot chain.
//
// The SHOOT executor 0x4BD090 (order 2) does not play SHTOUT itself. Not yet
// started (+0x2A == 0) and ready (0x508AB0), it takes the target: p1 = 1 a
// unit (+0x2DB, +0x2DD cleared), p1 = 2 an item (+0x2DD, +0x2DB cleared);
// a valid target must lie within [-10, 10] degrees of the facing (0x505960 /
// 0x5059B0), otherwise the order waits (no turn of its own). An invalid
// target is cleared and the shot goes on. It then clears +0x233 / +0x227,
// starts SHTLOAD 0x30 through 0x501190 and marks itself started; started,
// it ends once the unit is ready again (0x508AB0 != 0). A unit in 0x40-0x42,
// 0x3C, 0x29 or 0x4E ends the order at once.
//
// The chain is the clip-end machine 0x7C7AB0 (l.286-600), for every unit:
//   - SHTLOAD end: a crossbow in slot B (item type 0xC) plays SHTLOAD2 0x32,
//     any other unit SHTIDLE 0x36, or SHTIDLEH 0x39 when the aim direction's
//     z is >= 0.1 (_DAT_009D5340);
//   - SHTLOAD2 end: SHTIDLE / SHTIDLEH by the same test;
//   - SHTIDLE / SHTIDLEH end: SHTOUT 0x33 / SHTOUTH 0x38;
//   - SHTOUT / SHTOUTH: the shot leaves (0x4EA700 / 0x431480) once the clip
//     time left is <= releaseLeftMs; at the clip end the unit idles.
//
// The chain runs from the unit's action state, not from the order: in the
// original the queue may drop the SHOOT order by its deadline while the
// actions go on. The port keeps the order queued while the chain runs (it
// is not expired) so the think does not start another order over the clips
// [H]. A missing clip in the chain is skipped to the next step [H]; a unit
// without a SHTLOAD clip plays SHTOUT directly (the port's old path). The aim
// test uses the direction from the unit's position, not the hand point [H].

// shotChain is a unit's running 0x7C7AB0 shot actions.
type shotChain struct {
	move   string // "" none, else one of shotMoves
	unit   int    // +0x2DB target unit (0 none)
	item   int    // +0x2DD target item (0 none)
	fired  bool
	xbow   bool
	high   bool // SHTIDLEH / SHTOUTH
	missed bool // the target was invalid when the order started
}

// shotIdleAimZ is _DAT_009D5340 (0.1): the aim direction z at and above
// which the high idle / release variants are used.
const shotIdleAimZ = 0.1

// shotReadyAction is 0x508AB0 for the port's combat actions: no reaction,
// fall, stand-up or death is running and no shot chain [H: the original
// tests the action ids 1-6, 8, 0x43, 0x59, 0x5A].
func (rt *aiRuntime) shotReady(en *aiEnt) bool {
	if en.shot.move != "" {
		return false
	}
	cu := rt.cb.get(en.rec)
	return cu == nil || cu.action == 0
}

// shootOrder is 0x4BD090.
func (rt *aiRuntime) shootOrder(en *aiEnt, o *ai.Order) {
	a := en.act
	if cu := rt.cb.get(en.rec); cu != nil {
		switch {
		case rules.InDownState(cu.action), cu.action == rules.ActionStandUp, cu.action == rules.ActionDownAttacked, cu.action == rules.ActionHDrop:
			rt.pop(en)
			return
		}
	}
	if en.started {
		if rt.shotReady(en) {
			rt.pop(en)
		}
		return
	}
	if !rt.shotReady(en) {
		if rt.cb.dead(en.rec) {
			rt.pop(en)
		}
		return
	}
	ch := shotChain{}
	switch o.P[0] {
	case 1:
		if t := rt.ents[o.P[1]]; t != nil && o.P[1] != 0 {
			ch.unit = o.P[1]
			rel := wrap180(rt.heading(en) - physics.HeadingTo(rt.stagePos(en), rt.stagePos(t)))
			if rel < -10 || rel > 10 {
				return // waits for the facing (the TURN order is the AI's)
			}
		} else {
			ch.missed = true
		}
	case 2:
		if s := rt.structByID(o.P[1]); s != nil {
			ch.item = o.P[1]
			rel := wrap180(rt.heading(en) - physics.HeadingTo(rt.stagePos(en), rt.structStage(s.Pos)))
			if rel < -10 || rel > 10 {
				return
			}
		} else {
			ch.missed = true
		}
	}
	en.started = true
	cu := rt.cb.get(en.rec)
	if cu == nil || cu.ranged == 0 {
		rt.pop(en)
		return
	}
	if bow, ok := rt.cb.slotItem(rt.cb.equipment(cu), eqBow); ok {
		ch.xbow = strings.Contains(strings.ToUpper(bow.def.ItemType), "CROSSBOW") // item type 0xC
	}
	a.mover = nil
	en.attacking, en.action = true, aiActionAttack
	en.shot = ch
	if !rt.shotPlay(en, "SHTLOAD") {
		// No SHTLOAD clip: the shot leaves at the SHTOUT start (old path).
		rt.shotFire(en)
		if !rt.shotPlay(en, "SHTOUT") {
			en.shot = shotChain{}
		}
		en.shot.fired = true
	}
}

// shotPlay starts the chain step move; false when the unit has no clip.
func (rt *aiRuntime) shotPlay(en *aiEnt, move string) bool {
	act := clipFor(en.act, animation.ActionKey{Movement: move})
	if act == nil {
		return false
	}
	en.shot.move = move
	rt.playClip(en, act, false)
	return true
}

// shotHigh is the aim test of 0x7C7AB0 case 0x30/0x32: the normalised
// direction to the target has z >= 0.1.
func (rt *aiRuntime) shotHigh(en *aiEnt) bool {
	from := rt.stagePos(en)
	var to [3]float32
	switch {
	case en.shot.unit != 0 && rt.ents[en.shot.unit] != nil:
		to = rt.stagePos(rt.ents[en.shot.unit])
	case en.shot.item != 0 && rt.structByID(en.shot.item) != nil:
		to = rt.structStage(rt.structByID(en.shot.item).Pos)
	default:
		return false
	}
	dx, dy, dz := float64(to[0]-from[0]), float64(to[1]-from[1]), float64(to[2]-from[2])
	l := math.Sqrt(dx*dx + dy*dy + dz*dz)
	return l > 0 && dz/l >= shotIdleAimZ
}

// shotIdle plays SHTIDLE / SHTIDLEH, or goes straight to the release step
// when the unit has neither.
func (rt *aiRuntime) shotIdle(en *aiEnt) {
	en.shot.high = rt.shotHigh(en)
	mv := "SHTIDLE"
	if en.shot.high {
		mv = "SHTIDLEH"
	}
	if rt.shotPlay(en, mv) || en.shot.high && rt.shotPlay(en, "SHTIDLE") {
		return
	}
	rt.shotOut(en)
}

// shotOut plays SHTOUT / SHTOUTH; a unit with neither fires and ends.
func (rt *aiRuntime) shotOut(en *aiEnt) {
	if en.shot.high && rt.shotPlay(en, "SHTOUTH") || rt.shotPlay(en, "SHTOUT") {
		return
	}
	rt.shotFire(en)
	rt.shotEnd(en)
}

// shotFire launches the shot at the chain's target (0x4EA700 / 0x431480).
// A chain without a valid target launches nothing [H: the original fires
// toward its stored aim point].
func (rt *aiRuntime) shotFire(en *aiEnt) {
	en.shot.fired = true
	switch {
	case en.shot.unit != 0 && rt.ents[en.shot.unit] != nil:
		rt.cb.shoot(en.rec, en.shot.unit)
	case en.shot.item != 0:
		if s := rt.structByID(en.shot.item); s != nil {
			rt.cb.shootAt(en.rec, rt.structStage(s.Pos))
		}
	}
}

// shotEnd is the SHTOUT end: the unit idles (0x508B90) and is ready again.
func (rt *aiRuntime) shotEnd(en *aiEnt) {
	en.shot = shotChain{}
	en.attacking, en.action = false, aiActionIdle
	if a := en.act; a != nil && a.idle != nil && !rt.idlePlaying(a) {
		rt.playIdle(en)
	}
}

// stepShot advances en's shot chain one tick (0x7C7AB0).
func (rt *aiRuntime) stepShot(en *aiEnt) {
	if en.shot.move == "" || en.act == nil || en.act.anim == nil {
		return
	}
	move, left, ok := rt.shotClips.shotClipState(en.act)
	if !ok || move != en.shot.move {
		en.shot = shotChain{} // another action replaced the clip (a hit, a fall)
		return
	}
	switch move {
	case "SHTLOAD":
		if left <= 0 {
			if !en.shot.xbow || !rt.shotPlay(en, "SHTLOAD2") {
				rt.shotIdle(en)
			}
		}
	case "SHTLOAD2":
		if left <= 0 {
			rt.shotIdle(en)
		}
	case "SHTIDLE", "SHTIDLEH":
		if left <= 0 {
			rt.shotOut(en)
		}
	case "SHTOUT", "SHTOUTH":
		cu := rt.cb.get(en.rec)
		rel := releaseLeftMs(0, false, en.shot.xbow)
		if cu != nil {
			rel = releaseLeftMs(specialKind(cu.special), false, en.shot.xbow)
		}
		if !en.shot.fired && left <= rel {
			rt.shotFire(en)
		}
		if left <= 0 {
			rt.shotEnd(en)
		}
	}
}

// structByID is the live structure of item recno id (nil when gone).
func (rt *aiRuntime) structByID(id int) *structure.Structure {
	if rt.cb == nil || rt.cb.structs == nil || id == 0 {
		return nil
	}
	s := rt.cb.structs.Get(id)
	if s == nil || s.Removed {
		return nil
	}
	return s
}

// structStage converts a structure (world) position to the stage frame.
func (rt *aiRuntime) structStage(p [3]float32) [3]float32 {
	if rt.ps != nil && rt.ps.mp != nil && rt.ps.mp.stage != nil {
		o := rt.ps.mp.stage.Origin
		return [3]float32{p[0] - o[0], p[1] - o[1], p[2]}
	}
	return p
}

// shootAt launches s's shot at a stage point (an item target).
func (cb *combatSim) shootAt(shooter int, to [3]float32) bool {
	s := cb.units[shooter]
	if s == nil || s.ranged == 0 {
		return false
	}
	if fam := cb.shotFamily(s); fam != physics.FamARW {
		return cb.launchShot(s, fam, to)
	}
	cb.launchArrow(s, to)
	return true
}
