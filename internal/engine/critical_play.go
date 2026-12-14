package engine

import (
	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	"joanofarc/internal/ui"
)

// criticalStrip is the combo-strip state machine of 0x462810 on the object
// 0xA4F820 [C: i40 sec 6.2, i16 Q4.5]: while the script switch (set_critical_attack_enabled,
// +0x38) is on, every hero attack press first clears the hero's critical flag
// (+0x1B4); with the strip armed (+0x18) the press is compared with the
// displayed sequence (letters +0x1F, length +0x25): a match advances (+0x1D),
// a mismatch resets it, and the last letter plays CRITATT, disarms the strip,
// raises the CRITICAL banner (+0x19) and sets the flag for the swing.
//
// The strip is armed by 0x462970, called from the hero per-frame 0x416680
// when the main character lost more than CRI_DIFF HP since the last arming
// (critical_armer.go); it expires CRI_TIME ms after arming (0x45FAE0).
type criticalStrip struct {
	seq      []byte
	progress int
	armed    bool
	fired    bool // completion not yet turned into a banner by the HUD
	banner   ui.CriticalBanner
	// list is the eligible combo rows (+0x39, built once by 0x45F860(0));
	// listBuilt latches the build.
	list      []*animation.Action
	listBuilt bool
	// stampMs is the arming time (+0x27, game clock ms).
	stampMs int64
	// Arms counts 0x462970 calls that copied a sequence (tests).
	Arms int
	// meleeHit marks a landed melee hit of the controlled hero between the
	// damage of 0x509950 and its counter tail (combatSim.critTally).
	meleeHit bool
	// killBanner is byte +0x1B, set by 0x509D70 on a critical kill: while it
	// is set 0x45FAE0 draws the CK / CKGLOW0n sprites in place of CA on the
	// timeline of the last completion (+0x2F is not restarted) and clears
	// the byte at the timeline's end (hud.go). [PORT] ui.BuildCritical has
	// the CA variant only, so the CA sprites stay on screen meanwhile.
	killBanner bool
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
