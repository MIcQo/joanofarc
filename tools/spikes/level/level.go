// Package level validates the .PLN (terrain sectors) and .pfd (path-finding
// data) grammars documented in src/docs/04-file-formats.md §7.
package level

import (
	"encoding/binary"
	"fmt"
	"sort"
)

func i32(b []byte, p int) (int, error) {
	if p < 0 || p+4 > len(b) {
		return 0, fmt.Errorf("eof at %d", p)
	}
	return int(int32(binary.LittleEndian.Uint32(b[p:]))), nil
}

// VertexStride maps the sector mesh vertex-format code to bytes per vertex
// (engine table at 0x5CDAE0).
var VertexStride = map[int]int{1: 36, 2: 60, 3: 28, 4: 24, 5: 72, 6: 20, 7: 72, 8: 40}

// Chunk tags (little-endian FourCC).
const (
	tagPMAT = 0x54414D50
	tagPVTX = 0x58545650
	tagPTRI = 0x49525450
	tagPSTP = 0x50545350
	tagPEX1 = 0x31584550
	tagPEX2 = 0x32584550
	tagPEND = 0x444E4550
)

// Sector summarises one terrain sector mesh.
type Sector struct {
	Name              string
	Index             int
	Format            int
	Verts, Tris, Mats int
	BadTriIndex       int // triangle index >= Verts
	VtxOff, Stride    int // byte offset of the first vertex in the file, vertex stride
}

// PLN header: i32 flag(1); i32 format(3); i32 nEntries; i32 nLoad; then
// (nEntries+1) entries {char name[34]; i16 sectorIndex; u32 offset}; last = sentinel (EOF).
// Sector payload: i32 1; char name[33]; i32 vertexFormat; i32 nMatrices; f32[16]×nMatrices;
// 'PMAT' i32 n; n×{u8[0x54]; 4×{i32 layerFlag; if ≠0: char tex[33]}};
// 'PVTX' i32 ?; i32 nVert; nVert×stride; 'PTRI' i32 ?; i32 nTri; nTri×3×u16; nTri×u16;
// 'PSTP' i32 flag; if flag: i32; nMat×i16; i32 m; m×u16; i32;  'PEX1' i32; 'PEX2' i32; 'PEND'.
func ParsePLN(b []byte) ([]Sector, error) {
	if v, _ := i32(b, 4); v != 3 {
		return nil, fmt.Errorf("format %d, expected 3", v)
	}
	n, err := i32(b, 8)
	if err != nil || n <= 0 || 16+40*(n+1) > len(b) {
		return nil, fmt.Errorf("bad entry count %d", n)
	}
	type ent struct {
		idx, off int
		name     string
	}
	es := make([]ent, n+1)
	for i := range es {
		o := 16 + 40*i
		raw := b[o : o+34]
		nm := raw
		for j, c := range raw {
			if c == 0 {
				nm = raw[:j]
				break
			}
		}
		es[i] = ent{int(int16(binary.LittleEndian.Uint16(b[o+34:]))), int(binary.LittleEndian.Uint32(b[o+36:])), string(nm)}
	}
	if es[n].off != len(b) {
		return nil, fmt.Errorf("sentinel %d != size %d", es[n].off, len(b))
	}
	ends := make([]int, 0, n+1)
	for _, e := range es {
		ends = append(ends, e.off)
	}
	sort.Ints(ends)
	next := func(off int) int {
		i := sort.SearchInts(ends, off+1)
		if i < len(ends) {
			return ends[i]
		}
		return len(b)
	}
	var out []Sector
	for _, e := range es[:n] {
		if e.idx < 1 {
			continue
		}
		s, end, err := parseSector(b, e.off)
		if err != nil {
			return nil, fmt.Errorf("sector %s: %w", e.name, err)
		}
		if end != next(e.off) {
			return nil, fmt.Errorf("sector %s: ends at %d, next entry at %d", e.name, end, next(e.off))
		}
		s.Index = e.idx
		out = append(out, s)
	}
	return out, nil
}

func parseSector(b []byte, p int) (Sector, int, error) {
	var s Sector
	get := func() (int, error) { v, err := i32(b, p); p += 4; return v, err }
	expect := func(tag int, name string) error {
		v, err := get()
		if err != nil {
			return err
		}
		if v != tag {
			return fmt.Errorf("expected %s at %d", name, p-4)
		}
		return nil
	}
	if v, err := get(); err != nil || v != 1 {
		return s, p, fmt.Errorf("lead value %d", v)
	}
	if p+33 > len(b) {
		return s, p, fmt.Errorf("eof in name")
	}
	nm := b[p : p+33]
	for j, c := range nm {
		if c == 0 {
			nm = nm[:j]
			break
		}
	}
	s.Name = string(nm)
	p += 33
	var err error
	if s.Format, err = get(); err != nil {
		return s, p, err
	}
	stride, ok := VertexStride[s.Format]
	if !ok {
		return s, p, fmt.Errorf("unknown vertex format %d", s.Format)
	}
	nm2, err := get()
	if err != nil {
		return s, p, err
	}
	p += 64 * nm2
	if err := expect(tagPMAT, "PMAT"); err != nil {
		return s, p, err
	}
	if s.Mats, err = get(); err != nil {
		return s, p, err
	}
	for m := 0; m < s.Mats; m++ {
		p += 0x54
		for l := 0; l < 4; l++ {
			f, err := get()
			if err != nil {
				return s, p, err
			}
			if f != 0 {
				p += 33
			}
		}
	}
	if err := expect(tagPVTX, "PVTX"); err != nil {
		return s, p, err
	}
	p += 4
	if s.Verts, err = get(); err != nil {
		return s, p, err
	}
	s.VtxOff, s.Stride = p, stride
	p += s.Verts * stride
	if err := expect(tagPTRI, "PTRI"); err != nil {
		return s, p, err
	}
	p += 4
	if s.Tris, err = get(); err != nil {
		return s, p, err
	}
	if p+8*s.Tris > len(b) {
		return s, p, fmt.Errorf("eof in triangles")
	}
	for i := 0; i < 3*s.Tris; i++ {
		if int(binary.LittleEndian.Uint16(b[p+2*i:])) >= s.Verts {
			s.BadTriIndex++
		}
	}
	p += 8 * s.Tris
	if err := expect(tagPSTP, "PSTP"); err != nil {
		return s, p, err
	}
	flag, err := get()
	if err != nil {
		return s, p, err
	}
	if flag != 0 { // never exercised by shipped data ([H] grammar)
		p += 4 + 2*s.Mats
		m, err := get()
		if err != nil {
			return s, p, err
		}
		p += 2*m + 4
	}
	if err := expect(tagPEX1, "PEX1"); err != nil {
		return s, p, err
	}
	p += 4
	if err := expect(tagPEX2, "PEX2"); err != nil {
		return s, p, err
	}
	p += 4
	if err := expect(tagPEND, "PEND"); err != nil {
		return s, p, err
	}
	return s, p, nil
}

// PFD (path-finding data, record-mode strings, raw longs):
// i32 nModels; nModels×{u16 len; char path[len]};
// i32 nPoints; nPoints×f32[3];
// i32 nPolys; nPolys×{i32[8]; i32 n; i32[n]};
// i32 nEdges; nEdges×i32[4];
// i32 hasGrid; if ≠0: i32 x0, y0, W1, H1, cellW, cellH; i32[W1×H1];
//
//	i32 nSub; nSub×{i32 a, b, ×4; i32[(a+1)×(b+1)]}   ([H]: nSub is 0 in all shipped files)
type PFD struct {
	Models, Points, Polys, Edges int
	GridW, GridH, CellW, CellH   int
	Sub                          int
}

func ParsePFD(b []byte) (*PFD, error) {
	f := &PFD{}
	p := 0
	get := func() (int, error) { v, err := i32(b, p); p += 4; return v, err }
	var err error
	if f.Models, err = get(); err != nil {
		return nil, err
	}
	for i := 0; i < f.Models; i++ {
		if p+2 > len(b) {
			return nil, fmt.Errorf("eof in model path")
		}
		p += 2 + int(binary.LittleEndian.Uint16(b[p:]))
	}
	if f.Points, err = get(); err != nil {
		return nil, err
	}
	p += 12 * f.Points
	if f.Polys, err = get(); err != nil {
		return nil, err
	}
	for i := 0; i < f.Polys; i++ {
		p += 32
		n, err := get()
		if err != nil {
			return nil, err
		}
		if n < 0 || n > 1024 {
			return nil, fmt.Errorf("poly %d: %d neighbours", i, n)
		}
		p += 4 * n
	}
	if f.Edges, err = get(); err != nil {
		return nil, err
	}
	p += 16 * f.Edges
	has, err := get()
	if err != nil {
		return nil, err
	}
	if has != 0 {
		vals := make([]int, 6)
		for i := range vals {
			if vals[i], err = get(); err != nil {
				return nil, err
			}
		}
		f.GridW, f.GridH, f.CellW, f.CellH = vals[2], vals[3], vals[4], vals[5]
		p += 4 * f.GridW * f.GridH
		if f.Sub, err = get(); err != nil {
			return nil, err
		}
		for i := 0; i < f.Sub; i++ {
			a, _ := get()
			c, _ := get()
			p += 16 + 4*(a+1)*(c+1)
		}
	}
	if p != len(b) {
		return f, fmt.Errorf("ended at %d of %d", p, len(b))
	}
	return f, nil
}

// GRI (terrain grid; the real terrain source, .PLN is an optional cache):
// i32 W; i32 H; i32 (=4); i32 nSectors; char sectorName[32]×nSectors;
// i32 nTex; nTex×{char texture[32]; char texture2[32]};
// 16 × RLE stream, each decoding to exactly (W+1)×(H+1) bytes (one 8-bit plane per grid vertex).
// RLE (0x59DC10): byte b != 0xFF → literal; 0xFF n → n == 0 ends the stream, else next byte v repeated n times.
type GRI struct {
	W, H, Sectors int
	Textures      [][2]string
	Planes        [][]byte
}

func cstr(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

// DecodeRLE decodes one stream starting at p and returns the data and the next offset.
func DecodeRLE(b []byte, p int) ([]byte, int, error) {
	var out []byte
	for {
		if p >= len(b) {
			return nil, p, fmt.Errorf("eof in RLE stream")
		}
		c := b[p]
		p++
		if c != 0xFF {
			out = append(out, c)
			continue
		}
		if p >= len(b) {
			return nil, p, fmt.Errorf("eof after escape")
		}
		n := int(b[p])
		p++
		if n == 0 {
			return out, p, nil
		}
		if p >= len(b) {
			return nil, p, fmt.Errorf("eof in run")
		}
		v := b[p]
		p++
		for k := 0; k < n; k++ {
			out = append(out, v)
		}
	}
}

func ParseGRI(b []byte) (*GRI, error) {
	g := &GRI{}
	var err error
	vals := make([]int, 4)
	for k := range vals {
		if vals[k], err = i32(b, 4*k); err != nil {
			return nil, err
		}
	}
	g.W, g.H, g.Sectors = vals[0], vals[1], vals[3]
	p := 16 + 32*g.Sectors
	nT, err := i32(b, p)
	if err != nil || nT < 0 || nT > 32 {
		return nil, fmt.Errorf("bad texture count %d", nT)
	}
	p += 4
	if p+64*nT > len(b) {
		return nil, fmt.Errorf("eof in texture table")
	}
	for k := 0; k < nT; k++ {
		g.Textures = append(g.Textures, [2]string{cstr(b[p : p+32]), cstr(b[p+32 : p+64])})
		p += 64
	}
	want := (g.W + 1) * (g.H + 1)
	for s := 0; s < 16; s++ {
		plane, np, err := DecodeRLE(b, p)
		if err != nil {
			return nil, fmt.Errorf("plane %d: %w", s, err)
		}
		if len(plane) != want {
			return nil, fmt.Errorf("plane %d decodes to %d bytes, want %d", s, len(plane), want)
		}
		g.Planes = append(g.Planes, plane)
		p = np
	}
	if p != len(b) {
		return g, fmt.Errorf("ended at %d of %d", p, len(b))
	}
	return g, nil
}

// Phase 4B plane semantics [C]/[S] (S07 §2): planes are stored column-major,
// index = x*(H+1) + y. Height = int16(p8<<8 | p7) world units (verified exactly against .PLN).
func (g *GRI) Index(x, y int) int { return x*(g.H+1) + y }
func (g *GRI) Height(x, y int) int {
	i := g.Index(x, y)
	return int(int16(uint16(g.Planes[8][i])<<8 | uint16(g.Planes[7][i])))
}
