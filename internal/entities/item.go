package entities

import (
	"bytes"
	"encoding/binary"
)

// ItemBaseSize is the base item record size written by 0x481BA0 (S12 §3.5).
const (
	ItemBaseSize       = 0xBE
	ItemOffSub9EPtr    = 0x9E // u32 -> rec[0x12] + rec[0x40] + (rec40[+0x24] != 0 -> u16)
	ItemOffTailA2Ptr   = 0xA2 // u32 -> u16
	ItemSub40Size      = 0x40
	ItemSub40OffTail24 = 0x24 // u32 -> u16
)

// ItemClassExtraSize maps item class tags to the byte length of their derived
// extra record in .SAV section 10 (S12 §3.5). -1 indicates base-only (no extra
// record).
var ItemClassExtraSize = map[uint16]int{
	1:  0x19,
	2:  0xC,
	3:  0xC,
	6:  -1,
	10: 0xB,
	17: -1,
	20: -1,
}

// Item represents an entity in item_array (.SAV section 10, S06 §3.1, S12 §3.5).
type Item struct {
	Class        uint16
	Raw          [ItemBaseSize]byte
	ModelPath    string // decoded path without trailing NUL
	ModelPathRaw []byte // exact raw bytes incl. NUL when loaded from a save
	SubHead      *[EquippedItemRecSize]byte
	SubRec       *[ItemSub40Size]byte
	SubTail      *uint16
	Tail         *uint16
	Extra        []byte // derived per-class extra record (nil when base-only)
}

// SyncToRaw updates pointer-as-flag fields on freshly constructed items without
// overwriting retail pointers.
func (it *Item) SyncToRaw() {
	if it.SubHead != nil && it.SubRec != nil && binary.LittleEndian.Uint32(it.Raw[ItemOffSub9EPtr:]) == 0 {
		binary.LittleEndian.PutUint32(it.Raw[ItemOffSub9EPtr:], 1)
	}
	if it.SubRec != nil && it.SubTail != nil && binary.LittleEndian.Uint32(it.SubRec[ItemSub40OffTail24:]) == 0 {
		binary.LittleEndian.PutUint32(it.SubRec[ItemSub40OffTail24:], 1)
	}
	if it.Tail != nil && binary.LittleEndian.Uint32(it.Raw[ItemOffTailA2Ptr:]) == 0 {
		binary.LittleEndian.PutUint32(it.Raw[ItemOffTailA2Ptr:], 1)
	}
	if len(it.ModelPathRaw) == 0 && it.ModelPath != "" {
		it.ModelPathRaw = append([]byte(it.ModelPath), 0)
	}
}

// SyncFromRaw derives ModelPath from ModelPathRaw.
func (it *Item) SyncFromRaw() {
	if len(it.ModelPathRaw) > 0 {
		raw := it.ModelPathRaw
		if idx := bytes.IndexByte(raw, 0); idx >= 0 {
			raw = raw[:idx]
		}
		it.ModelPath = string(raw)
	}
}
