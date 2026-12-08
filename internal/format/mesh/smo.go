// Package mesh parses rigid (.SMO) meshes (M2) and skeletal meshes/animations
// (.AM1/.AM2/.AM3, M5) documented in docs/04-file-formats.md §6 and S05.
package mesh

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
)

// SMOVertex is one 32-byte rigid mesh vertex (doc 04 §6.1: normal, position, uv).
type SMOVertex struct {
	Normal   [3]float32
	Position [3]float32
	UV       [2]float32
}

// SMOObject is one sub-mesh inside a .SMO rigid mesh.
type SMOObject struct {
	NTri         int
	NVert        int
	Colors       [4][4]float32 // 4 RGBA material blocks
	Sphere       [4]float32    // bounding sphere center xyz, radius
	TextureIndex int32         // index into SMO.Textures (-1 = none)
	ExtraTex     [2]int32      // optional extra texture indices from trailer tag 1 (-1 = none)
	Strip        []uint16      // original D3DPT_TRIANGLESTRIP indices
	Triangles    []uint16      // non-degenerate triangle list indices (3 per tri)
	Vertices     []SMOVertex
}

// SMOTexture is one texture reference (or embedded image) in a .SMO file.
type SMOTexture struct {
	Name     string
	Embedded []byte // non-empty when embedded image size > 0
}

// SMO is a decoded v500 rigid mesh (doc 04 §6.1).
type SMO struct {
	Version  int32
	Sphere   [4]float32
	Objects  []SMOObject
	Textures []SMOTexture
	Tags     []int32
	Trailing int // unconsumed bytes (0 for all shipped files except grass03.SMO = 1)
}

type reader struct {
	b []byte
	p int
}

func (r *reader) need(n int) error {
	if n < 0 || r.p+n > len(r.b) {
		return fmt.Errorf("eof: need %d bytes at offset %d (len %d)", n, r.p, len(r.b))
	}
	return nil
}

func (r *reader) i32() (int32, error) {
	if err := r.need(4); err != nil {
		return 0, err
	}
	v := int32(binary.LittleEndian.Uint32(r.b[r.p : r.p+4]))
	r.p += 4
	return v, nil
}

func (r *reader) f32() (float32, error) {
	if err := r.need(4); err != nil {
		return 0, err
	}
	v := math.Float32frombits(binary.LittleEndian.Uint32(r.b[r.p : r.p+4]))
	r.p += 4
	return v, nil
}

func (r *reader) u16() (uint16, error) {
	if err := r.need(2); err != nil {
		return 0, err
	}
	v := binary.LittleEndian.Uint16(r.b[r.p : r.p+2])
	r.p += 2
	return v, nil
}

func (r *reader) bytes(n int) ([]byte, error) {
	if err := r.need(n); err != nil {
		return nil, err
	}
	out := r.b[r.p : r.p+n]
	r.p += n
	return out, nil
}

// StripToTriangles expands a D3DPT_TRIANGLESTRIP index buffer into a triangle
// list, alternating winding order per triangle and skipping degenerate
// triangles where any two vertex indices match (S05 §4).
func StripToTriangles(strip []uint16) []uint16 {
	if len(strip) < 3 {
		return nil
	}
	tris := make([]uint16, 0, (len(strip)-2)*3)
	for i := 0; i+2 < len(strip); i++ {
		i0, i1, i2 := strip[i], strip[i+1], strip[i+2]
		if i0 == i1 || i1 == i2 || i0 == i2 {
			continue
		}
		if i%2 == 0 {
			tris = append(tris, i0, i1, i2)
		} else {
			tris = append(tris, i0, i2, i1)
		}
	}
	return tris
}

// ParseSMO decodes a rigid .SMO v500 mesh file (doc 04 §6.1).
func ParseSMO(b []byte) (*SMO, error) {
	r := &reader{b: b}
	ver, err := r.i32()
	if err != nil {
		return nil, fmt.Errorf("mesh/smo: %w", err)
	}
	if ver != 500 {
		return nil, fmt.Errorf("mesh/smo (doc 04 §6.1): unsupported version %d (want 500)", ver)
	}
	nObj, err := r.i32()
	if err != nil {
		return nil, err
	}
	nTex, err := r.i32()
	if err != nil {
		return nil, err
	}
	reserved, err := r.i32()
	if err != nil {
		return nil, err
	}
	if reserved != 0 {
		return nil, fmt.Errorf("mesh/smo: reserved header field = %d (want 0)", reserved)
	}
	if nObj < 0 || nObj > 10000 || nTex < 0 || nTex > 10000 {
		return nil, fmt.Errorf("mesh/smo: invalid counts objects=%d textures=%d", nObj, nTex)
	}

	smo := &SMO{
		Version:  ver,
		Objects:  make([]SMOObject, nObj),
		Textures: make([]SMOTexture, nTex),
	}
	for i := 0; i < 4; i++ {
		if smo.Sphere[i], err = r.f32(); err != nil {
			return nil, err
		}
	}

	for o := 0; o < int(nObj); o++ {
		nTri, err := r.i32()
		if err != nil {
			return nil, fmt.Errorf("mesh/smo obj %d: %w", o, err)
		}
		nVert, err := r.i32()
		if err != nil {
			return nil, fmt.Errorf("mesh/smo obj %d: %w", o, err)
		}
		if nTri < 0 || nVert < 0 || nTri > 1_000_000 || nVert > 1_000_000 {
			return nil, fmt.Errorf("mesh/smo obj %d: invalid nTri=%d nVert=%d", o, nTri, nVert)
		}

		obj := SMOObject{
			NTri:     int(nTri),
			NVert:    int(nVert),
			ExtraTex: [2]int32{-1, -1},
		}
		for c := 0; c < 4; c++ {
			for k := 0; k < 4; k++ {
				if obj.Colors[c][k], err = r.f32(); err != nil {
					return nil, fmt.Errorf("mesh/smo obj %d colors: %w", o, err)
				}
			}
		}
		for k := 0; k < 4; k++ {
			if obj.Sphere[k], err = r.f32(); err != nil {
				return nil, fmt.Errorf("mesh/smo obj %d sphere: %w", o, err)
			}
		}
		if obj.TextureIndex, err = r.i32(); err != nil {
			return nil, fmt.Errorf("mesh/smo obj %d texIdx: %w", o, err)
		}
		if obj.TextureIndex < -1 || int(obj.TextureIndex) >= int(nTex) {
			return nil, fmt.Errorf("mesh/smo obj %d: textureIndex %d out of [-1, %d)", o, obj.TextureIndex, nTex)
		}

		if nTri > 0 {
			stripLen := int(nTri) + 2
			if err := r.need(stripLen * 2); err != nil {
				return nil, fmt.Errorf("mesh/smo obj %d strip: %w", o, err)
			}
			obj.Strip = make([]uint16, stripLen)
			for i := 0; i < stripLen; i++ {
				ix, _ := r.u16()
				if int(ix) >= int(nVert) {
					return nil, fmt.Errorf("mesh/smo obj %d strip[%d]=%d >= nVert %d", o, i, ix, nVert)
				}
				obj.Strip[i] = ix
			}
			obj.Triangles = StripToTriangles(obj.Strip)
		}

		if err := r.need(int(nVert) * 32); err != nil {
			return nil, fmt.Errorf("mesh/smo obj %d verts: %w", o, err)
		}
		obj.Vertices = make([]SMOVertex, nVert)
		for v := 0; v < int(nVert); v++ {
			var vt SMOVertex
			vt.Normal[0], _ = r.f32()
			vt.Normal[1], _ = r.f32()
			vt.Normal[2], _ = r.f32()
			vt.Position[0], _ = r.f32()
			vt.Position[1], _ = r.f32()
			vt.Position[2], _ = r.f32()
			vt.UV[0], _ = r.f32()
			vt.UV[1], _ = r.f32()
			obj.Vertices[v] = vt
		}

		smo.Objects[o] = obj
	}

	for t := 0; t < int(nTex); t++ {
		rawName, err := r.bytes(20)
		if err != nil {
			return nil, fmt.Errorf("mesh/smo tex %d name: %w", t, err)
		}
		if j := bytes.IndexByte(rawName, 0); j >= 0 {
			rawName = rawName[:j]
		}
		sz, err := r.i32()
		if err != nil {
			return nil, fmt.Errorf("mesh/smo tex %d size: %w", t, err)
		}
		tex := SMOTexture{Name: string(rawName)}
		if sz > 0 {
			emb, err := r.bytes(int(sz))
			if err != nil {
				return nil, fmt.Errorf("mesh/smo tex %d embedded (%d bytes): %w", t, sz, err)
			}
			tex.Embedded = make([]byte, len(emb))
			copy(tex.Embedded, emb)
		}
		smo.Textures[t] = tex
	}

	for r.p+4 <= len(b) {
		tag, _ := r.i32()
		smo.Tags = append(smo.Tags, tag)
		switch tag {
		case 0:
			smo.Trailing = len(b) - r.p
			return smo, nil
		case 1:
			if err := r.need(8 * int(nObj)); err != nil {
				return nil, fmt.Errorf("mesh/smo trailer tag 1: %w", err)
			}
			for o := 0; o < int(nObj); o++ {
				smo.Objects[o].ExtraTex[0], _ = r.i32()
				smo.Objects[o].ExtraTex[1], _ = r.i32()
			}
		case 2:
			if _, err := r.bytes(9 * int(nObj)); err != nil {
				return nil, fmt.Errorf("mesh/smo trailer tag 2: %w", err)
			}
		case 3:
			if _, err := r.bytes(8); err != nil {
				return nil, fmt.Errorf("mesh/smo trailer tag 3: %w", err)
			}
		default:
			return nil, fmt.Errorf("mesh/smo: unknown trailer tag %d at offset %d", tag, r.p-4)
		}
	}
	smo.Trailing = len(b) - r.p
	return smo, nil
}

// MarshalSMO encodes s into a valid v500 .SMO binary (for synthetic tests).
func MarshalSMO(s *SMO) ([]byte, error) {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, int32(500))
	_ = binary.Write(&buf, binary.LittleEndian, int32(len(s.Objects)))
	_ = binary.Write(&buf, binary.LittleEndian, int32(len(s.Textures)))
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))
	for i := 0; i < 4; i++ {
		_ = binary.Write(&buf, binary.LittleEndian, s.Sphere[i])
	}
	for _, obj := range s.Objects {
		nTri := 0
		if len(obj.Strip) >= 3 {
			nTri = len(obj.Strip) - 2
		}
		_ = binary.Write(&buf, binary.LittleEndian, int32(nTri))
		_ = binary.Write(&buf, binary.LittleEndian, int32(len(obj.Vertices)))
		for c := 0; c < 4; c++ {
			for k := 0; k < 4; k++ {
				_ = binary.Write(&buf, binary.LittleEndian, obj.Colors[c][k])
			}
		}
		for k := 0; k < 4; k++ {
			_ = binary.Write(&buf, binary.LittleEndian, obj.Sphere[k])
		}
		_ = binary.Write(&buf, binary.LittleEndian, obj.TextureIndex)
		for _, ix := range obj.Strip {
			_ = binary.Write(&buf, binary.LittleEndian, ix)
		}
		for _, v := range obj.Vertices {
			_ = binary.Write(&buf, binary.LittleEndian, v.Normal)
			_ = binary.Write(&buf, binary.LittleEndian, v.Position)
			_ = binary.Write(&buf, binary.LittleEndian, v.UV)
		}
	}
	for _, tex := range s.Textures {
		var nm [20]byte
		copy(nm[:], tex.Name)
		buf.Write(nm[:])
		_ = binary.Write(&buf, binary.LittleEndian, int32(len(tex.Embedded)))
		buf.Write(tex.Embedded)
	}
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))
	return buf.Bytes(), nil
}
