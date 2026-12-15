package engine

import (
	"encoding/binary"

	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/savecompat"
)

// Crew slot arrays of the siege engines in section 13.
//
// The unit type loader 0x525080 (l.542-560) reads the type's crew slot count
// +0x1AD with atoi from the AttachPointCount value and allocates the slot
// tables from it. Every unit whose type has K = +0x1AD > 0 owns two arrays
// of K longs: +0x378 (the seated unit of each slot) and +0x37C (the unit
// that reserved it). The unit element writer 0x47DBE0 (l.40-50) stores K
// longs of +0x378, then K longs of +0x37C, between the +0x2A1 block and the
// two counted tails; the reader 0x47DE30 (l.101-125) re-allocates both arrays
// from the type and reads them back in the same order. The script keeps the
// arrays as SideState.Attach (builtins_m8b.go), keyed by the engine's recno.

// unitCrewCount is the type +0x1AD of the unit record rec (+0x3B type id),
// 0 for an unknown type.
func unitCrewCount(t *entities.UnitTypeTable, rec []byte) int {
	if t == nil || len(rec) < entities.UnitOffType+2 {
		return 0
	}
	ut, ok := t.ByID(int(int16(binary.LittleEndian.Uint16(rec[entities.UnitOffType:]))))
	if !ok {
		return 0
	}
	if n := unitRawInt(ut, "AttachPointCount"); n > 0 {
		return n
	}
	return 0
}

// crewKLookup is savecompat.ParseOptions.UnitKLookup over the type table.
func crewKLookup(t *entities.UnitTypeTable) func([]byte) int {
	if t == nil {
		return nil
	}
	return func(rec []byte) int { return unitCrewCount(t, rec) }
}

// saveKLookup is the crew count lookup of the engine's data, nil without it.
func (e *Engine) saveKLookup() func([]byte) int {
	if e == nil || e.FS == nil {
		return nil
	}
	cat, err := loadUnitsHostCatalogues(e.FS)
	if err != nil || cat == nil {
		return nil
	}
	return crewKLookup(cat.utypes)
}

// exportCrew writes the live crew arrays into the section 13 records of the
// units whose type has crew slots: K occupants, then K reservations; a slot
// the script never touched is 0 (the arrays are zero-filled at creation).
func exportCrew(units *savecompat.UnitArraySnapshot, t *entities.UnitTypeTable, attach map[int]*gscript.AttachSlots) {
	if units == nil || t == nil {
		return
	}
	for i := range units.Slots {
		sl := &units.Slots[i]
		if !sl.Live {
			continue
		}
		k := unitCrewCount(t, sl.Unit.Raw[:])
		if k == 0 {
			continue
		}
		longs := make([]uint32, 2*k)
		if a := attach[i+1]; a != nil {
			for j := 0; j < k; j++ {
				if j < len(a.Occ) {
					longs[j] = uint32(int32(a.Occ[j]))
				}
				if j < len(a.Res) {
					longs[k+j] = uint32(int32(a.Res[j]))
				}
			}
		}
		sl.Unit.KLongs = longs
	}
}

// importCrew rebuilds the crew arrays from a loaded section 13.
func importCrew(units *savecompat.UnitArraySnapshot, t *entities.UnitTypeTable) map[int]*gscript.AttachSlots {
	out := map[int]*gscript.AttachSlots{}
	if units == nil {
		return out
	}
	for i, sl := range units.Slots {
		if !sl.Live {
			continue
		}
		k := len(sl.Unit.KLongs) / 2
		if t != nil {
			if n := unitCrewCount(t, sl.Unit.Raw[:]); n > 0 && 2*n <= len(sl.Unit.KLongs) {
				k = n
			}
		}
		if k == 0 {
			continue
		}
		a := &gscript.AttachSlots{Occ: make([]int, k), Res: make([]int, k)}
		for j := 0; j < k; j++ {
			a.Occ[j] = int(int32(sl.Unit.KLongs[j]))
			a.Res[j] = int(int32(sl.Unit.KLongs[k+j]))
		}
		out[i+1] = a
	}
	return out
}
