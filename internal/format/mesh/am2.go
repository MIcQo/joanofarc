package mesh

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
)

// AM2Clip is one clip table entry: a named [StartMs, EndMs] window on the
// library's shared timeline (clips are separated by 1,000 ms gaps).
type AM2Clip struct {
	Name    string
	RawName [50]byte
	Flags   float32 // 0 in all shipped files
	StartMs float32
	EndMs   float32
}

// AM2Key is one bone key: a time in ms and a row-major 3×4 affine matrix
// (rows = [r0 r1 r2 | t]). Applied to column vectors: p' = M[:, :3]·p + M[:, 3].
// The keys are model-space bone transforms (S05 §3a): they map the bone-space
// influence positions of .AM1 vertices straight to model space.
type AM2Key struct {
	TimeMs float32
	M      [3][4]float32
}

// AM2ColourKey is one per-material colour key (16 bytes: time ms + RGB).
type AM2ColourKey struct{ T, R, G, B float32 }

// AM2AlphaKey is one per-material alpha key (8 bytes: time ms + alpha 0..1).
type AM2AlphaKey struct{ T, A float32 }

// AM2Material holds the colour and alpha key lists of one model material
// (trailer tag 1, joan.exe FUN_005B5350).
type AM2Material struct {
	Colour []AM2ColourKey
	Alpha  []AM2AlphaKey
}

// AM2Effect is one 59-byte effect record: a particle script fired when the
// clip time passes Time (ms). Ref is stored as in the file (-1 becomes -999 in
// memory in the original). Fired once at clip start by the consumer 0x5ABE30
// (docs/ghidra/h6-saves-assets.md Q3.19); see animation.EffectsForClip (EffectDef).
type AM2Effect struct {
	Time   float32
	Ref    int32
	Script string // particle script name, e.g. "weapon_heal.txt" (script\pscript\)
	Flag   uint8
}

// AM2TrailerKind classifies the bytes after the last key track.
type AM2TrailerKind uint8

const (
	AM2TrailerNone    AM2TrailerKind = iota // file ends after the tracks
	AM2TrailerZero                          // a single i32 0 (tag 0 only)
	AM2TrailerTrack                         // tag 1 block(s), with or without a final tag 0
	AM2TrailerDeviant                       // does not parse with the exact grammar
)

// AM2 is a decoded animation clip library (doc 04 §6.4).
type AM2 struct {
	Reserved int32
	TotalMs  float32
	Clips    []AM2Clip
	// Tracks holds one key list per skeleton bone, in .AM3 bone order.
	Tracks [][]AM2Key

	TrailerKind AM2TrailerKind
	Trailer     []byte // raw trailer bytes (exact output)
	// Materials is the per-material colour/alpha key table (N = material count).
	Materials []AM2Material
	Effects   []AM2Effect
	// Terminated reports a final tag 0 after a tag 1 block.
	Terminated bool
}

// ParseAM2 decodes a .AM2 clip library. Key times must be non-decreasing and
// finite (validated on all 2,132,313 shipped keys); a trailer that deviates
// from the documented grammar is kept raw and reported as AM2TrailerDeviant.
func ParseAM2(b []byte) (*AM2, error) {
	r := &reader{b: b}
	var hdr [3]int32
	for i := range hdr {
		v, err := r.i32()
		if err != nil {
			return nil, fmt.Errorf("mesh/am2 header: %w", err)
		}
		hdr[i] = v
	}
	nBones, nClips := hdr[0], hdr[1]
	if nBones < 0 || nBones > 1024 || nClips < 0 || nClips > 4096 || r.need(int(nClips)*62+int(nBones)*4+4) != nil {
		return nil, fmt.Errorf("mesh/am2 (doc 04 §6.4): invalid counts bones=%d clips=%d", nBones, nClips)
	}
	a := &AM2{Reserved: hdr[2]}
	a.TotalMs, _ = r.f32()
	a.Clips = make([]AM2Clip, nClips)
	for c := range a.Clips {
		raw, _ := r.bytes(50)
		cl := &a.Clips[c]
		copy(cl.RawName[:], raw)
		cl.Name = cString(raw)
		cl.Flags, _ = r.f32()
		cl.StartMs, _ = r.f32()
		cl.EndMs, _ = r.f32()
	}
	a.Tracks = make([][]AM2Key, nBones)
	for bn := range a.Tracks {
		n, err := r.i32()
		if err != nil {
			return nil, fmt.Errorf("mesh/am2 bone %d: %w", bn, err)
		}
		if n < 0 || r.need(52*int(n)) != nil {
			return nil, fmt.Errorf("mesh/am2 bone %d: bad key count %d", bn, n)
		}
		keys := make([]AM2Key, n)
		prev := float32(math.Inf(-1))
		for k := range keys {
			key := &keys[k]
			key.TimeMs, _ = r.f32()
			for i := 0; i < 3; i++ {
				for j := 0; j < 4; j++ {
					key.M[i][j], _ = r.f32()
				}
			}
			if !finite32(key.TimeMs) || key.TimeMs < prev {
				return nil, fmt.Errorf("mesh/am2 bone %d key %d: time %v not finite or decreasing", bn, k, key.TimeMs)
			}
			prev = key.TimeMs
		}
		a.Tracks[bn] = keys
	}
	a.Trailer = append([]byte(nil), b[r.p:]...)
	a.decodeTrailer()
	return a, nil
}

// decodeTrailer parses the exact grammar (joan.exe FUN_005B5350): a loop of
// i32 tags; 0 or EOF ends it, 1 introduces materials + effects, any other tag
// is skipped. Any structural failure or leftover bytes marks it deviant.
func (a *AM2) decodeTrailer() {
	t := a.Trailer
	a.Materials, a.Effects, a.Terminated = nil, nil, false
	if len(t) == 0 {
		a.TrailerKind = AM2TrailerNone
		return
	}
	a.TrailerKind = AM2TrailerDeviant
	r := &reader{b: t}
	var mats []AM2Material
	var fx []AM2Effect
	sawTrack := false
	count := func(elem int) (int, bool) {
		n, err := r.i32()
		if err != nil || n < 0 || int64(n)*int64(elem) > int64(len(t)-r.p) {
			return 0, false
		}
		return int(n), true
	}
	for r.p < len(t) {
		tag, err := r.i32()
		if err != nil {
			return
		}
		if tag == 0 {
			if r.p != len(t) {
				return
			}
			a.Terminated = true
			break
		}
		if tag != 1 {
			continue
		}
		sawTrack = true
		n, ok := count(8)
		if !ok {
			return
		}
		for i := 0; i < n; i++ {
			var m AM2Material
			nc, ok := count(16)
			if !ok {
				return
			}
			m.Colour = make([]AM2ColourKey, nc)
			for k := range m.Colour {
				c := &m.Colour[k]
				c.T, _ = r.f32()
				c.R, _ = r.f32()
				c.G, _ = r.f32()
				c.B, _ = r.f32()
			}
			na, ok := count(8)
			if !ok {
				return
			}
			m.Alpha = make([]AM2AlphaKey, na)
			for k := range m.Alpha {
				m.Alpha[k].T, _ = r.f32()
				m.Alpha[k].A, _ = r.f32()
			}
			mats = append(mats, m)
		}
		ne, ok := count(59)
		if !ok {
			return
		}
		for i := 0; i < ne; i++ {
			var e AM2Effect
			e.Time, _ = r.f32()
			e.Ref, _ = r.i32()
			raw, _ := r.bytes(50)
			e.Script = cString(raw)
			e.Flag = r.b[r.p]
			r.p++
			fx = append(fx, e)
		}
	}
	if sawTrack {
		a.TrailerKind = AM2TrailerTrack
	} else if len(t) == 4 && a.Terminated {
		a.TrailerKind = AM2TrailerZero
	} else {
		return
	}
	a.Materials, a.Effects = mats, fx
}

// MarshalAM2 encodes a as a .AM2 file; the raw Trailer is written verbatim.
func MarshalAM2(a *AM2) ([]byte, error) {
	var buf bytes.Buffer
	w := func(v any) { _ = binary.Write(&buf, binary.LittleEndian, v) }
	w(int32(len(a.Tracks)))
	w(int32(len(a.Clips)))
	w(a.Reserved)
	w(a.TotalMs)
	for _, c := range a.Clips {
		w(nameField50(c.RawName, c.Name))
		w(c.Flags)
		w(c.StartMs)
		w(c.EndMs)
	}
	for _, tr := range a.Tracks {
		w(int32(len(tr)))
		for _, k := range tr {
			w(k.TimeMs)
			w(k.M)
		}
	}
	buf.Write(a.Trailer)
	return buf.Bytes(), nil
}

func finite32(f float32) bool {
	return !math.IsNaN(float64(f)) && !math.IsInf(float64(f), 0)
}
