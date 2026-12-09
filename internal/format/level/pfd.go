package level

import (
	"encoding/binary"
	"fmt"
)

// PFD is a decoded path-finding file (.pfd; doc 04 §7, S07 §3.1). It holds
// the stage's navigation polygons, the portal edges between them and the
// terrain height grid. All coordinates are integers in stage-local units.
type PFD struct {
	// Models lists the obstacle model paths in file order. Raw keeps the exact
	// stored bytes (the paths are NUL-padded), so files round-trip byte-exactly.
	Models []PFDModel
	// Points are the shared polygon vertices (x, y, z). Polygons index them 1-based.
	Points [][3]int32
	Polys  []PFDPoly
	Edges  []PFDEdge
	// Grid is the terrain height lookup grid; nil when the file has none.
	Grid *PFDGrid
	// GridFlag is the stored "has grid" value (1 in every shipped file).
	GridFlag int32
	// Tiles are optional refinement grids (none in the shipped data).
	Tiles []PFDGrid
}

// PFDModel is one obstacle model path.
type PFDModel struct {
	Raw []byte
}

// Path returns the model path up to the first NUL byte.
func (m PFDModel) Path() string { return cstr(m.Raw) }

// PFDPoly is one navigation polygon (loader 0x670980).
type PFDPoly struct {
	// Flag is 1 for polygons that lie on a model surface (wall walks, bridges):
	// their ground height comes from the polygon plane. Flag 0 polygons follow
	// the terrain height grid.
	Flag int32
	// BBox is the integer bounding box (minX, minY, minZ, maxX, maxY, maxZ).
	BBox [6]int32
	// ModelRef is the 1-based index into Models (0 = none).
	ModelRef int32
	// Verts are 1-based indices into Points, wound counter-clockwise. Side k
	// (1-based) runs from Verts[k-1] to Verts[k mod n].
	Verts []int32
}

// PFDEdge links side SideA of polygon PolyA with side SideB of polygon PolyB
// (1-based ids and sides). Each portal is stored once; the loader links both
// directions (0x664130). SideB = 0 links only A → B.
type PFDEdge struct {
	PolyA, SideA, PolyB, SideB int32
}

// PFDGrid is a (W+1)×(H+1) grid of int32 values stored row-major
// (index y·(W+1)+x). In stage files the values are the terrain heights and equal
// the .gri height planes vertex for vertex.
type PFDGrid struct {
	X0, Y0       int32
	Cols, Rows   int32 // W+1, H+1
	CellW, CellH int32
	Values       []int32
}

// At returns the grid value at vertex (x, y).
func (g *PFDGrid) At(x, y int) int32 { return g.Values[y*int(g.Cols)+x] }

const pfdMaxCount = 1 << 24

type pfdReader struct {
	b []byte
	p int
}

func (r *pfdReader) i32() (int32, error) {
	if r.p+4 > len(r.b) {
		return 0, fmt.Errorf("pfd: eof at offset %d", r.p)
	}
	v := int32(binary.LittleEndian.Uint32(r.b[r.p:]))
	r.p += 4
	return v, nil
}

func (r *pfdReader) count(what string, elemSize int) (int, error) {
	n, err := r.i32()
	if err != nil {
		return 0, err
	}
	if n < 0 || n > pfdMaxCount || int64(n)*int64(elemSize) > int64(len(r.b)-r.p) {
		return 0, fmt.Errorf("pfd: bad %s count %d at offset %d", what, n, r.p-4)
	}
	return int(n), nil
}

func (r *pfdReader) grid() (PFDGrid, error) {
	var g PFDGrid
	var hdr [6]int32
	for i := range hdr {
		v, err := r.i32()
		if err != nil {
			return g, err
		}
		hdr[i] = v
	}
	g.X0, g.Y0, g.Cols, g.Rows, g.CellW, g.CellH = hdr[0], hdr[1], hdr[2], hdr[3], hdr[4], hdr[5]
	if g.Cols < 0 || g.Rows < 0 {
		return g, fmt.Errorf("pfd: bad grid size %dx%d", g.Cols, g.Rows)
	}
	n := int64(g.Cols) * int64(g.Rows)
	if n > int64(len(r.b)-r.p)/4 {
		return g, fmt.Errorf("pfd: grid %dx%d exceeds file", g.Cols, g.Rows)
	}
	g.Values = make([]int32, n)
	for i := range g.Values {
		g.Values[i] = int32(binary.LittleEndian.Uint32(r.b[r.p:]))
		r.p += 4
	}
	return g, nil
}

// ParsePFD decodes a .pfd file. The whole file must be consumed.
func ParsePFD(b []byte) (*PFD, error) {
	r := &pfdReader{b: b}
	f := &PFD{}
	n, err := r.count("model", 2)
	if err != nil {
		return nil, err
	}
	for i := range n {
		if r.p+2 > len(b) {
			return nil, fmt.Errorf("pfd: eof in model %d", i)
		}
		l := int(binary.LittleEndian.Uint16(b[r.p:]))
		if r.p+2+l > len(b) {
			return nil, fmt.Errorf("pfd: model %d path overruns file", i)
		}
		f.Models = append(f.Models, PFDModel{Raw: append([]byte(nil), b[r.p+2:r.p+2+l]...)})
		r.p += 2 + l
	}
	if n, err = r.count("point", 12); err != nil {
		return nil, err
	}
	f.Points = make([][3]int32, n)
	for i := range f.Points {
		for k := 0; k < 3; k++ {
			f.Points[i][k], _ = r.i32()
		}
	}
	if n, err = r.count("polygon", 36); err != nil {
		return nil, err
	}
	f.Polys = make([]PFDPoly, n)
	for i := range f.Polys {
		p := &f.Polys[i]
		var hdr [8]int32
		for k := range hdr {
			if hdr[k], err = r.i32(); err != nil {
				return nil, err
			}
		}
		p.Flag = hdr[0]
		copy(p.BBox[:], hdr[1:7])
		p.ModelRef = hdr[7]
		nv, err := r.count("polygon vertex", 4)
		if err != nil {
			return nil, fmt.Errorf("polygon %d: %w", i+1, err)
		}
		p.Verts = make([]int32, nv)
		for k := range p.Verts {
			p.Verts[k], _ = r.i32()
		}
	}
	if n, err = r.count("edge", 16); err != nil {
		return nil, err
	}
	f.Edges = make([]PFDEdge, n)
	for i := range f.Edges {
		e := &f.Edges[i]
		e.PolyA, _ = r.i32()
		e.SideA, _ = r.i32()
		e.PolyB, _ = r.i32()
		e.SideB, _ = r.i32()
	}
	has, err := r.i32()
	if err != nil {
		return nil, err
	}
	if has != 0 {
		g, err := r.grid()
		if err != nil {
			return nil, err
		}
		f.Grid = &g
		f.GridFlag = has
		nt, err := r.count("tile", 28)
		if err != nil {
			return nil, err
		}
		for i := range nt {
			t, err := r.grid()
			if err != nil {
				return nil, fmt.Errorf("tile %d: %w", i, err)
			}
			f.Tiles = append(f.Tiles, t)
		}
	}
	if r.p != len(b) {
		return f, fmt.Errorf("pfd: %d trailing bytes", len(b)-r.p)
	}
	return f, nil
}

// MarshalPFD encodes f in the .pfd layout. ParsePFD → MarshalPFD is byte-exact
// for every shipped file.
func MarshalPFD(f *PFD) ([]byte, error) {
	var out []byte
	put := func(v int32) { out = binary.LittleEndian.AppendUint32(out, uint32(v)) }
	putGrid := func(g *PFDGrid) error {
		if int64(len(g.Values)) != int64(g.Cols)*int64(g.Rows) {
			return fmt.Errorf("pfd: grid has %d values, want %d", len(g.Values), int64(g.Cols)*int64(g.Rows))
		}
		for _, v := range []int32{g.X0, g.Y0, g.Cols, g.Rows, g.CellW, g.CellH} {
			put(v)
		}
		for _, v := range g.Values {
			put(v)
		}
		return nil
	}
	put(int32(len(f.Models)))
	for _, m := range f.Models {
		if len(m.Raw) > 0xFFFF {
			return nil, fmt.Errorf("pfd: model path too long")
		}
		out = binary.LittleEndian.AppendUint16(out, uint16(len(m.Raw)))
		out = append(out, m.Raw...)
	}
	put(int32(len(f.Points)))
	for _, p := range f.Points {
		put(p[0])
		put(p[1])
		put(p[2])
	}
	put(int32(len(f.Polys)))
	for _, p := range f.Polys {
		put(p.Flag)
		for _, v := range p.BBox {
			put(v)
		}
		put(p.ModelRef)
		put(int32(len(p.Verts)))
		for _, v := range p.Verts {
			put(v)
		}
	}
	put(int32(len(f.Edges)))
	for _, e := range f.Edges {
		put(e.PolyA)
		put(e.SideA)
		put(e.PolyB)
		put(e.SideB)
	}
	if f.Grid == nil {
		if len(f.Tiles) != 0 {
			return nil, fmt.Errorf("pfd: tiles without a grid")
		}
		put(0)
		return out, nil
	}
	flag := f.GridFlag
	if flag == 0 {
		flag = 1
	}
	put(flag)
	if err := putGrid(f.Grid); err != nil {
		return nil, err
	}
	put(int32(len(f.Tiles)))
	for i := range f.Tiles {
		if err := putGrid(&f.Tiles[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}
