package engine

import (
	"joanofarc/internal/animation"
	"joanofarc/internal/audio"
	"joanofarc/internal/input"
	"joanofarc/internal/physics"
	"joanofarc/internal/rules"
)

// The controlled hero's action set (M9 T4): energy attack 0x1E, rush 0x53,
// jump attacks 0x1C(D) / 0x1D, down attack 0x22, the bow, and the potion keys
// [C i16 Q4.1-Q4.4, i23 sections 2-3]. Costs scale with the EP_CONSUME
// enhancer (epConsume starts at 100).

const (
	// rushTapMs is the double-tap window of ctl+0x82/+0x86 (300 ms) [C h1].
	rushTapMs = 300
	// jumpAttackGateMs: a jump-phase light attack needs more than 50 ms since
	// the last jump-phase stamp (U+0x351) [C i16 Q4.3].
	jumpAttackGateMs = 50
)

// heroCU is the controlled hero's combat unit.
func (ps *playSession) heroCU() *cunit { return ps.cb.get(int(ps.recno)) }

// heroCanAct is 0x500BA0: first gate now >= stamp(+0x20F) + CLB_IDLE [C],
// then [H: alive, not reacting or down, no attack clip still playing, not
// mounted]. A never-set stamp (0) passes [H: the original compares 0 + 20 ms
// with the game clock, which is past it after the first frames].
func (ps *playSession) heroCanAct() bool {
	cu := ps.heroCU()
	if cu == nil || !ps.cb.alive(cu) || ps.cb.heroLocked() || ps.cb.mounted(cu) {
		return false
	}
	if cu.clbStamp != 0 && !physics.ClbIdleReady(int(ps.cb.clock), int(cu.clbStamp), ps.cb.clbIdle) {
		return false
	}
	return ps.cb.heroSwing() == nil || ps.cb.clipDone(cu)
}

func (ps *playSession) heroRow(k animation.ActionKey) *animation.Action {
	if ps.actions == nil {
		return nil
	}
	if a, ok := ps.actions.Find(k); ok && a.HasClip {
		return a
	}
	return nil
}

// heroStart plays an attack row as the given action and starts its hit
// resolution (0x501190 with a hit action).
func (ps *playSession) heroStart(a *animation.Action, action int) {
	ps.cb.setGuard(int(ps.recno), false)
	ps.current = nil
	ps.rootClip = true
	ps.setAnim(a, false)
	ps.rootClip = false
	ps.oneShot = true
	ps.cb.beginSwing(int(ps.recno), action, a)
}

// heroEnergyAttack is 0x437910: cost EP = ftol(epConsume * (maxEP*EGATK_MP)/100
// /100) and HP = ftol(maxHP*EGATK_HP/100); EP >= cost and HP > cost; the
// skill gate is 0x500D40(0x1E) (a player unit needs the ENGATK row's
// COMBOAVAIL 'Y') or 0x50D4B0 (the ENERGY_ATTACK skill taken); starts action
// 0x1E (ENGATK) and stamps the EP regen clock. JOAN's ENGATK row is 'N' and
// ENERGY_ATTACK_UP unlocks at level 19, so mission 1 has no energy attack.
func (ps *playSession) heroEnergyAttack() bool {
	cb, cu := ps.cb, ps.heroCU()
	if !ps.heroCanAct() || ps.jumpPhase {
		return false
	}
	row := ps.heroRow(animation.ActionKey{Position: "STAND", Movement: "ENGATK"})
	if row == nil || !rowAvailable(row) && ps.energySkillTaken() == 0 {
		return false
	}
	ep, hp := rules.EnergyAttackCost(cb.cc, cb.effMaxE(cu), cb.effMaxH(cu), cb.epConsume(cu))
	if !rules.CanEnergyAttack(cu.ep, cu.hp, ep, hp) {
		return false
	}
	cu.ep -= ep
	cu.hp -= hp
	cu.epStamp = cb.clock
	cb.syncRecord(cu)
	ps.queued, ps.combo = 0, ""
	ps.heroStart(row, 0x1E)
	return true
}

// heroRush is the rush of 0x4367C0 (action 0x53, param 4 = the forward
// double tap). The first block needs 0x500D40(0x53): the row's ENERGY_PT
// strictly below EP and, for a player unit, COMBOAVAIL 'Y' or the
// RUSH_ATTACK skill taken (0x50D320(0xC)); it costs ENERGY_PT scaled by
// epConsume for a unit with equipment, cost <= EP. When that fails, a light
// press reaches the second block, which has NO skill gate: ENERGY_PT <= EP,
// unscaled cost [C 0x4367C0; quirk: the light-key rush is open before
// RUSH_ATTACK is learned].
func (ps *playSession) heroRush(light bool) bool {
	cb, cu := ps.cb, ps.heroCU()
	if !ps.heroCanAct() || ps.jumpPhase {
		return false
	}
	row := ps.heroRow(animation.ActionKey{Position: "STAND", Movement: "RUSH"})
	if row == nil {
		return false
	}
	cost := rules.RushCost(row.Row.EnergyPt, cb.epConsume(cu), cb.equipment(cu) != nil)
	switch {
	case (rowAvailable(row) || ps.skillTakenAny(skillRushAttack)) && rules.CanRush(cu.ep, cost, row.Row.EnergyPt):
	case light && row.Row.EnergyPt <= cu.ep:
		cost = row.Row.EnergyPt
	default:
		return false
	}
	cu.ep -= cost
	cb.syncRecord(cu)
	ps.queued, ps.combo = 0, ""
	ps.heroStart(row, 0x53)
	return true
}

// heroDownAttack is order 19 (0x4BC8A0): action 0x22 needs a DOWNATK row, no
// mount and no ladder; it costs nothing. No key is bound to it in the Go
// input layer (the original issues it from the AI and a "down" keystroke).
func (ps *playSession) heroDownAttack() bool {
	if !ps.heroCanAct() || ps.jumpPhase {
		return false
	}
	row := ps.heroRow(animation.ActionKey{Position: "STAND", Movement: "DOWNATK"})
	if row == nil {
		return false
	}
	ps.queued, ps.combo = 0, ""
	ps.heroStart(row, 0x22)
	return true
}

// heroJumpAttack is the airborne branch of 0x4367C0: light = action 0x1C with
// the 'D' row once combo is empty and the jump phase is older than 50 ms;
// heavy = action 0x1D (the 'E' row, no combo/50 ms gate) costing
// ENERGY_PT * epConsume / 100 [C 0x4367C0].
func (ps *playSession) heroJumpAttack(heavy bool) bool {
	cb, cu := ps.cb, ps.heroCU()
	if !ps.jumpPhase || !ps.heroCanAct() {
		return false
	}
	if !heavy {
		if ps.combo != "" {
			return false
		}
		row := ps.heroRow(animation.ActionKey{Position: "JUMP", Movement: "ATTACK", Combo: "D"})
		if row == nil || ps.airMs <= jumpAttackGateMs {
			return false
		}
		ps.heroStart(row, 0x1C)
		return true
	}
	row := ps.heroRow(animation.ActionKey{Position: "JUMP", Movement: "JATTACKB", Combo: "E"})
	// 0x416ED0 (COMBOAVAIL 'Y') or the JUMP_ATTACK_B skill 0x50D3D0(10, 0).
	if row == nil || !rowAvailable(row) && ps.skillValue(skillJumpAttackB) == 0 {
		return false
	}
	cost := row.Row.EnergyPt * cb.epConsume(cu) / 100
	if cost > cu.ep {
		return false
	}
	cu.ep -= cost
	cb.syncRecord(cu)
	ps.jump.gLevel = actionGravityLevel(row)
	ps.heroStart(row, 0x1D)
	return true
}

// heroJumpAttackDive is 0x501190 lines 479-482: when JATTACKB (0x1D) finishes
// while still airborne, the idle request (1) is rewritten to JATTBI (0x08,
// GravityLevel 10 on JOAN) so the hero plunges toward the ground [C].
func (ps *playSession) heroJumpAttackDive() bool {
	row := ps.heroRow(animation.ActionKey{Position: "JUMP", Movement: "JATTBI"})
	if row == nil {
		return false
	}
	ps.jump.gLevel = actionGravityLevel(row)
	ps.heroStart(row, 0x08)
	return true
}

// heroJumpAttackLand is 0x501190 lines 474-477: landing from JATTACKB (0x1D)
// or JATTBI (0x08) rewrites DOWN (0x18) to JATTBD (0x19), which triggers the
// 360-degree landing AoE slam (JOAN_ATK_JUMP_B_END) [C].
func (ps *playSession) heroJumpAttackLand() bool {
	row := ps.heroRow(animation.ActionKey{Position: "STAND", Movement: "JATTBD"})
	if row == nil {
		return false
	}
	ps.queued, ps.combo = 0, ""
	ps.heroStart(row, 0x19)
	return true
}

// heroControls handles the hero's action keys in the order of the original
// controller: bow toggle and fire, potions, energy attack, then the rush and
// jump chords. It reports whether a key consumed the frame's attack presses.
func (ps *playSession) heroControls(f *input.Frame, dtMs int) bool {
	cb := ps.cb
	light, heavy := f.IsPressed(input.ActLightAttack), f.IsPressed(input.ActHeavyAttack)
	// F3/F4 work on foot and mounted (0x43C5C0 routes both keys) [C i16 Q4.7].
	if f.IsPressed(input.ActUseHPItem) {
		cb.usePotion(ps.heroCU(), true)
	}
	if f.IsPressed(input.ActUseEPItem) {
		cb.usePotion(ps.heroCU(), false)
	}
	if cu := ps.heroCU(); cu != nil && cb.mounted(cu) {
		// 0x43C5C0 -> 0x43CA90: the rider only has the lance attacks; the
		// on-foot chain never starts [C].
		if heavy {
			ps.heroMountedAttack(true)
		} else if light {
			ps.heroMountedAttack(false)
		}
		return light || heavy
	}
	// Double tap (0x430480 l.93-125): first the tap test, ctl+0x82 != 0,
	// clock - ctl+0x86 < 300 and the press edge of that key: tap 4 (forward)
	// reaches 0x4367C0 as the rush, taps 5 / 7 / 6 (back, strafe right, strafe
	// left) are the dodges 0x15 / 0x16 / 0x17 (heroDodge). Then, on any frame
	// with a keyboard event, ctl+0x82 = the first edge-pressed of keys 4..7
	// (forward, back, strafe left, strafe right) else 0, and ctl+0x86 = clock:
	// any other key press between the two taps cancels the tap. [C i51
	// 0x430480] "a keyboard event" (DAT_00A51D5E) is any action pressed this
	// frame.
	tap := false
	ps.dodgeTap = 0
	if ps.tapKey != 0 && cb.clock-ps.fwdEdgeAt < rushTapMs && f.IsPressed(ps.tapKey) {
		switch ps.tapKey {
		case input.ActMoveForward:
			ps.rushUntil = cb.clock + rushTapMs
			tap = true
		case input.ActMoveBack:
			ps.dodgeTap = input.FlickBack
		case input.ActStrafeLeft:
			ps.dodgeTap = input.FlickLeft
		case input.ActStrafeRight:
			ps.dodgeTap = input.FlickRight
		}
	}
	if anyPressed(f) {
		ps.tapKey = 0
		for _, k := range [4]input.Action{input.ActMoveForward, input.ActMoveBack, input.ActStrafeLeft, input.ActStrafeRight} {
			if f.IsPressed(k) {
				ps.tapKey = k
				break
			}
		}
		ps.fwdEdgeAt = cb.clock
	}
	// J pad (0x432D30): a double flick of the stick up at full tilt is tap 4
	// (the rush); with button A held the double flicks down / left / right
	// are taps 5 / 6 / 7, the same dodges as the keys [C i1 §5, 0x432D30
	// l.86-120].
	if ps.scheme == input.SchemeJ && f.PadOn {
		if code, dbl := ps.flick.Update(int(cb.clock), f.PadAngle(), f.PadClass(), f.IsDown(input.ActCenterCamera)); dbl {
			if code == input.FlickFwd {
				ps.rushUntil = cb.clock + rushTapMs
				tap = true
			} else {
				ps.dodgeTap = code
			}
		}
	}
	if ps.heroBow(f, light) {
		return true
	}
	// 0x437910: energy = the key or both attack keys together.
	if f.IsPressed(input.ActEnergyAttack) || light && heavy {
		if ps.heroEnergyAttack() {
			return true
		}
	}
	// 0x4363A0(defend): the defend key starts the down attack when a downed
	// enemy is in reach; otherwise it is the guard (0x436250) [C].
	if f.IsDown(input.ActDefend) && ps.heroDownAttackKey() {
		return true
	}
	if ps.heroJumpKey(f, dtMs) {
		return true
	}
	if ps.jumpPhase {
		// 0x4367C0 lines 115 & 174: light and heavy are checked independently;
		// airborne attack presses never fall through to ground STAND/ATTACK.
		if light && ps.heroJumpAttack(false) {
			return true
		}
		if heavy && ps.heroJumpAttack(true) {
			return true
		}
		return light || heavy
	}
	// On that frame the skill-gated rush needs no attack key; the ungated one
	// needs the light key pressed on the same frame (heroRush).
	if tap && ps.cb.heroSwing() == nil {
		if ps.heroRush(light) {
			ps.rushUntil = 0
			return true
		}
	}
	return false
}

// dodgeAction maps the double-tap code to the dodge action: 5 -> 0x15 JUMP_B,
// 7 -> 0x16 JUMP_R, 6 -> 0x17 JUMP_L [C 0x430480 l.219-262, 0x432D30
// l.186-229].
var dodgeAction = map[int]struct {
	action   int
	movement string
}{
	input.FlickBack:  {0x15, "JUMP_B"},
	input.FlickRight: {0x16, "JUMP_R"},
	input.FlickLeft:  {0x17, "JUMP_L"},
}

// heroDodge is the dodge tail of the controller chain (0x430480 l.219-262,
// the same block in 0x432D30): it runs after the attack, rush and jump
// handlers declined the frame, when this frame completed a double tap 5..7
// (ps.dodgeTap). The action starts only when 0x500BA0 passes (heroCanAct),
// the hero is not in the jump phase (+0x213 != 1) nor in IDLEUP 5 / IDLEDN 6,
// it has an action list (+0x2F1) and that list holds a row with the action
// id (0x416DC0); then 0x501190(action, 0, 1). The clip's Bip01 root travel
// moves the body (0x52DAA0 first branch lists 0x15..0x17; 0x4F0B50 gives
// these tasks no base speed), which heroStart / attackMotion apply. The tap
// frame is consumed whether or not the action started (the chain returns 1).
func (ps *playSession) heroDodge() bool {
	d, ok := dodgeAction[ps.dodgeTap]
	if !ok {
		return false
	}
	ps.dodgeTap = 0
	if !ps.heroCanAct() || ps.jumpPhase || ps.actions == nil {
		return true
	}
	if act := ps.cb.actionOf(int(ps.recno)); act == 5 || act == 6 {
		return true
	}
	row := ps.heroRow(animation.ActionKey{Movement: d.movement})
	if row == nil {
		return true
	}
	ps.queued, ps.combo = 0, ""
	ps.heroStart(row, d.action)
	return true
}

// anyPressed reports a frame with a key press (DAT_00A51D5E != 0, any keyboard event this frame [C i51]).
func anyPressed(f *input.Frame) bool {
	for _, p := range f.Pressed {
		if p {
			return true
		}
	}
	return false
}

// The bow range mode lives in bow_aim.go.

// gameOver is the effect of the game over interface 0x6B8AF0 on the world
// (call_gameover_msg): once only (the +0x9EC flag), every unit's order queue
// is cancelled and it returns to idle, the main character returns to idle and
// the game over music (track 6) takes over. The hero's corpse is never
// removed, so is_unit_dead stays true for the finish scripts [C i14 G2].
func (ps *playSession) gameOver() {
	if ps.over {
		return
	}
	ps.over = true
	if ps.cursor != nil {
		ps.cursor.SetCursorCaptured(false) // 0x6B7160 -> 0x592C30: show/unlock cursor on game over
	}
	// 0x6B8AF0 l.18-27: the main character's idle request first (valid
	// record, alive); 0x508B90 leaves a unit in a ready action (0x508AB0).
	ps.heroIdleRequest()
	// l.29-42: every unit record from the highest down, the main character
	// skipped: the running order is cancelled (0x4BB660) and freed, the task
	// IDLE 7 prio 0x7F p1 1 is given (0x527FB0 with the 0x4E4520(7, 0x7F, 1,
	// 0, 0, 0) block, dis 0x6B8B12-0x6B8B1D) and 0x508B90(0, 1) runs.
	for rec := ps.unitSlots(); rec >= 1; rec-- {
		if rec == int(ps.recno) {
			continue
		}
		if _, ok := ps.mp.ents.Units.Get(int32(rec)); !ok {
			continue
		}
		ps.haltUnit(rec, true)
	}
	ps.bowLeaveFor() // 0x6B8AF0 -> 0x42B6E0: range mode ends, follow camera, hero shown (bow_aim.go)
	ps.queued, ps.combo = 0, ""
	ps.audio.gameOverMusic(ps.scenario)
	if ps.audio == nil && ps.silent != nil {
		ps.silent.music.Update(0, audio.Situation{Enabled: true, Outcome: 2, Scenario: ps.scenario}) // the same pick draw
	}
}

// stepBodyAlone advances the hero's vertical body on ticks where locomotion
// did not (locked in a reaction, knocked down, mid attack or in range mode):
// a knock-back hop must play out while the hero cannot move, at any frame
// length. A body at rest on the ground is left alone.
func (ps *playSession) stepBodyAlone(dtMs int) {
	if ps.bodyStepped {
		ps.bodyStepped = false
		return
	}
	if ps.body.OnGround && ps.body.VZ == 0 && !ps.jump.active() {
		return
	}
	q := ps.navPos() // ground-referenced, see navPos
	gh := q[2]
	if g, ok := ps.mp.groundFunc()(q[0], q[1], q[2]); ok {
		gh = g
	}
	ps.navZ = gh
	ps.stepBody(gh/physics.UnitsPerMetre, dtMs)
	ps.pos[2] = ps.body.Z * physics.UnitsPerMetre
	ps.placeHero()
}
