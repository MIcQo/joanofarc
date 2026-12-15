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
	s, _ := heroStripRecs(ents, types, ctl, armour, onMap)
	return s
}

// heroStripRecs is heroStrip plus the unit recno of each slot (the strip's
// tag list +0x125 that the level-up arrows 0x704260 walk).
func heroStripRecs(ents *entities.WorldEntities, types *entities.UnitTypeTable, ctl int32, armour func(rec int32, t entities.UnitType) string, onMap func(rec int32) bool) ([]ui.HeroSlot, []int32) {
	cu, ok := ents.Units.Get(ctl)
	if !ok || types == nil {
		return nil, nil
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
	var recsOut []int32
	for i := range recs {
		if recs[i] == 0 {
			continue
		}
		u, _ := ents.Units.Get(recs[i])
		cf := strings.TrimSpace(utype[i].Def.Raw["cfilename"])
		squad, morale := stripSquad(ents, u)
		arm := ""
		if armour != nil {
			arm = armour(recs[i], utype[i])
		}
		out = append(out, ui.HeroSlot{
			Portrait: ui.StripPortrait(cf, arm),
			HP:       int(u.HP), MaxHP: int(u.BaseMaxHP), Morale: morale, Squad: squad,
			SquadClass: squadMajorityClass(ents, types, u),
			Controlled: recs[i] == ctl,
			Active:     u.Raw[0x2F] == 0 && u.Raw[unitOffPrisoner] == 0 && (onMap == nil || onMap(recs[i])),
			OnHold:     unitOnHold(u.Raw[:]),
		})
		recsOut = append(recsOut, recs[i])
	}
	return out, recsOut
}

// stripSquad is the squad part of a strip slot in 0x6F9B60: the count box
// shows the raw member count byte of the team object (+0x33 -> +2, signed,
// box drawn when non-zero, 0x58FCA0), and the CMBASE / CMORAL pips need a
// team with count > 0 and use 0x6FFB40: the integer mean of morale +0x163
// over the hero and every valid member record [C i36 3.7]. The majority class
// 0x6FFC40 is squadMajorityClass.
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

// squadMajorityClass is 0x6FFC40: the type class (type record 0x42D0A0 +2,
// unitClassID, FACTS g5#Q4.5, h3 sec 1) held by most valid members of the
// unit's team (+0x33, count +2, i16 recnos from +3; invalid recnos skipped
// like 0x428B70). The leader itself is not counted. The running best starts
// at class 0 and moves to a member's class right after its bucket is
// incremented, only when that bucket strictly exceeds the best one, so a tie
// stays with the class that reached the count first ([3,5,5,3] gives 5). No
// team, an empty team or a negative count byte give 0.
//
// The strip draw 0x6F9B60 calls it twice and draws nothing from it: at
// 0x6FC7B8 the result (stored to a local at 0x6FC7BD) only drives a member
// search 0x6FC7D4..0x6FC866 that breaks on the first member of that class
// and then continues the slot loop at 0x6FAF45 with the hit unused; at
// 0x6FC987 the result is stored to a local at 0x6FC98C that is never read
// before the return at 0x6FCA80. It is carried as HeroSlot.SquadClass.
func squadMajorityClass(ents *entities.WorldEntities, types *entities.UnitTypeTable, u *entities.Unit) int {
	if u.Sub33 == nil {
		return 0
	}
	var buckets [10]int
	best := 0
	for _, m := range teamList(u.Sub33[:]) {
		mr, ok := ents.Units.Get(int32(m))
		if !ok || m == 0 {
			continue
		}
		// Every original unit has a type record; a Go record without a loaded
		// type takes class 1 as memberClassPos (ai_teams.go) and unitClassID do.
		c := 1
		if ut, ok := types.ByID(unitTypeID(mr)); ok {
			c = unitClassID(ut.Def.Raw["unitclass"])
		}
		buckets[c]++
		if buckets[best] < buckets[c] {
			best = c
		}
	}
	return best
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
