package world

import (
	"strings"

	"joanofarc/internal/entities"
	"joanofarc/internal/resources"
)

// Nation ids by .uni Kingdom value (case-insensitive). Checked against both
// retail autosaves: English → 1, French → 2; Mercen is the third live nation.
var kingdomNations = map[string]int16{
	"ENGLISH": 1,
	"FRENCH":  2,
	"MERCEN":  3,
}

// NationForKingdom maps a .uni/.pla Kingdom value to a nation id; unknown,
// empty and "none" kingdoms yield 0.
func NationForKingdom(k string) int16 {
	return kingdomNations[strings.ToUpper(strings.TrimSpace(k))]
}

// Spawn links a created unit to its placement.
type Spawn struct {
	Recno     int32
	Stage     *Stage
	Placement resources.UnitPlacement
	Type      *entities.UnitType // nil when the unit code is unknown
}

// Populate creates one unit per .uni placement, stage by stage in .wor node
// order and placement by placement in file order. Slot numbers therefore
// follow that order (the Mission 2 autosave holds S3L1_1's 46 units in slots
// 1–46 and S3L1_2's 88 in slots 47–134, then Joan). Positions are world
// coordinates (stage origin + local X/Y; Z as stored) and the heading is HD.
// types may be nil.
func (w *World) Populate(ents *entities.WorldEntities, types *entities.UnitTypeTable) []Spawn {
	var out []Spawn
	for _, st := range w.Stages {
		for _, pl := range st.Units {
			u := entities.Unit{
				NationID: NationForKingdom(pl.Kingdom),
				X:        st.Origin[0] + pl.X,
				Y:        st.Origin[1] + pl.Y,
				Z:        pl.Z,
				Heading:  pl.HD,
			}
			sp := Spawn{Stage: st, Placement: pl}
			if types != nil {
				if ut, ok := types.ByCode(pl.UnitFile); ok {
					sp.Type = &ut
				}
			}
			rec := ents.Units.Add(u)
			ents.AddNationMember(int32(u.NationID)) // 0x509250: the nation counts every unit it was given
			if up, ok := ents.Units.Get(rec); ok {
				up.Recno = int16(rec)
				up.SyncToRaw()
			}
			ents.RefreshNationLists(rec) // 0x509250 -> 0x4B5E40
			sp.Recno = rec
			out = append(out, sp)
		}
	}
	return out
}
