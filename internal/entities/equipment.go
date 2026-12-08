package entities

import "encoding/binary"

// EquipmentRecordSize is the size of the hero equipment header record (0x47E850).
const (
	EquipmentRecordSize  = 0x1E
	EquippedItemRecSize  = 0x12
	ContainerItemRecSize = 0x18
)

// ContainerDim holds the fixed (rows, cellSize, cols) constructor literals
// passed to 0x457290 (Q3.10 resolved, S12 §3.5).
type ContainerDim struct {
	Rows     int
	CellSize int
	Cols     int
}

// CellCount returns Rows * Cols.
func (d ContainerDim) CellCount() int {
	return d.Rows * d.Cols
}

// ContainerDims are the fixed dimensions of the three hero equipment containers
// in pointer order (+0x12, +0x16, +0x1A of the 0x1E equipment record; S12 §3.5).
var ContainerDims = [3]ContainerDim{
	{Rows: 1, CellSize: 4, Cols: 1},
	{Rows: 1, CellSize: 6, Cols: 8},
	{Rows: 1, CellSize: 6, Cols: 4},
}

// Equipment pointer offsets inside the 0x1E equipment header record (S12 §3.5).
var (
	EquippedSlotPtrOffsets = [4]int{0x02, 0x06, 0x0A, 0x0E}
	ContainerPtrOffsets    = [3]int{0x12, 0x16, 0x1A}
)

// Container models one hero inventory/equipment grid container (0x47EDE0):
// Rows*Cols grid cells of CellSize bytes plus a SlotArray of 0x18-byte items
// with a LIFO free list.
type Container struct {
	Dim   ContainerDim
	Cells [][]byte
	Items *SlotArray[[ContainerItemRecSize]byte]
}

// NewContainer allocates a zeroed Container with fixed constructor dimensions d.
func NewContainer(d ContainerDim) *Container {
	cells := make([][]byte, d.CellCount())
	for i := range cells {
		cells[i] = make([]byte, d.CellSize)
	}
	return &Container{
		Dim:   d,
		Cells: cells,
		Items: NewSlotArray[[ContainerItemRecSize]byte](0),
	}
}

// Equipment represents a hero's equipment record (0x47E850): the 0x1E header,
// up to 4 equipped item records (0x12 bytes each), and up to 3 grid containers
// with fixed dimensions (1,4,1), (1,6,8), (1,6,4).
type Equipment struct {
	Raw        [EquipmentRecordSize]byte
	Equipped   [4]*[EquippedItemRecSize]byte
	Containers [3]*Container
}

// NewHeroEquipment initializes a fresh hero Equipment with all three standard
// containers allocated and their presence flags set.
func NewHeroEquipment() *Equipment {
	eq := &Equipment{}
	for i, dim := range ContainerDims {
		eq.Containers[i] = NewContainer(dim)
		binary.LittleEndian.PutUint32(eq.Raw[ContainerPtrOffsets[i]:], 1)
	}
	return eq
}

// SyncPointers ensures non-zero pointer-as-flag fields in Raw whenever an
// Equipped slot or Container is non-nil (without overwriting retail pointers).
func (e *Equipment) SyncPointers() {
	for i, off := range EquippedSlotPtrOffsets {
		if e.Equipped[i] != nil && binary.LittleEndian.Uint32(e.Raw[off:]) == 0 {
			binary.LittleEndian.PutUint32(e.Raw[off:], 1)
		}
	}
	for i, off := range ContainerPtrOffsets {
		if e.Containers[i] != nil && binary.LittleEndian.Uint32(e.Raw[off:]) == 0 {
			binary.LittleEndian.PutUint32(e.Raw[off:], 1)
		}
	}
}
