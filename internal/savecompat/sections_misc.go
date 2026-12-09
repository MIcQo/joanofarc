package savecompat

import (
	"encoding/binary"
	"fmt"
)

// Record sizes of the seven sections added from the g6 Ghidra pass
// (docs/ghidra/g6-saves-config.md, Q2.8).
const (
	WorldElemSize   = 0x92
	WorldSubSize    = 0xD5
	WorldItemSize   = 0xAC
	BattleSize      = 0x745
	ScenarioSize    = 0x289
	StageRecSize    = 0x1B2
	ObjectiveSize   = 0x1A
	ProfileSize     = 0x48
	ProfileNameSize = 0x20
	HeroRecSize     = 0x432
	TerritorySize   = 0xE0
	TriggerSize     = 0x43
	MessageSize     = 0x1F

	// Offsets used by the grammar (they decide what follows in the stream).
	worldOffSubFlag  = 0x6E
	worldOffItemCnt  = 0x72
	worldOffCapacity = 0x76
	scenOffInB       = 0x17  // S lives at B+0x17 (S+0 = mission number)
	scenOffStageCnt  = 0xC   // S[+0xC] i32
	scenOffUnitCnt   = 0x287 // S[+0x287] i16
	battleOffObjCnt  = 0x309 // B[+0x309] i16
	battleOffObjs    = 0x30B
	battleOffListACt = 0x720
	battleOffListBCt = 0x72C
	stageOffStr1Ptr  = 0x19E
	stageOffStr2Ptr  = 0x1A2
	msgOffLen1       = 0x13
	msgOffLen2       = 0x15
)

func readSlotCount(r *Reader, what string) (int, error) {
	n, err := r.ReadI32()
	if err != nil {
		return 0, err
	}
	if n < 0 || n > 1_000_000 {
		return 0, fmt.Errorf("invalid %s count %d", what, n)
	}
	return int(n), nil
}

func le16at(b []byte, off int) int16 { return int16(binary.LittleEndian.Uint16(b[off:])) }

// ---------------------------------------------------------------- section 3

// WorldSlot is one slot of the world array (section 3).
type WorldSlot struct {
	Live  bool
	Elem  [WorldElemSize]byte
	Sub   *[WorldSubSize]byte   // present iff Elem[+0x6E] != 0
	Items [][WorldItemSize]byte // Elem[+0x72] entries
}

// WorldArraySnapshot mirrors section 3 (writer 0x4854C0).
type WorldArraySnapshot struct {
	Hdr0, Hdr1 uint32 // arr+0x2E, arr+0x32
	Slots      []WorldSlot
	FreeList   []FreeEntry
}

// NewWorldElem builds a deterministic element: +0x6E non-zero iff hasSub,
// +0x72 = itemCount, +0x76 capacity 17 (retail) or itemCount if larger,
// +0x7A/+0x82 zero.
func NewWorldElem(hasSub bool, itemCount int) [WorldElemSize]byte {
	var e [WorldElemSize]byte
	if hasSub {
		binary.LittleEndian.PutUint32(e[worldOffSubFlag:], 1)
	}
	binary.LittleEndian.PutUint32(e[worldOffItemCnt:], uint32(itemCount))
	capc := 17
	if itemCount > capc {
		capc = itemCount
	}
	binary.LittleEndian.PutUint32(e[worldOffCapacity:], uint32(capc))
	return e
}

func ParseWorldSection(raw []byte) (*WorldArraySnapshot, error) {
	r := NewReader(raw, true)
	s := &WorldArraySnapshot{}
	var err error
	if s.Hdr0, err = r.ReadU32(); err != nil {
		return nil, err
	}
	if s.Hdr1, err = r.ReadU32(); err != nil {
		return nil, err
	}
	n, err := readSlotCount(r, "world slot")
	if err != nil {
		return nil, err
	}
	s.Slots = make([]WorldSlot, n)
	for i := range s.Slots {
		flag, err := r.ReadU16()
		if err != nil {
			return nil, err
		}
		if flag == 0 {
			continue
		}
		sl := &s.Slots[i]
		sl.Live = true
		rec, err := r.ReadRec(WorldElemSize)
		if err != nil {
			return nil, err
		}
		copy(sl.Elem[:], rec)
		if le32(sl.Elem[:], worldOffSubFlag) != 0 {
			sub, err := r.ReadRec(WorldSubSize)
			if err != nil {
				return nil, err
			}
			var a [WorldSubSize]byte
			copy(a[:], sub)
			sl.Sub = &a
		}
		cnt := le32(sl.Elem[:], worldOffItemCnt)
		if cnt > 100000 {
			return nil, fmt.Errorf("world element %d: item count %d", i+1, cnt)
		}
		for k := 0; k < int(cnt); k++ {
			it, err := r.ReadRec(WorldItemSize)
			if err != nil {
				return nil, err
			}
			var a [WorldItemSize]byte
			copy(a[:], it)
			sl.Items = append(sl.Items, a)
		}
	}
	if s.FreeList, err = r.ReadFreeList(); err != nil {
		return nil, err
	}
	if r.Remaining() != 0 {
		return nil, fmt.Errorf("section 3 left %d trailing bytes", r.Remaining())
	}
	return s, nil
}

func MarshalWorldSection(s *WorldArraySnapshot) ([]byte, error) {
	w := NewWriter(true)
	w.PutU32(s.Hdr0)
	w.PutU32(s.Hdr1)
	w.PutI32(int32(len(s.Slots)))
	for i := range s.Slots {
		sl := &s.Slots[i]
		if !sl.Live {
			w.PutU16(0)
			continue
		}
		w.PutU16(1)
		w.WriteRec(sl.Elem[:])
		if le32(sl.Elem[:], worldOffSubFlag) != 0 {
			if sl.Sub == nil {
				return nil, fmt.Errorf("world slot %d: +0x6E set but Sub nil", i+1)
			}
			w.WriteRec(sl.Sub[:])
		}
		if int(le32(sl.Elem[:], worldOffItemCnt)) != len(sl.Items) {
			return nil, fmt.Errorf("world slot %d: +0x72 count %d != %d items", i+1, le32(sl.Elem[:], worldOffItemCnt), len(sl.Items))
		}
		for k := range sl.Items {
			w.WriteRec(sl.Items[k][:])
		}
	}
	w.WriteFreeList(s.FreeList)
	return w.Bytes(), nil
}

// ---------------------------------------------------------------- section 4

// StageRec is elem1B2: a 0x1B2 record plus up to two strings. Strings are
// Windows-1252, NUL-terminated, length includes the NUL.
type StageRec struct {
	Rec  [StageRecSize]byte
	Str1 []byte // present iff Rec[+0x19E] != 0
	// Str2 is the raw second-string payload as stored on disk. Its length is
	// strlen(second)+1 but, because of the original bug in 0x483B90, its
	// content is the FIRST string's bytes (then heap garbage). Present iff
	// Rec[+0x1A2] != 0. Use BuggyStr2 to build it.
	Str2 []byte
}

// BuggyStr2 reproduces the original writer bug: the second string is written
// from the first string's pointer with the second string's length
// (strlen(second)+1). Bytes past the first string are zero (retail has heap
// garbage there, which no reader uses).
func BuggyStr2(first, second string) []byte {
	out := make([]byte, len(second)+1)
	copy(out, first)
	return out
}

// Objective is obj1A: a 0x1A record plus up to two strings (no writer bug).
type Objective struct {
	Rec        [ObjectiveSize]byte
	Str1, Str2 []byte // present iff Rec[+1] / Rec[+5] != 0
}

// BattleSnapshot mirrors section 4 (writer 0x484780).
type BattleSnapshot struct {
	B        [BattleSize]byte   // includes S at +0x17
	S        [ScenarioSize]byte // written again standalone; must equal B[0x17:]
	Stages   []StageRec         // S[+0xC] entries
	Embedded StageRec           // the extra elem1B2 at S+0x14
	Units    []UnitSnapshot     // i16 S[+0x287] entries, section-13 element grammar, no slot flag
	Objs     []Objective        // i16 B[+0x309] entries
	ListA    []uint16           // B[+0x71C]/B[+0x720]
	ListB    []uint16           // B[+0x728]/B[+0x72C]
}

// SyncScenario copies S into B at +0x17 so both copies agree.
func (b *BattleSnapshot) SyncScenario() { copy(b.B[scenOffInB:], b.S[:]) }

func readCStr(r *Reader) ([]byte, error) {
	n, err := r.ReadU16()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, fmt.Errorf("zero-length string record")
	}
	return r.ReadRec(int(n))
}

func writeCStr(w *Writer, s []byte) error {
	if len(s) == 0 || len(s) > 0xFFFF {
		return fmt.Errorf("invalid string record length %d", len(s))
	}
	w.PutU16(uint16(len(s)))
	w.WriteRec(s)
	return nil
}

func readStage(r *Reader) (StageRec, error) {
	var e StageRec
	rec, err := r.ReadRec(StageRecSize)
	if err != nil {
		return e, err
	}
	copy(e.Rec[:], rec)
	if le32(e.Rec[:], stageOffStr1Ptr) != 0 {
		if e.Str1, err = readCStr(r); err != nil {
			return e, err
		}
	}
	if le32(e.Rec[:], stageOffStr2Ptr) != 0 {
		if e.Str2, err = readCStr(r); err != nil {
			return e, err
		}
	}
	return e, nil
}

func writeStage(w *Writer, e *StageRec) error {
	w.WriteRec(e.Rec[:])
	if le32(e.Rec[:], stageOffStr1Ptr) != 0 {
		if err := writeCStr(w, e.Str1); err != nil {
			return err
		}
	}
	if le32(e.Rec[:], stageOffStr2Ptr) != 0 {
		if err := writeCStr(w, e.Str2); err != nil {
			return err
		}
	}
	return nil
}

func ParseBattleSection(raw []byte, kLookup func([]byte) int) (*BattleSnapshot, error) {
	r := NewReader(raw, true)
	s := &BattleSnapshot{}
	rec, err := r.ReadRec(BattleSize)
	if err != nil {
		return nil, err
	}
	copy(s.B[:], rec)
	if rec, err = r.ReadRec(ScenarioSize); err != nil {
		return nil, err
	}
	copy(s.S[:], rec)
	nst := le32(s.S[:], scenOffStageCnt)
	if nst > 100000 {
		return nil, fmt.Errorf("stage count %d", nst)
	}
	for i := 0; i < int(nst); i++ {
		e, err := readStage(r)
		if err != nil {
			return nil, fmt.Errorf("stage %d: %w", i, err)
		}
		s.Stages = append(s.Stages, e)
	}
	if s.Embedded, err = readStage(r); err != nil {
		return nil, fmt.Errorf("embedded stage: %w", err)
	}
	nu := le16at(s.S[:], scenOffUnitCnt)
	for i := 0; i < int(nu); i++ {
		u, err := readUnit(r, kLookup)
		if err != nil {
			return nil, fmt.Errorf("unit %d: %w", i, err)
		}
		s.Units = append(s.Units, u)
	}
	no := le16at(s.B[:], battleOffObjCnt)
	for i := 0; i < int(no); i++ {
		var o Objective
		rec, err := r.ReadRec(ObjectiveSize)
		if err != nil {
			return nil, err
		}
		copy(o.Rec[:], rec)
		if le32(o.Rec[:], 1) != 0 {
			if o.Str1, err = readCStr(r); err != nil {
				return nil, err
			}
		}
		if le32(o.Rec[:], 5) != 0 {
			if o.Str2, err = readCStr(r); err != nil {
				return nil, err
			}
		}
		s.Objs = append(s.Objs, o)
	}
	for _, dst := range []*[]uint16{&s.ListA, &s.ListB} {
		data, w, h, err := r.ReadBlock()
		if err != nil {
			return nil, err
		}
		if h != 2 {
			return nil, fmt.Errorf("u16 list block height %d, want 2", h)
		}
		for i := 0; i < int(w); i++ {
			*dst = append(*dst, binary.LittleEndian.Uint16(data[i*2:]))
		}
	}
	if r.Remaining() != 0 {
		return nil, fmt.Errorf("section 4 left %d trailing bytes", r.Remaining())
	}
	return s, nil
}

func writeU16Block(w *Writer, v []uint16) error {
	buf := make([]byte, len(v)*2)
	for i, x := range v {
		binary.LittleEndian.PutUint16(buf[i*2:], x)
	}
	return w.WriteBlock(buf, uint32(len(v)), 2)
}

func MarshalBattleSection(s *BattleSnapshot) ([]byte, error) {
	if int(le32(s.S[:], scenOffStageCnt)) != len(s.Stages) ||
		int(le16at(s.S[:], scenOffUnitCnt)) != len(s.Units) ||
		int(le16at(s.B[:], battleOffObjCnt)) != len(s.Objs) {
		return nil, fmt.Errorf("section 4 counts in B/S do not match slice lengths")
	}
	w := NewWriter(true)
	w.WriteRec(s.B[:])
	w.WriteRec(s.S[:])
	for i := range s.Stages {
		if err := writeStage(w, &s.Stages[i]); err != nil {
			return nil, err
		}
	}
	if err := writeStage(w, &s.Embedded); err != nil {
		return nil, err
	}
	for i := range s.Units {
		if err := writeUnit(w, &s.Units[i]); err != nil {
			return nil, err
		}
	}
	for i := range s.Objs {
		o := &s.Objs[i]
		w.WriteRec(o.Rec[:])
		if le32(o.Rec[:], 1) != 0 {
			if err := writeCStr(w, o.Str1); err != nil {
				return nil, err
			}
		}
		if le32(o.Rec[:], 5) != 0 {
			if err := writeCStr(w, o.Str2); err != nil {
				return nil, err
			}
		}
	}
	if err := writeU16Block(w, s.ListA); err != nil {
		return nil, err
	}
	if err := writeU16Block(w, s.ListB); err != nil {
		return nil, err
	}
	return w.Bytes(), nil
}

// ---------------------------------------------------------------- section 11

// ModifySlot is one slot of the modify-item array; ID is the item/entity recno.
type ModifySlot struct {
	Live bool
	ID   int16
}

// ModifyArraySnapshot mirrors section 11 (writer 0x482B50).
type ModifyArraySnapshot struct {
	Slots    []ModifySlot
	FreeList []FreeEntry
}

func ParseModifySection(raw []byte) (*ModifyArraySnapshot, error) {
	r := NewReader(raw, true)
	n, err := readSlotCount(r, "modify slot")
	if err != nil {
		return nil, err
	}
	s := &ModifyArraySnapshot{Slots: make([]ModifySlot, n)}
	for i := range s.Slots {
		f, err := r.ReadU16()
		if err != nil {
			return nil, err
		}
		if f == 0 {
			continue
		}
		id, err := r.ReadI16()
		if err != nil {
			return nil, err
		}
		s.Slots[i] = ModifySlot{Live: true, ID: id}
	}
	if s.FreeList, err = r.ReadFreeList(); err != nil {
		return nil, err
	}
	if r.Remaining() != 0 {
		return nil, fmt.Errorf("section 11 left %d trailing bytes", r.Remaining())
	}
	return s, nil
}

func MarshalModifySection(s *ModifyArraySnapshot) ([]byte, error) {
	w := NewWriter(true)
	w.PutI32(int32(len(s.Slots)))
	for _, sl := range s.Slots {
		if !sl.Live {
			w.PutU16(0)
			continue
		}
		w.PutU16(1)
		w.PutI16(sl.ID)
	}
	w.WriteFreeList(s.FreeList)
	return w.Bytes(), nil
}

// ---------------------------------------------------------------- section 14

// HeroSnapshot is the profile hero record (0x432 + 0x3B + optional list +
// equipment). Same layout as the unit element without the 0x33 sub-record.
type HeroSnapshot struct {
	Raw        [HeroRecSize]byte
	Sub3B      [0x3B]byte
	SubPtr4    [4]byte
	SubPtr4Arr [][8]byte
	Equipment  *EquipmentSnapshot // present iff Raw[+0x1C1] != 0
}

// ProfileCharacter is one character entry of a profile.
type ProfileCharacter struct {
	Code   [ProfileNameSize]byte
	Hero   HeroSnapshot
	Heroes []HeroSnapshot // i16 count, only non-null slots are stored
}

// Profile mirrors the section 14 profile element (0x483250).
type Profile struct {
	P          [ProfileSize]byte
	Name       [ProfileNameSize]byte
	CharCodes  [][ProfileNameSize]byte
	Characters []ProfileCharacter // same count as CharCodes
	List1      []uint16
	List2      []uint16
	CommandPts uint32 // P+0x40, RTS command points
}

// ProfileSlot is one slot of the profile array.
type ProfileSlot struct {
	Live    bool
	Profile Profile
}

// ProfileArraySnapshot mirrors section 14 (writer 0x4838E0). NOTE: counts and
// the tail value are put_long here, unlike Player.dat (put_short).
type ProfileArraySnapshot struct {
	Hdr      int16 // arr+0x2E
	Slots    []ProfileSlot
	FreeList []FreeEntry
}

func readHero(r *Reader) (HeroSnapshot, error) {
	var h HeroSnapshot
	rec, err := r.ReadRec(HeroRecSize)
	if err != nil {
		return h, err
	}
	copy(h.Raw[:], rec)
	if rec, err = r.ReadRec(0x3B); err != nil {
		return h, err
	}
	copy(h.Sub3B[:], rec)
	if rec, err = r.ReadRec(4); err != nil {
		return h, err
	}
	copy(h.SubPtr4[:], rec)
	if le32(h.SubPtr4[:], 0) != 0 {
		n, err := readSlotCount(r, "hero list")
		if err != nil {
			return h, err
		}
		for i := 0; i < n; i++ {
			e, err := r.ReadRec(8)
			if err != nil {
				return h, err
			}
			var a [8]byte
			copy(a[:], e)
			h.SubPtr4Arr = append(h.SubPtr4Arr, a)
		}
	}
	if le32(h.Raw[:], UnitOffEquipmentPtr) != 0 {
		if h.Equipment, err = readEquipment(r); err != nil {
			return h, err
		}
	}
	return h, nil
}

func writeHero(w *Writer, h *HeroSnapshot) error {
	w.WriteRec(h.Raw[:])
	w.WriteRec(h.Sub3B[:])
	w.WriteRec(h.SubPtr4[:])
	if le32(h.SubPtr4[:], 0) != 0 {
		w.PutI32(int32(len(h.SubPtr4Arr)))
		for i := range h.SubPtr4Arr {
			w.WriteRec(h.SubPtr4Arr[i][:])
		}
	}
	if le32(h.Raw[:], UnitOffEquipmentPtr) != 0 {
		if h.Equipment == nil {
			return fmt.Errorf("hero equipment pointer set but Equipment nil")
		}
		return writeEquipment(w, h.Equipment)
	}
	return nil
}

func readU16List(r *Reader) ([]uint16, error) {
	n, err := readSlotCount(r, "u16 list")
	if err != nil {
		return nil, err
	}
	var out []uint16
	for i := 0; i < n; i++ {
		v, err := r.ReadU16()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func writeU16List(w *Writer, v []uint16) {
	w.PutI32(int32(len(v)))
	for _, x := range v {
		w.PutU16(x)
	}
}

func readProfile(r *Reader) (Profile, error) {
	var p Profile
	rec, err := r.ReadRec(ProfileSize)
	if err != nil {
		return p, err
	}
	copy(p.P[:], rec)
	if rec, err = r.ReadRec(ProfileNameSize); err != nil {
		return p, err
	}
	copy(p.Name[:], rec)
	n, err := readSlotCount(r, "profile character")
	if err != nil {
		return p, err
	}
	for i := 0; i < n; i++ {
		c, err := r.ReadRec(ProfileNameSize)
		if err != nil {
			return p, err
		}
		var a [ProfileNameSize]byte
		copy(a[:], c)
		p.CharCodes = append(p.CharCodes, a)
	}
	for i := 0; i < n; i++ {
		var ch ProfileCharacter
		c, err := r.ReadRec(ProfileNameSize)
		if err != nil {
			return p, err
		}
		copy(ch.Code[:], c)
		if ch.Hero, err = readHero(r); err != nil {
			return p, err
		}
		cnt, err := r.ReadI16()
		if err != nil {
			return p, err
		}
		for k := 0; k < int(cnt); k++ {
			h, err := readHero(r)
			if err != nil {
				return p, err
			}
			ch.Heroes = append(ch.Heroes, h)
		}
		p.Characters = append(p.Characters, ch)
	}
	if p.List1, err = readU16List(r); err != nil {
		return p, err
	}
	if p.List2, err = readU16List(r); err != nil {
		return p, err
	}
	p.CommandPts, err = r.ReadU32()
	return p, err
}

func writeProfile(w *Writer, p *Profile) error {
	if len(p.CharCodes) != len(p.Characters) {
		return fmt.Errorf("profile: %d char codes vs %d characters", len(p.CharCodes), len(p.Characters))
	}
	w.WriteRec(p.P[:])
	w.WriteRec(p.Name[:])
	w.PutI32(int32(len(p.CharCodes)))
	for i := range p.CharCodes {
		w.WriteRec(p.CharCodes[i][:])
	}
	for i := range p.Characters {
		ch := &p.Characters[i]
		w.WriteRec(ch.Code[:])
		if err := writeHero(w, &ch.Hero); err != nil {
			return err
		}
		w.PutI16(int16(len(ch.Heroes)))
		for k := range ch.Heroes {
			if err := writeHero(w, &ch.Heroes[k]); err != nil {
				return err
			}
		}
	}
	writeU16List(w, p.List1)
	writeU16List(w, p.List2)
	w.PutU32(p.CommandPts)
	return nil
}

func ParseProfileSection(raw []byte) (*ProfileArraySnapshot, error) {
	r := NewReader(raw, true)
	n, err := readSlotCount(r, "profile slot")
	if err != nil {
		return nil, err
	}
	s := &ProfileArraySnapshot{Slots: make([]ProfileSlot, n)}
	if s.Hdr, err = r.ReadI16(); err != nil {
		return nil, err
	}
	for i := range s.Slots {
		f, err := r.ReadU16()
		if err != nil {
			return nil, err
		}
		if f == 0 {
			continue
		}
		p, err := readProfile(r)
		if err != nil {
			return nil, fmt.Errorf("profile %d: %w", i+1, err)
		}
		s.Slots[i] = ProfileSlot{Live: true, Profile: p}
	}
	if s.FreeList, err = r.ReadFreeList(); err != nil {
		return nil, err
	}
	if r.Remaining() != 0 {
		return nil, fmt.Errorf("section 14 left %d trailing bytes", r.Remaining())
	}
	return s, nil
}

func MarshalProfileSection(s *ProfileArraySnapshot) ([]byte, error) {
	w := NewWriter(true)
	w.PutI32(int32(len(s.Slots)))
	w.PutI16(s.Hdr)
	for i := range s.Slots {
		if !s.Slots[i].Live {
			w.PutU16(0)
			continue
		}
		w.PutU16(1)
		if err := writeProfile(w, &s.Slots[i].Profile); err != nil {
			return nil, err
		}
	}
	w.WriteFreeList(s.FreeList)
	return w.Bytes(), nil
}

// ---------------------------------------------------------------- section 20

// MessageSlot is one message-log slot. Text1 holds i16(e+0x13)+1 bytes; Text2
// holds i16(e+0x15)+1 bytes and is present iff i16(e+0x15) > 0. Windows-1252.
type MessageSlot struct {
	Live  bool
	Rec   [MessageSize]byte
	Text1 []byte
	Text2 []byte
}

// MessageLogSnapshot mirrors section 20 (writer 0x486110).
type MessageLogSnapshot struct {
	Hdr      [3]uint32 // +0x2E, +0x32, +0x36
	ArrA     [9]uint32 // +0x3A + 4i
	ArrB     [9]uint32 // +0x5E + 4i
	Slots    []MessageSlot
	FreeList []FreeEntry
}

func ParseMessageSection(raw []byte) (*MessageLogSnapshot, error) {
	r := NewReader(raw, true)
	s := &MessageLogSnapshot{}
	var err error
	for i := range s.Hdr {
		if s.Hdr[i], err = r.ReadU32(); err != nil {
			return nil, err
		}
	}
	for i := range s.ArrA {
		if s.ArrA[i], err = r.ReadU32(); err != nil {
			return nil, err
		}
	}
	for i := range s.ArrB {
		if s.ArrB[i], err = r.ReadU32(); err != nil {
			return nil, err
		}
	}
	n, err := readSlotCount(r, "message slot")
	if err != nil {
		return nil, err
	}
	s.Slots = make([]MessageSlot, n)
	for i := range s.Slots {
		f, err := r.ReadU16()
		if err != nil {
			return nil, err
		}
		if f == 0 {
			continue
		}
		sl := &s.Slots[i]
		sl.Live = true
		rec, err := r.ReadRec(MessageSize)
		if err != nil {
			return nil, err
		}
		copy(sl.Rec[:], rec)
		if sl.Text1, err = r.ReadRec(int(le16at(sl.Rec[:], msgOffLen1)) + 1); err != nil {
			return nil, err
		}
		if l2 := int(le16at(sl.Rec[:], msgOffLen2)); l2 > 0 {
			if sl.Text2, err = r.ReadRec(l2 + 1); err != nil {
				return nil, err
			}
		}
	}
	if s.FreeList, err = r.ReadFreeList(); err != nil {
		return nil, err
	}
	if r.Remaining() != 0 {
		return nil, fmt.Errorf("section 20 left %d trailing bytes", r.Remaining())
	}
	return s, nil
}

func MarshalMessageSection(s *MessageLogSnapshot) ([]byte, error) {
	w := NewWriter(true)
	for _, v := range s.Hdr {
		w.PutU32(v)
	}
	for _, v := range s.ArrA {
		w.PutU32(v)
	}
	for _, v := range s.ArrB {
		w.PutU32(v)
	}
	w.PutI32(int32(len(s.Slots)))
	for i := range s.Slots {
		sl := &s.Slots[i]
		if !sl.Live {
			w.PutU16(0)
			continue
		}
		w.PutU16(1)
		l1, l2 := int(le16at(sl.Rec[:], msgOffLen1)), int(le16at(sl.Rec[:], msgOffLen2))
		if len(sl.Text1) != l1+1 || (l2 > 0 && len(sl.Text2) != l2+1) {
			return nil, fmt.Errorf("message slot %d: text lengths do not match record", i+1)
		}
		w.WriteRec(sl.Rec[:])
		w.WriteRec(sl.Text1)
		if l2 > 0 {
			w.WriteRec(sl.Text2)
		}
	}
	w.WriteFreeList(s.FreeList)
	return w.Bytes(), nil
}
