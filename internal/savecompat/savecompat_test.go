package savecompat

import (
	"bytes"
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecordPrimitivesAndLargeRecords(t *testing.T) {
	w := NewWriter(true)
	w.PutU16(0x1234)
	w.PutU32(0xDEADBEEF)
	w.WriteRec([]byte("hello"))

	// Large record >= 65536 must write u16 prefix 0 (S12 §2).
	big := bytes.Repeat([]byte{0xAB}, 70000)
	w.WriteRec(big)

	if err := w.WriteBlock([]byte{1, 2, 3, 4, 5, 6}, 3, 2); err != nil {
		t.Fatal(err)
	}
	w.WriteFreeList([]FreeEntry{
		{Recno: 1, Poison: FreeListPoison},
		{Recno: 5, Poison: FreeListPoison},
	})

	raw := w.Bytes()
	r := NewReader(raw, true)
	if v, err := r.ReadU16(); err != nil || v != 0x1234 {
		t.Fatalf("ReadU16 = 0x%X err=%v", v, err)
	}
	if v, err := r.ReadU32(); err != nil || v != 0xDEADBEEF {
		t.Fatalf("ReadU32 = 0x%X err=%v", v, err)
	}
	if rec, err := r.ReadRec(5); err != nil || string(rec) != "hello" {
		t.Fatalf("ReadRec(5) = %q err=%v", rec, err)
	}
	if rec, err := r.ReadRec(70000); err != nil || !bytes.Equal(rec, big) {
		t.Fatalf("ReadRec(70000) err=%v len=%d", err, len(rec))
	}
	blk, bw, bh, err := r.ReadBlock()
	if err != nil || bw != 3 || bh != 2 || !bytes.Equal(blk, []byte{1, 2, 3, 4, 5, 6}) {
		t.Fatalf("ReadBlock = (%v, %dx%d, %v)", blk, bw, bh, err)
	}
	fl, err := r.ReadFreeList()
	if err != nil || len(fl) != 2 || fl[0].Recno != 1 || fl[1].Recno != 5 || fl[0].Poison != FreeListPoison {
		t.Fatalf("ReadFreeList = %+v err=%v", fl, err)
	}
	if r.Remaining() != 0 {
		t.Fatalf("Remaining = %d, want 0", r.Remaining())
	}
}

func buildSyntheticSAV(t *testing.T) (*SAVFile, ParseOptions) {
	t.Helper()
	sf := &SAVFile{}
	sf.Header.Magic = [4]byte{'R', 'S', 'a', 'v'}
	sf.Header.PathPrefix = [3]byte{'S', 'A', 'V'}
	sf.Header.SaveTimeUTC = 133000000000000000
	sf.Header.SaveTimeLocal = 133000036000000000
	sf.Header.GameMode = 9
	sf.Header.SysByte3B = 12
	sf.Header.DayNumber = 0x00223A26
	sf.Header.TimeOfDayMin = 900.5
	sf.Header.SetSaveName("Mission1-Synthetic")
	sf.Header.MissionNumber = 1

	for i := 0; i < SAVSectionCount; i++ {
		secNum := i + 1
		sf.Sections[i].Number = secNum
		if sizes, ok := FixedSectionRecSizes[secNum]; ok {
			recs := make([][]byte, len(sizes))
			for j, sz := range sizes {
				recs[j] = bytes.Repeat([]byte{byte(secNum + j)}, sz)
			}
			sf.Sections[i].FixedRecs = recs
		} else {
			sf.Sections[i].Raw = []byte{byte(secNum), 0xAA, 0xBB}
		}
	}

	// Section 7: Nations (1 empty slot, 1 live nation with optional u16 list + free list).
	var n1 NationSnapshot
	binary.LittleEndian.PutUint32(n1.Raw[0x1531:], 1)
	binary.LittleEndian.PutUint16(n1.Raw[0x152D:], 2)
	n1.ExtraLists[0] = []uint16{10, 20}
	n1.SubRecords[0][0] = 0x77
	sf.Sections[6].Nations = &NationArraySnapshot{
		Header: 42,
		Slots: []NationSlotSnapshot{
			{Live: false},
			{Live: true, Nation: n1},
		},
		FreeList: []FreeEntry{{Recno: 1, Poison: FreeListPoison}},
	}

	// Section 9: Facilities (exercise all 5 writer kinds + free list).
	facWriters := map[uint16]FacilityWriterKind{
		1: FacilityWriterExtraC7,
		2: FacilityWriterExtra15,
		3: FacilityWriterBaseOnly,
		4: FacilityWriterExtra2E9B,
		5: FacilityWriterExtra20,
	}
	var f1, f2, f3, f4, f5 FacilitySnapshot
	f1.Class, f1.WriterKind, f1.Extra = 1, FacilityWriterExtraC7, bytes.Repeat([]byte{0x11}, 0xC7)
	tailVal := uint16(99)
	binary.LittleEndian.PutUint32(f1.Raw[FacilityOffTail69Ptr:], 1)
	f1.Tail = &tailVal

	f2.Class, f2.WriterKind, f2.Extra = 2, FacilityWriterExtra15, make([]byte, 0x15)
	binary.LittleEndian.PutUint32(f2.Extra[0:], 1)
	f2.SubLists = [][][]byte{{bytes.Repeat([]byte{0x22}, 0xE)}}

	f3.Class, f3.WriterKind = 3, FacilityWriterBaseOnly
	f4.Class, f4.WriterKind, f4.Extra = 4, FacilityWriterExtra2E9B, bytes.Repeat([]byte{0x44}, 0x2E9B)

	f5.Class, f5.WriterKind, f5.Extra = 5, FacilityWriterExtra20, make([]byte, 0x20)
	binary.LittleEndian.PutUint32(f5.Extra[0:], 1)
	binary.LittleEndian.PutUint32(f5.Extra[0x10:], 1)
	f5.SubLists = [][][]byte{
		{bytes.Repeat([]byte{0x55}, 0xA)},
		nil,
		{bytes.Repeat([]byte{0x66}, 0xA), bytes.Repeat([]byte{0x77}, 0xA)},
	}
	sf.Sections[8].Facilities = &FacilityArraySnapshot{
		Slots: []FacilitySlotSnapshot{
			{Live: true, Facility: f1},
			{Live: false},
			{Live: true, Facility: f2},
			{Live: true, Facility: f3},
			{Live: true, Facility: f4},
			{Live: true, Facility: f5},
		},
		FreeList: []FreeEntry{{Recno: 2, Poison: FreeListPoison}},
	}

	// Section 10: Items (class 1 with 0x19 extra + sub-records, class 6 base-only, empty slot).
	var it1 ItemSnapshot
	it1.Class = 1
	it1.ModelPathRaw = append([]byte(`item\sword.smo`), 0)
	binary.LittleEndian.PutUint32(it1.Raw[ItemOffSub9EPtr:], 1)
	binary.LittleEndian.PutUint32(it1.Raw[ItemOffTailA2Ptr:], 1)
	sh := [ItemSubHeadSize]byte{1, 2, 3}
	sr := [ItemSub40Size]byte{}
	binary.LittleEndian.PutUint32(sr[ItemSub40OffTail24:], 1)
	st := uint16(55)
	tv := uint16(66)
	it1.SubHead = &sh
	it1.SubRec = &sr
	it1.SubTail = &st
	it1.Tail = &tv
	it1.HasExtra = true
	it1.Extra = bytes.Repeat([]byte{0x33}, 0x19)

	var it2 ItemSnapshot
	it2.Class = 6 // base-only

	sf.Sections[9].Items = &ItemArraySnapshot{
		Slots: []ItemSlotSnapshot{
			{Live: true, Item: it1},
			{Live: false},
			{Live: true, Item: it2},
		},
	}

	// Section 13: Units (hero with equipment + 3 fixed containers + conditional sub-records).
	var u UnitSnapshot
	binary.LittleEndian.PutUint16(u.Raw[0x000:], 1) // recno 1
	binary.LittleEndian.PutUint32(u.Raw[UnitOffSub33Ptr:], 1)
	binary.LittleEndian.PutUint32(u.Raw[UnitOffEquipmentPtr:], 1)
	binary.LittleEndian.PutUint32(u.Raw[UnitOffExtra2A1Ptr:], 1)
	binary.LittleEndian.PutUint32(u.Raw[UnitOffTail335Ptr:], 1)
	sub33 := [0x58]byte{0x99}
	u.Sub33 = &sub33
	u.Sub3B[0] = 0x88
	binary.LittleEndian.PutUint32(u.SubPtr4[:], 1)
	u.SubPtr4Arr = [][8]byte{{1, 2, 3, 4, 5, 6, 7, 8}}

	eq := &EquipmentSnapshot{}
	binary.LittleEndian.PutUint32(eq.Raw[equippedPtrOffsets[0]:], 1)
	eqItem := [EquippedItemRecSize]byte{0xAA}
	eq.Equipped[0] = &eqItem
	for ci, dim := range ContainerDims {
		binary.LittleEndian.PutUint32(eq.Raw[containerPtrOffsets[ci]:], 1)
		cells := make([][]byte, dim.Rows*dim.Cols)
		for j := range cells {
			cells[j] = bytes.Repeat([]byte{byte(ci + 1)}, dim.CellSize)
		}
		eq.Containers[ci] = &ContainerSnapshot{
			Dim:   dim,
			Cells: cells,
			Slots: []ContainerSlotSnapshot{
				{Live: true, Raw: [ContainerItemRecSize]byte{byte(ci + 10)}},
				{Live: false},
			},
			FreeList: []FreeEntry{{Recno: 2, Poison: FreeListPoison}},
		}
	}
	u.Equipment = eq
	u.Extra2A1 = &CountedBlockSnapshot{
		Head:  bytes.Repeat([]byte{0x12}, 0x21),
		Items: [][]byte{bytes.Repeat([]byte{0x34}, 0x21)},
	}
	u.Tail24[0] = CountedBlockSnapshot{Head: make([]byte, 0x24)}
	u.Tail24[1] = CountedBlockSnapshot{Head: make([]byte, 0x24), Items: [][]byte{make([]byte, 0x24)}}
	tail335 := uint16(777)
	u.Tail335 = &tail335

	sf.Sections[12].Units = &UnitArraySnapshot{
		Header: [9]uint16{1, 2, 3, 4, 5, 6, 7, 8, 9},
		Slots: []UnitSlotSnapshot{
			{Live: true, Unit: u},
			{Live: false},
		},
		FreeList: []FreeEntry{{Recno: 2, Poison: FreeListPoison}},
	}

	sf.Sections[5].News = &NewsSnapshot{}
	sf.Sections[7].Places = &PlaceArraySnapshot{}
	sf.Sections[11].Throws = &ThrowItemArraySnapshot{}
	sf.Sections[2].World = &WorldArraySnapshot{Hdr0: 1, Hdr1: 1, Slots: []WorldSlot{{Live: true, Elem: NewWorldElem(false, 0)}}}
	var bs BattleSnapshot
	sf.Sections[3].Battle = &bs
	sf.Sections[10].Modify = &ModifyArraySnapshot{Slots: []ModifySlot{{Live: true, ID: 1}}}
	sf.Sections[13].Profiles = &ProfileArraySnapshot{Hdr: 1}
	sf.Sections[17].Territory = &TerritorySnapshot{}
	sf.Sections[18].Triggers = &TriggerSnapshot{}
	sf.Sections[19].Messages = &MessageLogSnapshot{}
	return sf, ParseOptions{FacilityWriters: facWriters}
}

func TestSyntheticSAVFullEntityDTORoundTrip(t *testing.T) {
	sf, opts := buildSyntheticSAV(t)
	raw1, err := MarshalSAV(sf)
	if err != nil {
		t.Fatalf("MarshalSAV #1: %v", err)
	}

	parsed, err := ParseSAV(raw1, opts)
	if err != nil {
		t.Fatalf("ParseSAV: %v", err)
	}
	if parsed.Header.SaveName() != "Mission1-Synthetic" || parsed.Header.MissionNumber != 1 {
		t.Fatalf("header mismatch: %+v", parsed.Header)
	}
	if parsed.Sections[6].Nations == nil || parsed.Sections[8].Facilities == nil ||
		parsed.Sections[9].Items == nil || parsed.Sections[12].Units == nil {
		t.Fatal("expected all 4 entity section DTOs to be populated")
	}

	// Clear Raw on entity sections so MarshalSAV is proven to re-encode from DTOs only.
	parsed.Sections[6].Raw = nil
	parsed.Sections[8].Raw = nil
	parsed.Sections[9].Raw = nil
	parsed.Sections[12].Raw = nil

	raw2, err := MarshalSAV(parsed)
	if err != nil {
		t.Fatalf("MarshalSAV #2: %v", err)
	}
	if !bytes.Equal(raw1, raw2) {
		t.Fatalf("DTO round-trip bytes differ (len %d vs %d)", len(raw2), len(raw1))
	}
}

func FuzzParseSAV(f *testing.F) {
	f.Add([]byte{})
	f.Add(MarkerBytes)
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = ParseSAV(data, ParseOptions{})
	})
}

// TestRetailSAVEntityRoundTrip is the T1 M6 acceptance test: parses every
// retail .SAV under $JOA_DATA_DIR/SAVE into snapshot DTOs (sections 7, 9, 10,
// 13 + fixed sections), clears Raw on those sections, re-marshals from DTOs,
// and asserts byte-for-byte identity. Skips when JOA_DATA_DIR is unset.
func TestRetailSAVEntityRoundTrip(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set; skipping T1 retail .SAV round-trip test")
	}

	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			n := strings.ToLower(d.Name())
			if p != root && (n == "src" || n == "re") && filepath.Dir(p) == root {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(p), ".sav") {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Skip("no .SAV files found in JOA_DATA_DIR")
	}

	for _, p := range files {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		sf, err := ParseSAV(raw, ParseOptions{})
		if err != nil {
			t.Errorf("%s: ParseSAV: %v", filepath.Base(p), err)
			continue
		}
		// Force MarshalSAV to serialize sections 7, 9, 10, 13 from DTOs, never Raw.
		for i := range sf.Sections {
			// sections 6, 8, 12 remain opaque spans (not in g6 scope)
			if sf.Sections[i].Raw != nil && FixedSectionRecSizes[i+1] == nil && i != 5 && i != 7 && i != 11 {
				sf.Sections[i].Raw = nil // typed sections re-encode from DTOs only
			}
		}

		out, err := MarshalSAV(sf)
		if err != nil {
			t.Errorf("%s: MarshalSAV: %v", filepath.Base(p), err)
			continue
		}
		if !bytes.Equal(out, raw) {
			t.Errorf("%s: DTO round-trip differs (got %d bytes, want %d bytes)", filepath.Base(p), len(out), len(raw))
			continue
		}
		t.Logf("%s: byte-exact DTO round-trip OK (%d bytes; nations=%d facilities=%d items=%d units=%d)",
			filepath.Base(p), len(raw),
			len(sf.Sections[6].Nations.Slots),
			len(sf.Sections[8].Facilities.Slots),
			len(sf.Sections[9].Items.Slots),
			len(sf.Sections[12].Units.Slots))
	}
}
