package engine

import (
	"encoding/binary"
	"strings"

	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	"joanofarc/internal/resources"
)

// skillNewCombo is the UPITEM kind of a combo skill (NEW_COMBO, 0x531BA0).
const skillNewCombo = 9

// comboStepAllowed is the availability test of the chain lookup in 0x4367C0
// (the next row of a running combo): the row's COMBOAVAIL (+0x0E) is 'Y'
// (0x416ED0), or the player-wide skill table holds a learned NEW_COMBO skill
// named by the row's combo string (0x50D170: kind 9, UPITEM Para1 (+0x46, 6
// bytes) equal to the combo, taken == slots) [C]. The first press of a chain
// is not tested (0x4367C0 starts 0x1C/0x41 directly). Without a mission
// script the skill table is empty, so only 'Y' rows chain.
func (ps *playSession) comboStepAllowed(a *animation.Action) bool {
	if a == nil {
		return false
	}
	return rowAvailable(a) || ps.comboLearned(a.Row.Combo)
}

// rowAvailable is 0x416ED0: the row's COMBOAVAIL (+0x0E) is 'Y' or 'y'.
func rowAvailable(a *animation.Action) bool {
	if a == nil {
		return false
	}
	f := strings.TrimSpace(a.Row.ComboAvail)
	return f != "" && (f[0] == 'Y' || f[0] == 'y')
}

// playerSkills walks the controlled hero's skill table (unit +0x1AA, per
// unit, i46 3) from the last entry down, as the 0x50D1xx-0x50D4xx readers do,
// with each entry's UPITEM row; fn returns true to stop. Without a mission
// script the table is empty.
func (ps *playSession) playerSkills(fn func(e entities.SkillEntry, r resources.UpItemRow) bool) {
	ps.skillsOf(ps.recno, fn)
}

// skillsOf walks the skill table (+0x1AA) of unit rec from the last entry
// down, like playerSkills.
func (ps *playSession) skillsOf(rec int32, fn func(e entities.SkillEntry, r resources.UpItemRow) bool) {
	if ps.mp == nil || ps.mp.script == nil || ps.mp.script.unitsHost == nil {
		return
	}
	uh := ps.mp.script.unitsHost
	if uh.std == nil && !uh.stdTry && uh.fsys != nil {
		uh.stdTry = true
		uh.std, _ = resources.LoadSTDSet(uh.fsys)
	}
	up, ok := uh.ents.Units.Get(rec)
	if uh.std == nil || !ok || binary.LittleEndian.Uint32(up.SubPtr4[:]) == 0 {
		return
	}
	rows := uh.std.UpItem
	for i := len(up.SubPtr4Arr) - 1; i >= 0; i-- {
		e := skillEntry(up.SubPtr4Arr[i])
		if e.Item < 1 || e.Item > len(rows) {
			continue
		}
		if fn(e, rows[e.Item-1]) {
			return
		}
	}
}

// comboLearned is 0x50D170: a NEW_COMBO skill named combo with taken == slots.
func (ps *playSession) comboLearned(combo string) bool {
	found := false
	if combo == "" {
		return false
	}
	ps.playerSkills(func(e entities.SkillEntry, r resources.UpItemRow) bool {
		found = upKind(r.Type) == skillNewCombo && strings.TrimSpace(r.Para1) == combo && e.Slots == e.Taken
		return found
	})
	return found
}

// UPITEM skill kinds of the special attacks (0x531BA0).
const (
	skillJumpAttackB  = 0xA
	skillDownAttack   = 0xB
	skillRushAttack   = 0xC
	skillEnergyAttack = 0xD
	skillHorseAttackB = 0x10
)

// skillTakenAny is 0x50D320(kind): some entry of the kind has taken > 0.
func (ps *playSession) skillTakenAny(kind int) bool { return ps.skillTakenAnyOf(ps.recno, kind) }

// skillTakenAnyOf is 0x50D320(kind) on the skill table of unit rec.
func (ps *playSession) skillTakenAnyOf(rec int32, kind int) bool {
	found := false
	ps.skillsOf(rec, func(e entities.SkillEntry, r resources.UpItemRow) bool {
		found = upKind(r.Type) == kind && e.Taken > 0
		return found
	})
	return found
}

// energySkillTaken is 0x50D4B0: the taken count of the last ENERGY_ATTACK
// entry (0 when none).
func (ps *playSession) energySkillTaken() int {
	n := 0
	ps.playerSkills(func(e entities.SkillEntry, r resources.UpItemRow) bool {
		if upKind(r.Type) == skillEnergyAttack {
			n = e.Taken
			return true
		}
		return false
	})
	return n
}

// skillValue is 0x50D3D0(kind, 0): the learned count of the last entry of the
// kind with taken == slots (0 when none). [H] (i57 r44) JUMP_ATTACK_B and
// HORSE_ATTACK_B are not UPITEM rows, so the original appends a junk entry
// (item 0) whose kind is read from before the table [U i24]; the port never
// creates it, so those two skills are never learned.
func (ps *playSession) skillValue(kind int) int { return ps.skillValueOf(ps.recno, kind) }

// skillValueOf is 0x50D3D0(kind, 0) on the skill table of unit rec.
func (ps *playSession) skillValueOf(rec int32, kind int) int {
	v := 0
	ps.skillsOf(rec, func(e entities.SkillEntry, r resources.UpItemRow) bool {
		if upKind(r.Type) == kind && e.Taken == e.Slots {
			v = e.Learned
			return true
		}
		return false
	})
	return v
}
