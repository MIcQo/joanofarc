package mesh

import "fmt"

// MDAMorphVertex is one base vertex of a morphed object (28 bytes).
type MDAMorphVertex struct {
	Index  int32
	Pos    [3]float32
	Normal [3]float32
}

// MDAObject is the per-object header: total vertex count and the morphed base set.
type MDAObject struct {
	NumVerts int32
	Base     []MDAMorphVertex
}

// MDAFrameVertex is one morph-frame vertex (52 bytes). Pos / Normal are the
// absolute target arrays used by the single-frame morph 0x5C8360. V3 / V4 are
// the per-frame position and normal DELTAS, used only by the weighted morph
// paths (0x5C9120, 0x5C9350, per-draw stepper 0x5C8960): cur = base + sum(w[i]
// * frame[i].delta) (i39 2.4 [C]; the earlier "unused tangent deltas" reading
// is withdrawn). No weighted-morph evaluator exists in Go yet.
//
// Original bug (0x5C8360): the normal delta is built from the frame's POSITION
// array (obj+0x64[i] = targetPos[i] - currentNormal[i]) instead of the target
// normal. Not reproduced here; invisible for unnormalised flag/grass normals.
type MDAFrameVertex struct {
	Index  int32
	Pos    [3]float32
	Normal [3]float32
	V3, V4 [3]float32
}

// MDAFrame is one named morph target with per-object vertex lists.
type MDAFrame struct {
	Name    string
	Objects [][]MDAFrameVertex
}

// MDA is a decoded .MDA morph-target file.
type MDA struct {
	Objects []MDAObject
	Frames  []MDAFrame
}

// FrameIndex returns the 1-based index of the named frame (0 if absent), like
// FUN_005C90A0.
func (m *MDA) FrameIndex(name string) int {
	for i, f := range m.Frames {
		if f.Name == name {
			return i + 1
		}
	}
	return 0
}

// ParseMDA decodes a .MDA file. Trailing bytes are an error.
func ParseMDA(b []byte) (*MDA, error) {
	r := &reader{b: b}
	cnt := func(elem int, what string) (int, error) {
		n, err := r.i32()
		if err != nil {
			return 0, fmt.Errorf("mesh/mda %s: %w", what, err)
		}
		if n < 0 || int64(n)*int64(elem) > int64(len(b)-r.p) {
			return 0, fmt.Errorf("mesh/mda %s: bad count %d", what, n)
		}
		return int(n), nil
	}
	nObj, err := cnt(8, "objects")
	if err != nil {
		return nil, err
	}
	m := &MDA{Objects: make([]MDAObject, nObj)}
	for i := range m.Objects {
		nv, err := r.i32()
		if err != nil {
			return nil, fmt.Errorf("mesh/mda object %d: %w", i, err)
		}
		nm, err := cnt(28, "morphed")
		if err != nil {
			return nil, err
		}
		o := &m.Objects[i]
		o.NumVerts = nv
		o.Base = make([]MDAMorphVertex, nm)
		for k := range o.Base {
			v := &o.Base[k]
			v.Index, _ = r.i32()
			for j := range v.Pos {
				v.Pos[j], _ = r.f32()
			}
			for j := range v.Normal {
				v.Normal[j], _ = r.f32()
			}
		}
	}
	nf, err := cnt(50, "frames")
	if err != nil {
		return nil, err
	}
	m.Frames = make([]MDAFrame, nf)
	for i := range m.Frames {
		f := &m.Frames[i]
		raw, err := r.bytes(50)
		if err != nil {
			return nil, fmt.Errorf("mesh/mda frame %d: %w", i, err)
		}
		f.Name = cString(raw)
		f.Objects = make([][]MDAFrameVertex, nObj)
		for o := range f.Objects {
			n, err := cnt(52, "frame vertices")
			if err != nil {
				return nil, err
			}
			vs := make([]MDAFrameVertex, n)
			for k := range vs {
				v := &vs[k]
				v.Index, _ = r.i32()
				for _, arr := range []*[3]float32{&v.Pos, &v.Normal, &v.V3, &v.V4} {
					for j := range arr {
						arr[j], _ = r.f32()
					}
				}
			}
			f.Objects[o] = vs
		}
	}
	if r.p != len(b) {
		return nil, fmt.Errorf("mesh/mda: %d trailing bytes", len(b)-r.p)
	}
	return m, nil
}

// MAKey is one morph weight key.
type MAKey struct{ TimeMs, Weight float32 }

// MATrack is the weight curve of one MDA frame.
type MATrack struct {
	Frame string
	Keys  []MAKey
}

// MA is a decoded .MA morph animation.
type MA struct {
	DurationMs float32
	Tracks     []MATrack
}

// ParseMA decodes a .MA file against the frame names of its MDA. As in the
// original (FUN_005CAE80) a track whose name is not an MDA frame has no key
// block; ParseMA keeps such a track with nil Keys and no bytes consumed.
// Name matching is exact (case-sensitive), like the original.
func ParseMA(b []byte, mda *MDA) (*MA, error) {
	r := &reader{b: b}
	n, err := r.i32()
	if err != nil {
		return nil, fmt.Errorf("mesh/ma header: %w", err)
	}
	if n < 0 || int64(n)*50 > int64(len(b)-r.p) {
		return nil, fmt.Errorf("mesh/ma: bad track count %d", n)
	}
	ma := &MA{}
	ma.DurationMs, err = r.f32()
	if err != nil {
		return nil, fmt.Errorf("mesh/ma header: %w", err)
	}
	for i := 0; i < int(n); i++ {
		raw, err := r.bytes(50)
		if err != nil {
			return nil, fmt.Errorf("mesh/ma track %d: %w", i, err)
		}
		t := MATrack{Frame: cString(raw)}
		if mda != nil && mda.FrameIndex(t.Frame) > 0 {
			nk, err := r.i32()
			if err != nil || nk < 0 || int64(nk)*8 > int64(len(b)-r.p) {
				return nil, fmt.Errorf("mesh/ma track %q: bad key count", t.Frame)
			}
			t.Keys = make([]MAKey, nk)
			for k := range t.Keys {
				t.Keys[k].TimeMs, _ = r.f32()
				t.Keys[k].Weight, _ = r.f32()
			}
		}
		ma.Tracks = append(ma.Tracks, t)
	}
	if r.p != len(b) {
		return nil, fmt.Errorf("mesh/ma: %d trailing bytes", len(b)-r.p)
	}
	return ma, nil
}
