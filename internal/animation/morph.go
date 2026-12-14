package animation

import (
	"math"
	"strings"
)

// Weighted morph of the .MDA morph object (i39 2.4, [C]): instant set
// 0x5C9120, timed set 0x5C9350 with its catch-up of a pending blend, the
// per-draw stepper 0x5C8960, the .MA weight evaluator 0x5CB3D0 and the
// speech-script row weights of 0x4D1BE0. All times are the game clock
// (DAT_00A500BA, ms, unsigned).

// MorphFrame is one .MDA frame (stride 0x44 record): Pos/Normal are the
// absolute arrays (+0x34/+0x3C) used when a single-frame target snaps,
// DPos/DNormal the deltas (+0x38/+0x40, MDA vec3 #3 and #4) used by the
// weighted paths. All arrays are indexed by morph vertex.
type MorphFrame struct {
	Pos, Normal   [][3]float32
	DPos, DNormal [][3]float32
}

// Morph is the morph object (fields named by their original offsets).
type Morph struct {
	Frames          []MorphFrame // +0x34 count, +0x38 array
	Start, End      uint32       // +0x48, +0x4C
	Dur             int32        // +0x50
	Last            uint32       // +0x54: last update time
	Cur, CurN       [][3]float32 // +0x58, +0x5C
	Delta, DeltaN   [][3]float32 // +0x60, +0x64: pending blend
	Base, BaseN     [][3]float32 // +0x68, +0x6C
	Settled, Target int32        // +0x70, +0x74 (1-based frame, 0 = none)
	MA              *MorphAnim   // +0x78
	MAStart         uint32       // +0x7C
}

// NewMorph builds a morph object for the base positions and normals.
func NewMorph(base, baseN [][3]float32, frames []MorphFrame) *Morph {
	n := len(base)
	m := &Morph{Frames: frames, Base: base, BaseN: baseN}
	m.Cur, m.CurN = make([][3]float32, n), make([][3]float32, n)
	m.Delta, m.DeltaN = make([][3]float32, n), make([][3]float32, n)
	copy(m.Cur, base)
	copy(m.CurN, baseN)
	return m
}

func fma3(dst *[3]float32, w float32, v [3]float32) {
	dst[0] = float32(w*v[0]) + dst[0]
	dst[1] = float32(w*v[1]) + dst[1]
	dst[2] = float32(w*v[2]) + dst[2]
}

// SetWeights is the instant weighted set 0x5C9120 at game clock now: cur =
// base + sum_i w[i] * frame[i].delta (zero weights skipped); +0x70 = 0, and
// start = end = now with duration 0 (+0x48/+0x4C/+0x50), which ends a
// pending timed blend and lets the next Step write the vertices out.
func (m *Morph) SetWeights(w []float32, now uint32) {
	m.Settled = 0
	m.Start, m.End, m.Dur = now, now, 0
	for v := range m.Cur {
		p, n := m.Base[v], m.BaseN[v]
		for i := 0; i < len(m.Frames) && i < len(w); i++ {
			if w[i] != 0 {
				fma3(&p, w[i], m.Frames[i].DPos[v])
				fma3(&n, w[i], m.Frames[i].DNormal[v])
			}
		}
		m.Cur[v], m.CurN[v] = p, n
	}
}

// BlendWeights is the timed weighted set 0x5C9350(w, start, dur).
func (m *Morph) BlendWeights(w []float32, start uint32, dur int32, now uint32) {
	if dur == 0 || start+uint32(dur) <= now {
		m.SetWeights(w, now)
		return
	}
	if m.Dur != 0 && m.Last < m.End {
		var f float32
		if m.Start < start {
			switch {
			case start < m.End:
				from := m.Last
				if m.Last < m.Start {
					from = m.Start
				}
				f = float32(float64(start-from) / float64(dur))
			case m.End < m.Last:
				f = 0
			default:
				from := m.Last
				if m.Last < m.Start {
					from = m.Start
				}
				// The divisor is the NEW duration (original behaviour).
				f = float32(float64(m.End-from) / float64(dur))
			}
		}
		if f != 0 {
			for v := range m.Cur {
				fma3(&m.Cur[v], f, m.Delta[v])
				fma3(&m.CurN[v], f, m.DeltaN[v])
			}
		}
	}
	for v := range m.Cur {
		d := [3]float32{m.Base[v][0] - m.Cur[v][0], m.Base[v][1] - m.Cur[v][1], m.Base[v][2] - m.Cur[v][2]}
		dn := [3]float32{m.BaseN[v][0] - m.CurN[v][0], m.BaseN[v][1] - m.CurN[v][1], m.BaseN[v][2] - m.CurN[v][2]}
		for i := 0; i < len(m.Frames) && i < len(w); i++ {
			if w[i] != 0 {
				fma3(&d, w[i], m.Frames[i].DPos[v])
				fma3(&dn, w[i], m.Frames[i].DNormal[v])
			}
		}
		m.Delta[v], m.DeltaN[v] = d, dn
	}
	if start < now {
		m.Last = start
	} else {
		m.Last = now - 1
	}
	m.Settled, m.Target = 0, 0
	m.Start, m.End, m.Dur = start, start+uint32(dur), dur
}

// Step is the per-draw stepper 0x5C8960 without the vertex write-out. It
// returns false when the original returns before the write-out (no change
// this call): already updated at now, or a finished blend already applied.
// The last partial step of a weighted blend (Target 0) is never applied here;
// only the catch-up of the next BlendWeights call makes it up, so the end
// pose depends on where the frames fall (original behaviour).
func (m *Morph) Step(now uint32) bool {
	if m.Last == now {
		return false
	}
	if m.MA != nil {
		m.MA.Apply(m, float32(now-m.MAStart), true, now)
	}
	if m.Settled == 0 {
		if now < m.End {
			if m.Start <= now {
				from := m.Last
				if m.Last < m.Start {
					from = m.Start
				}
				f := float32(float64(now-from) / float64(m.Dur))
				for v := range m.Cur {
					fma3(&m.Cur[v], f, m.Delta[v])
					fma3(&m.CurN[v], f, m.DeltaN[v])
				}
			}
		} else {
			if m.End <= m.Last {
				return false
			}
			m.Settled = m.Target
			if m.Settled != 0 {
				fr := &m.Frames[m.Settled-1]
				copy(m.Cur, fr.Pos)
				copy(m.CurN, fr.Normal)
			}
		}
	}
	m.Last = now
	return true
}

// MorphNormal is the write-out normal of an unskinned plane: normalize(cur
// normal). VertexType7Normal (vertex type 7) and SkinnedMorphNormal use the
// POSITION instead, two original defects that only change lighting.
func MorphNormal(n [3]float32) [3]float32 { return normalize3(n) }

// VertexType7Normal is the type-7 write-out: normal = normalize(cur position).
func VertexType7Normal(p [3]float32) [3]float32 { return normalize3(p) }

// SkinnedMorphNormal is the skinned write-out: the position transformed by
// the vertex's bone matrix, and normal = normalize(transformed position).
func SkinnedMorphNormal(bone *Affine, p [3]float32) (pos, normal [3]float32) {
	pos = bone.Apply(p)
	return pos, normalize3(pos)
}

func normalize3(v [3]float32) [3]float32 {
	l := float32(math.Sqrt(float64(float32(v[0]*v[0]) + float32(v[1]*v[1]) + float32(v[2]*v[2]))))
	if l == 0 {
		return v
	}
	return [3]float32{v[0] / l, v[1] / l, v[2] / l}
}

// MorphKey is one .MA weight key.
type MorphKey struct{ T, W float32 }

// MorphAnim is a loaded .MA: Tracks[i] is the weight curve of MDA frame i+1
// (loader 0x5CAE80 stores each track at frameIndex - 1; frames without a
// track have no keys).
type MorphAnim struct {
	Duration float32
	Tracks   [][]MorphKey
}

// Weights is 0x5CB3D0's evaluation: per track, j = last key with T <= t;
// none -> 0; j last -> its weight; otherwise (1 - f) * w[j+1] + f * w[j]
// with f = (T[j+1] - t) / (T[j+1] - T[j]). Looping wraps t with fmod; a
// non-looping t >= Duration gives every track its last key's weight.
func (a *MorphAnim) Weights(t float32, loop bool, out []float32) []float32 {
	out = out[:0]
	if !loop && a.Duration <= t {
		for _, tr := range a.Tracks {
			// The original reads keys[count-1] without a count check; a frame
			// without a track would read before a null array. [PORT] 0 here.
			w := float32(0)
			if len(tr) > 0 {
				w = tr[len(tr)-1].W
			}
			out = append(out, w)
		}
		return out
	}
	if loop && !(t < a.Duration) {
		t = float32(math.Mod(float64(t), float64(a.Duration)))
	}
	for _, tr := range a.Tracks {
		j := -1
		for k := 0; k < len(tr) && tr[k].T <= t; k++ {
			j = k
		}
		switch {
		case j < 0:
			out = append(out, 0)
		case j == len(tr)-1:
			out = append(out, tr[j].W)
		default:
			f := (tr[j+1].T - t) / (tr[j+1].T - tr[j].T)
			out = append(out, float32((1-float64(f))*float64(tr[j+1].W)+float64(f)*float64(tr[j].W)))
		}
	}
	return out
}

// Apply evaluates the weights at t and applies them with the instant set;
// skipped when the morph was already updated at now.
func (a *MorphAnim) Apply(m *Morph, t float32, loop bool, now uint32) {
	if m.Last == now {
		return
	}
	m.SetWeights(a.Weights(t, loop, nil), now)
}

// SpeechWeights parses one model field of a speech-script row [C: 0x4D1BE0
// l.130-150, 0x5C90A0, 0x7C07B0]: strtok(cell, "|") (empty tokens are
// skipped, no trimming); a token with '[' takes pct = atoi(text after '[')
// / 100.0 (integer atoi) and is cut at '[', else pct = 1.0; the rest is a
// frame NAME looked up case-insensitively among the MDA frame names (1-based,
// 0 = not found). w[idx-1] = pct, sum += pct, then w[0] += 1 - sum. The
// original writes w[-1] for an unknown name (out of bounds; skipped here,
// the pct still counts in the sum) and dereferences null for a '[' with no
// ']' (the port treats the rest of the token as the number). No shipped
// speech script uses it (i49).
//
// Reach [C i65 2]: 0x4D1BE0 runs per frame from the dialog tick 0x63B5E0
// (world update 0x4E5FC0 -> 0x63C650) only for a dialog whose speech flag
// +0x336 is 1, i.e. a dialogue entry flagged 'M' that carries a speech-script
// block (text.DialogueEntry.Speech). All 1158 shipped headers are 'N', so it
// stays unwired: a port would bind a speech player to the speaker's morph
// (unit +0x2F5, 0x4D1AF0) and tick it while the panel is opaque, and such a
// dialog completes on the speech object state +0x130 == 4, not the voice.
func SpeechWeights(field string, names []string) []float32 {
	w := make([]float32, len(names))
	var sum float32
	for _, tok := range strings.Split(field, "|") {
		if tok == "" {
			continue
		}
		pct := float32(1)
		if i := strings.IndexByte(tok, '['); i >= 0 {
			num := tok[i+1:]
			if j := strings.IndexByte(num, ']'); j >= 0 {
				num = num[:j]
			}
			pct = float32(cAtoi(num)) / 100.0
			tok = tok[:i]
		}
		idx := 0
		for k, n := range names {
			if strings.EqualFold(n, tok) {
				idx = k + 1
				break
			}
		}
		if idx > 0 {
			w[idx-1] = pct
		}
		sum += pct
	}
	if len(w) > 0 {
		w[0] += 1 - sum
	}
	return w
}

// cAtoi is the MSVC atoi: leading white space, an optional sign, then
// decimal digits up to the first other character (0 when none).
func cAtoi(s string) int {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] >= '\t' && s[i] <= '\r') {
		i++
	}
	neg := false
	if i < len(s) && (s[i] == '-' || s[i] == '+') {
		neg = s[i] == '-'
		i++
	}
	v := 0
	for ; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
		v = v*10 + int(s[i]-'0')
	}
	if neg {
		return -v
	}
	return v
}

// SpeechRowTiming is the timed set of the next speech row: start = obj+0x18
// + (rowTime - obj+0x14), dur = nextRowTime - rowTime.
func SpeechRowTiming(objStart, objBase, rowTime, nextRowTime uint32) (start uint32, dur int32) {
	return objStart + (rowTime - objBase), int32(nextRowTime - rowTime)
}
