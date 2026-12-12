package engine

import (
	gscript "joanofarc/internal/gameplay/script"
)

// GiveItem stores a script-given item (give_item_to_unit / _troop, 0x65C5F0 /
// 0x65C770) into the unit's equipment through the card's 0x495F40 port, so the
// F1 card shows it. Units without equipment get nothing, as in the original.
// The troop variant uses the same search [H: which container 0x65C770 prefers
// was not read]. The combat mirror is refreshed by
// syncGivenItems on the next HUD frame.
func (h *unitsHost) GiveItem(u, typeID, level, qty int, _ bool) {
	up, ok := h.ents.Units.Get(int32(u))
	if !ok || up.Equipment == nil || h.items == nil {
		return
	}
	code := ""
	if ut, ok := h.utypes.ByID(unitTypeID(up)); ok {
		code = ut.Code
	}
	d := decodeInventory(up.Equipment, h.items, code)
	if d == nil {
		return
	}
	if d.AddItem(typeID, level, qty, [3]uint32{}) != 0 { // bag first, the troop bag second (i32 3.2)
		h.noteUnique(typeID) // 0x65C770 -> 0x50FD90 -> 0x495F40 -> 0x472620 (unique_drop.go)
	}
	encodeInventory(up.Equipment, d)
	if h.equipDirty == nil {
		h.equipDirty = map[int]bool{}
	}
	h.equipDirty[u] = true
}

// syncGivenItems refreshes the combat mirror of units whose equipment a
// script changed.
func (h *hudRuntime) syncGivenItems() {
	ps := h.ps
	if ps == nil || ps.mp == nil || ps.mp.script == nil || ps.mp.script.unitsHost == nil {
		return
	}
	uh := ps.mp.script.unitsHost
	for u := range uh.equipDirty {
		ps.refreshEquipment(u)
		delete(uh.equipDirty, u)
	}
}

var _ gscript.ItemGiver = (*unitsHost)(nil)
