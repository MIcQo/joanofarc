package engine

import (
	"encoding/binary"

	"joanofarc/internal/entities"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
)

// The enhancer pipeline (0x497E10 and its consumers) [C i16 Q5.2, i23 s4].
// Nothing is cached: every query folds the equipped weapon slots, the bow and
// the carried rings again, and the ring requirement gate (0x4A42F0) reads the
// live HP/EP, so a ring switches on and off with them. The cunit stat fields
// stay BASE values (they are mirrored into the record every frame); the eff*
// getters add the enhancer term at the point of use.

// Equipped slot indices of entities.Equipment.Equipped (record offsets +2, +6,
// +0xA, +0xE of the 0x1E equipment object).
const (
	eqSlot0 = iota
	eqSlot1
	eqBow
	eqAmmo
)

// equipItem is a decoded entry {i16 item id, i16 count, i16 level} [H: the
// first six bytes of the 0x12 / 0x18 byte save records, i16 Q5.1].
type equipItem struct {
	id, count, level int
	def              resources.ItemDef
}

func decodeItem(b []byte, cat *resources.ItemCatalogue) (equipItem, bool) {
	id := int(int16(binary.LittleEndian.Uint16(b[0:])))
	def, ok := cat.ByID(id)
	if !ok {
		return equipItem{}, false
	}
	return equipItem{
		id: id, def: def,
		count: int(int16(binary.LittleEndian.Uint16(b[2:]))),
		level: int(int16(binary.LittleEndian.Uint16(b[4:]))),
	}, true
}

// equipment is the unit's equipment object (nil: no +0x1C1).
func (cb *combatSim) equipment(cu *cunit) *entities.Equipment {
	if r := cb.record(cu); r != nil {
		return r.Equipment
	}
	return nil
}

// slotItem is one equipped slot.
func (cb *combatSim) slotItem(eq *entities.Equipment, slot int) (equipItem, bool) {
	if eq == nil || eq.Equipped[slot] == nil || cb.items == nil {
		return equipItem{}, false
	}
	return decodeItem(eq.Equipped[slot][:], cb.items)
}

// weaponKind is the weapon-set kind (equipment +0x00).
func weaponKind(eq *entities.Equipment) int { return int(int16(binary.LittleEndian.Uint16(eq.Raw[:]))) }

// ringItems lists the live entries of the ring container in index order.
func (cb *combatSim) ringItems(eq *entities.Equipment) []equipItem {
	if eq == nil || eq.Containers[0] == nil || cb.items == nil {
		return nil
	}
	var out []equipItem
	n := eq.Containers[0].Items.Slots()
	for i := 1; i <= n; i++ {
		if rec, ok := eq.Containers[0].Items.Get(int32(i)); ok && eq.Containers[0].Items.IsLive(int32(i)) {
			if it, ok := decodeItem(rec[:], cb.items); ok {
				out = append(out, it)
			}
		}
	}
	return out
}

// enh is 0x497E10(type, recno) for a unit: 0 for a unit without equipment
// (callers then use the plain value), otherwise the live fold.
func (cb *combatSim) enh(cu *cunit, t int) int {
	eq := cb.equipment(cu)
	if eq == nil {
		return enhDefault(t)
	}
	var slots []int
	if k := weaponKind(eq); k > 0 && k < 2 {
		for _, s := range []int{eqSlot0, eqSlot1, eqBow} {
			if it, ok := cb.slotItem(eq, s); ok {
				if v, has := it.def.EffectValue(t, it.level); has {
					slots = append(slots, v)
				}
			}
		}
	}
	var rings []rules.EnhRing
	for _, it := range cb.ringItems(eq) {
		v, has := it.def.EffectValue(t, it.level)
		it := it
		rings = append(rings, rules.EnhRing{ID: it.id, Level: it.level, Value: v, Has: has,
			Gate: func() bool { return cb.requirementsMet(cu, it) }})
	}
	return rules.FoldEnhancer(t, slots, rings)
}

// enhDefault is the fold of an empty equipment: 100 for MORALE_DROP and
// EP_CONSUME, else 0.
func enhDefault(t int) int {
	if t == rules.EnhMoraleDrop || t == rules.EnhEPConsume {
		return 100
	}
	return 0
}

// requirementsMet is 0x4A42F0 (item, level, recno): every requirement
// {type, V, I, flag} compares the unit's live value with the threshold. The
// stat getters used here re-enter enh; a per-type guard returns the base value
// for a type already being folded, which breaks the MAX_HIT_POINT ring with a
// MAX_HIT_POINT requirement recursion [H: the original recurses forever].
func (cb *combatSim) requirementsMet(cu *cunit, it equipItem) bool {
	for _, rq := range it.def.Requirements {
		thr := rq.Value + (it.level-it.def.MinLevel)*rq.Inc
		var cur, need int
		switch rq.Type {
		case 1:
			cur, need = cu.hp, cb.effMaxH(cu)*thr/100
		case 2:
			cur, need = cu.ep, cb.effMaxE(cu)*thr/100
		case 3:
			cur, need = cb.effStr(cu), thr
		case 4:
			cur, need = cb.effDex(cu), thr
		case 5:
			cur, need = cb.effDef(cu), thr
		case 6:
			cur, need = cb.effLead(cu), thr
		case 0x12:
			cur, need = cb.teamMorale(cu.rec, 0), thr // 0x5103C0: team morale (i50)
		default:
			continue
		}
		if !rq.Over {
			if need < cur {
				return false
			}
		} else if cur < need {
			return false
		}
	}
	return true
}

// teamMorale is 0x5103C0 for unit record rec: without a team (+0x31 == 0)
// its own morale (+0x163); in a team without its own team object (+0x33 ==
// 0, a member) the leader's 0x5103C0 (via 0x4216D0); a leader with members
// averages its morale with every valid member's, integer division by
// 1 + valid members; a leader with an empty list keeps its own. [PORT] An
// invalid leader (the original would call through a null record) and a
// leader chain deeper than 4 give the unit's own morale.
func (cb *combatSim) teamMorale(rec, depth int) int {
	morale := func(r int, ur *entities.Unit) int {
		if cu := cb.units[r]; cu != nil {
			return cu.morale
		}
		return int(ur.Morale)
	}
	units := cb.ps.mp.ents.Units
	ur, ok := units.Get(int32(rec))
	if !ok {
		if cu := cb.units[rec]; cu != nil {
			return cu.morale
		}
		return 0
	}
	own := morale(rec, ur)
	if rdI16(ur.Raw[:], entities.UnitOffTeam) == 0 {
		return own
	}
	if ur.Sub33 == nil {
		l := rdI16(ur.Raw[:], entities.UnitOffLeader)
		if _, ok := units.Get(int32(l)); !ok || l == 0 || depth >= 4 {
			return own
		}
		return cb.teamMorale(l, depth+1)
	}
	list := teamList(ur.Sub33[:])
	if len(list) == 0 {
		return own
	}
	sum, n := own, 1
	for _, m := range list {
		if mr, ok := units.Get(int32(m)); ok && m != 0 {
			sum += morale(m, mr)
			n++
		}
	}
	return sum / n
}

// guarded runs the fold of type t once per unit at a time; a re-entrant query
// of the same type gets the empty-equipment value.
func (cb *combatSim) guarded(cu *cunit, t int) int {
	bit := uint32(1) << uint(t)
	if cu.enhBusy&bit != 0 {
		return enhDefault(t)
	}
	cu.enhBusy |= bit
	defer func() { cu.enhBusy &^= bit }()
	return cb.enh(cu, t)
}

func (cb *combatSim) effMaxH(cu *cunit) int { return cu.maxH + cb.guarded(cu, rules.EnhMaxHP) } // 0x523320
func (cb *combatSim) effMaxE(cu *cunit) int { return cu.maxE + cb.guarded(cu, rules.EnhMaxEP) } // 0x523700
func (cb *combatSim) effStr(cu *cunit) int  { return cu.str + cb.guarded(cu, rules.EnhStrength) }
func (cb *combatSim) effDex(cu *cunit) int  { return cu.dex + cb.guarded(cu, rules.EnhDexterity) }
func (cb *combatSim) effDef(cu *cunit) int  { return cu.def + cb.guarded(cu, rules.EnhDefense) }
func (cb *combatSim) effLead(cu *cunit) int { return cu.lead + cb.guarded(cu, rules.EnhLeadership) }

// epConsume is 0x497E10(0x15): the EP cost scaler, 100 without equipment.
func (cb *combatSim) epConsume(cu *cunit) int { return cb.guarded(cu, rules.EnhEPConsume) }

// weaponTerms is the weapon part of 0x5104F0: with equipment in weapon-set
// kind 1 the sum of the slot 0/1 item values (Damage + (level-MinLevel)*Inc)
// scaled by q(7); a unit with no equipped weapon keeps its unit.res value
// [H: the original always places the unit.res items into the slots, Go's
// preview units and fresh heroes have none].
func (cb *combatSim) weaponTerms(cu *cunit, f *rules.Fighter) {
	eq := cb.equipment(cu)
	if eq == nil {
		return
	}
	f.Mods = true
	f.WeaponMult = float32(cb.guarded(cu, rules.EnhWeaponDamage)+100) * 0.01
	f.PowerMult = float32(cb.guarded(cu, rules.EnhWeaponMult)+100) * 0.01
	if weaponKind(eq) == 1 {
		sum, any := 0, false
		for _, s := range []int{eqSlot0, eqSlot1} {
			if it, ok := cb.slotItem(eq, s); ok {
				sum += it.def.WeaponValue(it.level)
				any = true
			}
		}
		if any {
			f.WeaponValue = sum
		}
	}
	if bow, ok := cb.slotItem(eq, eqBow); ok {
		f.RangedValue = bow.def.WeaponValue(bow.level)
		if am, ok := cb.slotItem(eq, eqAmmo); ok {
			f.RangedValue += am.def.WeaponValue(am.level)
			f.RangedAmmo = true
		}
	}
}

// reduceTerms are the victim's damage-sustained factors (0x510E80, 0x510F10).
func (cb *combatSim) reduceTerms(cu *cunit, f *rules.Fighter) {
	if cb.equipment(cu) == nil {
		return
	}
	f.Mods = true
	q16 := cb.guarded(cu, rules.EnhDamageSustain)
	f.ReduceMelee = rules.MeleeReduce(cb.guarded(cu, rules.EnhReduceMelee), q16)
	f.ReduceRank = rules.RangedReduce(q16)
}

// troopCapacity is 0x448080 for a leader.
func (cb *combatSim) troopCapacity(cu *cunit, members int) int {
	return rules.TroopCapacity(cb.effLead(cu), cb.guarded(cu, rules.EnhTroopSize), cb.equipment(cu) != nil, members)
}
