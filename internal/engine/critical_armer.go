package engine

import (
	"strings"

	"joanofarc/internal/animation"
)

// The CRITICAL combo armer (docs/ghidra/i16 Q4.5, i40 6.2; 0x416680 ->
// 0x462970, list built by 0x45F860(0)).
//
// 0x416680 (hero per-frame), outside RTS mode (DAT_00A5B9F8 != 4): when the
// main character's HP mirror +0x139 exceeds its HP +0x135 by more than
// CRI_DIFF, it calls 0x462970, sets the strip active (DAT_00A4F838 =
// obj+0x18 = 1, also when 0x462970 returned early) and copies HP into the
// mirror. 0x462970 runs only with the script switch (+0x38) on and a non-empty
// list: stamp +0x27 = clock, draw rand(count) on the simulation stream
// (0x590540 on 0xA45FA8) before checking that the hero has an action table,
// redraw while the row's COMBOAVAIL (+0xE) is not 'Y' / 'y', copy the row's
// combo letters (+8, up to 6), length = number of 'A' / 'B' letters before
// the terminator, progress 0, banner off. The UI 0x45FAE0 clears the strip
// once clock >= stamp + CRI_TIME.

// critMaxRedraws bounds the redraw loop [H: the original loops forever when
// no listed row is available; the port gives up and leaves the strip as it
// was].
const critMaxRedraws = 4096

// critEligible is the 0x45F860(0) row filter: row +0 == 0, action id 0x1C
// (MOVEMENT ATTACK), a non-empty combo with no 'C' / 'D' letter whose length
// (letters before the first NUL or blank, at most 6) is not 1. Row +0 is the
// POSITION id, not ANIM_CODE (record +0x20 -> 0x4157C0: strcmp "STAND" -> 0,
// "JUMP" -> 1, anything else 0), and +4 is MOVEMENT; ANIM_CODE is not stored
// in the row [C i65 8 side finding, 0x414A30].
func critEligible(a *animation.Action) bool {
	if a == nil || strings.TrimSpace(a.Row.Position) == "JUMP" ||
		!strings.EqualFold(strings.TrimSpace(a.Row.Movement), "ATTACK") {
		return false
	}
	c := a.Row.Combo
	if c == "" || c[0] == ' ' {
		return false
	}
	n := 0
	for ; n < 6 && n < len(c); n++ {
		if c[n] == 'C' || c[n] == 'D' {
			return false
		}
		if c[n] == ' ' || c[n] == 0 {
			break
		}
	}
	return n != 1
}

// critAvailable is 0x416ED0: the row's COMBOAVAIL byte is 'Y' or 'y'.
func critAvailable(a *animation.Action) bool {
	v := strings.TrimSpace(a.Row.ComboAvail)
	return v != "" && (v[0] == 'Y' || v[0] == 'y')
}

// buildList is 0x45F860(0): the eligible rows of the main character's action
// table in table order.
func (c *criticalStrip) buildList(set *animation.ActionSet) {
	if c.listBuilt {
		return
	}
	c.listBuilt = true
	if set == nil {
		return
	}
	for _, a := range set.Actions {
		if critEligible(a) {
			c.list = append(c.list, a)
		}
	}
}

// armFrom is 0x462970: switchOn is +0x38, hasTable is hero +0x2F1 != 0 and
// rand is the simulation stream's rand(n). It reports whether a sequence was
// copied.
func (c *criticalStrip) armFrom(switchOn, hasTable bool, nowMs int64, rand func(n int) int) bool {
	if !switchOn || len(c.list) == 0 {
		return false
	}
	c.stampMs = nowMs
	a := c.list[rand(len(c.list))]
	if !hasTable {
		return false
	}
	any := false
	for _, r := range c.list {
		if critAvailable(r) {
			any = true
			break
		}
	}
	if !any {
		return false // [PORT] see critMaxRedraws
	}
	for i := 0; !critAvailable(a); i++ {
		if i == critMaxRedraws {
			return false
		}
		a = c.list[rand(len(c.list))]
	}
	src := a.Row.Combo
	if len(src) > 6 {
		src = src[:6]
	}
	if i := strings.IndexByte(src, 0); i >= 0 {
		src = src[:i]
	}
	n := 0
	for i := 0; i < len(src); i++ {
		if src[i] == 'A' || src[i] == 'B' {
			n++
		}
	}
	// The compare walks the copied letters; the length counts 'A' / 'B' only.
	c.seq = []byte(src[:min(n, len(src))])
	c.progress = 0
	c.fired = false
	c.banner.Active = false
	c.Arms++
	return true
}

// expire is the 0x45FAE0 test: the strip turns off once clock >= stamp +
// CRI_TIME.
func (c *criticalStrip) expire(nowMs int64, criTime int) {
	if c.armed && nowMs >= c.stampMs+int64(criTime) {
		c.armed = false
	}
}

// critHeroFrame is the CRITICAL part of the hero per-frame 0x416680.
func (ps *playSession) critHeroFrame() {
	if ps.mp == nil || ps.mp.ents == nil || ps.cb == nil || ps.hero == nil {
		return
	}
	sc := ps.mp.script
	switchOn := sc != nil && sc.unitsHost != nil && sc.unitsHost.Side().Get("critical_attack") != 0
	c := ps.critical()
	now := ps.mm.clock
	if switchOn {
		c.expire(now, ps.cb.kc.CriTime)
	}
	if ps.rts.Active { // DAT_00A5B9F8 == 4
		return
	}
	u, ok := ps.mp.ents.Units.Get(ps.recno)
	if !ok {
		return
	}
	hp := u.HP
	if cu := ps.cb.get(int(ps.recno)); cu != nil {
		hp = int32(cu.hp)
	}
	if int(u.MaxHP-hp) <= ps.cb.kc.CriDiff { // +0x139 - +0x135 > CRI_DIFF
		return
	}
	c.buildList(ps.actions)
	c.armFrom(switchOn, ps.actions != nil, now, func(n int) int { return int(ps.cb.rng.Range(uint32(n))) })
	c.armed = true // DAT_00A4F838 = 1, also after an early return (an empty sequence never compares)
	u.MaxHP = hp
}

// critSwitchOn is the script switch +0x38 of the CRITICAL object ("critical_attack").
func (ps *playSession) critSwitchOn() bool {
	sc := ps.mp.script
	return sc != nil && sc.unitsHost != nil && sc.unitsHost.Side().Get("critical_attack") != 0
}
