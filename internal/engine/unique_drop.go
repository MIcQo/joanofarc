package engine

import (
	gscript "joanofarc/internal/gameplay/script"
)

// uniqueDropPos is the item position field +0x56 (f32 x, y, z).
const uniqueDropPos = 0x56

var _ gscript.UniqueDropper = (*missionScript)(nil)

// DropUnique is the death drop 0x50AFE0 the script delete runs for a unit
// above level 3 (0x50B390, docs/ghidra/i41 G1): the unit's unique item
// (+0x1C5, level +0x1C7) is created on the floor at the unit's position,
// with the item nation +8 = the unit nation and the 0x52 pick-up record
// (type, level +0x1C7, count type +0x2A) at +0xA2 (spawnFloorItem: the
// tail record plus the port's floor table). [PORT] rule known (FACTS i51), not
// ported: the heading (0x499FD0),
// the building floor z (+0x218 + 0.1 when the body has a building) and the
// +0x114 tail (0x42CF20) are not written; the "game type 2" skip is not
// modelled (the port has no game type 2).
func (m *missionScript) DropUnique(u int) {
	up, ok := m.ents.Units.Get(int32(u))
	if !ok {
		return
	}
	id := rdI16(up.Raw[:], unitOffTreasure)
	if id <= 0 {
		return
	}
	// 0x50AFE0: a unique treasure already handed out is re-rolled and the
	// result written back to +0x1C5 / +0x1C7.
	lvl := rdI16(up.Raw[:], unitOffTreasureV)
	if nid, nlvl := m.rerollUnique(id, lvl); nid != id || nlvl != lvl {
		id = nid
		putU16(up.Raw[:], unitOffTreasure, uint16(id))
		putU16(up.Raw[:], unitOffTreasureV, uint16(nlvl))
		if id <= 0 {
			return // [C: 0x50AFE0] item 0 would read before the type table (0x425CE0); unreachable with shipped data
		}
	}
	lvl = rdI16(up.Raw[:], unitOffTreasureV)
	if m.spawnFloorItem(id, lvl, m.itemQuantity(id), [3]float32{up.X, up.Y, up.Z}, int(up.NationID), 0) == 0 {
		return
	}
	if m.fac == nil {
		m.fac = &facilityRuntime{}
	}
	m.fac.UniqueDrops++
}

// Unique item registry: game B+0x71C / +0x720, list A of i11 6 (u16 item
// type ids), copied from the profile at mission start and saved in the
// battle section (saveSession reads and writes unitsHost.UniqueGot).
//   - 0x472620 appends a type id (no duplicates) when 0x495F40 puts an item
//     whose type has UniqueItem (+0x25B) into a unit's inventory;
//   - 0x472740 tests whether a type id is in the list;
//   - the death drop 0x50AFE0 and the box drop 0x48BA70 replace a unique
//     treasure that was already handed out by a draw from the DROPITEM.RES
//     list "unique_random_list" (0x463ED0 -> 0x464100 -> 0x464030, game
//     stream 0xA45FA8): the drawn id and level overwrite the stored ones.

// uniqueItem is the item type's UniqueItem flag (+0x25B).
func (h *unitsHost) uniqueItem(id int) bool {
	return h.items != nil && id >= 1 && id <= len(h.items.Items) && h.items.Items[id-1].UniqueItem
}

// uniqueHandedOut is 0x472740.
func (h *unitsHost) uniqueHandedOut(id int) bool {
	for _, v := range h.UniqueGot {
		if int(v) == id {
			return true
		}
	}
	return false
}

// noteUnique is the 0x495F40 tail: a unique item type joins the registry
// (0x472620).
func (h *unitsHost) noteUnique(id int) {
	if !h.uniqueItem(id) || h.uniqueHandedOut(id) {
		return
	}
	h.UniqueGot = append(h.UniqueGot, uint16(id))
}

// rerollUnique is the 0x50AFE0 / 0x48BA70 check: a unique treasure already
// handed out becomes a draw from unique_random_list. Without a draw stream
// (DropRand nil) or without the list the treasure is kept (unreachable with
// shipped data: item/dropitem.res ships unique_random_list); an empty draw
// yields id 0 and the old level (0x464030 writes only the id).
func (h *unitsHost) rerollUnique(id, level int) (int, int) {
	if !h.uniqueItem(id) || !h.uniqueHandedOut(id) || h.DropRand == nil {
		return id, level
	}
	l := h.drops.Index("unique_random_list")
	if l == 0 {
		return id, level
	}
	nid, nlvl := h.drops.Draw(l, h.DropRand)
	if nid == 0 {
		return 0, level
	}
	return nid, nlvl
}
