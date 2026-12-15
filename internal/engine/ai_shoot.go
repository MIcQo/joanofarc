package engine

import (
	"math"
	"strings"

	"joanofarc/internal/ai"
	"joanofarc/internal/animation"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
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
// [H] (i57 r38). A missing clip in the chain is skipped to the next step [H] (i57 r38); a unit
// without a SHTLOAD clip plays SHTOUT directly (the port's old path). The aim
// test is shotHigh (the hand bone origin and the 0x4945C0 launch solve).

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
	// Order cancellation tests the shot action, including the draw.
	en.action, _ = animation.ActionID(move)
	rt.playClip(en, act, false)
	return true
}

// shotHigh is the aim test of 0x7C7AB0 [C: dq 0x7C7AB0 l.286-308 and
// l.448-472; i56 D6, whose "dir = target - origin" is corrected here]. For a
// non-hero unit with a valid unit target (+0x2DB) the vector is the launch
// solve 0x4945C0(family) -> 0x496D40 from the hand node to the target's feet
// (+0xE..+0x16), normalised; z >= 0.1 (0x9D5340) is the high variant:
//   - SHTLOAD end (case 0x30, fam 1 = the PROJ block of THROWI, floor 0.25):
//     the node is the ammo type's attach bone (+10, 0x5BA160 -> 0x5CF8F0,
//     origin through the bone matrix +0x58); no hand-item test;
//   - SHTLOAD2 end (case 0x32, fam 0 = the ARW block, floor 0): needs the
//     hand item (+0x1BD); the node is the bolt's bone (+0x9E). The shipped
//     ARW block has MXD 0 and AV 0, so the solve is 0/0 and the vector NaN;
//     the x87 test (fcomps; test ah,1) takes the low branch: a crossbow unit
//     always holds SHTIDLE [C: dis 0x7C92BA].
//
// An item target (+0x2DD) or no target leaves the vector zero: SHTIDLE.
// The node is the rig bone of the drawn actor at the step (pose sampled
// once, only at the chain transition) [S: bone world origin = node matrix
// +0x58 translation].
func (rt *aiRuntime) shotHigh(en *aiEnt, fam int) bool {
	t := rt.ents[en.shot.unit]
	if en.shot.unit == 0 || t == nil || rt.cb == nil {
		return false
	}
	cu := rt.cb.get(en.rec)
	if cu == nil {
		return false
	}
	ammo, ok := rt.cb.slotItem(rt.cb.equipment(cu), eqAmmo)
	if fam == physics.FamARW && (!ok || ammo.count <= 0) {
		return false // case 0x32: no hand item, zero vector
	}
	from := rt.stagePos(en)
	if ok {
		bone, _ := itemAttachBone(ammo.def.AttachBoneName)
		if fam == physics.FamARW {
			bone = crossbowBoneTag3
		}
		if p, found := boneWorld(en.act, bone); found {
			from = p
		}
	}
	floor := float32(0)
	if fam == physics.FamPROJ {
		floor = physics.ElevationFloor["PROJ"]
	}
	return shotAimHigh(rt.cb.projs[physics.FamilyNames[fam]], floor, from, rt.stagePos(t))
}

// shotAimHigh is the 0x496D40 solve from from to to, normalised: z >= 0.1.
// A NaN vector (the 0/0 of a block without range or speed) is low.
func shotAimHigh(p resources.ProjectileParams, floor float32, from, to [3]float32) bool {
	v := physics.SolveLaunch(p, floor, from, to).Velocity
	n := float32(math.Sqrt(float64(v[0])*float64(v[0]) + float64(v[1])*float64(v[1]) + float64(v[2])*float64(v[2])))
	return v[2]/n >= shotIdleAimZ
}

// boneWorld is the stage position of bone of actor a in its current pose:
// the actor frame T(pos)·Rz(heading) applied to the bone's model-space
// origin. ok is false without a rig, pose or such bone.
func boneWorld(a *missionActor, bone string) ([3]float32, bool) {
	if a == nil || a.char == nil || a.char.Rig == nil || a.anim == nil {
		return [3]float32{}, false
	}
	m, ok := animation.Attachment(a.char.Rig, a.anim.Pose(), bone)
	if !ok {
		return [3]float32{}, false
	}
	return actorPoint(a, m), true
}

// boneWorldIndex is boneWorld for a rig bone index (-1: none).
func boneWorldIndex(a *missionActor, bone int) ([3]float32, bool) {
	if a == nil || bone < 0 || a.char == nil || a.char.Rig == nil || a.anim == nil {
		return [3]float32{}, false
	}
	pose := a.anim.Pose()
	if bone >= len(pose) {
		return [3]float32{}, false
	}
	return actorPoint(a, pose[bone]), true
}

// actorPoint is the stage position of the model-space origin of m.
func actorPoint(a *missionActor, m animation.Affine) [3]float32 {
	r := float64(a.heading) * math.Pi / 180
	c, s := float32(math.Cos(r)), float32(math.Sin(r))
	x, y := m[0][3], m[1][3]
	return [3]float32{a.pos[0] + c*x - s*y, a.pos[1] + s*x + c*y, a.pos[2] + m[2][3]}
}

// shotIdle plays SHTIDLE / SHTIDLEH, or goes straight to the release step
// when the unit has neither; fam is the 0x4945C0 family of the step that
// ended (PROJ after SHTLOAD, ARW after SHTLOAD2).
func (rt *aiRuntime) shotIdle(en *aiEnt, fam int) {
	en.shot.high = rt.shotHigh(en, fam)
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
			rt.cb.shootItem(en.rec, s)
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

// shotAction reports whether act is one of the 0x7C7AB0 / 0x4BD090 shot chain
// action ids (SHTLOAD 0x30, SHTLOAD2 0x32, SHTOUT 0x33, SHTIDLE 0x36, SHTOUTH
// 0x38, SHTIDLEH 0x39).
func shotAction(act int) bool {
	switch act {
	case 0x30, 0x32, 0x33, 0x36, 0x38, 0x39:
		return true
	}
	return false
}

// stepShot advances en's shot chain one tick (0x7C7AB0).
func (rt *aiRuntime) stepShot(en *aiEnt) {
	if en.shot.move == "" || en.act == nil || en.act.anim == nil {
		return
	}
	move, left, ok := rt.shotClips.shotClipState(en.act)
	if !ok || move != en.shot.move {
		en.shot = shotChain{} // another action replaced the clip (a hit, a fall)
		en.attacking = false
		if shotAction(en.action) {
			en.action = aiActionIdle
		}
		return
	}
	switch move {
	case "SHTLOAD":
		if left <= 0 {
			if !en.shot.xbow || !rt.shotPlay(en, "SHTLOAD2") {
				rt.shotIdle(en, physics.FamPROJ)
			}
		}
	case "SHTLOAD2":
		if left <= 0 {
			rt.shotIdle(en, physics.FamARW)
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

// shootItem launches s's shot at an item target (+0x2DD): families 1-5 aim
// through aimAtItem (0x5133E0), an arrow at the item position.
func (cb *combatSim) shootItem(shooter int, it *structure.Structure) bool {
	s := cb.units[shooter]
	if s == nil || s.ranged == 0 || it == nil {
		return false
	}
	if fam := cb.shotFamily(s); fam != physics.FamARW {
		return cb.launchShot(s, fam, cb.aimAtItem(s, it, fam))
	}
	cb.launchArrow(s, cb.structLocal(it.Pos))
	return true
}
