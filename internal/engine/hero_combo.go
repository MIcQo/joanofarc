package engine

import (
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

// playerSkills walks the player-wide skill table (0x531360) from the last
// entry down, as the 0x50D1xx-0x50D4xx readers do, with each entry's UPITEM
// row; fn returns true to stop. Without a mission script the table is empty.
func (ps *playSession) playerSkills(fn func(e entities.SkillEntry, r resources.UpItemRow) bool) {
	if ps.mp == nil || ps.mp.script == nil || ps.mp.script.unitsHost == nil {
		return
	}
	uh := ps.mp.script.unitsHost
	if uh.std == nil && !uh.stdTry && uh.fsys != nil {
		uh.stdTry = true
		uh.std, _ = resources.LoadSTDSet(uh.fsys)
	}
	if uh.std == nil || uh.Skills == nil {
		return
	}
	rows := uh.std.UpItem
	for i := len(uh.Skills.Entries) - 1; i >= 0; i-- {
		e := uh.Skills.Entries[i]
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
