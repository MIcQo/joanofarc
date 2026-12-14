package engine

import (
	"encoding/binary"
	"math"

	"joanofarc/internal/entities"
	"joanofarc/internal/gameplay/structure"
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

// ---- section 10 structure tails (gate 0x481470, wall 0x481A70) ----

// Item record (object +4) and class tail (object +0xC2) offsets of the live
// structure state [C i31 1.6, i64 F1].
const (
	itemRecOffType  = 0x06 // u16 object type id
	itemRecOffLevel = 0x4E // i32 level (object +0x52)
	itemRecOffPosX  = 0x52 // f32 x y z (object +0x56)

	gateTailHP       = 0x00 // +0xC2
	gateTailMaxHP    = 0x04 // +0xC6
	gateTailLocked   = 0x0C // +0xCE
	gateTailInvuln   = 0x0D // +0xCF
	gateTailAttacked = 0x0E // +0xD0
	gateTailState    = 0x0F // +0xD1
	gateTailFinal    = 0x10 // +0xD2
	gateTailSize     = 0x19

	wallTailHP     = 0x04 // +0xC6
	wallTailMaxHP  = 0x08 // +0xCA
	wallTailNav    = 0x22 // +0xE4: i16 navigation box applied (0x4A9180 / 0x4386B0)
	wallTailInvuln = 0x24 // +0xE6
	wallTailSize   = 0x2D
)

// structureSlot finds the section 10 item of a gate or wall structure: the
// same class, object type and world position. Item numbering differs
// between the original build, the fresh save (which skips classes it has no
// record for) and a loaded file, so the record itself is matched [PORT].
func structureSlot(items *savecompat.ItemArraySnapshot, s *structure.Structure) *savecompat.ItemSnapshot {
	for i := range items.Slots {
		sl := &items.Slots[i]
		it := &sl.Item
		if !sl.Live || int(it.Class) != s.Proto.Class || int(binary.LittleEndian.Uint16(it.Raw[itemRecOffType:])) != s.Proto.TypeID {
			continue
		}
		match := true
		for k := 0; k < 3; k++ {
			if math.Float32frombits(binary.LittleEndian.Uint32(it.Raw[itemRecOffPosX+4*k:])) != s.Pos[k] {
				match = false
				break
			}
		}
		if match {
			return it
		}
	}
	return nil
}

// structureTailItem reports whether a structure has a modelled class tail
// and returns its item record when the tail has the class size.
func structureTailItem(items *savecompat.ItemArraySnapshot, s *structure.Structure) *savecompat.ItemSnapshot {
	if s == nil || s.Proto == nil {
		return nil
	}
	want := 0
	switch s.Proto.Class {
	case structure.ClassGate:
		want = gateTailSize
	case structure.ClassWall:
		want = wallTailSize
	default:
		return nil
	}
	it := structureSlot(items, s)
	if it == nil || !it.HasExtra || len(it.Extra) < want {
		return nil
	}
	return it
}

func boolByte(b bool) byte {
	if b {
		return 1
	}
	return 0
}

// exportStructureTails returns a copy of items with the live gate and wall
// state written into the base level and the class tails (gate 0x481470:
// HP, max HP, locked, invulnerable, attacked, state, final state; wall
// 0x481A70: HP, max HP, invulnerable). Tail bytes the port does not model
// (gate +0xCA, the wall type +0x67 copy, model pointers and stages, the
// blocker cache) keep their record values.
func exportStructureTails(items *savecompat.ItemArraySnapshot, set *structure.Set) *savecompat.ItemArraySnapshot {
	if items == nil || set == nil {
		return items
	}
	out := &savecompat.ItemArraySnapshot{Slots: make([]savecompat.ItemSlotSnapshot, len(items.Slots))}
	for i, sl := range items.Slots {
		sl.Item.Extra = cloneBytes(sl.Item.Extra)
		out.Slots[i] = sl
	}
	for _, s := range set.All() {
		it := structureTailItem(out, s)
		if it == nil {
			continue
		}
		binary.LittleEndian.PutUint32(it.Raw[itemRecOffLevel:], uint32(int32(s.Level)))
		e := it.Extra
		switch s.Proto.Class {
		case structure.ClassGate:
			binary.LittleEndian.PutUint32(e[gateTailHP:], uint32(s.HP))
			binary.LittleEndian.PutUint32(e[gateTailMaxHP:], uint32(s.MaxHP))
			e[gateTailLocked] = byte(s.NeedKey)
			e[gateTailInvuln] = boolByte(s.Invulnerable)
			e[gateTailAttacked] = boolByte(s.Attacked)
			e[gateTailState] = byte(s.State)
			e[gateTailFinal] = byte(s.FinalState)
		case structure.ClassWall:
			binary.LittleEndian.PutUint32(e[wallTailHP:], uint32(s.HP))
			binary.LittleEndian.PutUint32(e[wallTailMaxHP:], uint32(s.MaxHP))
			e[wallTailInvuln] = boolByte(s.Invulnerable)
			binary.LittleEndian.PutUint16(e[wallTailNav:], uint16(boolByte(s.NavApplied)))
		}
	}
	return out
}

// restoreStructureTails is the section 10 read of the gate and wall tails
// (readers 0x4814D0 / 0x481AD0): the level, HP and flags are copied into the
// live structures and each gets its class fix-up (0x481540 / 0x481B40,
// structure.PostLoad) before the first tick. The records keep their bytes
// (the stale pointer and cache bytes are don't-care on load) so a load and
// re-save stays byte-exact.
func restoreStructureTails(items *savecompat.ItemArraySnapshot, set *structure.Set) {
	if items == nil || set == nil {
		return
	}
	for _, s := range set.All() {
		it := structureTailItem(items, s)
		if it == nil {
			continue
		}
		s.Removed = false // the record is live in the save
		s.Level = int(it.DamageStage())
		e := it.Extra
		switch s.Proto.Class {
		case structure.ClassGate:
			hp, _ := it.GateHP()
			maxHP, _ := it.GateMaxHP()
			st, _ := it.GateState()
			s.HP, s.MaxHP = hp, maxHP
			s.NeedKey = int(e[gateTailLocked])
			s.Invulnerable = e[gateTailInvuln] != 0
			s.Attacked = e[gateTailAttacked] != 0
			s.State = structure.GateState(st)
			s.FinalState = structure.GateState(e[gateTailFinal])
		case structure.ClassWall:
			hp, _ := it.WallHP()
			maxHP, _ := it.WallMaxHP()
			s.HP, s.MaxHP = hp, maxHP
			s.Invulnerable = e[wallTailInvuln] != 0
			// +0xE4 is inside the raw tail and the post-load fix-up 0x481B40
			// leaves it alone; the show hook 0x4386B0 acts on it (SyncNav).
			s.NavApplied = binary.LittleEndian.Uint16(e[wallTailNav:]) != 0
		}
		structure.PostLoad(s)
	}
}
