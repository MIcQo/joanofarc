package mesh

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
)

// uninitFill is the MSVC debug-heap fill pattern 0xCDCDCDCD. Six
// english_light_infantry* .AM1 files carry it in 416 influence normals
// (doc 04 §6.2).
const uninitFill = 0xCDCDCDCD

// AM1Influence is one bone influence of a skinned vertex: the vertex position
// and normal expressed in that bone's space (S05 §3). The skinned position is
// Σ wᵢ·(Mᵢ·pᵢ), so no inverse bind matrices exist.
type AM1Influence struct {
	Bone     int32
	Weight   float32
	Position [3]float32
	Normal   [3]float32
	// NormalMissing marks a zero or 0xCDCDCDCD normal (doc 04 §6.2 loader
	// rule). Normal keeps the bytes as read until RepairNormals runs.
	NormalMissing bool
}

// AM1Vertex is one skinned vertex.
type AM1Vertex struct {
	UV         [2]float32
	Adjacency  []int32 // neighbour list; skipped by the original loader (S05 §3)
	Influences []AM1Influence
}

// AM1Object is one sub-mesh of a skinned mesh.
type AM1Object struct {
	NTri         int
	NVert        int
	Colors       [3][4]float32 // three RGBA material blocks (four in .SMO)
	Sphere       [4]float32
	TextureIndex int32
	ExtraTex     [2]int32 // trailer tag 1 (-1 = none)
	Strip        []uint16
	Triangles    []uint16
	Vertices     []AM1Vertex
}

// MeshTag is one tagged trailer block, kept verbatim for byte-exact output.
type MeshTag struct {
	Tag     int32
	Payload []byte
}

// AM1 is a decoded v500 skinned mesh (doc 04 §6.2).
type AM1 struct {
	Version  int32
	Bones    int
	Sphere   [4]float32
	Objects  []AM1Object
	Textures []SMOTexture
	// Tags lists the trailer blocks in file order; EndTag reports whether the
	// trailer was closed by tag 0 (586 of 588 shipped files).
	Tags     []MeshTag
	EndTag   bool
	Trailing int
}

// ModelSphere is the bounding sphere a loaded skinned model carries in
// model +0x34..+0x40 [C: dq / dis 0x5C0EF0, 0x5DA280, 0x5DC420, 0x5C53B0]:
// the model loader 0x5C0EF0 runs the geometry sphere 0x5C51B0 only for a
// rigid model; for a skinned one it copies (0x5C53B0) the skeleton object's
// sphere +0x10..+0x1C, which the version 500 reader 0x5DC420 fills from the
// file header with the radius halved (fdivs 2.0). The vertices are not read.
func (m *AM1) ModelSphere() (centre [3]float32, radius float32) {
	return [3]float32{m.Sphere[0], m.Sphere[1], m.Sphere[2]}, m.Sphere[3] / 2
}

// MaxInfluences returns the largest influence count of any vertex.
func (m *AM1) MaxInfluences() int {
	n := 0
	for i := range m.Objects {
		for j := range m.Objects[i].Vertices {
			if k := len(m.Objects[i].Vertices[j].Influences); k > n {
				n = k
			}
		}
	}
	return n
}

// ParseAM1 decodes a skinned .AM1 v500 mesh (doc 04 §6.2). Influence normals
// that are zero or the 0xCDCDCDCD fill are flagged NormalMissing; call
// RepairNormals to recompute them.
func ParseAM1(b []byte) (*AM1, error) {
	r := &reader{b: b}
	ver, err := r.i32()
	if err != nil {
		return nil, fmt.Errorf("mesh/am1: %w", err)
	}
	if ver != 500 {
		return nil, fmt.Errorf("mesh/am1 (doc 04 §6.2): unsupported version %d (want 500)", ver)
	}
	var hdr [4]int32
	for i := range hdr {
		if hdr[i], err = r.i32(); err != nil {
			return nil, fmt.Errorf("mesh/am1 header: %w", err)
		}
	}
	nBones, nObj, nTex, reserved := hdr[0], hdr[1], hdr[2], hdr[3]
	if reserved != 0 {
		return nil, fmt.Errorf("mesh/am1: reserved header field = %d (want 0)", reserved)
	}
	if nBones < 0 || nBones > 1024 || nObj < 0 || nObj > 10000 || nTex < 0 || nTex > 10000 {
		return nil, fmt.Errorf("mesh/am1: invalid counts bones=%d objects=%d textures=%d", nBones, nObj, nTex)
	}
	m := &AM1{Version: ver, Bones: int(nBones), Objects: make([]AM1Object, nObj), Textures: make([]SMOTexture, nTex)}
	for i := range m.Sphere {
		if m.Sphere[i], err = r.f32(); err != nil {
			return nil, fmt.Errorf("mesh/am1 sphere: %w", err)
		}
	}

	for o := range m.Objects {
		obj, err := parseAM1Object(r, o, nBones, nTex)
		if err != nil {
			return nil, err
		}
		m.Objects[o] = obj
	}

	for t := range m.Textures {
		tex, err := parseMeshTexture(r)
		if err != nil {
			return nil, fmt.Errorf("mesh/am1 tex %d: %w", t, err)
		}
		m.Textures[t] = tex
	}

	for r.p+4 <= len(b) {
		tag, _ := r.i32()
		var n int
		switch tag {
		case 0:
			m.EndTag = true
			m.Trailing = len(b) - r.p
			return m, nil
		case 1:
			n = 8 * int(nObj)
		case 2:
			n = 9 * int(nObj)
		case 3:
			n = 8
		default:
			return nil, fmt.Errorf("mesh/am1: unknown trailer tag %d at offset %d", tag, r.p-4)
		}
		pl, err := r.bytes(n)
		if err != nil {
			return nil, fmt.Errorf("mesh/am1 trailer tag %d: %w", tag, err)
		}
		m.Tags = append(m.Tags, MeshTag{Tag: tag, Payload: append([]byte(nil), pl...)})
		if tag == 1 {
			for o := range m.Objects {
				m.Objects[o].ExtraTex[0] = int32(binary.LittleEndian.Uint32(pl[8*o:]))
				m.Objects[o].ExtraTex[1] = int32(binary.LittleEndian.Uint32(pl[8*o+4:]))
			}
		}
	}
	m.Trailing = len(b) - r.p
	return m, nil
}

func parseAM1Object(r *reader, o int, nBones, nTex int32) (AM1Object, error) {
	nTri, err := r.i32()
	if err != nil {
		return AM1Object{}, fmt.Errorf("mesh/am1 obj %d: %w", o, err)
	}
	nVert, err := r.i32()
	if err != nil {
		return AM1Object{}, fmt.Errorf("mesh/am1 obj %d: %w", o, err)
	}
	if nTri < 0 || nVert < 0 || nTri > 1_000_000 || nVert > 1_000_000 {
		return AM1Object{}, fmt.Errorf("mesh/am1 obj %d: invalid nTri=%d nVert=%d", o, nTri, nVert)
	}
	obj := AM1Object{NTri: int(nTri), NVert: int(nVert), ExtraTex: [2]int32{-1, -1}}
	if err := r.need(48 + 16 + 4); err != nil {
		return obj, fmt.Errorf("mesh/am1 obj %d header: %w", o, err)
	}
	for c := range obj.Colors {
		for k := range obj.Colors[c] {
			obj.Colors[c][k], _ = r.f32()
		}
	}
	for k := range obj.Sphere {
		obj.Sphere[k], _ = r.f32()
	}
	obj.TextureIndex, _ = r.i32()
	if obj.TextureIndex < -1 || obj.TextureIndex >= nTex {
		return obj, fmt.Errorf("mesh/am1 obj %d: textureIndex %d out of [-1, %d)", o, obj.TextureIndex, nTex)
	}
	if nTri > 0 {
		stripLen := int(nTri) + 2
		if err := r.need(stripLen * 2); err != nil {
			return obj, fmt.Errorf("mesh/am1 obj %d strip: %w", o, err)
		}
		obj.Strip = make([]uint16, stripLen)
		for i := range obj.Strip {
			ix, _ := r.u16()
			if int32(ix) >= nVert {
				return obj, fmt.Errorf("mesh/am1 obj %d strip[%d]=%d >= nVert %d", o, i, ix, nVert)
			}
			obj.Strip[i] = ix
		}
		obj.Triangles = StripToTriangles(obj.Strip)
	}
	// Each vertex needs at least 16 bytes; bound the allocation by the input.
	if err := r.need(int(nVert) * 16); err != nil {
		return obj, fmt.Errorf("mesh/am1 obj %d verts: %w", o, err)
	}
	obj.Vertices = make([]AM1Vertex, nVert)
	for v := range obj.Vertices {
		vt := &obj.Vertices[v]
		vt.UV[0], _ = r.f32()
		vt.UV[1], _ = r.f32()
		nAdj, _ := r.i32()
		nInf, _ := r.i32()
		if nAdj < 0 || nAdj > 64 || nInf < 0 || nInf > 16 {
			return obj, fmt.Errorf("mesh/am1 obj %d vert %d: nAdj=%d nInf=%d", o, v, nAdj, nInf)
		}
		if err := r.need(4*int(nAdj) + 32*int(nInf)); err != nil {
			return obj, fmt.Errorf("mesh/am1 obj %d vert %d: %w", o, v, err)
		}
		if nAdj > 0 {
			vt.Adjacency = make([]int32, nAdj)
			for i := range vt.Adjacency {
				vt.Adjacency[i], _ = r.i32()
			}
		}
		vt.Influences = make([]AM1Influence, nInf)
		for i := range vt.Influences {
			in := &vt.Influences[i]
			in.Bone, _ = r.i32()
			if in.Bone < 0 || in.Bone >= nBones {
				return obj, fmt.Errorf("mesh/am1 obj %d vert %d: bone %d out of [0, %d)", o, v, in.Bone, nBones)
			}
			in.Weight, _ = r.f32()
			for k := 0; k < 3; k++ {
				in.Position[k], _ = r.f32()
			}
			fill := 0
			for k := 0; k < 3; k++ {
				if binary.LittleEndian.Uint32(r.b[r.p:]) == uninitFill {
					fill++
				}
				in.Normal[k], _ = r.f32()
			}
			in.NormalMissing = fill == 3 || in.Normal == [3]float32{}
		}
	}
	return obj, nil
}

func parseMeshTexture(r *reader) (SMOTexture, error) {
	rawName, err := r.bytes(20)
	if err != nil {
		return SMOTexture{}, err
	}
	tex := SMOTexture{Name: cString(rawName)}
	copy(tex.RawName[:], rawName)
	sz, err := r.i32()
	if err != nil {
		return SMOTexture{}, err
	}
	if sz > 0 {
		emb, err := r.bytes(int(sz))
		if err != nil {
			return tex, fmt.Errorf("embedded image (%d bytes): %w", sz, err)
		}
		tex.Embedded = append([]byte(nil), emb...)
	}
	return tex, nil
}

// MarshalAM1 encodes m as a v500 .AM1 file. For a file parsed with ParseAM1
// (and not repaired) the output equals the input byte for byte.
func MarshalAM1(m *AM1) ([]byte, error) {
	var buf bytes.Buffer
	w := func(v any) { _ = binary.Write(&buf, binary.LittleEndian, v) }
	w(int32(500))
	w(int32(m.Bones))
	w(int32(len(m.Objects)))
	w(int32(len(m.Textures)))
	w(int32(0))
	w(m.Sphere)
	for _, obj := range m.Objects {
		nTri := 0
		if len(obj.Strip) >= 3 {
			nTri = len(obj.Strip) - 2
		}
		w(int32(nTri))
		w(int32(len(obj.Vertices)))
		w(obj.Colors)
		w(obj.Sphere)
		w(obj.TextureIndex)
		w(obj.Strip)
		for _, v := range obj.Vertices {
			w(v.UV)
			w(int32(len(v.Adjacency)))
			w(int32(len(v.Influences)))
			w(v.Adjacency)
			for _, in := range v.Influences {
				w(in.Bone)
				w(in.Weight)
				w(in.Position)
				w(in.Normal)
			}
		}
	}
	for _, tex := range m.Textures {
		nm := nameField20(tex.RawName, tex.Name)
		buf.Write(nm[:])
		w(int32(len(tex.Embedded)))
		buf.Write(tex.Embedded)
	}
	for _, tg := range m.Tags {
		w(tg.Tag)
		buf.Write(tg.Payload)
	}
	if m.EndTag {
		w(int32(0))
	}
	return buf.Bytes(), nil
}

// RepairNormals recomputes every influence normal flagged NormalMissing
// (doc 04 §6.2 loader rule) and returns how many it replaced.
//
// The repair stays in bone space, so it needs no pose: for an influence on
// bone b it sums the area-weighted normals of the vertex's triangles whose
// three corners all carry an influence on b, using their bone-b positions.
// The face orientation follows the winding that agrees with the object's
// intact normals. Without such a triangle it averages the intact bone-b
// normals of the neighbouring vertices, then the vertex's other intact
// normals, and finally falls back to +Z.
func (m *AM1) RepairNormals() int {
	repaired := 0
	for oi := range m.Objects {
		repaired += repairObjectNormals(&m.Objects[oi])
	}
	return repaired
}

func repairObjectNormals(obj *AM1Object) int {
	missing := 0
	for _, v := range obj.Vertices {
		for _, in := range v.Influences {
			if in.NormalMissing {
				missing++
			}
		}
	}
	if missing == 0 {
		return 0
	}
	tris := obj.Triangles
	boneSpace := func(v int, bone int32) ([3]float32, bool) {
		for _, in := range obj.Vertices[v].Influences {
			if in.Bone == bone {
				return in.Position, true
			}
		}
		return [3]float32{}, false
	}
	face := func(t int, bone int32) ([3]float64, bool) {
		a, okA := boneSpace(int(tris[t]), bone)
		b, okB := boneSpace(int(tris[t+1]), bone)
		c, okC := boneSpace(int(tris[t+2]), bone)
		if !okA || !okB || !okC {
			return [3]float64{}, false
		}
		return cross64(sub64(b, a), sub64(c, a)), true
	}

	// Orientation: compare face normals with intact normals of their corners.
	agree, disagree := 0, 0
	for t := 0; t+2 < len(tris); t += 3 {
		for k := 0; k < 3; k++ {
			v := obj.Vertices[tris[t+k]]
			if len(v.Influences) == 0 || v.Influences[0].NormalMissing {
				continue
			}
			in := v.Influences[0]
			if f, ok := face(t, in.Bone); ok {
				d := f[0]*float64(in.Normal[0]) + f[1]*float64(in.Normal[1]) + f[2]*float64(in.Normal[2])
				if d > 0 {
					agree++
				} else if d < 0 {
					disagree++
				}
			}
		}
	}
	sign := 1.0
	if disagree > agree {
		sign = -1
	}

	trisOf := make([][]int, len(obj.Vertices))
	for t := 0; t+2 < len(tris); t += 3 {
		for k := 0; k < 3; k++ {
			trisOf[tris[t+k]] = append(trisOf[tris[t+k]], t)
		}
	}
	repaired := 0
	for vi := range obj.Vertices {
		vt := &obj.Vertices[vi]
		for ii := range vt.Influences {
			in := &vt.Influences[ii]
			if !in.NormalMissing {
				continue
			}
			var sum [3]float64
			for _, t := range trisOf[vi] {
				if f, ok := face(t, in.Bone); ok {
					sum = add64(sum, f)
				}
			}
			if len64(sum) == 0 { // neighbours' intact normals on the same bone
				for _, t := range trisOf[vi] {
					for k := 0; k < 3; k++ {
						for _, nin := range obj.Vertices[tris[t+k]].Influences {
							if nin.Bone == in.Bone && !nin.NormalMissing {
								sum = add64(sum, to64(nin.Normal))
							}
						}
					}
				}
				sum = scale64(sum, sign) // undone below: these are already oriented
			}
			if len64(sum) == 0 {
				for _, oin := range vt.Influences {
					if !oin.NormalMissing {
						sum = add64(sum, scale64(to64(oin.Normal), sign))
					}
				}
			}
			n := [3]float32{0, 0, 1}
			if l := len64(sum); l > 0 {
				for k := 0; k < 3; k++ {
					n[k] = float32(sign * sum[k] / l)
				}
			}
			in.Normal = n
			in.NormalMissing = false
			repaired++
		}
	}
	return repaired
}

func to64(v [3]float32) [3]float64 { return [3]float64{float64(v[0]), float64(v[1]), float64(v[2])} }
func sub64(a, b [3]float32) [3]float64 {
	return [3]float64{float64(a[0]) - float64(b[0]), float64(a[1]) - float64(b[1]), float64(a[2]) - float64(b[2])}
}
func add64(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func scale64(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}
func cross64(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func len64(a [3]float64) float64 { return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2]) }
