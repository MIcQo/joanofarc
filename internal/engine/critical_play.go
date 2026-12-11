package engine

import (
	"joanofarc/internal/entities"
	"joanofarc/internal/ui"
)

// criticalStrip is the combo-strip state machine of 0x462810 on the object
// 0xA4F820 [C: i40 sec 6.2]: while the script switch (set_critical_attack_enabled,
// +0x38) is on, every hero attack press first clears the hero's critical flag
// (+0x1B4); with the strip armed (+0x18) the press is compared with the
// displayed sequence (letters +0x1F, length +0x25): a match advances (+0x1D),
// a mismatch resets it, and the last letter plays CRITATT, disarms the strip,
// raises the CRITICAL banner (+0x19) and sets the flag for the swing.
//
// Nothing in the image arms the strip that the decompile could attribute (the
// writer of +0x1F / +0x25 was not found; i40 sec 6.2 only names the
// completion), so in play it stays unarmed and the banner is unreachable
// until Arm is called [U]; tests drive it through Arm.
type criticalStrip struct {
	seq      []byte
	progress int
	armed    bool
	fired    bool // completion not yet turned into a banner by the HUD
	banner   ui.CriticalBanner
}

// Arm displays a combo sequence ('A' light, 'B' heavy letters) and arms the strip.
func (c *criticalStrip) Arm(seq string) {
	c.seq, c.progress, c.armed = []byte(seq), 0, len(seq) > 0
}

// Press is one controller press with the script switch on; it reports the
// completion of the displayed sequence.
func (c *criticalStrip) Press(letter byte) (complete bool) {
	if !c.armed || c.progress == len(c.seq) {
		return false
	}
	if letter != c.seq[c.progress] {
		c.progress = 0
		return false
	}
	c.progress++
	if c.progress == len(c.seq) {
		c.armed, c.fired = false, true
		return true
	}
	return false
}

// critical returns the session's strip.
func (ps *playSession) critical() *criticalStrip {
	if ps.crit == nil {
		ps.crit = &criticalStrip{}
	}
	return ps.crit
}

// critPress is the 0x462810 call of a hero attack press.
func (ps *playSession) critPress(letter byte) {
	if ps.mp == nil || ps.mp.script == nil || ps.mp.script.unitsHost == nil {
		return
	}
	if ps.mp.script.unitsHost.Side().Get("critical_attack") == 0 {
		return // +0x38 == 0: the whole function is skipped
	}
	u, ok := ps.mp.ents.Units.Get(ps.recno)
	if !ok {
		return
	}
	u.Raw[entities.UnitOffCritFlag] = 0
	if ps.critical().Press(letter) {
		ps.audio.playCode("CRITATT")
		u.Raw[entities.UnitOffCritFlag] = 1
	}
}

// critFire starts the banner on the game clock after a completion.
func (h *hudRuntime) critFire(ps *playSession) {
	if ps == nil || ps.crit == nil || !ps.crit.fired {
		return
	}
	ps.crit.fired = false
	ps.crit.banner.Trigger(h.e.Clock.GameTimeMS)
}
