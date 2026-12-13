package engine

// heroSetIdle is set_idle (0x508B90(0, 1)) on the controlled hero: the action
// becomes IDLE (1), so a swing, a pending combo press and an RTS walk end and
// the locomotion row (RUN / WALK) is left at once; footsteps stop with it.
// The plain IDLE row is played: the hero's locomotion re-picks IDLE every
// tick, so the IDLE2 / IDLE3 variant draw of 0x429EC0 is not made [H]. A
// climbing or mounted hero keeps its handler's clip [H: 0x508B90 has mount
// branches the port does not model].
func (ps *playSession) heroSetIdle() {
	if ps == nil || ps.hero == nil || ps.climbing() || ps.mountOf(int(ps.recno)) != 0 {
		return
	}
	if ps.cb != nil && (ps.cb.heroLocked() || ps.cb.dead(int(ps.recno))) {
		return // hit, down or dead: the reaction keeps its clip
	}
	if ps.cb != nil {
		ps.cb.endAttack(int(ps.recno))
		ps.cb.setGuard(int(ps.recno), false)
	}
	ps.oneShot, ps.queued, ps.combo, ps.rootClip = false, 0, "", false
	if ps.mp != nil && ps.mp.walker != nil {
		ps.mp.walker.moving = false
	}
	if idle := ps.anims["IDLE"]; idle != nil {
		ps.current = nil // setAnim skips the clip already current
		ps.setAnim(idle, true)
	}
}
