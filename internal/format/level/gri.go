// Package level parses static level geometry and visibility formats documented
// in docs/04-file-formats.md §4.2, §4.4, §7 and S07 §2:
//   - .gri: terrain grid (16 column-major RLE byte planes, height = int16(p8<<8|p7))
//   - .pln: optional precompiled terrain cache (validation oracle for .gri)
//   - .por: anti-portal occluder quads (radians)
//   - .stg: stage grid, 1024-unit scene sectors, and static prop placements
//   - .cm:  camera track keyframes (S03 §5)
//   - .pfd: navigation polygons, portals and the terrain height grid (S07 §3)
package level

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// GridCellSize is the universal terrain grid vertex spacing in world units (S07 §2).
const GridCellSize = 64.0

// GRI holds a decoded terrain grid (.gri; doc 04 §7, S07 §2).
// All 16 byte planes are stored column-major: index = x*(H+1) + y.
type GRI struct {
	W, H        int
	Sectors     int
	SectorNames []string
	Textures    [][2]string
	Planes      [16][]byte
}

// Index returns the column-major vertex index x*(H+1) + y.
func (g *GRI) Index(x, y int) int {
	return x*(g.H+1) + y
}

// Height returns the exact signed terrain height int16(p8<<8 | p7) in world
// units at grid vertex (x, y) (S07 §2).
func (g *GRI) Height(x, y int) int16 {
	i := g.Index(x, y)
	return int16(uint16(g.Planes[8][i])<<8 | uint16(g.Planes[7][i]))
}

// CellPresent reports whether the terrain cell with min corner (x, y) is solid
// (plane 0 != 0). Always false on the last row/column and at terrain holes.
func (g *GRI) CellPresent(x, y int) bool {
	if x < 0 || y < 0 || x >= g.W || y >= g.H {
		return false
	}
	return g.Planes[0][g.Index(x, y)] != 0
}

// VertexRGB returns the baked vertex colour RGB from planes 1, 2, 3.
func (g *GRI) VertexRGB(x, y int) [3]uint8 {
	i := g.Index(x, y)
	return [3]uint8{g.Planes[1][i], g.Planes[2][i], g.Planes[3][i]}
}

// BlendWeight returns the layer-2 blend weight from plane 4 (0..255).
func (g *GRI) BlendWeight(x, y int) uint8 {
	return g.Planes[4][g.Index(x, y)]
}

// SectorNum returns the scene-sector number from plane 9.
func (g *GRI) SectorNum(x, y int) uint8 {
	return g.Planes[9][g.Index(x, y)]
}

// BaseTex returns the base terrain texture index (plane 11).
func (g *GRI) BaseTex(x, y int) uint8 {
	return g.Planes[11][g.Index(x, y)]
}

// SecondTex returns the second terrain texture index (plane 13; 0 = none).
func (g *GRI) SecondTex(x, y int) uint8 {
	return g.Planes[13][g.Index(x, y)]
}

func readI32(b []byte, p int) (int, error) {
	if p < 0 || p+4 > len(b) {
		return 0, fmt.Errorf("eof at offset %d", p)
	}
	return int(int32(binary.LittleEndian.Uint32(b[p : p+4]))), nil
}

func cstr(b []byte) string {
	if idx := bytes.IndexByte(b, 0); idx >= 0 {
		return string(b[:idx])
	}
	return string(b)
}

// DecodeRLE decodes one .gri RLE stream (0x59DC10):
//   - byte c != 0xFF -> literal c
//   - 0xFF 0x00 -> end of stream
//   - 0xFF n v  -> repeat byte v n times
func DecodeRLE(b []byte, p, maxOut int) ([]byte, int, error) {
	out := make([]byte, 0, maxOut)
	for {
		if p >= len(b) {
			return nil, p, fmt.Errorf("eof in RLE stream")
		}
		c := b[p]
		p++
		if c != 0xFF {
			if len(out)+1 > maxOut {
				return nil, p, fmt.Errorf("RLE stream exceeds expected length %d", maxOut)
			}
			out = append(out, c)
			continue
		}
		if p >= len(b) {
			return nil, p, fmt.Errorf("eof after RLE escape")
		}
		n := int(b[p])
		p++
		if n == 0 {
			return out, p, nil
		}
		if p >= len(b) {
			return nil, p, fmt.Errorf("eof in RLE run value")
		}
		v := b[p]
		p++
		if len(out)+n > maxOut {
			return nil, p, fmt.Errorf("RLE run (%d) exceeds expected length %d", n, maxOut)
		}
		for k := 0; k < n; k++ {
			out = append(out, v)
		}
	}
}

// EncodeRLE encodes a byte plane into the .gri RLE format.
func EncodeRLE(plane []byte) []byte {
	var out bytes.Buffer
	for i := 0; i < len(plane); {
		v := plane[i]
		run := 1
		for i+run < len(plane) && plane[i+run] == v && run < 255 {
			run++
		}
		if v == 0xFF || run >= 4 {
			out.WriteByte(0xFF)
			out.WriteByte(byte(run))
			out.WriteByte(v)
		} else {
			for k := 0; k < run; k++ {
				out.WriteByte(v)
			}
		}
		i += run
	}
	out.WriteByte(0xFF)
	out.WriteByte(0x00)
	return out.Bytes()
}

// ParseGRI decodes a .gri terrain grid file (doc 04 §7, S07 §2).
func ParseGRI(b []byte) (*GRI, error) {
	if len(b) < 16 {
		return nil, fmt.Errorf("level/gri (doc 04 §7): short header (%d bytes)", len(b))
	}
	w, _ := readI32(b, 0)
	h, _ := readI32(b, 4)
	nSectors, _ := readI32(b, 12)
	if w <= 0 || h <= 0 || w > 1024 || h > 1024 {
		return nil, fmt.Errorf("level/gri: invalid grid dimensions %dx%d", w, h)
	}
	if nSectors < 0 || nSectors > 4096 {
		return nil, fmt.Errorf("level/gri: invalid sector count %d", nSectors)
	}
	p := 16
	if p+32*nSectors > len(b) {
		return nil, fmt.Errorf("level/gri: truncated sector names")
	}
	g := &GRI{
		W:           w,
		H:           h,
		Sectors:     nSectors,
		SectorNames: make([]string, nSectors),
	}
	for i := 0; i < nSectors; i++ {
		g.SectorNames[i] = cstr(b[p : p+32])
		p += 32
	}
	nTex, err := readI32(b, p)
	if err != nil || nTex < 0 || nTex > 64 {
		return nil, fmt.Errorf("level/gri: bad texture count %d", nTex)
	}
	p += 4
	if p+64*nTex > len(b) {
		return nil, fmt.Errorf("level/gri: truncated texture table")
	}
	g.Textures = make([][2]string, nTex)
	for i := 0; i < nTex; i++ {
		g.Textures[i] = [2]string{cstr(b[p : p+32]), cstr(b[p+32 : p+64])}
		p += 64
	}

	want := (w + 1) * (h + 1)
	for s := 0; s < 16; s++ {
		plane, np, err := DecodeRLE(b, p, want)
		if err != nil {
			return nil, fmt.Errorf("level/gri: plane %d: %w", s, err)
		}
		if len(plane) != want {
			return nil, fmt.Errorf("level/gri: plane %d decoded to %d bytes, want %d", s, len(plane), want)
		}
		g.Planes[s] = plane
		p = np
	}
	if p != len(b) {
		return nil, fmt.Errorf("level/gri: ended at %d of %d bytes", p, len(b))
	}
	return g, nil
}

// MarshalGRI encodes g into a valid .gri binary (for synthetic test fixtures).
func MarshalGRI(g *GRI) ([]byte, error) {
	want := (g.W + 1) * (g.H + 1)
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, int32(g.W))
	_ = binary.Write(&buf, binary.LittleEndian, int32(g.H))
	_ = binary.Write(&buf, binary.LittleEndian, int32(4))
	_ = binary.Write(&buf, binary.LittleEndian, int32(len(g.SectorNames)))
	for _, nm := range g.SectorNames {
		var tmp [32]byte
		copy(tmp[:], nm)
		buf.Write(tmp[:])
	}
	_ = binary.Write(&buf, binary.LittleEndian, int32(len(g.Textures)))
	for _, pair := range g.Textures {
		var t1, t2 [32]byte
		copy(t1[:], pair[0])
		copy(t2[:], pair[1])
		buf.Write(t1[:])
		buf.Write(t2[:])
	}
	for s := 0; s < 16; s++ {
		plane := g.Planes[s]
		if len(plane) == 0 {
			plane = make([]byte, want)
		}
		if len(plane) != want {
			return nil, fmt.Errorf("level/gri: plane %d len %d != %d", s, len(plane), want)
		}
		buf.Write(EncodeRLE(plane))
	}
	return buf.Bytes(), nil
}
