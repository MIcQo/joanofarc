package savecompat

import (
	"encoding/hex"
	"fmt"
	"math"
	"strings"
)

// Fresh-start entity synthesis for sections 9 and 10 (docs/ghidra/i13-save-
// remaining.md §4). Retail records carry heap pointers and stale residue that
// the loader zeroes; the builders write the deterministic part and leave the
// pointer fields at the constants every retail record of the class shares (a
// non-zero pointer is also the flag that makes the writer emit the tail and
// sub records, so the section sizes equal the retail ones).

// Item base record (0xBE) offsets; the record starts at object +4.
const (
	itemRecOffNation = 0x04 // u16 nation slot (Kingdom)
	itemRecOffName   = 0x08 // char[0x21] ObjectName
	itemRecOffCat    = 0x4A // u16 category (item class)
	itemRecOffPos    = 0x52 // f32 x y z, rotation at +0x5E
	itemRecOffDamage = 0x6E // u32 .pro Damage
	itemRecOffDef    = 0x72 // u32 .pro Defense
	itemRecOffDur    = 0x76 // u32 .pro Duration
	itemRecOffOpen   = 0x7B // u8 2 for OpenWithInteract objects
)

// itemTemplates are the bytes every Mission2-AutoSave item of a class shares
// (record, slot, type, nation, name, position, pointer residue zeroed) [H for
// the meaning of the individual bytes, C for equality on the 119 items].
var itemTemplates = map[uint16]string{
	1:  "000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000001000100010000000000000000000000000000000000000000000000000000000000803f000000000000000000000000000000000100000000000000000000000000000000000000000000000000000000000000f0447414604f7414000000000000000000000000000000000000000000000000",
	2:  "000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000002000200010000000000000000000000000000000000000000000000000000000000803f00000000000000000000000000000000010000000000000000000000000000000000000000000000000000000000000000000000604f7414000000000000000000000000000000000000000000000000",
	3:  "000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000003000300020000000000000000000000000000000000000000000000000000000000803f00000000000000000000000000000000010000000000000000000000000000000000000000000000000000000000000000000000604f7414000000000000000000000000000000000000000000000000",
	10: "00000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000a001e00010000000000000000000000000000000000000000000000000000000000803f320000001e0000001400000000000000010000000000000000000000000000000000000000000000000000000000000000000000604f7414000000000000000000000000000000000000000000000000",
	17: "000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000011002500000000000000000000000000000000000000000000000000000000000000803f00000000000000000000000000000000010000000000000000000000000000000000000000000000000000000000000000000000604f7414000000000000000000000000000000000000000000000000",
	20: "000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000014000700000000000000000000000000000000000000000000000000000000000000803f00000000000000000000000000000000010000000000000000000000000000000000000000000000000000000000000000000000604f7414000000000000000000000000000000000000000000000000",
}

// ObjectItemSpec describes one gameplay CreateObject item.
type ObjectItemSpec struct {
	Recno     int
	Type      int    // object table id (resources.ObjectTypes)
	Class     uint16 // category (ITEMCLAS row)
	Name      string // ObjectName
	ModelPath string // Path + ObjectFile
	X, Y, Z   float32
	HD        float64 // degrees
	Nation    uint16
	Damage    int32 // .pro
	Defense   int32
	Duration  int32
	Open      bool // .pro OpenWithInteract
	Treasure  int  // container content: item.res row (0 = none)
	Level     int  // treasure level
	HP        int32
}

// ObjectItemClassKnown reports the classes the section 10 reader knows.
func ObjectItemClassKnown(class uint16) bool {
	_, ok := DefaultItemExtraSizes[class]
	_, tpl := itemTemplates[class] // a class the reader knows still needs a fresh-save template
	return ok && tpl
}

// NewObjectItem builds the section 10 snapshot of a CreateObject item.
func NewObjectItem(s ObjectItemSpec) (ItemSnapshot, error) {
	h, ok := itemTemplates[s.Class]
	if !ok {
		return ItemSnapshot{}, fmt.Errorf("savecompat: no item template for class %d", s.Class)
	}
	tpl, err := hex.DecodeString(h)
	if err != nil || len(tpl) != ItemBaseSize {
		return ItemSnapshot{}, fmt.Errorf("savecompat: bad item template for class %d", s.Class)
	}
	it := ItemSnapshot{Class: s.Class}
	b := it.Raw[:]
	copy(b, tpl)
	put16(b, 0, uint16(s.Recno))
	put16(b, 6, uint16(s.Type))
	put16(b, itemRecOffNation, s.Nation)
	if err := putCStr(b[itemRecOffName:itemRecOffName+0x21], s.Name); err != nil {
		return it, err
	}
	for i, v := range [3]float32{s.X, s.Y, s.Z} {
		putF32(b, itemRecOffPos+4*i, v)
	}
	putF32(b, itemRecOffPos+12, float32(s.HD*math.Pi/180))
	// +0x7B is object +0x7F, the high byte of dword +0x7E = 0x200 [S i56 D37]:
	// written for OpenWithInteract types (0x489FB0), by the gate class init
	// 0x48C360 unconditionally, for every created class 0xB item (LADDER in
	// the STD.SET ITEMCLASS table, not gates as i56 reads it; ladders are not
	// synthesized here) and by set_item_can_interact_flag; the load reset
	// 0x485450 clears it. The zeros of the M2 gates with a nation are not
	// explained statically, so the observed rule stays (Mission2-AutoSave:
	// 3 of 3 gates without a nation have 2) [H: nation gates 0].
	if s.Open || (s.Class == 1 && s.Nation == 0) || s.Class == 11 {
		b[itemRecOffOpen] = 2
	}
	if s.Class == 10 {
		put32(b, itemRecOffDamage, uint32(s.Damage))
		put32(b, itemRecOffDef, uint32(s.Defense))
		put32(b, itemRecOffDur, uint32(s.Duration))
	}
	it.ModelPathRaw = append(EncodeCP1252(s.ModelPath), 0)
	tail := uint16(1)
	it.Tail = &tail
	switch s.Class {
	case 10: // container: i16 treasure item, i16 level, u32 1 at +7
		it.HasExtra, it.Extra = true, make([]byte, 0xB)
		put16(it.Extra, 0, uint16(s.Treasure))
		put16(it.Extra, 2, uint16(s.Level))
		it.Extra[7] = 1
	case 2, 3: // hit points, max hit points
		it.HasExtra, it.Extra = true, make([]byte, 0xC)
		put32(it.Extra, 0, uint32(s.HP))
		put32(it.Extra, 4, uint32(s.HP))
	case 1: // gate / bridge: hit points, max hit points; sub records
		it.HasExtra, it.Extra = true, make([]byte, 0x19)
		put32(it.Extra, 0, uint32(s.HP))
		put32(it.Extra, 4, uint32(s.HP))
		var head [ItemSubHeadSize]byte
		put16(head[:], 0, uint16(s.Type))
		put16(head[:], 2, 1)
		var rec [ItemSub40Size]byte
		for i, v := range [3]float32{s.X, s.Y, s.Z} {
			putF32(rec[:], 4*i, v)
		}
		putF32(rec[:], 0x1C, float32(s.HD*math.Pi/180))
		put16(rec[:], 0x20, s.Nation)
		put16(rec[:], 0x22, uint16(s.Recno))
		put32(rec[:], 0x24, 0x1474_4F60)
		put32(rec[:], 0x28, 0x1474_4550)
		sub, subTail := head, uint16(1)
		it.SubHead, it.SubRec, it.SubTail = &sub, &rec, &subTail
	}
	return it, nil
}

// FacilityClassID maps a .pla FACILITY_CLASS to the section 9 class id:
// BARRACK 1, SHOP 2 [C on Mission2-AutoSave]; RECRUIT 3 and WORKSHOP 16 (i23
// 9.1, 0x46D820). NewFacility has no writer layout for those two yet.
func FacilityClassID(name string) (uint16, bool) {
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "BARRACK":
		return 1, true
	case "SHOP":
		return 2, true
	case "RECRUIT":
		return 3, true
	case "WORKSHOP":
		return 16, true
	}
	return 0, false
}

// FacilitySpec describes one CreateFacility block.
type FacilitySpec struct {
	Class         uint16
	Recno         int
	Name          string // FACILITY_NAME
	X, Y, Z       float32
	HD            float64
	Width, Length float32
	Height        float32
	Place         uint16 // recno of the place named PLACE_NAME (the tail u16)
}

// NewFacility builds a section 9 snapshot: class, recno, name, centre, rotation
// and the corner pair centre -/+ (width/2, length/2) with z from Z-64 to Z+HEIGHT+64 at +0x35 [C on the 58
// M2 facilities]; shops carry the 0x15 extra with the selling ratio 0.5 and no
// sell list (the sell lists are script state [PORT]).
func NewFacility(s FacilitySpec) (FacilitySnapshot, error) {
	f := FacilitySnapshot{Class: s.Class}
	b := f.Raw[:]
	put16(b, 0, s.Class)
	put16(b, 2, uint16(s.Recno))
	if err := putCStr(b[4:4+0x21], s.Name); err != nil {
		return f, err
	}
	hw, hl := s.Width/2, s.Length/2
	for i, v := range [10]float32{s.X, s.Y, s.Z, float32(s.HD * math.Pi / 180),
		s.X - hw, s.Y - hl, s.Z - 64, s.X + hw, s.Y + hl, s.Z + s.Height + 64} {
		putF32(b, 0x25+4*i, v)
	}
	put32(b, FacilityOffTail69Ptr, 0x1237_3400)
	tail := s.Place
	f.Tail = &tail
	switch s.Class {
	case 1:
		f.WriterKind, f.Extra = FacilityWriterExtraC7, make([]byte, 0xC7)
	case 2:
		f.WriterKind, f.Extra = FacilityWriterExtra15, make([]byte, 0x15)
		putF32(f.Extra, 4, 0.5)
	case 3:
		// RECRUIT: the ctor 0x468300 zeroes obj+0x79..+0x98 and the init
		// 0x468410 sets +0x97 = +0x98 = 1 and allocates the pending list at
		// +0x89 (0x5843D0(10, 0x1E, 0): records of 0x0A bytes, empty at the
		// start) [C i53, i31 4.4]. The writer 0x480880 emits a list for each
		// non-zero pointer at tail +0x00, +0x04 and +0x10; the pointer is a
		// presence flag replaced on load (i39 1.2), written as 1. +0x91 (the
		// recruit link) stays 0 until barrack_set_recruit_list runs. The
		// lists at tail +0x00 / +0x04 start null: their only creator 0x468790
		// is called from barrack_set_recruit_list 0x654F10 alone.
		f.WriterKind, f.Extra = FacilityWriterExtra20, make([]byte, 0x20)
		put32(f.Extra, 0x10, 1)
		f.Extra[0x1E], f.Extra[0x1F] = 1, 1
		f.SubLists = [][][]byte{nil, nil, {}}
	default:
		return f, fmt.Errorf("savecompat: facility class %d has no writer", s.Class)
	}
	return f, nil
}
