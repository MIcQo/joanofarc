package savecompat

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// WorldNodeSpec is one CreateNode block of a .wor file together with the
// header of the node's own .stg (docs/ghidra/i12-save-world.md §4 step 5).
type WorldNodeSpec struct {
	Name          string  // NodeName, e.g. S3L1_2
	X, Y          float32 // node centre in 32-unit steps
	Width, Length float32 // node size in 32-unit steps
	GridX, GridY  int     // .stg CreateGrid X, Y
	Sectors       int     // CreateSceneSector + CreateWater blocks of the .stg
}

// WorldSpec is what section 3 is derived from: the world name as the stage
// record holds it (`scenario3\S3L1w`), the .wor CreateGrid and the nodes in
// file order. The engine fills it from MAP\<dir>\<world>w.wor and the .stg
// headers; savecompat itself reads no files.
type WorldSpec struct {
	Name         string
	GridX, GridY int
	Nodes        []WorldNodeSpec
}

const (
	worldGridShift = 11 // maxX/maxY = CreateGrid << 11
	worldZMin      = -5000
	worldZMax      = 5000
	worldNodeCap   = 17 // retail node array capacity (0x547BF0 grows by 0x10 + k)
	worldNodeUnit  = 32
)

// ErrWorldSpec is returned for a world that cannot be written.
var ErrWorldSpec = errors.New("savecompat: invalid world description")

func putF32(b []byte, off int, v float32) { put32(b, off, math.Float32bits(v)) }

// SynthesizeWorldSection builds section 3 from a world description by the
// recipe of docs/ghidra/i12-save-world.md §4: one live slot, the retail-shaped
// element, the 4-float sub record and one 0xAC record per node. Fields the
// loader overwrites (pointers, stream state, counters) stay zero.
func SynthesizeWorldSection(sp WorldSpec) (*WorldArraySnapshot, error) {
	if len(sp.Nodes) == 0 || sp.Name == "" {
		return nil, fmt.Errorf("%w: world %q with %d nodes", ErrWorldSpec, sp.Name, len(sp.Nodes))
	}
	e := NewWorldElem(true, len(sp.Nodes))
	e[0], e[1] = 1, 1
	put16(e[:], 2, 1)
	put16(e[:], 4, 1)
	display := sp.Name
	if i := strings.LastIndexByte(display, '\\'); i >= 0 {
		display = display[:i+1] + strings.ToUpper(display[i+1:])
	} else {
		display = strings.ToUpper(display)
	}
	if err := putCStr(e[6:6+0x21], display); err != nil {
		return nil, err
	}
	if err := putCStr(e[0x27:0x27+0x21], sp.Name); err != nil {
		return nil, err
	}
	maxX, maxY := float32(int64(sp.GridX)<<worldGridShift), float32(int64(sp.GridY)<<worldGridShift)
	for i, v := range [6]float32{0, 0, worldZMin, maxX, maxY, worldZMax} {
		putF32(e[:], 0x48+4*i, v)
	}
	e[0x61] = 1 // scene loaded (the loader resets it and 0x49AE00 sets it again)
	e[0x60] = 1 // nodes already created: the loader must not re-parse the .wor
	put32(e[:], worldOffCapacity, worldNodeCap)
	if len(sp.Nodes) > worldNodeCap {
		put32(e[:], worldOffCapacity, uint32(len(sp.Nodes)))
	}

	var sub [WorldSubSize]byte
	for i, v := range [4]float32{worldZMin, maxX, maxY, worldZMax} {
		putF32(sub[:], 8+4*i, v)
	}
	slot := WorldSlot{Live: true, Elem: e, Sub: &sub}
	for _, n := range sp.Nodes {
		var r [WorldItemSize]byte
		cx, cy := n.X*worldNodeUnit, n.Y*worldNodeUnit
		w, l := n.Width*worldNodeUnit, n.Length*worldNodeUnit
		minX, minY := cx-w/2, cy-l/2
		for i, v := range [6]float32{minX, minY, worldZMin, cx + w/2, cy + l/2, worldZMax} {
			putF32(r[:], 8+4*i, v)
		}
		if err := putCStr(r[0x20:0x41], n.Name); err != nil {
			return nil, err
		}
		put32(r[:], 0x44, uint32(int32(minX)))
		put32(r[:], 0x48, uint32(int32(minY)))
		put16(r[:], 0x4C, uint16(n.GridX))
		put16(r[:], 0x4E, uint16(n.GridY))
		put32(r[:], 0x50, 4)
		put32(r[:], 0x68, uint32((n.Sectors/0x100+1)*0x100))
		slot.Items = append(slot.Items, r)
	}
	return &WorldArraySnapshot{Hdr0: 1, Hdr1: 1, Slots: []WorldSlot{slot}}, nil
}
