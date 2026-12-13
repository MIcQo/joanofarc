package engine

import (
	"encoding/binary"
	"strings"

	"joanofarc/internal/entities"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
	"joanofarc/internal/ui"
)

// stripTypes is the 8-entry hero type table DAT_00A6A570, filled by the HUD
// ctor 0x6F94F0 from the names at 0xA27D48 [C i66 Q1].
var stripTypes = [8]string{"JOAN_OF_ARC", "JEAN_DE_METZ", "LAHIRE", "ALENCON", "ORLEAN", "CHARLIE7", "arthur_de_richemont", "FLAVY"}

// unitOffStripGate is the byte tested == 0 by the list builder 0x6FF950.
const unitOffStripGate = 0x30

// heroStrip is the list builder 0x6FF950 plus the per-slot fields of 0x6F9B60
// [C i66 Q1]. It is rebuilt every frame (nothing is cached). A unit is kept
// when it has the controlled hero's nation, tier +0x104 > 3, +0x30 == 0, its
// type is in stripTypes and 0x42D0E0 (dead) is false; the lowest recno wins
// per type; the list is compacted in table order (capped at 8). The i36 note
// "dead heroes not hidden" was wrong: dead heroes leave the strip.
// armour returns the armour item code of a unit (+0x15F armour item id -> item code).
// Tint Active is +0x2F == 0 && +0x2E1 == 0 && onMap(rec), the view test 0x717A90
// (hudRuntime.minimapWindow; nil: true) [C i66 Q1, i67 Q3b].
func heroStrip(ents *entities.WorldEntities, types *entities.UnitTypeTable, ctl int32, armour func(rec int32, t entities.UnitType) string, onMap func(rec int32) bool) []ui.HeroSlot {
	cu, ok := ents.Units.Get(ctl)
	if !ok || types == nil {
		return nil
	}
	var recs [len(stripTypes)]int32
	var utype [len(stripTypes)]entities.UnitType
	ents.Units.ForEachLive(func(rec int32, u *entities.Unit) {
		if u.NationID != cu.NationID || rdI32(u.Raw[:], entities.UnitOffTier) <= 3 || u.Raw[unitOffStripGate] != 0 ||
			rules.IsDead(u.HP, u.StateFlag) {
			return
		}
		t, ok := types.ByID(unitTypeID(u))
		if !ok {
			return
		}
		for i, n := range stripTypes {
			if strings.EqualFold(t.Def.Code, n) && recs[i] == 0 { // ascending recno: the first is the lowest
				recs[i], utype[i] = rec, t
			}
		}
	})
	var out []ui.HeroSlot
	for i := range recs {
		if recs[i] == 0 {
			continue
		}
		u, _ := ents.Units.Get(recs[i])
		cf := strings.TrimSpace(utype[i].Def.Raw["cfilename"])
		squad, morale := stripSquad(ents, u)
		out = append(out, ui.HeroSlot{
			Portrait: ui.StripPortrait(cf, armour(recs[i], utype[i])),
			HP:       int(u.HP), MaxHP: int(u.BaseMaxHP), Morale: morale, Squad: squad,
			Controlled: recs[i] == ctl,
			Active:     u.Raw[0x2F] == 0 && u.Raw[unitOffPrisoner] == 0 && (onMap == nil || onMap(recs[i])),
			OnHold:     unitOnHold(u.Raw[:]),
		})
	}
	return out
}

// stripSquad is the squad part of a strip slot in 0x6F9B60: the count box
// shows the raw member count byte of the team object (+0x33 -> +2, signed,
// box drawn when non-zero, 0x58FCA0), and the CMBASE / CMORAL pips need a
// team with count > 0 and use 0x6FFB40: the integer mean of morale +0x163
// over the hero and every valid member record [C i36 3.7]. The majority class
// 0x6FFC40 is computed there too, but its result is never drawn or stored,
// so it has no port.
func stripSquad(ents *entities.WorldEntities, u *entities.Unit) (count, morale int) {
	if u.Sub33 == nil {
		return 0, 0
	}
	count = int(int8(u.Sub33[teamOffCount]))
	if count <= 0 {
		return count, 0
	}
	sum, n := int(u.Morale), 1
	for _, m := range teamList(u.Sub33[:]) {
		if mr, ok := ents.Units.Get(int32(m)); ok && m != 0 {
			sum += int(mr.Morale)
			n++
		}
	}
	return count, sum / n
}

// armourCode returns the strip's armour lookup: unit +0x15F is the armour item
// id (1-based, 0 none), seeded at spawn from the type's EArmorCode (initUnit,
// 0x4F8550) and overwritten by WearArmour / set_unit_armor_id [C i67 Q2]; the
// item code is read from the item table. An unknown id gives "" (no portrait).
func armourCode(ents *entities.WorldEntities, items *resources.ItemCatalogue) func(rec int32, t entities.UnitType) string {
	return func(rec int32, _ entities.UnitType) string {
		u, ok := ents.Units.Get(rec)
		if !ok {
			return ""
		}
		d, ok := items.ByID(int(int16(binary.LittleEndian.Uint16(u.Raw[entities.UnitOffArmorID:]))))
		if !ok {
			return ""
		}
		return strings.TrimSpace(d.Code)
	}
}
