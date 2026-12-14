package engine

import (
	"encoding/binary"
	"math"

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
// tail record plus the port's floor table), placed by placeUniqueDrop.
// Nothing drops in scenario mode 2 (0x4CD510, TRAINING). 0x50B390 zeroes the
// unit's +0x114 for the call, so the item model is never hidden here.
func (m *missionScript) DropUnique(u int) {
	if m.scenarioMode() == scenarioTrainingMode {
		return
	}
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
	if m.placeUniqueDrop(u, id, lvl, [3]float32{up.X, up.Y, up.Z}, up.Heading, int(up.NationID), 0, 0) == 0 {
		return
	}
	if m.fac == nil {
		m.fac = &facilityRuntime{}
	}
	m.fac.UniqueDrops++
}

// uniqueDropRise is the double 0x9CF9F0 0x50AFE0 adds to the body floor
// (fld +0x218; faddl 0x9CF9F0; fstps at dis 0x50B13D-0x50B149): 0.2.
const uniqueDropRise = 0.2

// placeUniqueDrop is the placement half of 0x50AFE0 for unit rec: item id
// at level lvl is created at the unit position pos (world, +0xE..+0x16);
// when the unit's actor body has a stored polygon (+0x2F5 -> +0x5C ->
// 0x6AF310, +0x20E != 0) z is the body floor +0x218 + 0.2 instead. The item
// heading +0x62 is the unit heading +0x1A (0x499FD0, radians; the port keeps
// the heading in degrees, headingDeg), nation +8 the unit nation, and when
// the unit's +0x114 is 1 or -2 the item model is hidden (0x42CF20(0) on
// item +0x86, dis 0x50B294-0x50B2B4); the model collision kind +0xB8 = 0
// has nothing to clear (floor items have no collision body). owner is the
// floor record's owner. Returns the item recno, 0 when none was made.
func (m *missionScript) placeUniqueDrop(rec, id, lvl int, pos [3]float32, headingDeg float32, nation, owner int, u114 int32) int {
	if m.bodyFloor != nil {
		if f, ok := m.bodyFloor(int32(rec)); ok {
			pos[2] = float32(float64(f) + uniqueDropRise)
		}
	}
	it := m.spawnFloorItem(id, lvl, m.itemQuantity(id), pos, nation, owner)
	if it == 0 {
		return 0
	}
	if r, ok := m.ents.Items.Get(int32(it)); ok {
		yaw := float32(float64(headingDeg) * math.Pi / 180)
		binary.LittleEndian.PutUint32(r.Raw[itemOffYaw:], math.Float32bits(yaw))
	}
	if u114 == 1 || u114 == -2 {
		fl := m.floor[int32(it)]
		fl.hidden = true
		m.floor[int32(it)] = fl
	}
	return it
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
