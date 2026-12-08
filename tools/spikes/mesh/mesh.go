// Package mesh validates the .SMO (rigid mesh), .AM1 (skinned mesh), .AM3
// (skeleton) and .AM2 (clip library) grammars documented in
// src/docs/04-file-formats.md §6, including semantic invariants that pin down
// field order (unit normals, weight sums, index ranges, orthonormal keys).
package mesh

import (
	"encoding/binary"
	"fmt"
	"math"
)

type rd struct {
	b []byte
	p int
}

func (r *rd) need(n int) error {
	if n < 0 || r.p+n > len(r.b) {
		return fmt.Errorf("eof: need %d at %d (len %d)", n, r.p, len(r.b))
	}
	return nil
}
func (r *rd) i32() (int, error) {
	if err := r.need(4); err != nil {
		return 0, err
	}
	v := int(int32(binary.LittleEndian.Uint32(r.b[r.p:])))
	r.p += 4
	return v, nil
}
func (r *rd) f32() (float64, error) {
	if err := r.need(4); err != nil {
		return 0, err
	}
	v := float64(math.Float32frombits(binary.LittleEndian.Uint32(r.b[r.p:])))
	r.p += 4
	return v, nil
}
func (r *rd) u16() (int, error) {
	if err := r.need(2); err != nil {
		return 0, err
	}
	v := int(binary.LittleEndian.Uint16(r.b[r.p:]))
	r.p += 2
	return v, nil
}
func (r *rd) skip(n int) error {
	if err := r.need(n); err != nil {
		return err
	}
	r.p += n
	return nil
}
func (r *rd) vec3() ([3]float64, error) {
	var v [3]float64
	for i := range v {
		f, err := r.f32()
		if err != nil {
			return v, err
		}
		v[i] = f
	}
	return v, nil
}

func length(v [3]float64) float64 { return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2]) }

// Kind selects the variant.
type Kind int

const (
	SMO Kind = iota // header 32 B; object header 8+64+16+4; vertex 32 B (normal, position, uv)
	AM1             // header 36 B; object header 8+48+16+4; skinned vertex
)

// Stats counts invariant checks so tests can report (and bound) violations.
type Stats struct {
	Normals, BadNormals int // |n| outside [0.99, 1.01]
	ZeroNormals         int // |n| == 0 (degenerate, reported separately)
	NearNormals         int // of BadNormals: |n| within [0.9, 1.1] (authoring imprecision)
	UninitNormals       int // normals whose bytes are 0xCDCDCDCD x3 (MSVC debug-heap fill left by the exporter); not counted in BadNormals
	WeightSums, BadSums int // Σw outside [0.99, 1.01]
	BadBones            int // bone index outside [0, nBones)
	BadStrip            int // strip index >= nVert
	BadTexIdx           int // texture index outside [-1, nTextures)
}

func (s *Stats) normal(n [3]float64) {
	s.Normals++
	l := length(n)
	switch {
	case l == 0:
		s.ZeroNormals++
	case l < 0.99 || l > 1.01:
		s.BadNormals++
		if l >= 0.9 && l <= 1.1 {
			s.NearNormals++
		}
	}
}

// Summary is what the walker learned.
type Summary struct {
	Objects, Textures, Bones int
	Tris, Verts              int
	EmbeddedTextures         int
	Tags                     []int
	Trailing                 int // bytes left after the walk (0 = exact)
	Stats                    Stats
}

// Walk validates a v500 mesh file.
func Walk(b []byte, k Kind) (*Summary, error) {
	r := &rd{b: b}
	ver, err := r.i32()
	if err != nil {
		return nil, err
	}
	if ver != 500 {
		return nil, fmt.Errorf("version %d", ver)
	}
	s := &Summary{}
	hdr := []*int{&s.Objects, &s.Textures}
	if k == AM1 {
		hdr = []*int{&s.Bones, &s.Objects, &s.Textures}
	}
	for _, f := range hdr {
		if *f, err = r.i32(); err != nil {
			return nil, err
		}
	}
	reserved, err := r.i32()
	if err != nil {
		return nil, err
	}
	if reserved != 0 {
		return nil, fmt.Errorf("reserved header field = %d, expected 0", reserved)
	}
	if err := r.skip(16); err != nil { // bounding sphere
		return nil, err
	}
	colours := 64
	if k == AM1 {
		colours = 48
	}
	for o := 0; o < s.Objects; o++ {
		nTri, err := r.i32()
		if err != nil {
			return nil, err
		}
		nV, err := r.i32()
		if err != nil {
			return nil, err
		}
		if nTri < 0 || nV < 0 {
			return nil, fmt.Errorf("obj %d: nTri=%d nV=%d", o, nTri, nV)
		}
		s.Tris += nTri
		s.Verts += nV
		if err := r.skip(colours + 16); err != nil { // RGBA blocks + per-object sphere
			return nil, err
		}
		tex, err := r.i32()
		if err != nil {
			return nil, err
		}
		if tex < -1 || tex >= s.Textures {
			s.Stats.BadTexIdx++
		}
		if nTri > 0 { // D3DPT_TRIANGLESTRIP: nTri = primitive count = len(indices) - 2 (degenerates included)
			for i := 0; i < nTri+2; i++ {
				ix, err := r.u16()
				if err != nil {
					return nil, err
				}
				if ix >= nV {
					s.Stats.BadStrip++
				}
			}
		}
		for v := 0; v < nV; v++ {
			if k == SMO { // normal(3f) position(3f) uv(2f)
				n, err := r.vec3()
				if err != nil {
					return nil, err
				}
				s.Stats.normal(n)
				if err := r.skip(12 + 8); err != nil {
					return nil, err
				}
				continue
			}
			if err := r.skip(8); err != nil { // uv
				return nil, err
			}
			nAdj, err := r.i32()
			if err != nil {
				return nil, err
			}
			nInf, err := r.i32()
			if err != nil {
				return nil, err
			}
			if nAdj < 0 || nAdj > 64 || nInf < 0 || nInf > 16 {
				return nil, fmt.Errorf("obj %d vert %d: nAdj=%d nInf=%d", o, v, nAdj, nInf)
			}
			if err := r.skip(4 * nAdj); err != nil { // adjacency (skipped by the loader)
				return nil, err
			}
			sum := 0.0
			for i := 0; i < nInf; i++ { // {u32 bone; f32 w; f32 pos[3]; f32 nrm[3]}
				bone, err := r.i32()
				if err != nil {
					return nil, err
				}
				if bone < 0 || bone >= s.Bones {
					s.Stats.BadBones++
				}
				w, err := r.f32()
				if err != nil {
					return nil, err
				}
				sum += w
				if err := r.skip(12); err != nil {
					return nil, err
				}
				if r.p+12 <= len(r.b) && binary.LittleEndian.Uint32(r.b[r.p:]) == 0xCDCDCDCD &&
					binary.LittleEndian.Uint32(r.b[r.p+4:]) == 0xCDCDCDCD && binary.LittleEndian.Uint32(r.b[r.p+8:]) == 0xCDCDCDCD {
					s.Stats.UninitNormals++
					r.p += 12
					continue
				}
				n, err := r.vec3()
				if err != nil {
					return nil, err
				}
				s.Stats.normal(n)
			}
			if nInf > 0 {
				s.Stats.WeightSums++
				if sum < 0.99 || sum > 1.01 {
					s.Stats.BadSums++
				}
			}
		}
	}
	for t := 0; t < s.Textures; t++ { // char name[20] (not always NUL-terminated); i32 size; size bytes
		if err := r.skip(20); err != nil {
			return nil, err
		}
		sz, err := r.i32()
		if err != nil {
			return nil, err
		}
		if sz > 0 {
			s.EmbeddedTextures++
			if err := r.skip(sz); err != nil {
				return nil, err
			}
		}
	}
	for r.p+4 <= len(b) { // tagged trailer: 1 → 8 B/object, 2 → 9 B/object, 3 → 8 B, 0 → end
		tag, _ := r.i32()
		s.Tags = append(s.Tags, tag)
		switch tag {
		case 0:
			s.Trailing = len(b) - r.p
			return s, nil
		case 1:
			err = r.skip(8 * s.Objects)
		case 2:
			err = r.skip(9 * s.Objects)
		case 3:
			err = r.skip(8)
		default:
			return nil, fmt.Errorf("unknown trailer tag %d at %d", tag, r.p-4)
		}
		if err != nil {
			return nil, err
		}
	}
	s.Trailing = len(b) - r.p
	return s, nil
}

// Skeleton is a parsed .AM3 bone hierarchy.
type Skeleton struct {
	Names    []string
	Children [][]int
}

// WalkAM3: i32 nBones; per bone {i32 index; char name[50]; i32 nChild; i32 child[nChild]}.
func WalkAM3(b []byte) (*Skeleton, int, error) {
	r := &rd{b: b}
	n, err := r.i32()
	if err != nil {
		return nil, 0, err
	}
	sk := &Skeleton{}
	for i := 0; i < n; i++ {
		idx, err := r.i32()
		if err != nil {
			return nil, 0, err
		}
		if idx != i {
			return nil, 0, fmt.Errorf("bone %d has index %d", i, idx)
		}
		if err := r.need(50); err != nil {
			return nil, 0, err
		}
		raw := r.b[r.p : r.p+50]
		r.p += 50
		name := raw
		for j, c := range raw {
			if c == 0 {
				name = raw[:j]
				break
			}
		}
		nc, err := r.i32()
		if err != nil {
			return nil, 0, err
		}
		if nc < 0 || nc > 64 {
			return nil, 0, fmt.Errorf("bone %d nChild=%d", i, nc)
		}
		ch := make([]int, nc)
		for c := range ch {
			if ch[c], err = r.i32(); err != nil {
				return nil, 0, err
			}
		}
		sk.Names = append(sk.Names, string(name))
		sk.Children = append(sk.Children, ch)
	}
	return sk, len(b) - r.p, nil
}

// Clip is one entry of an .AM2 clip table.
type Clip struct {
	Name       string
	Flags      float64
	Start, End float64 // ms on the library timeline
}

// AM2 is a parsed clip library.
type AM2 struct {
	Bones, Clips      int
	TotalMs           float64
	ClipTable         []Clip
	Keys              []int // key count per bone
	BadMatrices       int   // keys whose 3x3 part is not orthonormal (tolerance 1e-2); legitimate: keys are general affine (scale/shear)
	NonFinite         int   // keys containing NaN/Inf
	ScaledMatrices    int   // of BadMatrices: rows mutually orthogonal with one common length ≠ 1 (uniform scale)
	NonMonotonicTimes int
	TrailerKind       string // "none", "zero", "track"
	Trailing          int
}

// WalkAM2: i32 nBones; i32 nClips; i32 reserved; f32 totalMs;
// clip[nClips]{char name[50]; f32 flags; f32 startMs; f32 endMs};
// per bone {i32 n; key[n]{f32 timeMs; f32 m[3][4] row-major (rotation | translation)}};
// optional trailer (effect track): EOF | i32 0 | i32 1, i32 k, entry[k+1]{i32 flag; i32 x}, fx[#flag==1]{i32; char script[50]; i32; u8}.
// The trailer grammar is [S]: six files deviate (doc 04 §6.4).
func WalkAM2(b []byte) (*AM2, error) {
	r := &rd{b: b}
	a := &AM2{}
	var err error
	if a.Bones, err = r.i32(); err != nil {
		return nil, err
	}
	if a.Clips, err = r.i32(); err != nil {
		return nil, err
	}
	if _, err = r.i32(); err != nil {
		return nil, err
	}
	if a.TotalMs, err = r.f32(); err != nil {
		return nil, err
	}
	for c := 0; c < a.Clips; c++ {
		if err := r.need(62); err != nil {
			return nil, err
		}
		raw := r.b[r.p : r.p+50]
		name := raw
		for j, ch := range raw {
			if ch == 0 {
				name = raw[:j]
				break
			}
		}
		r.p += 50
		cl := Clip{Name: string(name)}
		cl.Flags, _ = r.f32()
		cl.Start, _ = r.f32()
		cl.End, _ = r.f32()
		a.ClipTable = append(a.ClipTable, cl)
	}
	for bn := 0; bn < a.Bones; bn++ {
		n, err := r.i32()
		if err != nil {
			return nil, err
		}
		if n < 0 || r.need(52*n) != nil {
			return nil, fmt.Errorf("bone %d: bad key count %d", bn, n)
		}
		a.Keys = append(a.Keys, n)
		prev := math.Inf(-1)
		for k := 0; k < n; k++ {
			t, _ := r.f32()
			if t < prev {
				a.NonMonotonicTimes++
			}
			prev = t
			var m [3][4]float64
			for i := 0; i < 3; i++ {
				for j := 0; j < 4; j++ {
					m[i][j], _ = r.f32()
					if math.IsNaN(m[i][j]) || math.IsInf(m[i][j], 0) {
						a.NonFinite++
					}
				}
			}
			dot := func(i, j int) float64 { return m[i][0]*m[j][0] + m[i][1]*m[j][1] + m[i][2]*m[j][2] }
			ortho := math.Abs(dot(0, 1)) < 1e-2*math.Sqrt(dot(0, 0)*dot(1, 1)) &&
				math.Abs(dot(0, 2)) < 1e-2*math.Sqrt(dot(0, 0)*dot(2, 2)) &&
				math.Abs(dot(1, 2)) < 1e-2*math.Sqrt(dot(1, 1)*dot(2, 2))
			l0, l1, l2 := math.Sqrt(dot(0, 0)), math.Sqrt(dot(1, 1)), math.Sqrt(dot(2, 2))
			unit := math.Abs(l0-1) < 1e-2 && math.Abs(l1-1) < 1e-2 && math.Abs(l2-1) < 1e-2
			if !(ortho && unit) {
				a.BadMatrices++
				if ortho && math.Abs(l0-l1) < 1e-2*l0 && math.Abs(l0-l2) < 1e-2*l0 {
					a.ScaledMatrices++
				}
			}
		}
	}
	// From here on, errors are trailer deviations: return the parsed bones too.
	switch {
	case r.p == len(b):
		a.TrailerKind = "none"
	default:
		tag, err := r.i32()
		if err != nil {
			return a, err
		}
		switch tag {
		case 0:
			a.TrailerKind = "zero"
		case 1:
			a.TrailerKind = "track"
			k, err := r.i32()
			if err != nil {
				return a, err
			}
			fx := 0
			for e := 0; e <= k; e++ {
				flag, err := r.i32()
				if err != nil {
					return a, err
				}
				if flag == 1 {
					fx++
				}
				if err := r.skip(4); err != nil {
					return a, err
				}
			}
			if err := r.skip(59 * fx); err != nil {
				return a, err
			}
		default:
			return a, fmt.Errorf("unknown trailer tag %d", tag)
		}
	}
	a.Trailing = len(b) - r.p
	return a, nil
}
