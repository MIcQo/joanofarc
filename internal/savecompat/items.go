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
	11: -1,   // LADDER: base record only (i23 9.2)
	13: 0x45, // named trigger: char[0x41] target name + recno (0x4819E0, i39 1.1)
	14: 0x0C, // 0x481800; +0xC2 i32 set to 1 at init
	18: 0,    // 0x4813E0: read_rec(obj+0xC2, 0) still consumes a zero u16 prefix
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
			wantExtra = -1 // the original default arm 0x481CD0: base record only (i39 1.1)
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

// Stale and runtime-only raw offsets of the base record (object offset - 4),
// zeroed by 0x481ED0 after a load (i39 1.1). The original leaves heap
// garbage there, so a byte-compare harness has to mask them.
var itemStaleRanges = [][2]int{
	{0x7E, 0x8E}, // 0x7E u8, 0x7F u8, 0x80 u16, pointers at 0x82 / 0x86 / 0x8A
	{0xA6, 0xBE}, // 6 runtime pointers
}

// Tail offsets zeroed by the class fix-ups (gate 0x481540, wall 0x481B40).
var (
	gateStaleTail = [][2]int{{0x11, 0x19}} // +0xD3 count, +0xD7 pointer
	wallStaleTail = [][2]int{{0x10, 0x14}, {0x18, 0x1C}, {0x25, 0x29}, {0x29, 0x2D}}
)

const (
	ItemClassGate = 1
	ItemClassWall = 4
	// ItemClassLadder is the STD.SET ITEMCLASS row 11 (LADDER).
	ItemClassLadder = 11
	// ItemClassSwitch, ItemClassPath and ItemClassKeg are the ITEMCLASS rows
	// 13, 14 and 18 (factory 0x49EA90: constructors 0x434040, 0x4352B0,
	// 0x48F740).
	ItemClassSwitch = 13
	ItemClassPath   = 14
	ItemClassKeg    = 18

	itemOffDamageStage = 0x4E // base obj+0x52, i32 damage stage (counts down)
	gateTailState      = 0x0F // obj+0xD1
)

func (it *ItemSnapshot) tailI32(off int) (int32, bool) {
	if !it.HasExtra || len(it.Extra) < off+4 {
		return 0, false
	}
	return int32(le32(it.Extra, off)), true
}

// DamageStage is the base damage level (raw 0x4E) every class saves.
func (it *ItemSnapshot) DamageStage() int32 { return int32(le32(it.Raw[:], itemOffDamageStage)) }

// GateHP is the gate (class 1) hit points, tail +0x00.
func (it *ItemSnapshot) GateHP() (int32, bool) {
	if it.Class != ItemClassGate {
		return 0, false
	}
	return it.tailI32(0)
}

// GateMaxHP is the gate maximum hit points, tail +0x04.
func (it *ItemSnapshot) GateMaxHP() (int32, bool) {
	if it.Class != ItemClassGate {
		return 0, false
	}
	return it.tailI32(4)
}

// GateState is gate tail +0x0F: 0 closed, 1 open, 2 closing, 3 opening, 4
// close requested [S names].
func (it *ItemSnapshot) GateState() (uint8, bool) {
	if it.Class != ItemClassGate || !it.HasExtra || len(it.Extra) <= gateTailState {
		return 0, false
	}
	return it.Extra[gateTailState], true
}

// WallHP is the wall / tower (class 4) hit points, tail +0x04.
func (it *ItemSnapshot) WallHP() (int32, bool) {
	if it.Class != ItemClassWall {
		return 0, false
	}
	return it.tailI32(4)
}

// WallMaxHP is the wall maximum hit points, tail +0x08.
func (it *ItemSnapshot) WallMaxHP() (int32, bool) {
	if it.Class != ItemClassWall {
		return 0, false
	}
	return it.tailI32(8)
}

// ClearStale applies the load-time resets of the original to the snapshot: the
// stale base bytes (0x481ED0), the gate / wall runtime tail fields, the
// presence pointers replaced by 1/0 and, with settleGate, the gate state
// snap-back 2 -> 0, 3 -> 1 (0x481540). The tower-fire emitter ids (raw 0x92 /
// 0x94) are deliberately kept.
func (it *ItemSnapshot) ClearStale(settleGate bool) {
	for _, r := range itemStaleRanges {
		for i := r[0]; i < r[1]; i++ {
			it.Raw[i] = 0
		}
	}
	for _, off := range []int{ItemOffSub9EPtr, ItemOffTailA2Ptr} {
		v := byte(0)
		if le32(it.Raw[:], off) != 0 {
			v = 1
		}
		it.Raw[off], it.Raw[off+1], it.Raw[off+2], it.Raw[off+3] = v, 0, 0, 0
	}
	var ranges [][2]int
	switch it.Class {
	case ItemClassGate:
		ranges = gateStaleTail
		if settleGate && it.HasExtra && len(it.Extra) > gateTailState {
			switch it.Extra[gateTailState] {
			case 2:
				it.Extra[gateTailState] = 0
			case 3:
				it.Extra[gateTailState] = 1
			}
		}
	case ItemClassWall:
		ranges = wallStaleTail
	}
	for _, r := range ranges {
		for i := r[0]; i < r[1] && i < len(it.Extra); i++ {
			it.Extra[i] = 0
		}
	}
}
