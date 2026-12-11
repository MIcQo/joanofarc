package savecompat

import "fmt"

const (
	ItemBaseSize       = 0xBE
	ItemOffSub9EPtr    = 0x9E
	ItemOffTailA2Ptr   = 0xA2
	ItemSubHeadSize    = 0x12
	ItemSub40Size      = 0x40
	ItemSub40OffTail24 = 0x24
)

// DefaultItemExtraSizes maps known retail item class IDs to their derived
// extra record size in .SAV section 10 (-1 = base writer only; S12 §3.5).
var DefaultItemExtraSizes = map[uint16]int{
	1:  0x19,
	2:  0xC,
	3:  0xC,
	4:  0x2D, // WALL: 45 raw bytes after the base record (0x481A70, i23 9.2)
	6:  -1,
	10: 0xB,
	11: -1, // LADDER: base record only (i23 9.2)
	17: -1,
	20: -1,
}

// ItemSnapshot mirrors one live item written by 0x481BA0 + derived virtual
// writer in .SAV section 10 (S12 §3.5).
type ItemSnapshot struct {
	Class        uint16
	Raw          [ItemBaseSize]byte
	ModelPathRaw []byte // exact model-path bytes incl. NUL (empty when len == 0)
	SubHead      *[ItemSubHeadSize]byte
	SubRec       *[ItemSub40Size]byte
	SubTail      *uint16
	Tail         *uint16
	HasExtra     bool
	Extra        []byte
}

// ItemSlotSnapshot is one 1-based slot in section 10 (item_array).
type ItemSlotSnapshot struct {
	Live bool
	Item ItemSnapshot
}

// ItemArraySnapshot mirrors .SAV section 10 (item_array, writer 0x481FB0).
// Note: section 10 writes NO DynArrayB free-list trailer (S12 §3.5).
type ItemArraySnapshot struct {
	Slots []ItemSlotSnapshot
}

// ParseItemSection decodes .SAV section 10 using an explicit class -> extra
// size table (defaults to DefaultItemExtraSizes when extraSizes == nil).
func ParseItemSection(raw []byte, extraSizes map[uint16]int) (*ItemArraySnapshot, error) {
	if extraSizes == nil {
		extraSizes = DefaultItemExtraSizes
	}
	r := NewReader(raw, true)
	nSlots, err := r.ReadI32()
	if err != nil {
		return nil, err
	}
	if nSlots < 0 || nSlots > 100000 {
		return nil, fmt.Errorf("invalid item slot count %d", nSlots)
	}

	snap := &ItemArraySnapshot{
		Slots: make([]ItemSlotSnapshot, nSlots),
	}

	for i := 0; i < int(nSlots); i++ {
		cls, err := r.ReadU16()
		if err != nil {
			return nil, fmt.Errorf("item slot %d class: %w", i+1, err)
		}
		if cls == 0 {
			continue
		}
		wantExtra, known := extraSizes[cls]
		if !known {
			return nil, fmt.Errorf("item slot %d: unknown class %d (add to ItemExtraSizes table)", i+1, cls)
		}

		base, err := r.ReadRec(ItemBaseSize)
		if err != nil {
			return nil, fmt.Errorf("item slot %d class %d base: %w", i+1, cls, err)
		}
		it := ItemSnapshot{Class: cls}
		copy(it.Raw[:], base)

		pathLen, err := r.ReadU16()
		if err != nil {
			return nil, fmt.Errorf("item slot %d model path len: %w", i+1, err)
		}
		if pathLen > 0 {
			mp, err := r.ReadRec(int(pathLen))
			if err != nil {
				return nil, fmt.Errorf("item slot %d model path: %w", i+1, err)
			}
			it.ModelPathRaw = mp
		}

		if le32(it.Raw[:], ItemOffSub9EPtr) != 0 {
			sh, err := r.ReadRec(ItemSubHeadSize)
			if err != nil {
				return nil, fmt.Errorf("item slot %d sub head: %w", i+1, err)
			}
			var headArr [ItemSubHeadSize]byte
			copy(headArr[:], sh)
			it.SubHead = &headArr

			sr, err := r.ReadRec(ItemSub40Size)
			if err != nil {
				return nil, fmt.Errorf("item slot %d sub 0x40: %w", i+1, err)
			}
			var subArr [ItemSub40Size]byte
			copy(subArr[:], sr)
			it.SubRec = &subArr

			if le32(subArr[:], ItemSub40OffTail24) != 0 {
				tv, err := r.ReadU16()
				if err != nil {
					return nil, fmt.Errorf("item slot %d sub tail: %w", i+1, err)
				}
				it.SubTail = &tv
			}
		}

		if le32(it.Raw[:], ItemOffTailA2Ptr) != 0 {
			tv, err := r.ReadU16()
			if err != nil {
				return nil, fmt.Errorf("item slot %d tail: %w", i+1, err)
			}
			it.Tail = &tv
		}

		if wantExtra >= 0 {
			ex, err := r.ReadRec(wantExtra)
			if err != nil {
				return nil, fmt.Errorf("item slot %d class %d extra %#x: %w", i+1, cls, wantExtra, err)
			}
			it.HasExtra = true
			it.Extra = ex
		}

		snap.Slots[i] = ItemSlotSnapshot{Live: true, Item: it}
	}

	if r.Remaining() != 0 {
		return nil, fmt.Errorf("section 10 consumed %d of %d bytes", r.Offset(), len(raw))
	}
	return snap, nil
}

// MarshalItemSection encodes snap into exact .SAV section 10 bytes.
func MarshalItemSection(snap *ItemArraySnapshot) ([]byte, error) {
	w := NewWriter(true)
	w.PutI32(int32(len(snap.Slots)))

	for i, slot := range snap.Slots {
		if !slot.Live {
			w.PutU16(0)
			continue
		}
		it := &slot.Item
		if it.Class == 0 {
			return nil, fmt.Errorf("item slot %d: live item cannot have class 0", i+1)
		}
		w.PutU16(it.Class)
		w.WriteRec(it.Raw[:])

		w.PutU16(uint16(len(it.ModelPathRaw)))
		if len(it.ModelPathRaw) > 0 {
			w.WriteRec(it.ModelPathRaw)
		}

		if le32(it.Raw[:], ItemOffSub9EPtr) != 0 {
			var sh [ItemSubHeadSize]byte
			if it.SubHead != nil {
				sh = *it.SubHead
			}
			w.WriteRec(sh[:])

			var sr [ItemSub40Size]byte
			if it.SubRec != nil {
				sr = *it.SubRec
			}
			w.WriteRec(sr[:])

			if le32(sr[:], ItemSub40OffTail24) != 0 {
				var st uint16
				if it.SubTail != nil {
					st = *it.SubTail
				}
				w.PutU16(st)
			}
		}

		if le32(it.Raw[:], ItemOffTailA2Ptr) != 0 {
			var tv uint16
			if it.Tail != nil {
				tv = *it.Tail
			}
			w.PutU16(tv)
		}

		if it.HasExtra {
			w.WriteRec(it.Extra)
		}
	}
	return w.Bytes(), nil
}
