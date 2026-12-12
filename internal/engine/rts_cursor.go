package engine

import (
	"joanofarc/internal/input"
	"joanofarc/internal/ui"
)

// unitTypeIDOf is the unit type id (type+2 = the unit class, h3 sec 1) of a
// unit record, 0 when unknown.
func (ps *playSession) unitTypeIDOf(rec int32) int {
	if ps == nil || ps.mp == nil || ps.mp.ents == nil || ps.mp.script == nil || ps.mp.script.unitsHost == nil {
		return 0
	}
	u, ok := ps.mp.ents.Units.Get(rec)
	if !ok {
		return 0
	}
	ut, ok := ps.mp.script.unitsHost.utypes.ByID(unitTypeID(u))
	if !ok {
		return 0
	}
	return unitClassID(ut.Def.Raw["unitclass"])
}

// fillTypeIDs sets ScreenUnit.TypeID for the projected units.
func (ps *playSession) fillTypeIDs(units []input.ScreenUnit) {
	for i := range units {
		units[i].TypeID = ps.unitTypeIDOf(units[i].Recno)
	}
}

// attackClass is the attack cursor family [C: 0x4450F0, dis
// 0x445365-0x445487]: the unit type decides only when the current group
// holds exactly one unit (+0xF9+g == 1) and it is valid (0x408A8A == 0);
// two or more selected, or none, write INFATT00 (0x9CFF18). Type id 7 keeps
// the previous cursor [C i37 sec 10].
func (h *hudRuntime) attackClass(ps *playSession) ui.AttackClass {
	id := 0
	if sel := ps.rts.Selection(); len(sel) == 1 {
		id = ps.unitTypeIDOf(sel[0])
	}
	c, keep := ui.AttackClassOf(id)
	if keep {
		return h.sc.rtsAttack
	}
	h.sc.rtsAttack = c
	return c
}
