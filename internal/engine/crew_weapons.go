package engine

import (
	"encoding/binary"

	"joanofarc/internal/entities"
)

// Hand weapons of a unit: +0x1BD is the item recno in hand slot A, +0x1BF
// the one in slot B (shield or bow).
//
// 0x50A480(item, bone, slot, out) stores the item in the slot; a different
// valid item already there (0x425D50 == 0) is deleted (0x49F370) when the
// caller passes no out pointer, as every caller below does.
//
// The original first fills the two slots in 0x52B970, from the model build
// 0x442820: an attached unit (+0x384 valid) keeps a valid slot A item or
// makes one of the engine slot's weapon type; any other unit keeps valid
// items and makes the missing ones from its equipment by the weapon-set
// kind, exactly as 0x65B9B0 does. [PORT] The port builds no model per unit
// record, so the two words stay 0 until the first call below: an unattached
// unit whose slot A word is 0 shows its own weapon (ownHandAHidden), and the
// first 0x65B9B0 / re-draw makes the item records.
const (
	unitOffHandA = 0x1BD
	unitOffHandB = 0x1BF
	itemOffType  = 0x0A // item +0x0A: the item type id
)

func handOff(slot int) int {
	if slot == 1 {
		return unitOffHandB
	}
	return unitOffHandA
}

// handItem is the item recno in a hand slot and 0x425D50 == 0 for it.
func handItem(ents *entities.WorldEntities, r *entities.Unit, slot int) (item int, valid bool) {
	item = rdI16(r.Raw[:], handOff(slot))
	if item != 0 {
		_, valid = ents.Items.Get(int32(item))
	}
	return item, valid
}

// setHand is 0x50A480(item, bone, slot, 0) on unit u.
func (cb *combatSim) setHand(u, slot, item int) {
	ents := cb.ps.mp.ents
	r, ok := ents.Units.Get(int32(u))
	if !ok {
		return
	}
	if old, valid := handItem(ents, r, slot); valid && old != item {
		ents.Items.Delete(int32(old))
	}
	putU16(r.Raw[:], handOff(slot), uint16(int16(item)))
}

// newHandItem is 0x49EA90(type) for the equipment slot record 0x4974F0(0 /
// 1) or 0x497560 returned: 0 when the slot holds nothing.
func (cb *combatSim) newHandItem(eq *entities.Equipment, eqSlot int) int {
	sc := cb.ps.mp.script
	if eq.Equipped[eqSlot] == nil || sc == nil || sc.unitsHost == nil {
		return 0
	}
	id := int(int16(binary.LittleEndian.Uint16(eq.Equipped[eqSlot][:])))
	if id < 1 {
		return 0
	}
	return sc.unitsHost.NewItem(id)
}

// dropHandA is 0x50A480(0, 0, 0, 0): hand slot A is emptied and the item it
// held is deleted.
func (cb *combatSim) dropHandA(u int) { cb.setHand(u, 0, 0) }

// redrawWeapons puts a unit's own weapons back in its hands, by the
// weapon-set kind of its equipment (+0x1C1 -> word 0; 0 = nothing): kind 1
// fills slot A from the equipment's weapon slot 0x4974F0(0) (+2) and slot B
// from 0x4974F0(1) (+6); kind 2 and above fill only slot B, from the bow
// slot 0x497560 (+0x0A). A filled slot gets a new item of the slot's type
// (0x49EA90), stored by 0x50A480(item, type +0x0A, slot, 0), which deletes
// the item it replaces.
//
// fresh is the inline form of the kill handler 0x7C6240 (dis
// 0x7C67BC..0x7C6952): the items are always made. Without fresh it is
// 0x65B9B0 (get_default_weapon, 0x657CC0, 0x535020, 0x4E8500): a slot whose
// item is valid keeps it (0x50A480 with the same item) and only an invalid
// or empty slot gets a new one. Slot A of a kind 2 unit is touched by
// neither form.
func (cb *combatSim) redrawWeapons(u int, fresh bool) {
	if cb.ps == nil || cb.ps.mp == nil || cb.ps.mp.ents == nil {
		return
	}
	ents := cb.ps.mp.ents
	r, ok := ents.Units.Get(int32(u))
	if !ok || r.Equipment == nil {
		return
	}
	draw := func(slot, eqSlot int) {
		if !fresh {
			if _, valid := handItem(ents, r, slot); valid {
				return
			}
		}
		if item := cb.newHandItem(r.Equipment, eqSlot); item != 0 {
			cb.setHand(u, slot, item)
		}
	}
	switch kind := weaponKind(r.Equipment); {
	case kind == 0:
	case kind < 2:
		draw(0, eqSlot0)
		draw(1, eqSlot1)
	default:
		draw(1, eqBow)
	}
}

// ownHandAHidden reports that the unit's own slot A weapon is not in its
// hand: the unit crews an engine (0x657670 replaced slot A by the slot's
// weapon or by nothing), or slot A holds a valid item of another type than
// its equipment's slot A weapon (a slot weapon kept by 0x65B9B0).
func ownHandAHidden(ents *entities.WorldEntities, rec int32) bool {
	if ents == nil {
		return false
	}
	r, ok := ents.Units.Get(rec)
	if !ok {
		return false
	}
	if rdI32(r.Raw[:], unitOffAttEngine) != 0 {
		return true
	}
	item, valid := handItem(ents, r, 0)
	if !valid {
		return false
	}
	it, _ := ents.Items.Get(int32(item))
	own := 0
	if r.Equipment != nil && r.Equipment.Equipped[eqSlot0] != nil {
		own = int(binary.LittleEndian.Uint16(r.Equipment.Equipped[eqSlot0][:]))
	}
	return int(binary.LittleEndian.Uint16(it.Raw[itemOffType:])) != own
}

// cascadeCrew releases unit c from slot i of the dying engine (0x7C6240, one
// branch of the slot loop): the crew link goes (+0x380 = -1, +0x384 = +0x388
// = 0), its orders are cancelled (0x528300, 0x4BB660, queue freed), then the
// unit state +0x21D is zeroed and the idle request 0x508B90(0, 1) runs on
// the record idleRec. On a battering ram (type +0x118 == 0xB) an operator
// slot (role flag & 2) whose unit is not dead (0x42D0E0) dies with the
// engine (+0x120 = 0, 0x4FE510(0), 0x7C6240 with the same killer); every
// other released unit gets its weapons back (redrawWeapons, fresh).
func (cb *combatSim) cascadeCrew(c, i, idleRec int, ram bool, roles []string, killer *cunit) {
	cr, ok := cb.ps.mp.ents.Units.Get(int32(c))
	if c < 1 || !ok {
		return
	}
	wrI32(cr.Raw[:], unitOffAttCache, -1)
	wrI32(cr.Raw[:], unitOffAttIndex, 0)
	wrI32(cr.Raw[:], unitOffAttEngine, 0)
	if cb.ps.ai != nil {
		cb.ps.ai.interruptOrders(c) // 0x528300, then 0x4BB660 on a running order
	} else if cb.cancelOrders != nil {
		cb.cancelOrders(c)
	}
	if ir, ok := cb.ps.mp.ents.Units.Get(int32(idleRec)); ok && idleRec > 0 {
		putU16(ir.Raw[:], unitOffAnimSpec, 0)
		if iu := cb.units[idleRec]; iu != nil && cb.alive(iu) {
			if idleRec == cb.hero {
				cb.ps.heroSetIdle()
			} else {
				cb.endAttack(idleRec)
				cb.toIdle(iu)
			}
		}
	}
	cu := cb.units[c]
	if ram && i < len(roles) && slotKind(roles[i])&2 != 0 && cu != nil && cb.alive(cu) {
		cu.flag, cu.hp = 0, 0
		cb.syncRecord(cu)
		cb.onDeath(cu, killer)
		cb.die(cu)
		return
	}
	cb.redrawWeapons(c, true)
}
