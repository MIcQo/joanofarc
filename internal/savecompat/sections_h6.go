package savecompat

import (
	"encoding/binary"
	"fmt"
	"math"
)

// Record sizes from docs/ghidra/h6-saves-assets.md (Q3.23).
const (
	NewsSize      = 0x52
	PlaceSize     = 0x1F6
	ThrowItemSize = 0x6C

	placeOffLink = 0x1DE
)

// placeStaleOffs are the stale-pointer dwords zeroed by the loader (0x47FD00).
var placeStaleOffs = []int{0x1D6, 0x1DA, 0x1E2, 0x1E6, 0x1EA, 0x1EE, 0x1F2}

// throwStaleOffs are the stale pointers zeroed by the loader (0x482E00).
var throwStaleOffs = []int{0x04, 0x26, 0x2E, 0x66}

// ------------------------------------------------------------ section 6

// NewsSnapshot mirrors section 6 news_array: long count + count x rec[0x52],
// no slot flags, no free list. Record bodies are unvalidated (0 records in
// every retail sample); only +0x00 kind, +0x0C, +0x14 (day stamp), +0x18
// (subject recno) are known. Fresh saves should write zero records.
// TODO(ghidra h6 Q3.23): record body unvalidated.
type NewsSnapshot struct {
	Recs [][NewsSize]byte
}

func ParseNewsSection(raw []byte) (*NewsSnapshot, error) {
	r := NewReader(raw, true)
	n, err := readSlotCount(r, "news")
	if err != nil {
		return nil, err
	}
	s := &NewsSnapshot{}
	for i := 0; i < n; i++ {
		rec, err := r.ReadRec(NewsSize)
		if err != nil {
			return nil, err
		}
		var a [NewsSize]byte
		copy(a[:], rec)
		s.Recs = append(s.Recs, a)
	}
	if r.Remaining() != 0 {
		return nil, fmt.Errorf("section 6 left %d trailing bytes", r.Remaining())
	}
	return s, nil
}

func MarshalNewsSection(s *NewsSnapshot) ([]byte, error) {
	w := NewWriter(true)
	w.PutI32(int32(len(s.Recs)))
	for i := range s.Recs {
		w.WriteRec(s.Recs[i][:])
	}
	return w.Bytes(), nil
}

// ------------------------------------------------------------ section 8

// Place is one place_array element (rec[0x1F6]). Fields are decoded from Raw
// on parse and re-applied over Raw on marshal; unknown bytes round-trip.
type Place struct {
	RecNo  int32
	Name   [0x20]byte // NUL padded ANSI
	Owner  int32      // +0x26 owner nation
	Pos    [3]float32 // +0x2A..+0x32
	Orient [6]uint32  // +0x3A orientation/box block
	Raw    [PlaceSize]byte
}

// HasLink reports whether a linked object is present (+0x1DE != 0), in which
// case the stream carries a trailing i16 link id.
func (p *Place) HasLink() bool { return binary.LittleEndian.Uint32(p.Raw[placeOffLink:]) != 0 }

func (p *Place) decode() {
	le := binary.LittleEndian
	p.RecNo = int32(le.Uint32(p.Raw[0:]))
	copy(p.Name[:], p.Raw[4:0x24])
	p.Owner = int32(le.Uint32(p.Raw[0x26:]))
	for i := range p.Pos {
		p.Pos[i] = math.Float32frombits(le.Uint32(p.Raw[0x2A+4*i:]))
	}
	for i := range p.Orient {
		p.Orient[i] = le.Uint32(p.Raw[0x3A+4*i:])
	}
}

func (p *Place) encode() [PlaceSize]byte {
	le := binary.LittleEndian
	b := p.Raw
	le.PutUint32(b[0:], uint32(p.RecNo))
	copy(b[4:0x24], p.Name[:])
	le.PutUint32(b[0x26:], uint32(p.Owner))
	for i := range p.Pos {
		le.PutUint32(b[0x2A+4*i:], math.Float32bits(p.Pos[i]))
	}
	for i := range p.Orient {
		le.PutUint32(b[0x3A+4*i:], p.Orient[i])
	}
	return b
}

// ZeroStale clears the stale pointer dwords (the loader ignores them).
func (p *Place) ZeroStale() {
	for _, o := range placeStaleOffs {
		binary.LittleEndian.PutUint32(p.Raw[o:], 0)
	}
}

// SetLinked sets +0x1DE to 1 (linked) or 0, as fresh-save writers should.
func (p *Place) SetLinked(linked bool) {
	var v uint32
	if linked {
		v = 1
	}
	binary.LittleEndian.PutUint32(p.Raw[placeOffLink:], v)
}

// PlaceSlot is one DynArrayB slot of section 8.
type PlaceSlot struct {
	Live   bool
	Place  Place
	LinkID int16 // recno of the linked object (hero = 1), iff Place.HasLink()
}

// PlaceArraySnapshot mirrors section 8 (writer 0x47FE80).
type PlaceArraySnapshot struct {
	Slots    []PlaceSlot
	FreeList []FreeEntry
}

func ParsePlaceSection(raw []byte) (*PlaceArraySnapshot, error) {
	r := NewReader(raw, true)
	n, err := readSlotCount(r, "place slot")
	if err != nil {
		return nil, err
	}
	s := &PlaceArraySnapshot{Slots: make([]PlaceSlot, n)}
	for i := range s.Slots {
		f, err := r.ReadU16()
		if err != nil {
			return nil, err
		}
		if f == 0 {
			continue
		}
		rec, err := r.ReadRec(PlaceSize)
		if err != nil {
			return nil, err
		}
		sl := &s.Slots[i]
		sl.Live = true
		copy(sl.Place.Raw[:], rec)
		sl.Place.decode()
		if sl.Place.HasLink() {
			if sl.LinkID, err = r.ReadI16(); err != nil {
				return nil, err
			}
		}
	}
	if s.FreeList, err = r.ReadFreeList(); err != nil {
		return nil, err
	}
	if r.Remaining() != 0 {
		return nil, fmt.Errorf("section 8 left %d trailing bytes", r.Remaining())
	}
	return s, nil
}

func MarshalPlaceSection(s *PlaceArraySnapshot) ([]byte, error) {
	w := NewWriter(true)
	w.PutI32(int32(len(s.Slots)))
	for i := range s.Slots {
		sl := &s.Slots[i]
		if !sl.Live {
			w.PutU16(0)
			continue
		}
		w.PutU16(1)
		b := sl.Place.encode()
		w.WriteRec(b[:])
		if binary.LittleEndian.Uint32(b[placeOffLink:]) != 0 {
			w.PutI16(sl.LinkID)
		}
	}
	w.WriteFreeList(s.FreeList)
	return w.Bytes(), nil
}

// ------------------------------------------------------------ section 12

// ThrowItem is one throw_item_array element (rec[0x6C], an in-flight
// projectile). Known: +0x08 entity recno, +0x0C kind, +0x2A attacker recno,
// +0x36 damage%. The rest is kept raw (retail samples have no live element).
// TODO(ghidra h6 Q3.23): body unvalidated beyond the grammar.
type ThrowItem struct {
	Raw [ThrowItemSize]byte
}

func (t *ThrowItem) Entity() int32   { return int32(binary.LittleEndian.Uint32(t.Raw[0x08:])) }
func (t *ThrowItem) Kind() uint8     { return t.Raw[0x0C] }
func (t *ThrowItem) Attacker() int32 { return int32(binary.LittleEndian.Uint32(t.Raw[0x2A:])) }

// ZeroStale clears the stale pointer dwords (+0x04,+0x26,+0x2E,+0x66).
func (t *ThrowItem) ZeroStale() {
	for _, o := range throwStaleOffs {
		binary.LittleEndian.PutUint32(t.Raw[o:], 0)
	}
}

// ThrowSlot is one DynArrayB slot of section 12.
type ThrowSlot struct {
	Live bool
	Item ThrowItem
}

// ThrowItemArraySnapshot mirrors section 12 (writer 0x482EA0).
type ThrowItemArraySnapshot struct {
	Slots    []ThrowSlot
	FreeList []FreeEntry
}

func ParseThrowItemSection(raw []byte) (*ThrowItemArraySnapshot, error) {
	r := NewReader(raw, true)
	n, err := readSlotCount(r, "throw item slot")
	if err != nil {
		return nil, err
	}
	s := &ThrowItemArraySnapshot{Slots: make([]ThrowSlot, n)}
	for i := range s.Slots {
		f, err := r.ReadU16()
		if err != nil {
			return nil, err
		}
		if f == 0 {
			continue
		}
		rec, err := r.ReadRec(ThrowItemSize)
		if err != nil {
			return nil, err
		}
		s.Slots[i].Live = true
		copy(s.Slots[i].Item.Raw[:], rec)
	}
	if s.FreeList, err = r.ReadFreeList(); err != nil {
		return nil, err
	}
	if r.Remaining() != 0 {
		return nil, fmt.Errorf("section 12 left %d trailing bytes", r.Remaining())
	}
	return s, nil
}

func MarshalThrowItemSection(s *ThrowItemArraySnapshot) ([]byte, error) {
	w := NewWriter(true)
	w.PutI32(int32(len(s.Slots)))
	for i := range s.Slots {
		if !s.Slots[i].Live {
			w.PutU16(0)
			continue
		}
		w.PutU16(1)
		w.WriteRec(s.Slots[i].Item.Raw[:])
	}
	w.WriteFreeList(s.FreeList)
	return w.Bytes(), nil
}

// ------------------------------------------------------------ section 18

// Territory shape types (+0x48+i).
const (
	ShapeRectangle = 0
	ShapeCircle    = 1
	ShapeQuad      = 2
)

// Territory is one section 18 record (0xE0, script CreateTerritory 0x4F9330).
// Raw keeps the original bytes verbatim (including the uninitialised stack
// residue words such as 0x77xxxxxx in unused coordinate slots, and the
// unwritten bytes +0x24,+0x44,+0x47); typed fields overlay Raw on marshal.
// Use ZeroResidue before writing a fresh save.
type Territory struct {
	RecNo                int32
	Name                 [0x20]byte
	SettlementType       uint8 // 0 settlement,1 small_camp,2 large_camp,3 castle,4 paris
	Terrain              uint8
	ShapeCount           uint8 // 1..4
	BBox                 [4]int32
	Owner                int32 // nation id, -1 neutral
	ScrName              [8]byte
	DisableBeingAttacked uint8
	ShapeType            [4]uint8
	Coord                [9][4]int32 // [slot][shape] at +0x4C+16*slot+4*shape
	Raw                  [TerritorySize]byte
}

func (t *Territory) decode() {
	le := binary.LittleEndian
	b := &t.Raw
	t.RecNo = int32(le.Uint32(b[0:]))
	copy(t.Name[:], b[4:0x24])
	t.SettlementType, t.Terrain, t.ShapeCount = b[0x25], b[0x26], b[0x27]
	for i := range t.BBox {
		t.BBox[i] = int32(le.Uint32(b[0x28+4*i:]))
	}
	t.Owner = int32(le.Uint32(b[0x38:]))
	copy(t.ScrName[:], b[0x3C:0x44])
	t.DisableBeingAttacked = b[0x45]
	copy(t.ShapeType[:], b[0x48:0x4C])
	for s := range t.Coord {
		for i := range t.Coord[s] {
			t.Coord[s][i] = int32(le.Uint32(b[0x4C+16*s+4*i:]))
		}
	}
}

func (t *Territory) encode() [TerritorySize]byte {
	le := binary.LittleEndian
	b := t.Raw
	le.PutUint32(b[0:], uint32(t.RecNo))
	copy(b[4:0x24], t.Name[:])
	b[0x25], b[0x26], b[0x27] = t.SettlementType, t.Terrain, t.ShapeCount
	for i := range t.BBox {
		le.PutUint32(b[0x28+4*i:], uint32(t.BBox[i]))
	}
	le.PutUint32(b[0x38:], uint32(t.Owner))
	copy(b[0x3C:0x44], t.ScrName[:])
	b[0x45] = t.DisableBeingAttacked
	copy(b[0x48:0x4C], t.ShapeType[:])
	for s := range t.Coord {
		for i := range t.Coord[s] {
			le.PutUint32(b[0x4C+16*s+4*i:], uint32(t.Coord[s][i]))
		}
	}
	return b
}

// usedSlots lists the coordinate slots a shape type writes.
func usedSlots(shape uint8) []int {
	switch shape {
	case ShapeRectangle:
		return []int{0, 1, 2, 3}
	case ShapeCircle:
		return []int{0, 1, 8}
	default:
		return []int{0, 1, 2, 3, 4, 5, 6, 7}
	}
}

// ZeroResidue clears everything the original never writes: the unused
// coordinate slots of each shape, all slots of shapes >= ShapeCount, and the
// unwritten bytes +0x24,+0x44,+0x46,+0x47 (stack residue in retail files;
// consumers select slots by shape type, so zero is safe) [ghidra h6 Q3.22].
func (t *Territory) ZeroResidue() {
	for i := 0; i < 4; i++ {
		var keep [9]bool
		if i < int(t.ShapeCount) {
			for _, s := range usedSlots(t.ShapeType[i]) {
				keep[s] = true
			}
		}
		for s := 0; s < 9; s++ {
			if !keep[s] {
				t.Coord[s][i] = 0
			}
		}
		if i >= int(t.ShapeCount) {
			t.ShapeType[i] = 0
		}
	}
	for _, o := range []int{0x24, 0x44, 0x46, 0x47} {
		t.Raw[o] = 0
	}
	// Raw carries residue in coordinate slots; rebuild it from typed fields.
	for o := 0x4C; o < TerritorySize; o++ {
		t.Raw[o] = 0
	}
}

// TerritorySnapshot mirrors section 18: a plain array (no slot flags, no free
// list). Retail records round-trip verbatim (residue included).
type TerritorySnapshot struct {
	Recs []Territory
}

func ParseTerritorySection(raw []byte) (*TerritorySnapshot, error) {
	r := NewReader(raw, true)
	n, err := readSlotCount(r, "territory")
	if err != nil {
		return nil, err
	}
	s := &TerritorySnapshot{}
	for i := 0; i < n; i++ {
		rec, err := r.ReadRec(TerritorySize)
		if err != nil {
			return nil, err
		}
		var t Territory
		copy(t.Raw[:], rec)
		t.decode()
		s.Recs = append(s.Recs, t)
	}
	if r.Remaining() != 0 {
		return nil, fmt.Errorf("section 18 left %d trailing bytes", r.Remaining())
	}
	return s, nil
}

func MarshalTerritorySection(s *TerritorySnapshot) ([]byte, error) {
	w := NewWriter(true)
	w.PutI32(int32(len(s.Recs)))
	for i := range s.Recs {
		b := s.Recs[i].encode()
		w.WriteRec(b[:])
	}
	return w.Bytes(), nil
}

// ------------------------------------------------------------ section 19

// Trigger is one section 19 record (0x43, packed, creator 0x47E200). The four
// args at +0x13,+0x17,+0x1B,+0x1F are f32 for types 0x100/0x1000/0x800
// (x, z, extent a, extent b; e.g. 12055.0, 13201.0, 165.0, 60.0) and i32 for
// others; they are stored as raw bits with float accessors. Raw preserves
// unmodelled bytes; args a type does not use are stack residue (write 0).
type Trigger struct {
	Type    uint32    // +0x00 trigger type bit
	Arg     int32     // +0x04
	ID      int16     // +0x08 place/territory/unit recno
	I0A     int32     // +0x0A
	I0E     int16     // +0x0E
	P10     int16     // +0x10
	B12     uint8     // +0x12
	ArgBits [4]uint32 // +0x13,+0x17,+0x1B,+0x1F
	B23     uint8     // +0x23
	I26     int32     // +0x26
	I2A     int32     // +0x2A
	B2E     uint8     // +0x2E
	I3F     int32     // +0x3F, only stored for types 4, 8, 0x80
	Raw     [TriggerSize]byte
}

// Float returns arg i (0..3) as f32 (valid for area triggers).
func (t *Trigger) Float(i int) float32 { return math.Float32frombits(t.ArgBits[i]) }

// SetFloat stores f32 arg i.
func (t *Trigger) SetFloat(i int, v float32) { t.ArgBits[i] = math.Float32bits(v) }

func (t *Trigger) decode() {
	le := binary.LittleEndian
	b := &t.Raw
	t.Type = le.Uint32(b[0:])
	t.Arg = int32(le.Uint32(b[4:]))
	t.ID = int16(le.Uint16(b[8:]))
	t.I0A = int32(le.Uint32(b[0x0A:]))
	t.I0E = int16(le.Uint16(b[0x0E:]))
	t.P10 = int16(le.Uint16(b[0x10:]))
	t.B12 = b[0x12]
	for i := range t.ArgBits {
		t.ArgBits[i] = le.Uint32(b[0x13+4*i:])
	}
	t.B23 = b[0x23]
	t.I26 = int32(le.Uint32(b[0x26:]))
	t.I2A = int32(le.Uint32(b[0x2A:]))
	t.B2E = b[0x2E]
	t.I3F = int32(le.Uint32(b[0x3F:]))
}

func (t *Trigger) encode() [TriggerSize]byte {
	le := binary.LittleEndian
	b := t.Raw
	le.PutUint32(b[0:], t.Type)
	le.PutUint32(b[4:], uint32(t.Arg))
	le.PutUint16(b[8:], uint16(t.ID))
	le.PutUint32(b[0x0A:], uint32(t.I0A))
	le.PutUint16(b[0x0E:], uint16(t.I0E))
	le.PutUint16(b[0x10:], uint16(t.P10))
	b[0x12] = t.B12
	for i := range t.ArgBits {
		le.PutUint32(b[0x13+4*i:], t.ArgBits[i])
	}
	b[0x23] = t.B23
	le.PutUint32(b[0x26:], uint32(t.I26))
	le.PutUint32(b[0x2A:], uint32(t.I2A))
	b[0x2E] = t.B2E
	le.PutUint32(b[0x3F:], uint32(t.I3F))
	return b
}

// TriggerSnapshot mirrors section 19: rec[1] + long count + count x rec[0x43].
type TriggerSnapshot struct {
	Flag byte // obj+0x1D
	Recs []Trigger
}

func ParseTriggerSection(raw []byte) (*TriggerSnapshot, error) {
	r := NewReader(raw, true)
	f, err := r.ReadRec(1)
	if err != nil {
		return nil, err
	}
	n, err := readSlotCount(r, "trigger")
	if err != nil {
		return nil, err
	}
	s := &TriggerSnapshot{Flag: f[0]}
	for i := 0; i < n; i++ {
		rec, err := r.ReadRec(TriggerSize)
		if err != nil {
			return nil, err
		}
		var t Trigger
		copy(t.Raw[:], rec)
		t.decode()
		s.Recs = append(s.Recs, t)
	}
	if r.Remaining() != 0 {
		return nil, fmt.Errorf("section 19 left %d trailing bytes", r.Remaining())
	}
	return s, nil
}

func MarshalTriggerSection(s *TriggerSnapshot) ([]byte, error) {
	w := NewWriter(true)
	w.WriteRec([]byte{s.Flag})
	w.PutI32(int32(len(s.Recs)))
	for i := range s.Recs {
		b := s.Recs[i].encode()
		w.WriteRec(b[:])
	}
	return w.Bytes(), nil
}
