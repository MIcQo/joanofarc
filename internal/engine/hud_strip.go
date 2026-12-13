package engine

import (
	"strings"

	"joanofarc/internal/entities"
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
// armour returns the armour item code of a unit (+0x15F -> item code).
// Tint Active is +0x2F == 0 && +0x2E1 == 0; the view-window position test
// 0x717A90 is not modelled and counted true [H].
func heroStrip(ents *entities.WorldEntities, types *entities.UnitTypeTable, ctl int32, armour func(rec int32, t entities.UnitType) string) []ui.HeroSlot {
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
		out = append(out, ui.HeroSlot{
			Portrait: ui.StripPortrait(cf, armour(recs[i], utype[i])),
			HP:       int(u.HP), MaxHP: int(u.BaseMaxHP), Morale: int(u.Morale),
			Controlled: recs[i] == ctl,
			Active:     u.Raw[0x2F] == 0 && u.Raw[unitOffPrisoner] == 0,
			OnHold:     unitOnHold(u.Raw[:]),
		})
	}
	return out
}

// armourCodeOf is the armour item code of a unit [S i66: +0x15F is
// initialised from unit.res EArmorCode, initialiser not read]: the code of the
// last armour worn through WearArmour, else the type's EArmorCode.
func (h *hudRuntime) armourCodeOf(rec int32, t entities.UnitType) string {
	if c, ok := h.armourWorn[rec]; ok {
		return c
	}
	return strings.TrimSpace(t.Def.Raw["earmorcode"])
}
