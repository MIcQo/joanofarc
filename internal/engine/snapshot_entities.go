package engine

import (
	"joanofarc/internal/entities"
	"joanofarc/internal/savecompat"
)

// EntitySnapshots bundles the four M6 entity section DTOs (sections 7, 9, 10, 13)
// exchanged between live entities.WorldEntities and savecompat (doc 07 §3, §8).
type EntitySnapshots struct {
	Nations    *savecompat.NationArraySnapshot
	Facilities *savecompat.FacilityArraySnapshot
	Items      *savecompat.ItemArraySnapshot
	Units      *savecompat.UnitArraySnapshot
}

// ImportEntitySnapshots constructs a live entities.WorldEntities from
// savecompat section 7, 9, 10, and 13 DTOs, preserving exact 1-based slot
// positions, LIFO free lists, poison dwords, typed fields, and raw shadows.
func ImportEntitySnapshots(snaps EntitySnapshots) *entities.WorldEntities {
	w := entities.NewWorldEntities()

	if snaps.Nations != nil {
		w.NationHeader = snaps.Nations.Header
		slots := make([]entities.SlotEntry[entities.Nation], len(snaps.Nations.Slots))
		for i, s := range snaps.Nations.Slots {
			if !s.Live {
				continue
			}
			n := entities.Nation{
				Raw:        s.Nation.Raw,
				SubRecords: s.Nation.SubRecords,
			}
			for li := 0; li < 3; li++ {
				if len(s.Nation.ExtraLists[li]) > 0 {
					n.ExtraLists[li] = append([]uint16(nil), s.Nation.ExtraLists[li]...)
				}
			}
			slots[i] = entities.SlotEntry[entities.Nation]{Live: true, Value: n}
		}
		w.Nations = entities.RestoreSlotArray(slots, toEntityFreeList(snaps.Nations.FreeList))
	}

	if snaps.Facilities != nil {
		slots := make([]entities.SlotEntry[entities.Facility], len(snaps.Facilities.Slots))
		for i, s := range snaps.Facilities.Slots {
			if !s.Live {
				continue
			}
			f := entities.Facility{
				Class:     s.Facility.Class,
				Raw:       s.Facility.Raw,
				ExtraKind: entities.FacilityExtraKind(s.Facility.WriterKind),
				Extra:     cloneBytes(s.Facility.Extra),
				SubLists:  cloneByteMatrix(s.Facility.SubLists),
			}
			if s.Facility.Tail != nil {
				v := *s.Facility.Tail
				f.Tail = &v
			}
			slots[i] = entities.SlotEntry[entities.Facility]{Live: true, Value: f}
		}
		w.Facilities = entities.RestoreSlotArray(slots, toEntityFreeList(snaps.Facilities.FreeList))
	}

	if snaps.Items != nil {
		slots := make([]entities.SlotEntry[entities.Item], len(snaps.Items.Slots))
		for i, s := range snaps.Items.Slots {
			if !s.Live {
				continue
			}
			it := entities.Item{
				Class:        s.Item.Class,
				Raw:          s.Item.Raw,
				ModelPathRaw: cloneBytes(s.Item.ModelPathRaw),
			}
			if s.Item.SubHead != nil {
				v := *s.Item.SubHead
				it.SubHead = &v
			}
			if s.Item.SubRec != nil {
				v := *s.Item.SubRec
				it.SubRec = &v
			}
			if s.Item.SubTail != nil {
				v := *s.Item.SubTail
				it.SubTail = &v
			}
			if s.Item.Tail != nil {
				v := *s.Item.Tail
				it.Tail = &v
			}
			if s.Item.HasExtra {
				it.Extra = cloneBytes(s.Item.Extra)
				if it.Extra == nil {
					it.Extra = []byte{} // distinguish 0-byte extra record from base-only nil
				}
			}
			it.SyncFromRaw()
			slots[i] = entities.SlotEntry[entities.Item]{Live: true, Value: it}
		}
		w.Items = entities.RestoreSlotArray(slots, nil)
	}

	if snaps.Units != nil {
		w.UnitArrayHeader = snaps.Units.Header
		slots := make([]entities.SlotEntry[entities.Unit], len(snaps.Units.Slots))
		for i, s := range snaps.Units.Slots {
			if !s.Live {
				continue
			}
			u := importUnit(&s.Unit)
			slots[i] = entities.SlotEntry[entities.Unit]{Live: true, Value: u}
		}
		w.Units = entities.RestoreSlotArray(slots, toEntityFreeList(snaps.Units.FreeList))
	}

	return w
}

// ExportEntitySnapshots converts live entities.WorldEntities into savecompat
// DTOs for sections 7, 9, 10, and 13.
func ExportEntitySnapshots(w *entities.WorldEntities) EntitySnapshots {
	var out EntitySnapshots
	if w == nil {
		return out
	}

	if w.Nations != nil {
		rawSlots, fl := w.Nations.Snapshot()
		ns := &savecompat.NationArraySnapshot{
			Header:   w.NationHeader,
			Slots:    make([]savecompat.NationSlotSnapshot, len(rawSlots)),
			FreeList: toCompatFreeList(fl),
		}
		for i, s := range rawSlots {
			if !s.Live {
				continue
			}
			n := savecompat.NationSnapshot{
				Raw:        s.Value.Raw,
				SubRecords: s.Value.SubRecords,
			}
			for li := 0; li < 3; li++ {
				if len(s.Value.ExtraLists[li]) > 0 {
					n.ExtraLists[li] = append([]uint16(nil), s.Value.ExtraLists[li]...)
				}
			}
			ns.Slots[i] = savecompat.NationSlotSnapshot{Live: true, Nation: n}
		}
		out.Nations = ns
	}

	if w.Facilities != nil {
		rawSlots, fl := w.Facilities.Snapshot()
		fs := &savecompat.FacilityArraySnapshot{
			Slots:    make([]savecompat.FacilitySlotSnapshot, len(rawSlots)),
			FreeList: toCompatFreeList(fl),
		}
		for i, s := range rawSlots {
			if !s.Live {
				continue
			}
			v := s.Value
			v.SyncToRaw()
			fac := savecompat.FacilitySnapshot{
				Class:      v.Class,
				Raw:        v.Raw,
				WriterKind: savecompat.FacilityWriterKind(v.ExtraKind),
				Extra:      cloneBytes(v.Extra),
				SubLists:   cloneByteMatrix(v.SubLists),
			}
			if v.Tail != nil {
				tv := *v.Tail
				fac.Tail = &tv
			}
			fs.Slots[i] = savecompat.FacilitySlotSnapshot{Live: true, Facility: fac}
		}
		out.Facilities = fs
	}

	if w.Items != nil {
		rawSlots, _ := w.Items.Snapshot()
		is := &savecompat.ItemArraySnapshot{
			Slots: make([]savecompat.ItemSlotSnapshot, len(rawSlots)),
		}
		for i, s := range rawSlots {
			if !s.Live {
				continue
			}
			v := s.Value
			v.SyncToRaw()
			it := savecompat.ItemSnapshot{
				Class:        v.Class,
				Raw:          v.Raw,
				ModelPathRaw: cloneBytes(v.ModelPathRaw),
			}
			if v.SubHead != nil {
				sv := *v.SubHead
				it.SubHead = &sv
			}
			if v.SubRec != nil {
				sv := *v.SubRec
				it.SubRec = &sv
			}
			if v.SubTail != nil {
				sv := *v.SubTail
				it.SubTail = &sv
			}
			if v.Tail != nil {
				sv := *v.Tail
				it.Tail = &sv
			}
			if v.Extra != nil {
				it.HasExtra = true
				it.Extra = cloneBytes(v.Extra)
			}
			is.Slots[i] = savecompat.ItemSlotSnapshot{Live: true, Item: it}
		}
		out.Items = is
	}

	if w.Units != nil {
		rawSlots, fl := w.Units.Snapshot()
		us := &savecompat.UnitArraySnapshot{
			Header:   w.UnitArrayHeader,
			Slots:    make([]savecompat.UnitSlotSnapshot, len(rawSlots)),
			FreeList: toCompatFreeList(fl),
		}
		for i, s := range rawSlots {
			if !s.Live {
				continue
			}
			u := s.Value
			us.Slots[i] = savecompat.UnitSlotSnapshot{Live: true, Unit: exportUnit(&u)}
		}
		out.Units = us
	}

	return out
}

func importUnit(s *savecompat.UnitSnapshot) entities.Unit {
	u := entities.Unit{
		Raw:     s.Raw,
		Sub3B:   s.Sub3B,
		SubPtr4: s.SubPtr4,
	}
	if s.Sub33 != nil {
		v := *s.Sub33
		u.Sub33 = &v
	}
	if len(s.SubPtr4Arr) > 0 {
		u.SubPtr4Arr = append([][8]byte(nil), s.SubPtr4Arr...)
	}
	if s.Equipment != nil {
		eq := &entities.Equipment{Raw: s.Equipment.Raw}
		for i := 0; i < 4; i++ {
			if s.Equipment.Equipped[i] != nil {
				v := *s.Equipment.Equipped[i]
				eq.Equipped[i] = &v
			}
		}
		for i := 0; i < 3; i++ {
			if cs := s.Equipment.Containers[i]; cs != nil {
				cells := make([][]byte, len(cs.Cells))
				for ci, cell := range cs.Cells {
					cells[ci] = cloneBytes(cell)
				}
				cSlots := make([]entities.SlotEntry[[entities.ContainerItemRecSize]byte], len(cs.Slots))
				for si, sl := range cs.Slots {
					cSlots[si] = entities.SlotEntry[[entities.ContainerItemRecSize]byte]{Live: sl.Live, Value: sl.Raw}
				}
				eq.Containers[i] = &entities.Container{
					Dim: entities.ContainerDim{
						Rows:     cs.Dim.Rows,
						CellSize: cs.Dim.CellSize,
						Cols:     cs.Dim.Cols,
					},
					Cells: cells,
					Items: entities.RestoreSlotArray(cSlots, toEntityFreeList(cs.FreeList)),
				}
			}
		}
		u.Equipment = eq
	}
	if s.Extra2A1 != nil {
		blk := importCountedBlock(*s.Extra2A1)
		u.Extra2A1 = &blk
	}
	if len(s.KLongs) > 0 {
		u.KLongs = append([]uint32(nil), s.KLongs...)
	}
	u.Tail24[0] = importCountedBlock(s.Tail24[0])
	u.Tail24[1] = importCountedBlock(s.Tail24[1])
	if s.Tail335 != nil {
		v := *s.Tail335
		u.Tail335 = &v
	}
	u.SyncFromRaw()
	return u
}

func exportUnit(u *entities.Unit) savecompat.UnitSnapshot {
	u.SyncToRaw()
	s := savecompat.UnitSnapshot{
		Raw:     u.Raw,
		Sub3B:   u.Sub3B,
		SubPtr4: u.SubPtr4,
	}
	if u.Sub33 != nil {
		v := *u.Sub33
		s.Sub33 = &v
	}
	if len(u.SubPtr4Arr) > 0 {
		s.SubPtr4Arr = append([][8]byte(nil), u.SubPtr4Arr...)
	}
	if u.Equipment != nil {
		u.Equipment.SyncPointers()
		eq := &savecompat.EquipmentSnapshot{Raw: u.Equipment.Raw}
		for i := 0; i < 4; i++ {
			if u.Equipment.Equipped[i] != nil {
				v := *u.Equipment.Equipped[i]
				eq.Equipped[i] = &v
			}
		}
		for i := 0; i < 3; i++ {
			if c := u.Equipment.Containers[i]; c != nil {
				cells := make([][]byte, len(c.Cells))
				for ci, cell := range c.Cells {
					cells[ci] = cloneBytes(cell)
				}
				rawSlots, fl := c.Items.Snapshot()
				cSlots := make([]savecompat.ContainerSlotSnapshot, len(rawSlots))
				for si, sl := range rawSlots {
					cSlots[si] = savecompat.ContainerSlotSnapshot{Live: sl.Live, Raw: sl.Value}
				}
				eq.Containers[i] = &savecompat.ContainerSnapshot{
					Dim: savecompat.ContainerDim{
						Rows:     c.Dim.Rows,
						CellSize: c.Dim.CellSize,
						Cols:     c.Dim.Cols,
					},
					Cells:    cells,
					Slots:    cSlots,
					FreeList: toCompatFreeList(fl),
				}
			}
		}
		s.Equipment = eq
	}
	if u.Extra2A1 != nil {
		blk := exportCountedBlock(*u.Extra2A1)
		s.Extra2A1 = &blk
	}
	if len(u.KLongs) > 0 {
		s.KLongs = append([]uint32(nil), u.KLongs...)
	}
	s.Tail24[0] = exportCountedBlock(u.Tail24[0])
	s.Tail24[1] = exportCountedBlock(u.Tail24[1])
	if u.Tail335 != nil {
		v := *u.Tail335
		s.Tail335 = &v
	}
	return s
}

func importCountedBlock(b savecompat.CountedBlockSnapshot) entities.CountedBlock {
	items := make([][]byte, len(b.Items))
	for i, it := range b.Items {
		items[i] = cloneBytes(it)
	}
	return entities.CountedBlock{Head: cloneBytes(b.Head), Items: items}
}

func exportCountedBlock(b entities.CountedBlock) savecompat.CountedBlockSnapshot {
	items := make([][]byte, len(b.Items))
	for i, it := range b.Items {
		items[i] = cloneBytes(it)
	}
	return savecompat.CountedBlockSnapshot{Head: cloneBytes(b.Head), Items: items}
}

func toEntityFreeList(in []savecompat.FreeEntry) []entities.FreeEntry {
	if len(in) == 0 {
		return nil
	}
	out := make([]entities.FreeEntry, len(in))
	for i, e := range in {
		out[i] = entities.FreeEntry{Recno: e.Recno, Poison: e.Poison}
	}
	return out
}

func toCompatFreeList(in []entities.FreeEntry) []savecompat.FreeEntry {
	if len(in) == 0 {
		return nil
	}
	out := make([]savecompat.FreeEntry, len(in))
	for i, e := range in {
		out[i] = savecompat.FreeEntry{Recno: e.Recno, Poison: e.Poison}
	}
	return out
}

func cloneBytes(b []byte) []byte {
	if b == nil {
		return nil
	}
	out := make([]byte, len(b))
	copy(out, b)
	return out
}

func cloneByteMatrix(m [][][]byte) [][][]byte {
	if m == nil {
		return nil
	}
	out := make([][][]byte, len(m))
	for i, list := range m {
		if list == nil {
			continue
		}
		out[i] = make([][]byte, len(list))
		for j, rec := range list {
			out[i][j] = cloneBytes(rec)
		}
	}
	return out
}
