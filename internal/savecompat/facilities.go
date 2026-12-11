package savecompat

import "fmt"

const (
	FacilityBaseSize     = 0x75
	FacilityOffTail69Ptr = 0x69
)

// FacilityWriterKind identifies the derived virtual writer (vtable +0x54)
// used by a facility class in .SAV section 9 (S12 §3.5).
type FacilityWriterKind int

const (
	FacilityWriterBaseOnly  FacilityWriterKind = iota // base 0x4800A0 only
	FacilityWriterExtraC7                             // + rec[0xC7] (0x480200)
	FacilityWriterExtra2E9B                           // + rec[0x2E9B] (0x4802F0)
	FacilityWriterExtra15                             // + rec[0x15] + optional list of rec[0xE] (0x480410)
	FacilityWriterExtra20                             // + rec[0x20] + up to 3 lists of rec[0xA] (0x480690)
)

// DefaultFacilityWriters maps known retail facility classes to their exact
// writer kind without peeking heuristics (S12 §3.5).
var DefaultFacilityWriters = map[uint16]FacilityWriterKind{
	1:  FacilityWriterExtraC7,
	2:  FacilityWriterExtra15,
	3:  FacilityWriterExtra20,   // 0x480880 (i39 1.2)
	16: FacilityWriterExtra2E9B, // 0x480350
}

// FacilitySnapshot mirrors one live facility in .SAV section 9 (S12 §3.5).
type FacilitySnapshot struct {
	Class      uint16
	Raw        [FacilityBaseSize]byte
	Tail       *uint16 // present when Raw[+0x69] != 0
	WriterKind FacilityWriterKind
	Extra      []byte     // 0xC7, 0x2E9B, 0x15, or 0x20 bytes
	SubLists   [][][]byte // list[0] for Extra15 (elem 0xE); lists[0..2] for Extra20 (elem 0xA)
}

// FacilitySlotSnapshot is one 1-based slot in section 9 (facility_array).
type FacilitySlotSnapshot struct {
	Live     bool
	Facility FacilitySnapshot
}

// FacilityArraySnapshot mirrors .SAV section 9 (facility_array, writer 0x480C00).
type FacilityArraySnapshot struct {
	Slots    []FacilitySlotSnapshot
	FreeList []FreeEntry
}

func readRecList(r *Reader, elemSize int) ([][]byte, error) {
	n, err := r.ReadI32()
	if err != nil {
		return nil, err
	}
	if n < 0 || n > 100000 {
		return nil, fmt.Errorf("bad list count %d", n)
	}
	out := make([][]byte, n)
	for i := 0; i < int(n); i++ {
		rec, err := r.ReadRec(elemSize)
		if err != nil {
			return nil, fmt.Errorf("list elem %d: %w", i, err)
		}
		out[i] = rec
	}
	return out, nil
}

func writeRecList(w *Writer, items [][]byte) {
	w.PutI32(int32(len(items)))
	for _, rec := range items {
		w.WriteRec(rec)
	}
}

// ParseFacilitySection decodes .SAV section 9 using an explicit class -> writer
// table (defaults to DefaultFacilityWriters when writers == nil). Unknown
// classes fall back to the base record only, as the original default arm does.
func ParseFacilitySection(raw []byte, writers map[uint16]FacilityWriterKind) (*FacilityArraySnapshot, error) {
	if writers == nil {
		writers = DefaultFacilityWriters
	}
	r := NewReader(raw, true)
	nSlots, err := r.ReadI32()
	if err != nil {
		return nil, err
	}
	if nSlots < 0 || nSlots > 100000 {
		return nil, fmt.Errorf("invalid facility slot count %d", nSlots)
	}

	snap := &FacilityArraySnapshot{
		Slots: make([]FacilitySlotSnapshot, nSlots),
	}

	for i := 0; i < int(nSlots); i++ {
		cls, err := r.ReadU16()
		if err != nil {
			return nil, fmt.Errorf("slot %d class: %w", i+1, err)
		}
		if cls == 0 {
			continue
		}
		kind, known := writers[cls]
		if !known {
			kind = FacilityWriterBaseOnly // the original default arm 0x480110 (i39 1.2)
		}
		base, err := r.ReadRec(FacilityBaseSize)
		if err != nil {
			return nil, fmt.Errorf("facility slot %d class %d base: %w", i+1, cls, err)
		}
		fac := FacilitySnapshot{
			Class:      cls,
			WriterKind: kind,
		}
		copy(fac.Raw[:], base)
		if le32(fac.Raw[:], FacilityOffTail69Ptr) != 0 {
			v, err := r.ReadU16()
			if err != nil {
				return nil, fmt.Errorf("facility slot %d tail: %w", i+1, err)
			}
			fac.Tail = &v
		}

		switch kind {
		case FacilityWriterBaseOnly:
		case FacilityWriterExtraC7:
			extra, err := r.ReadRec(0xC7)
			if err != nil {
				return nil, fmt.Errorf("facility slot %d extra 0xC7: %w", i+1, err)
			}
			fac.Extra = extra
		case FacilityWriterExtra2E9B:
			extra, err := r.ReadRec(0x2E9B)
			if err != nil {
				return nil, fmt.Errorf("facility slot %d extra 0x2E9B: %w", i+1, err)
			}
			fac.Extra = extra
		case FacilityWriterExtra15:
			extra, err := r.ReadRec(0x15)
			if err != nil {
				return nil, fmt.Errorf("facility slot %d extra 0x15: %w", i+1, err)
			}
			fac.Extra = extra
			if le32(extra, 0) != 0 {
				list, err := readRecList(r, 0xE)
				if err != nil {
					return nil, fmt.Errorf("facility slot %d extra15 list: %w", i+1, err)
				}
				fac.SubLists = [][][]byte{list}
			}
		case FacilityWriterExtra20:
			extra, err := r.ReadRec(0x20)
			if err != nil {
				return nil, fmt.Errorf("facility slot %d extra 0x20: %w", i+1, err)
			}
			fac.Extra = extra
			fac.SubLists = make([][][]byte, 3)
			for li, off := range [3]int{0, 4, 0x10} {
				if le32(extra, off) != 0 {
					list, err := readRecList(r, 0xA)
					if err != nil {
						return nil, fmt.Errorf("facility slot %d extra20 list +%#x: %w", i+1, off, err)
					}
					fac.SubLists[li] = list
				}
			}
		default:
			return nil, fmt.Errorf("facility slot %d: unsupported writer kind %d", i+1, kind)
		}

		snap.Slots[i] = FacilitySlotSnapshot{Live: true, Facility: fac}
	}

	fl, err := r.ReadFreeList()
	if err != nil {
		return nil, err
	}
	snap.FreeList = fl
	if r.Remaining() != 0 {
		return nil, fmt.Errorf("section 9 consumed %d of %d bytes", r.Offset(), len(raw))
	}
	return snap, nil
}

// MarshalFacilitySection encodes snap into exact .SAV section 9 bytes.
func MarshalFacilitySection(snap *FacilityArraySnapshot) ([]byte, error) {
	w := NewWriter(true)
	w.PutI32(int32(len(snap.Slots)))

	for i, slot := range snap.Slots {
		if !slot.Live {
			w.PutU16(0)
			continue
		}
		fac := &slot.Facility
		if fac.Class == 0 {
			return nil, fmt.Errorf("facility slot %d: live facility cannot have class 0", i+1)
		}
		w.PutU16(fac.Class)
		w.WriteRec(fac.Raw[:])
		if le32(fac.Raw[:], FacilityOffTail69Ptr) != 0 {
			var tail uint16
			if fac.Tail != nil {
				tail = *fac.Tail
			}
			w.PutU16(tail)
		}

		switch fac.WriterKind {
		case FacilityWriterBaseOnly:
		case FacilityWriterExtraC7:
			if len(fac.Extra) != 0xC7 {
				return nil, fmt.Errorf("facility slot %d: extra len %d != 0xC7", i+1, len(fac.Extra))
			}
			w.WriteRec(fac.Extra)
		case FacilityWriterExtra2E9B:
			if len(fac.Extra) != 0x2E9B {
				return nil, fmt.Errorf("facility slot %d: extra len %d != 0x2E9B", i+1, len(fac.Extra))
			}
			w.WriteRec(fac.Extra)
		case FacilityWriterExtra15:
			if len(fac.Extra) != 0x15 {
				return nil, fmt.Errorf("facility slot %d: extra len %d != 0x15", i+1, len(fac.Extra))
			}
			w.WriteRec(fac.Extra)
			if le32(fac.Extra, 0) != 0 {
				var items [][]byte
				if len(fac.SubLists) > 0 {
					items = fac.SubLists[0]
				}
				writeRecList(w, items)
			}
		case FacilityWriterExtra20:
			if len(fac.Extra) != 0x20 {
				return nil, fmt.Errorf("facility slot %d: extra len %d != 0x20", i+1, len(fac.Extra))
			}
			w.WriteRec(fac.Extra)
			for li, off := range [3]int{0, 4, 0x10} {
				if le32(fac.Extra, off) != 0 {
					var items [][]byte
					if li < len(fac.SubLists) {
						items = fac.SubLists[li]
					}
					writeRecList(w, items)
				}
			}
		default:
			return nil, fmt.Errorf("facility slot %d: unsupported writer kind %d", i+1, fac.WriterKind)
		}
	}
	w.WriteFreeList(snap.FreeList)
	return w.Bytes(), nil
}

// ClearStale applies the load-time resets of the original: base raw 0x6D and
// 0x71 (0x4801D0) zeroed, the tail pointer at 0x69 and the class 2 / 3 list
// pointers replaced by 1/0, and for class 16 the six bytes at tail
// +0x2E95..+0x2E9A (0x4803C0) zeroed (i39 1.2).
func (f *FacilitySnapshot) ClearStale() {
	for _, off := range []int{0x6D, 0x71} {
		for i := 0; i < 4; i++ {
			f.Raw[off+i] = 0
		}
	}
	setFlag := func(b []byte, off int) {
		v := byte(0)
		if le32(b, off) != 0 {
			v = 1
		}
		b[off], b[off+1], b[off+2], b[off+3] = v, 0, 0, 0
	}
	setFlag(f.Raw[:], FacilityOffTail69Ptr)
	switch f.WriterKind {
	case FacilityWriterExtra15:
		if len(f.Extra) >= 4 {
			setFlag(f.Extra, 0)
		}
	case FacilityWriterExtra20:
		if len(f.Extra) >= 0x14 {
			for _, off := range [3]int{0, 4, 0x10} {
				setFlag(f.Extra, off)
			}
		}
	case FacilityWriterExtra2E9B:
		for i := 0x2E95; i <= 0x2E9A && i < len(f.Extra); i++ {
			f.Extra[i] = 0
		}
	}
}
