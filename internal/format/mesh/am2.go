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

// AM2Effect is one decoded record of the optional effect trailer (Q3.3: the
// meaning of the numeric fields is unknown).
type AM2Effect struct {
	A      int32
	Script string // particle script name, e.g. "weapon_heal.txt" (script\pscript\)
	B      int32
	Flag   uint8
}

// AM2TrailerKind classifies the bytes after the last key track.
type AM2TrailerKind uint8

const (
	AM2TrailerNone    AM2TrailerKind = iota // file ends after the tracks
	AM2TrailerZero                          // a single i32 0
	AM2TrailerTrack                         // i32 1 + effect track (decoded into Entries/Effects)
	AM2TrailerDeviant                       // does not follow the documented grammar (6 shipped files, Q3.3)
)

// AM2 is a decoded animation clip library (doc 04 §6.4).
type AM2 struct {
	Reserved int32
	TotalMs  float32
	Clips    []AM2Clip
	// Tracks holds one key list per skeleton bone, in .AM3 bone order.
	Tracks [][]AM2Key

	TrailerKind AM2TrailerKind
	Trailer     []byte     // raw trailer bytes (exact output)
	Entries     [][2]int32 // effect-track entries {flag, x}
	Effects     []AM2Effect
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

func (a *AM2) decodeTrailer() {
	t := a.Trailer
	a.Entries, a.Effects = nil, nil
	switch {
	case len(t) == 0:
		a.TrailerKind = AM2TrailerNone
		return
	case len(t) == 4 && binary.LittleEndian.Uint32(t) == 0:
		a.TrailerKind = AM2TrailerZero
		return
	}
	a.TrailerKind = AM2TrailerDeviant
	r := &reader{b: t}
	tag, _ := r.i32()
	k, err := r.i32()
	if tag != 1 || err != nil || k < 0 || r.need(8*(int(k)+1)) != nil {
		return
	}
	entries := make([][2]int32, k+1)
	fx := 0
	for i := range entries {
		entries[i][0], _ = r.i32()
		entries[i][1], _ = r.i32()
		if entries[i][0] == 1 {
			fx++
		}
	}
	if len(t)-r.p != 59*fx {
		return
	}
	effects := make([]AM2Effect, fx)
	for i := range effects {
		effects[i].A, _ = r.i32()
		raw, _ := r.bytes(50)
		effects[i].Script = cString(raw)
		effects[i].B, _ = r.i32()
		effects[i].Flag = r.b[r.p]
		r.p++
	}
	a.TrailerKind, a.Entries, a.Effects = AM2TrailerTrack, entries, effects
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
