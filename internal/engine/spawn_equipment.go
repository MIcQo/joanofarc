package engine

import (
	"encoding/binary"
	"strings"

	"joanofarc/internal/entities"
	"joanofarc/internal/resources"
)

// spawnEquipment is the item part of unit creation 0x4F8550: the unit type's
// default items go into the equipment slots at their item MinLevel (+0x36):
//   - PWeaponId (+0x171) -> weapon slot A (+2) via 0x4970C0(1,0,...), count 1,
//     the two extra dwords = the item's MP (+0x42); weapon-set mode = 1;
//   - SWeaponId (+0x173) -> weapon slot B (+6) via 0x4970C0(1,1,...);
//   - PRangeWeaponId (+0x175) -> the bow slot (+0xA) via 0x497270, count 1,
//     extras = MP; mode = 2 when it is still 0;
//   - SRangeWeaponId (+0x177) -> the ammo slot (+0xE) via 0x4973A0 with
//     count = the item's Quantity (+0x2A), no extras.
//
// This is what puts Joan's sword in the F1 card's weapon slot [C 0x4F8550;
// item +0x2A = Quantity, +0x42 = MP from the loader 0x4A0160].
func spawnEquipment(eq *entities.Equipment, items *resources.ItemCatalogue, r map[string]string) {
	if eq == nil || items == nil {
		return
	}
	put := func(slot int, code string, ammo bool) bool {
		code = strings.TrimSpace(code)
		if code == "" || strings.EqualFold(code, "none") {
			return false
		}
		id := items.IDByCode(code)
		def, ok := items.ByID(id)
		if !ok || id == 0 {
			return false
		}
		var rec [entities.EquippedItemRecSize]byte
		binary.LittleEndian.PutUint16(rec[0:], uint16(int16(id)))
		count, extra := 1, uint32(atoi(def.Raw["mp"]))
		if ammo {
			count, extra = def.Quantity, 0
		}
		binary.LittleEndian.PutUint16(rec[eqOffCount:], uint16(int16(count)))
		binary.LittleEndian.PutUint16(rec[eqOffLevel:], uint16(int16(def.MinLevel)))
		binary.LittleEndian.PutUint32(rec[eqOffExtra:], extra)
		binary.LittleEndian.PutUint32(rec[eqOffExtra+4:], extra)
		eq.Equipped[slot] = &rec
		return true
	}
	mode := int16(binary.LittleEndian.Uint16(eq.Raw[0:]))
	if put(eqSlot0, r["pweaponid"], false) {
		mode = 1
	}
	put(eqSlot1, r["sweaponid"], false)
	if put(eqBow, r["prangeweaponid"], false) && mode == 0 {
		mode = 2
	}
	put(eqAmmo, r["srangeweaponid"], true)
	binary.LittleEndian.PutUint16(eq.Raw[0:], uint16(mode))
	eq.SyncPointers()
}
