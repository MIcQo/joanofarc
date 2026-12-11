package engine

import (
	"encoding/binary"

	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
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

// heroCanAct is 0x500BA0 [H: alive, not reacting or down, no attack clip
// still playing, not mounted].
func (ps *playSession) heroCanAct() bool {
	cu := ps.heroCU()
	if cu == nil || !ps.cb.alive(cu) || ps.cb.heroLocked() || ps.cb.mounted(cu) {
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
// /100) and HP = ftol(maxHP*EGATK_HP/100); EP >= cost and HP > cost; starts
// action 0x1E (ENGATK) and stamps the EP regen clock.
func (ps *playSession) heroEnergyAttack() bool {
	cb, cu := ps.cb, ps.heroCU()
	if !ps.heroCanAct() || ps.jumpPhase {
		return false
	}
	row := ps.heroRow(animation.ActionKey{Position: "STAND", Movement: "ENGATK"})
	if row == nil {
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

// heroRush is the rush chord of 0x4367C0 (action 0x53): the row's ENERGY_PT
// scaled by epConsume for a unit with equipment; cost <= EP and the row's
// ENERGY_PT strictly below EP.
func (ps *playSession) heroRush() bool {
	cb, cu := ps.cb, ps.heroCU()
	if !ps.heroCanAct() || ps.jumpPhase {
		return false
	}
	row := ps.heroRow(animation.ActionKey{Position: "STAND", Movement: "RUSH"})
	if row == nil {
		return false
	}
	cost := rules.RushCost(row.Row.EnergyPt, cb.epConsume(cu), cb.equipment(cu) != nil)
	if !rules.CanRush(cu.ep, cost, row.Row.EnergyPt) {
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
// the 'D' row once the jump phase is older than 50 ms; heavy = action 0x1D
// (the 'E' row) costing ENERGY_PT * epConsume / 100. [H: the Go hero has no
// jump key yet, so the airborne state only arises from falling.]
func (ps *playSession) heroJumpAttack(heavy bool) bool {
	cb, cu := ps.cb, ps.heroCU()
	if !ps.jumpPhase || !ps.heroCanAct() || ps.combo != "" {
		return false
	}
	if !heavy {
		row := ps.heroRow(animation.ActionKey{Position: "JUMP", Movement: "ATTACK", Combo: "D"})
		if row == nil || ps.airMs <= jumpAttackGateMs {
			return false
		}
		ps.heroStart(row, 0x1C)
		return true
	}
	row := ps.heroRow(animation.ActionKey{Position: "JUMP", Movement: "JATTACKB", Combo: "E"})
	if row == nil {
		return false
	}
	cost := row.Row.EnergyPt * cb.epConsume(cu) / 100
	if cost > cu.ep {
		return false
	}
	cu.ep -= cost
	cb.syncRecord(cu)
	ps.heroStart(row, 0x1D)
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
	// Forward double-tap arms the rush chord (tap == 4) for rushTapMs [H: the
	// original recognises it on the edge frame only].
	if f.IsPressed(input.ActMoveForward) {
		if ps.fwdEdgeAt != 0 && cb.clock-ps.fwdEdgeAt < rushTapMs {
			ps.rushUntil = cb.clock + rushTapMs
		}
		ps.fwdEdgeAt = cb.clock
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
		switch {
		case light:
			return ps.heroJumpAttack(false)
		case heavy:
			return ps.heroJumpAttack(true)
		}
		return false
	}
	if (light || heavy) && cb.clock < ps.rushUntil && ps.cb.heroSwing() == nil {
		if ps.heroRush() {
			ps.rushUntil = 0
			return true
		}
	}
	return false
}

// ---- bow --------------------------------------------------------------------

// Bow phases: the ranged controller of ctl+0xAC [C i16 Q4.4].
const (
	bowOff   = iota
	bowLoad  // action 0x30: the draw clip
	bowReady // action 0x36: aimed, waiting for the shot
	bowShoot // action 0x33: the release clip
)

// heroBow is the range mode state of the controlled hero.
type heroBow struct {
	phase   int
	stamp   uint32 // clock when the phase began
	lock    int    // aim-assist target recno (ctl+0xBB), 0 = none
	lockPos [3]float32
}

func (ps *playSession) bowClip(name string) *animation.Action {
	return ps.heroRow(animation.ActionKey{Position: "STAND", Movement: name})
}

// hasBow: a bow item is equipped, or the unit type carries a ranged weapon.
func (cb *combatSim) hasBow(cu *cunit) bool {
	if eq := cb.equipment(cu); eq != nil && eq.Equipped[eqBow] != nil {
		return true
	}
	return cu.ranged > 0
}

// ammoLeft is the ranged ammo count: the equipped ammo stack, else the script
// side counter that get_unit_arrow_quantity reads.
func (cb *combatSim) ammoLeft(cu *cunit) int {
	if eq := cb.equipment(cu); eq != nil && eq.Equipped[eqAmmo] != nil {
		return int(int16(binary.LittleEndian.Uint16(eq.Equipped[eqAmmo][2:])))
	}
	if cb.ps.mp != nil && cb.ps.mp.script != nil {
		return max(cb.ps.mp.script.Side().Get(ammoKey(int32(cu.rec))), 0)
	}
	return 0
}

// useAmmo is 0x497490(item, 1): one less in the stack; the item is dropped at
// 0 (0x497440).
func (cb *combatSim) useAmmo(cu *cunit) {
	if eq := cb.equipment(cu); eq != nil && eq.Equipped[eqAmmo] != nil {
		b := eq.Equipped[eqAmmo]
		n := int16(binary.LittleEndian.Uint16(b[2:])) - 1
		if n <= 0 {
			eq.Equipped[eqAmmo] = nil
			binary.LittleEndian.PutUint32(eq.Raw[entities.EquippedSlotPtrOffsets[eqAmmo]:], 0)
			return
		}
		binary.LittleEndian.PutUint16(b[2:], uint16(n))
		return
	}
	if cb.ps.mp != nil && cb.ps.mp.script != nil {
		side := cb.ps.mp.script.Side()
		side.Set(ammoKey(int32(cu.rec)), max(side.Get(ammoKey(int32(cu.rec)))-1, 0))
	}
}

// aimView is the camera pose in the form the aim assist reads. The pose is the
// pivot; the eye sits Dist behind it along the view direction.
func (ps *playSession) aimView() rules.AimView {
	p := ps.cam.Pose
	ray := rules.AimRay(p.HDir, p.VDir)
	return rules.AimView{
		Eye: [3]float32{p.X - ray[0]*p.Dist, p.Y - ray[1]*p.Dist, p.Z - ray[2]*p.Dist},
		H:   p.HDir, V: p.VDir, AimH: ps.heading, AimV: 0,
		FPS: ps.scheme == input.SchemeFPS,
	}
}

// aimCandidates are the hostile, living, non-horse, non-animal units with the
// body half-height lift.
func (cb *combatSim) aimCandidates(self *cunit) []rules.AimCandidate {
	var out []rules.AimCandidate
	for _, rec := range cb.order {
		n := cb.units[rec]
		if n == self || !cb.alive(n) || !cb.hostile(self, n) || n.special == "HORSE" || n.special == "ANIMAL" {
			continue
		}
		p := cb.pos(n)
		p[2] += n.height * 0.5
		out = append(out, rules.AimCandidate{ID: rec, Pos: p})
	}
	return out
}

// bowAim keeps or searches the aim-assist lock (0x42C830 then 0x42C260).
func (ps *playSession) bowAim(cu *cunit) {
	cb, v := ps.cb, ps.aimView()
	if t := cb.units[ps.bow.lock]; ps.bow.lock != 0 {
		if t == nil || !cb.alive(t) || !cb.aim.AimLockHeld(v, cb.pos(cu), cb.pos(t)) {
			ps.bow.lock = 0
		}
	}
	if ps.bow.lock == 0 {
		ps.bow.lock = cb.aim.FindAimTarget(v, cb.aimCandidates(cu))
	}
}

func (ps *playSession) bowLeave() {
	ps.bow = heroBow{}
	ps.oneShot, ps.current = false, nil
	if cu := ps.heroCU(); cu != nil {
		ps.cb.toIdle(cu)
	}
}

func (ps *playSession) bowPlay(name string, loop bool, phase int) bool {
	a := ps.bowClip(name)
	if a == nil {
		return false
	}
	ps.current = nil
	ps.setAnim(a, loop)
	ps.oneShot = !loop
	ps.bow.phase, ps.bow.stamp = phase, ps.cb.clock
	return true
}

// heroBow runs the range mode for one frame: enter/leave on the toggle key,
// draw (0x30) -> ready (0x36) after duration*100/(q(RATE_OF_FIRE)+100), fire
// on the light-attack key (0x33). It reports whether it consumed the attack
// press.
func (ps *playSession) heroBow(f *input.Frame, light bool) bool {
	cb, cu := ps.cb, ps.heroCU()
	if cu == nil {
		return false
	}
	if f.IsPressed(input.ActRangeToggle) {
		if ps.bow.phase != bowOff {
			ps.bowLeave()
			return false
		}
		if ps.heroCanAct() && !ps.jumpPhase && cb.hasBow(cu) {
			ps.combo, ps.queued = "", 0
			cb.setGuard(cu.rec, false)
			ps.bow = heroBow{phase: bowReady, stamp: cb.clock}
			if cb.ammoLeft(cu) > 0 && ps.bowPlay("SHTLOAD", false, bowLoad) {
				return true
			}
			ps.bowPlay("SHTIDLE", true, bowReady)
		}
		return false
	}
	if ps.bow.phase == bowOff {
		return false
	}
	if !cb.alive(cu) || cb.heroLocked() || ps.jumpPhase {
		ps.bowLeave()
		return false
	}
	ps.bowAim(cu)
	switch ps.bow.phase {
	case bowLoad:
		if ps.drawn(cu) {
			ps.bowPlay("SHTIDLE", true, bowReady)
		}
	case bowShoot:
		if ps.hero.anim.Finished() {
			if cb.ammoLeft(cu) > 0 && ps.bowPlay("SHTLOAD", false, bowLoad) {
				break
			}
			ps.bowPlay("SHTIDLE", true, bowReady)
		}
	case bowReady:
		if light && cb.ammoLeft(cu) > 0 && cb.hasBow(cu) {
			ps.bowFire(cu)
		}
	}
	return true // range mode owns the frame: no heavy, energy, rush or melee chain starts [H: 0x42A810 aim/fire replaces them]
}

// drawn reports whether the draw clip has run for duration*100/(q(0x11)+100).
func (ps *playSession) drawn(cu *cunit) bool {
	_, c, ok := ps.hero.anim.Clip()
	if !ok {
		return true
	}
	need := float32(c.DurationMs()) * 100 / float32(ps.cb.guarded(cu, rules.EnhRateOfFire)+100)
	return float32(ps.hero.anim.ElapsedMs()) >= need || ps.hero.anim.Finished()
}

// bowFire is 0x42BA40: the direction is the lock target + 60 z, else the
// camera ray; the arrow leaves at the press (the original posts it from the
// shoot clip's hit script [H]).
func (ps *playSession) bowFire(cu *cunit) {
	cb, v := ps.cb, ps.aimView()
	from := cb.pos(cu)
	var to [3]float32
	if t := cb.units[ps.bow.lock]; t != nil && ps.bow.lock != 0 {
		to = cb.pos(t)
		to[2] += 60
	} else {
		ray := rules.AimRay(v.H, v.V)
		to = [3]float32{from[0] + ray[0]*cb.aim.MaxDist, from[1] + ray[1]*cb.aim.MaxDist, from[2] + 60 + ray[2]*cb.aim.MaxDist}
	}
	if ps.bowPlay("SHTOUT", false, bowShoot) {
		ps.heading = physics.HeadingTo(from, to) // the hero faces the shot
		ps.placeHero()
	}
	cb.launchArrow(cu, to)
}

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
	if ps.ai != nil {
		for rec := range ps.ai.ents {
			ps.ai.cancelOrders(rec)
		}
	}
	for _, rec := range ps.cb.order {
		cu := ps.cb.units[rec]
		cu.sw = nil
		if ps.cb.alive(cu) && !inHitSet(cu.action) && cu.action != rules.ActionStandUp {
			ps.cb.toIdle(cu)
		}
	}
	ps.bow = heroBow{}
	ps.queued, ps.combo = 0, ""
	ps.audio.gameOverMusic(ps.scenario)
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
	gh := ps.pos[2]
	if st := ps.mp.stage; st != nil && st.Nav != nil {
		gh = st.Nav.GroundHeight(ps.pos[0], ps.pos[1], ps.pos[2])
	}
	ps.stepBody(gh/physics.UnitsPerMetre, dtMs)
	ps.pos[2] = ps.body.Z * physics.UnitsPerMetre
	ps.placeHero()
}
