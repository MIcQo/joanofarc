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
	// itemRecOffTrigger is the dword object +0x7E (trigger mask); +0x7B is
	// its second byte (0x200 = TRIGGER_INTERACT).
	itemRecOffTrigger = 0x7A
	itemRecOffScale   = 0x6A // f32 object +0x6E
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
	// Wall (class 4) only [C i64 F1]: ItemTypeIdx is the STD.SET ITEMTYPE
	// index (type +0x02, record +0x4C), ModelLevel the starting level
	// (type +0x62 -> base +0x52, record +0x4E) and Margin0 the type +0x67
	// copy written at tail +0x0C.
	ItemTypeIdx uint16
	ModelLevel  int
	Margin0     int32
	// TriggerItemName is the SWITCH (class 13) target name (stage key
	// TriggerItemName).
	TriggerItemName string
	// TriggerMask, when HasTriggerMask, is the stage key TriggerType as its
	// trigger bit (0x494DC0): 0x4F3DF0 l.303-311 stores it in the dword
	// object +0x7E (record +0x7A) after the class init, replacing the preset.
	TriggerMask    uint32
	HasTriggerMask bool
	// Scale, when HasScale, is the stage key Scale (0x4F3DF0 l.264-273 ->
	// 0x49CAC0: object +0x6E, record +0x6A; 1.0 otherwise).
	Scale    float32
	HasScale bool
	// Gate (class 1) only: NeedKey is type +0x66 (the .pro NeedKey) that the
	// gate init 0x48C360 copies to +0xCE; InitState and FinalState are the
	// stage keys 0x4F3DF0 l.276-300 writes to +0xD1 and +0xD2 (atoi, bytes).
	NeedKey, InitState, FinalState int
	// PATH (class 14) only: with HasInitState the InitState key goes through
	// vtable +0x64 (0x491CB0, identity) to 0x477360(state), which writes the
	// type box state 0x6AFB10 and on success sets tail +0xC2 = state.
	HasInitState bool
}

// ObjectItemClassKnown reports the classes the section 10 reader knows.
func ObjectItemClassKnown(class uint16) bool {
	_, ok := DefaultItemExtraSizes[class]
	_, tpl := itemTemplates[class] // a class the reader knows still needs a fresh-save template
	tpl = tpl || class == ItemClassWall || class == ItemClassLadder || baseOnlyInit(class)
	return ok && tpl
}

// baseOnlyInit reports the classes whose init (vtable slot 2) is the base
// init 0x4178E0 plus tail writes only (dis of the vtable thunks: SWITCH
// 0x9D3BEC -> 0x492340, PATH 0x9D3B50 -> 0x491B70, KEG 0x9D3A18 -> 0x48F850),
// so their base record is built like a LADDER's.
func baseOnlyInit(class uint16) bool {
	switch class {
	case ItemClassSwitch, ItemClassPath, ItemClassKeg:
		return true
	}
	return false
}

// NewObjectItem builds the section 10 snapshot of a CreateObject item.
func NewObjectItem(s ObjectItemSpec) (ItemSnapshot, error) {
	h, ok := itemTemplates[s.Class]
	if s.Class == ItemClassWall {
		// No retail wall record was captured. WALL init 0x449A30 and HOUSE
		// init 0x48EB80 (vtables 0x9D3C88 / 0x9D397C slot 2) both run the
		// base init 0x4178E0 and then write only object +0x52 (level, type
		// +0x62) and their tails, so the base is the class 3 template with
		// the type-derived words replaced below.
		h, ok = itemTemplates[3], true
	}
	if s.Class == ItemClassLadder || baseOnlyInit(s.Class) {
		// A LADDER is built like a MISC item (0x49EA90 default branch:
		// 0x416A50 memset, then vtable +8 = 0x4178E0), so its base record is
		// the class 17 one with the type-derived words replaced below.
		h, ok = itemTemplates[17], true
	}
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
	// the STD.SET ITEMCLASS table, not gates as i56 reads it) and by
	// set_item_can_interact_flag; the load reset
	// 0x485450 clears it. The zeros of the M2 gates with a nation are not
	// explained statically, so the observed rule stays (Mission2-AutoSave:
	// 3 of 3 gates without a nation have 2) [H: nation gates 0].
	if s.Open || (s.Class == 1 && s.Nation == 0) || s.Class == 11 {
		b[itemRecOffOpen] = 2
	}
	if s.HasTriggerMask {
		put32(b, itemRecOffTrigger, s.TriggerMask)
	}
	if s.HasScale {
		putF32(b, itemRecOffScale, s.Scale)
	}
	if s.Class == ItemClassWall {
		put16(b, itemRecOffCat, ItemClassWall)
		put16(b, itemRecOffCat+2, s.ItemTypeIdx)
		put16(b, itemRecOffCat+4, uint16(s.ModelLevel))
	}
	if s.Class == ItemClassLadder || baseOnlyInit(s.Class) {
		// 0x4178E0: object +0x4E = type +0 (class), +0x50 = type +2 (STD.SET
		// ITEMTYPE index), dword +0x52 = 0 (level), +0x72 / +0x76 / +0x7A =
		// type +0x4E / +0x56 / +0x5A (.pro Damage, Defense, Duration); the
		// record starts at object +4. The KEG init 0x48F850 then sets the
		// level +0x52 to type +0x62, as the WALL init does.
		put16(b, itemRecOffCat, s.Class)
		put16(b, itemRecOffCat+2, s.ItemTypeIdx)
		put32(b, itemRecOffCat+4, 0)
		if s.Class == ItemClassKeg {
			put32(b, itemRecOffCat+4, uint32(int32(s.ModelLevel)))
		}
	}
	if s.Class == 10 || s.Class == ItemClassLadder || s.Class == ItemClassWall || baseOnlyInit(s.Class) {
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
	case ItemClassWall:
		// WALL tail 0x2D (writer 0x481A70) [C i64 F1]: +0x00 unused, +0x04
		// HP, +0x08 max HP (both type +0x5E), +0x0C type +0x67 copy; the
		// ghost / add-model pointers and stages, the fade and nav-box flags,
		// the invulnerable byte and the i_wall.cpp buffer start 0 (+0xE4
		// becomes 1 on the first tick; either value loads the same way).
		it.HasExtra, it.Extra = true, make([]byte, 0x2D)
		put32(it.Extra, 4, uint32(s.HP))
		put32(it.Extra, 8, uint32(s.HP))
		put32(it.Extra, 0xC, uint32(s.Margin0))
	case ItemClassSwitch:
		// SWITCH tail 0x45 (writer 0x4819E0): the constructor 0x434040
		// zero-fills +0xC2..+0x106; the stage key TriggerItemName (0x4F3DF0
		// l.313-322, at most 63 characters) is copied to +0xC2.
		it.HasExtra, it.Extra = true, make([]byte, 0x45)
		if err := putCStr(it.Extra[:0x41], s.TriggerItemName); err != nil {
			return it, err
		}
	case ItemClassPath:
		// PATH tail 0xC (writer 0x481800): constructor 0x4352B0 zero-fills
		// it, init 0x491B70 sets the dword +0xC2 = 1.
		// A stage InitState then reaches 0x477360: 0x6AFB10 refuses only a
		// block under a standing body and the stage synthesis has no bodies,
		// so the write succeeds and +0xC2 = state.
		it.HasExtra, it.Extra = true, make([]byte, 0xC)
		put32(it.Extra, 0, 1)
		if s.HasInitState {
			put32(it.Extra, 0, uint32(int32(int8(s.InitState))))
		}
	case ItemClassKeg:
		// KEG tail size 0 (writer 0x4813E0; constructor 0x48F740 memsets 0).
		it.HasExtra, it.Extra = true, []byte{}
	case 2, 3: // hit points, max hit points
		it.HasExtra, it.Extra = true, make([]byte, 0xC)
		put32(it.Extra, 0, uint32(s.HP))
		put32(it.Extra, 4, uint32(s.HP))
	case 1: // gate / bridge: hit points, max hit points; sub records
		// Gate init 0x48C360: +0xC2 = +0xC6 = type +0x5E, +0xCE = type
		// +0x66, +0xCF = +0xD1 = 0; the stage keys then set +0xD1 / +0xD2.
		it.HasExtra, it.Extra = true, make([]byte, 0x19)
		put32(it.Extra, 0, uint32(s.HP))
		put32(it.Extra, 4, uint32(s.HP))
		it.Extra[0xC] = byte(s.NeedKey)
		it.Extra[0xF] = byte(s.InitState)
		it.Extra[0x10] = byte(s.FinalState)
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
// 9.1, 0x46D820).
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
	// Workshop (class 16) only: the .pla tail after RECRUIT_LIST (0x46B840)
	// and the RECRUIT.RES list it names.
	Workshop WorkshopSpec
}

// WorkshopSpec is the .pla / RECRUIT.RES input of a fresh WORKSHOP record.
type WorkshopSpec struct {
	PayMode int32 // WORKSHOP_TYPE: 0 NORMAL, 1 IRON, 2 WOOD (+0x79)
	Fund    int32 // WORKSHOP_RESOURCE atoi (+0x2F0A)
	// ListID is the 1-based RECRUIT.RES list id of the RECRUIT_LIST code (0
	// when not found or the list has no rows: 0x46B730 then changes nothing).
	ListID uint32
	Rows   []WorkshopRowSpec // the list rows in file order
}

// WorkshopRowSpec is one RECRUIT.RES row resolved to the unit type.
type WorkshopRowSpec struct {
	Type int16   // unit type id
	Gold int16   // unit type +0x161 (Gold) [S: gold cost]
	N    int32   // row int column: required attached workers
	F    float32 // row float column: build seconds
}

// Fresh WORKSHOP record offsets (relative to the 0x2E9B extra = obj - 0x79)
// [C i63 Q3.1].
const (
	wsOffPayMode   = 0x00   // obj +0x79 i32
	wsOffSlots     = 0x04   // obj +0x7D i32 = 12 (0x469FA0) [H: meaning]
	wsOffRowCount  = 0x29   // obj +0xA2 i16
	wsOffRowType   = 0x2B   // obj +0xA4 i16[4]
	wsOffRowGold   = 0x33   // obj +0xAC i16[4]
	wsOffRowNeed   = 0x3B   // obj +0xB4 i16[4]
	wsOffRowMs     = 0x43   // obj +0xBC i32[4]
	wsOffListID    = 0x73   // obj +0xEC u32
	wsOffCurRow    = 0x2E8B // obj +0x2F04 i16 = 0xFFFF
	wsOffFund      = 0x2E91 // obj +0x2F0A i32
	wsOffBillboard = 0x2E97 // obj +0x2F10 ptr (rebuilt on load, i39)
	wsMaxRows      = 4
)

// newWorkshopExtra is the fresh 0x2E9B record: ctor 0x469E90 memsets it,
// init 0x469FA0 sets the current row 0xFFFF, +0x7D = 12 and the progress
// billboard, the line parser 0x46B840 the pay mode, the fund and (via
// 0x46B730 / 0x46A6F0) the rows: upsert by type, refused once 4 rows exist
// (even an overwrite) or for type 0; build ms = movsx16(ftol(F * 1000.0)).
// The attached-worker count +0xF0, its recnos +0xF2, the counters +0xCC and
// the queue +0x112 / +0x114 start 0.
func newWorkshopExtra(w WorkshopSpec) []byte {
	b := make([]byte, 0x2E9B)
	put32(b, wsOffPayMode, uint32(w.PayMode))
	put32(b, wsOffSlots, 12)
	put16(b, wsOffCurRow, 0xFFFF)
	put32(b, wsOffFund, uint32(w.Fund))
	put32(b, wsOffBillboard, 1) // a non-zero pointer: presence flag
	if w.ListID == 0 || len(w.Rows) == 0 {
		return b
	}
	put32(b, wsOffListID, w.ListID)
	n := 0
	for _, r := range w.Rows {
		if n >= wsMaxRows || r.Type == 0 {
			continue
		}
		i := 0
		for i < n && le16at(b, wsOffRowType+2*i) != r.Type {
			i++
		}
		put16(b, wsOffRowType+2*i, uint16(r.Type))
		put16(b, wsOffRowGold+2*i, uint16(r.Gold))
		put16(b, wsOffRowNeed+2*i, uint16(int16(r.N)))
		ms := int32(int16(int32(float64(r.F) * 1000.0)))
		put32(b, wsOffRowMs+4*i, uint32(ms))
		if i == n {
			n++
		}
	}
	put16(b, wsOffRowCount, uint16(n))
	return b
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
		//
		// +0x93 (tail +0x1A) stays 0 [C i66 Q3]: the per-tick update 0x468600
		// rewrites it every world tick as trunc(pool - 0.95 * pop) of the place
		// (20 for the default 400/400), nothing reads it (save copy only), and
		// the first-frame autosave (render before world update, 0x499960) is
		// taken before the first tick. A linked RECRUIT (+0x91 != 0) in a
		// mid-mission save would write int32(trunc(pool - 0.95*pop)) instead.
		f.WriterKind, f.Extra = FacilityWriterExtra20, make([]byte, 0x20)
		put32(f.Extra, 0x10, 1)
		f.Extra[0x1E], f.Extra[0x1F] = 1, 1
		f.SubLists = [][][]byte{nil, nil, {}}
	case 16:
		f.WriterKind, f.Extra = FacilityWriterExtra2E9B, newWorkshopExtra(s.Workshop)
	default:
		return f, fmt.Errorf("savecompat: facility class %d has no writer", s.Class)
	}
	return f, nil
}
