package savecompat

import "fmt"

const (
	UnitRecordSize       = 0x432
	UnitOffSub33Ptr      = 0x033
	UnitOffEquipmentPtr  = 0x1C1
	UnitOffExtra2A1Ptr   = 0x2A1
	UnitOffTail335Ptr    = 0x335
	EquipmentRecordSize  = 0x1E
	EquippedItemRecSize  = 0x12
	ContainerItemRecSize = 0x18
)

// ContainerDim holds the fixed (rows, cellSize, cols) constructor literals
// passed to 0x457290 in pointer order +0x12, +0x16, +0x1A (S12 §3.5).
type ContainerDim struct {
	Rows     int
	CellSize int
	Cols     int
}

// ContainerDims are the three hero equipment container dimensions (Q3.10).
var ContainerDims = [3]ContainerDim{
	{Rows: 1, CellSize: 4, Cols: 1},
	{Rows: 1, CellSize: 6, Cols: 8},
	{Rows: 1, CellSize: 6, Cols: 4},
}

var (
	equippedPtrOffsets  = [4]int{0x02, 0x06, 0x0A, 0x0E}
	containerPtrOffsets = [3]int{0x12, 0x16, 0x1A}
)

// CountedBlockSnapshot holds rec(head) + u32 count + count * rec(elem).
type CountedBlockSnapshot struct {
	Head  []byte
	Items [][]byte
}

// ContainerSlotSnapshot is one 1-based item slot inside a hero Container.
type ContainerSlotSnapshot struct {
	Live bool
	Raw  [ContainerItemRecSize]byte
}

// ContainerSnapshot mirrors one hero equipment grid container (0x47EDE0).
type ContainerSnapshot struct {
	Dim      ContainerDim
	Cells    [][]byte // Rows*Cols records of CellSize bytes
	Slots    []ContainerSlotSnapshot
	FreeList []FreeEntry
}

// EquipmentSnapshot mirrors a hero's equipment sub-record (0x47E850).
type EquipmentSnapshot struct {
	Raw        [EquipmentRecordSize]byte
	Equipped   [4]*[EquippedItemRecSize]byte
	Containers [3]*ContainerSnapshot
}

// UnitSnapshot mirrors one live unit written by 0x47DBE0 in .SAV section 13.
type UnitSnapshot struct {
	Raw        [UnitRecordSize]byte
	Sub33      *[0x58]byte // present when Raw[+0x33] != 0
	Sub3B      [0x3B]byte  // 0x47E5C0
	SubPtr4    [4]byte     // 0x47E640 pointer record
	SubPtr4Arr [][8]byte   // present when SubPtr4 != 0
	Equipment  *EquipmentSnapshot
	Extra2A1   *CountedBlockSnapshot // present when Raw[+0x2A1] != 0 (0x21 head/elem)
	KLongs     []uint32              // 2*K raw longs from unit type table +0x1AD
	Tail24     [2]CountedBlockSnapshot
	Tail335    *uint16 // present when Raw[+0x335] != 0
}

// UnitSlotSnapshot is one 1-based slot in section 13 (unit_array).
type UnitSlotSnapshot struct {
	Live bool
	Unit UnitSnapshot
}

// UnitArraySnapshot mirrors .SAV section 13 (unit_array, writer 0x47D7A0).
type UnitArraySnapshot struct {
	Header   [9]uint16 // put_short(+0x2E); 4 * put_short(+0x30..); 4 * put_short(+0x38..)
	Slots    []UnitSlotSnapshot
	FreeList []FreeEntry
}

func readCountedBlock(r *Reader, headSize, elemSize int) (CountedBlockSnapshot, error) {
	head, err := r.ReadRec(headSize)
	if err != nil {
		return CountedBlockSnapshot{}, err
	}
	n, err := r.ReadI32()
	if err != nil {
		return CountedBlockSnapshot{}, err
	}
	if n < 0 || n > 100000 {
		return CountedBlockSnapshot{}, fmt.Errorf("bad counted block size %d", n)
	}
	items := make([][]byte, n)
	for i := 0; i < int(n); i++ {
		rec, err := r.ReadRec(elemSize)
		if err != nil {
			return CountedBlockSnapshot{}, fmt.Errorf("item %d: %w", i, err)
		}
		items[i] = rec
	}
	return CountedBlockSnapshot{Head: head, Items: items}, nil
}

func writeCountedBlock(w *Writer, blk CountedBlockSnapshot, headSize, elemSize int) error {
	if len(blk.Head) != headSize {
		return fmt.Errorf("counted block head len %d != %d", len(blk.Head), headSize)
	}
	w.WriteRec(blk.Head)
	w.PutI32(int32(len(blk.Items)))
	for i, it := range blk.Items {
		if len(it) != elemSize {
			return fmt.Errorf("counted block item %d len %d != %d", i, len(it), elemSize)
		}
		w.WriteRec(it)
	}
	return nil
}

func readContainer(r *Reader, dim ContainerDim) (*ContainerSnapshot, error) {
	nCells := dim.Rows * dim.Cols
	cells := make([][]byte, nCells)
	for i := 0; i < nCells; i++ {
		c, err := r.ReadRec(dim.CellSize)
		if err != nil {
			return nil, fmt.Errorf("cell %d: %w", i, err)
		}
		cells[i] = c
	}
	nSlots, err := r.ReadI32()
	if err != nil {
		return nil, err
	}
	if nSlots < 0 || nSlots > 100000 {
		return nil, fmt.Errorf("bad container slot count %d", nSlots)
	}
	slots := make([]ContainerSlotSnapshot, nSlots)
	for i := 0; i < int(nSlots); i++ {
		flag, err := r.ReadU16()
		if err != nil {
			return nil, err
		}
		switch flag {
		case 0:
		case 1:
			rec, err := r.ReadRec(ContainerItemRecSize)
			if err != nil {
				return nil, fmt.Errorf("container item %d: %w", i+1, err)
			}
			var arr [ContainerItemRecSize]byte
			copy(arr[:], rec)
			slots[i] = ContainerSlotSnapshot{Live: true, Raw: arr}
		default:
			return nil, fmt.Errorf("container slot %d unexpected flag %d", i+1, flag)
		}
	}
	fl, err := r.ReadFreeList()
	if err != nil {
		return nil, err
	}
	return &ContainerSnapshot{
		Dim:      dim,
		Cells:    cells,
		Slots:    slots,
		FreeList: fl,
	}, nil
}

func writeContainer(w *Writer, cs *ContainerSnapshot, dim ContainerDim) error {
	nCells := dim.Rows * dim.Cols
	if len(cs.Cells) != nCells {
		return fmt.Errorf("container cell count %d != %d", len(cs.Cells), nCells)
	}
	for i, cell := range cs.Cells {
		if len(cell) != dim.CellSize {
			return fmt.Errorf("container cell %d len %d != %d", i, len(cell), dim.CellSize)
		}
		w.WriteRec(cell)
	}
	w.PutI32(int32(len(cs.Slots)))
	for _, slot := range cs.Slots {
		if !slot.Live {
			w.PutU16(0)
			continue
		}
		w.PutU16(1)
		w.WriteRec(slot.Raw[:])
	}
	w.WriteFreeList(cs.FreeList)
	return nil
}

func readEquipment(r *Reader) (*EquipmentSnapshot, error) {
	rawEq, err := r.ReadRec(EquipmentRecordSize)
	if err != nil {
		return nil, err
	}
	eq := &EquipmentSnapshot{}
	copy(eq.Raw[:], rawEq)

	for i, off := range equippedPtrOffsets {
		if le32(eq.Raw[:], off) != 0 {
			rec, err := r.ReadRec(EquippedItemRecSize)
			if err != nil {
				return nil, fmt.Errorf("equipped slot %d: %w", i, err)
			}
			var arr [EquippedItemRecSize]byte
			copy(arr[:], rec)
			eq.Equipped[i] = &arr
		}
	}
	for i, off := range containerPtrOffsets {
		if le32(eq.Raw[:], off) != 0 {
			cont, err := readContainer(r, ContainerDims[i])
			if err != nil {
				return nil, fmt.Errorf("container %d: %w", i, err)
			}
			eq.Containers[i] = cont
		}
	}
	return eq, nil
}

func writeEquipment(w *Writer, eq *EquipmentSnapshot) error {
	w.WriteRec(eq.Raw[:])
	for i, off := range equippedPtrOffsets {
		if le32(eq.Raw[:], off) != 0 {
			var arr [EquippedItemRecSize]byte
			if eq.Equipped[i] != nil {
				arr = *eq.Equipped[i]
			}
			w.WriteRec(arr[:])
		}
	}
	for i, off := range containerPtrOffsets {
		if le32(eq.Raw[:], off) != 0 {
			c := eq.Containers[i]
			if c == nil {
				return fmt.Errorf("equipment container %d pointer non-zero but snapshot is nil", i)
			}
			if err := writeContainer(w, c, ContainerDims[i]); err != nil {
				return fmt.Errorf("container %d: %w", i, err)
			}
		}
	}
	return nil
}

// ParseUnitSection decodes .SAV section 13 into a UnitArraySnapshot.
// kLookup returns K (the per-unit-type count of long pairs at +0x1AD); when
// nil, K defaults to 0 without scan-ahead heuristics (S12 §3.5).
func ParseUnitSection(raw []byte, kLookup func(unitRec []byte) int) (*UnitArraySnapshot, error) {
	r := NewReader(raw, true)
	snap := &UnitArraySnapshot{}
	for i := 0; i < 9; i++ {
		v, err := r.ReadU16()
		if err != nil {
			return nil, fmt.Errorf("header[%d]: %w", i, err)
		}
		snap.Header[i] = v
	}
	nSlots, err := r.ReadI32()
	if err != nil {
		return nil, err
	}
	if nSlots < 0 || nSlots > 100000 {
		return nil, fmt.Errorf("invalid unit slot count %d", nSlots)
	}
	snap.Slots = make([]UnitSlotSnapshot, nSlots)

	for i := 0; i < int(nSlots); i++ {
		flag, err := r.ReadU16()
		if err != nil {
			return nil, fmt.Errorf("unit slot %d flag: %w", i+1, err)
		}
		switch flag {
		case 0:
			continue
		case 1:
			u, err := readUnit(r, kLookup)
			if err != nil {
				return nil, fmt.Errorf("unit recno %d: %w", i+1, err)
			}
			snap.Slots[i] = UnitSlotSnapshot{Live: true, Unit: u}
		default:
			return nil, fmt.Errorf("unit recno %d: unexpected slot flag %d", i+1, flag)
		}
	}

	fl, err := r.ReadFreeList()
	if err != nil {
		return nil, err
	}
	snap.FreeList = fl
	if r.Remaining() != 0 {
		return nil, fmt.Errorf("section 13 consumed %d of %d bytes", r.Offset(), len(raw))
	}
	return snap, nil
}

func readUnit(r *Reader, kLookup func(unitRec []byte) int) (UnitSnapshot, error) {
	var u UnitSnapshot
	rec, err := r.ReadRec(UnitRecordSize)
	if err != nil {
		return u, err
	}
	copy(u.Raw[:], rec)

	if le32(u.Raw[:], UnitOffSub33Ptr) != 0 {
		sub, err := r.ReadRec(0x58)
		if err != nil {
			return u, fmt.Errorf("sub33: %w", err)
		}
		var arr [0x58]byte
		copy(arr[:], sub)
		u.Sub33 = &arr
	}

	sub3B, err := r.ReadRec(0x3B)
	if err != nil {
		return u, fmt.Errorf("sub3B: %w", err)
	}
	copy(u.Sub3B[:], sub3B)

	p4, err := r.ReadRec(4)
	if err != nil {
		return u, fmt.Errorf("subPtr4: %w", err)
	}
	copy(u.SubPtr4[:], p4)
	if le32(u.SubPtr4[:], 0) != 0 {
		n, err := r.ReadI32()
		if err != nil {
			return u, fmt.Errorf("subPtr4 count: %w", err)
		}
		if n < 0 || n > 100000 {
			return u, fmt.Errorf("bad subPtr4 count %d", n)
		}
		u.SubPtr4Arr = make([][8]byte, n)
		for k := 0; k < int(n); k++ {
			e, err := r.ReadRec(8)
			if err != nil {
				return u, fmt.Errorf("subPtr4[%d]: %w", k, err)
			}
			copy(u.SubPtr4Arr[k][:], e)
		}
	}

	if le32(u.Raw[:], UnitOffEquipmentPtr) != 0 {
		eq, err := readEquipment(r)
		if err != nil {
			return u, fmt.Errorf("equipment: %w", err)
		}
		u.Equipment = eq
	}

	if le32(u.Raw[:], UnitOffExtra2A1Ptr) != 0 {
		blk, err := readCountedBlock(r, 0x21, 0x21)
		if err != nil {
			return u, fmt.Errorf("extra2A1: %w", err)
		}
		u.Extra2A1 = &blk
	}

	k := 0
	if kLookup != nil {
		k = kLookup(u.Raw[:])
	}
	if k < 0 {
		return u, fmt.Errorf("negative KLongs %d", k)
	}
	if k > 0 {
		u.KLongs = make([]uint32, 2*k)
		for j := 0; j < 2*k; j++ {
			v, err := r.ReadU32()
			if err != nil {
				return u, fmt.Errorf("kLongs[%d]: %w", j, err)
			}
			u.KLongs[j] = v
		}
	}

	for ti := 0; ti < 2; ti++ {
		blk, err := readCountedBlock(r, 0x24, 0x24)
		if err != nil {
			return u, fmt.Errorf("tail24[%d]: %w", ti, err)
		}
		u.Tail24[ti] = blk
	}

	if le32(u.Raw[:], UnitOffTail335Ptr) != 0 {
		tv, err := r.ReadU16()
		if err != nil {
			return u, fmt.Errorf("tail335: %w", err)
		}
		u.Tail335 = &tv
	}

	return u, nil
}

// MarshalUnitSection encodes snap into exact .SAV section 13 bytes.
func MarshalUnitSection(snap *UnitArraySnapshot) ([]byte, error) {
	w := NewWriter(true)
	for i := 0; i < 9; i++ {
		w.PutU16(snap.Header[i])
	}
	w.PutI32(int32(len(snap.Slots)))

	for i, slot := range snap.Slots {
		if !slot.Live {
			w.PutU16(0)
			continue
		}
		w.PutU16(1)
		if err := writeUnit(w, &slot.Unit); err != nil {
			return nil, fmt.Errorf("unit recno %d: %w", i+1, err)
		}
	}
	w.WriteFreeList(snap.FreeList)
	return w.Bytes(), nil
}

func writeUnit(w *Writer, u *UnitSnapshot) error {
	w.WriteRec(u.Raw[:])

	if le32(u.Raw[:], UnitOffSub33Ptr) != 0 {
		var sub [0x58]byte
		if u.Sub33 != nil {
			sub = *u.Sub33
		}
		w.WriteRec(sub[:])
	}

	w.WriteRec(u.Sub3B[:])

	w.WriteRec(u.SubPtr4[:])
	if le32(u.SubPtr4[:], 0) != 0 {
		w.PutI32(int32(len(u.SubPtr4Arr)))
		for k := range u.SubPtr4Arr {
			w.WriteRec(u.SubPtr4Arr[k][:])
		}
	}

	if le32(u.Raw[:], UnitOffEquipmentPtr) != 0 {
		if u.Equipment == nil {
			return fmt.Errorf("equipment pointer non-zero but Equipment is nil")
		}
		if err := writeEquipment(w, u.Equipment); err != nil {
			return err
		}
	}

	if le32(u.Raw[:], UnitOffExtra2A1Ptr) != 0 {
		if u.Extra2A1 == nil {
			return fmt.Errorf("extra2A1 pointer non-zero but Extra2A1 is nil")
		}
		if err := writeCountedBlock(w, *u.Extra2A1, 0x21, 0x21); err != nil {
			return err
		}
	}

	for _, v := range u.KLongs {
		w.PutU32(v)
	}

	for ti := 0; ti < 2; ti++ {
		blk := u.Tail24[ti]
		if len(blk.Head) == 0 {
			blk.Head = make([]byte, 0x24)
		}
		if err := writeCountedBlock(w, blk, 0x24, 0x24); err != nil {
			return fmt.Errorf("tail24[%d]: %w", ti, err)
		}
	}

	if le32(u.Raw[:], UnitOffTail335Ptr) != 0 {
		var tv uint16
		if u.Tail335 != nil {
			tv = *u.Tail335
		}
		w.PutU16(tv)
	}
	return nil
}
