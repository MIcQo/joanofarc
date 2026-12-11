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
// (+0x1C5, level +0x1C7) is created on the floor at the unit's position.
// [H] the item level, nation, heading and the 0x52 pick-up record are not
// written (no item level field in the port), the pick-up sphere is not built
// and the "game type 2" skip is not modelled (the port has no game type 2).
// The item gets a tail record so it counts as lying on the floor (+0xA2).
func (m *missionScript) DropUnique(u int) {
	up, ok := m.ents.Units.Get(int32(u))
	if !ok {
		return
	}
	id := rdI16(up.Raw[:], unitOffTreasure)
	if id <= 0 {
		return
	}
	rec := m.NewItem(id)
	it, ok := m.ents.Items.Get(int32(rec))
	if !ok {
		return
	}
	for k, v := range [3]float32{up.X, up.Y, up.Z} {
		binary.LittleEndian.PutUint32(it.Raw[uniqueDropPos+4*k:], math.Float32bits(v))
	}
	it.Tail = new(uint16)
	it.SyncToRaw()
	if m.fac == nil {
		m.fac = &facilityRuntime{}
	}
	m.fac.UniqueDrops++
}
