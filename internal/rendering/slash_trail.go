package rendering

import (
	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
)

// Weapon slash trail (i70 Q2, trail object 0xAF bytes, ctor 0x687130, init
// 0x6871F0): the item type's BlurVertexCtr blade points are sampled through
// the weapon's world matrix while a melee swing runs; the samples live 150 ms
// and are drawn as a Hermite ribbon with the type's blur texture.

const (
	// SlashTrailMaxPoints is the blade point slots of a trail (+0x16 +
	// 0x18*i up to +0x8E; the sample push 0x6895C0 walks 5).
	SlashTrailMaxPoints = 5
	// SlashTrailRate is the sample rate +0x92 (60 per second): a sample is
	// taken when more than 1000/60 = 16 ms (integer) passed.
	SlashTrailRate = 60
	// SlashTrailRows is the row capacity +0x94.
	SlashTrailRows = 500
	// SlashTrailLife is the sample lifetime of the per-frame trim
	// (0x688550(0x96)).
	SlashTrailLife = 150
	// SlashTrailSwingMs is the swing duration when the start passes 0
	// (+0x9B = 0x514).
	SlashTrailSwingMs = 1300
	// SlashTrailTexture is the texture of a type without a blur texture
	// name (type +0xC5 empty).
	SlashTrailTexture = "SLASH_02"
	// slashSplit is the row split distance (0x9CF794): a sample pair whose
	// largest point distance m exceeds it gets trunc(m/2) - 1 Hermite rows.
	slashSplit float32 = 2.0
)

// trailSample is one list node (0x84 bytes): points +0, tangents +0x3C,
// stamp +0x78.
type trailSample struct {
	p     [SlashTrailMaxPoints]mgl32.Vec3
	t     [SlashTrailMaxPoints]mgl32.Vec3
	stamp uint32
}

// SlashTrail is one weapon trail. The zero value is unusable; use
// NewSlashTrail.
type SlashTrail struct {
	local [SlashTrailMaxPoints]mgl32.Vec3
	n     int
	// samples are newest first (head +0xA3 at index 0, tail +0xA7 last).
	samples []trailSample
	active  bool
	start   uint32 // +0x97 swing start clock, 0 = swing over
	dur     uint32 // +0x9B
	last    uint32 // +0x9F last sample clock
	dirty   bool   // +0x96
	// rows is +0x90: ribbon rows built; ribbon the row vertex positions
	// (n per row) and u the row texture coordinate.
	rows   int
	ribbon []mgl32.Vec3
	u      []float32
	// GPU mesh of the ribbon.
	mesh     platform.MeshID
	meshDirt bool
	verts    []float32
	idx      []uint32
}

// NewSlashTrail is a trail over the item type's blade points (BlurVertexCtr
// points from type +0xE6); nil when there are fewer than two (0x687CC0
// draws nothing for n < 2).
func NewSlashTrail(points [][3]float32) *SlashTrail {
	if len(points) < 2 {
		return nil
	}
	t := &SlashTrail{n: min(len(points), SlashTrailMaxPoints)}
	for i := 0; i < t.n; i++ {
		t.local[i] = points[i]
	}
	return t
}

// Active reports whether the trail actor is shown (+0x14).
func (t *SlashTrail) Active() bool { return t != nil && t.active }

// Start is 0x687500: clear the samples, start the swing at now for durMs
// (0 = SlashTrailSwingMs), no rows, show the trail. [PORT] the original also
// fills every ribbon row with the current blade points; with no rows built
// that ribbon is degenerate and draws nothing, so the port leaves it empty.
func (t *SlashTrail) Start(now, durMs uint32) {
	if t == nil || t.n == 0 {
		return
	}
	t.samples = t.samples[:0]
	t.start = now
	t.dur = durMs
	if t.dur == 0 {
		t.dur = SlashTrailSwingMs
	}
	t.rows = 0
	t.meshDirt = true
	t.active = true
}

// Step is the per-frame update 0x687880 at game clock now with the weapon's
// current world matrix (the item actor's mesh frame, 0x6883D0).
func (t *SlashTrail) Step(now uint32, weapon mgl32.Mat4) {
	if t == nil || !t.active {
		return
	}
	if t.start+t.dur < now {
		t.start = 0 // 0x687850
	}
	t.trim(now, SlashTrailLife)
	if t.last+uint32(1000/SlashTrailRate) < now {
		switch {
		case t.start == 0 && len(t.samples) > 2:
			t.trim(now, 1)
			t.sample(now, weapon)
			t.last = now
		case t.start == 0:
			t.trim(now, 1)
		default:
			t.sample(now, weapon)
			t.last = now
		}
	}
	if t.start == 0 && t.rows == 0 {
		t.active = false // 0x5EFDB0 hides the actor
	}
	if t.dirty {
		t.build()
	}
}

// sample is 0x6883D0 + 0x6895C0: a new head with the blade points through
// the weapon matrix, stamped now; the older neighbour's tangent becomes
// (its older neighbour - head) / 2 and the head's (older - head) / 2.
func (t *SlashTrail) sample(now uint32, weapon mgl32.Mat4) {
	if t.rows >= SlashTrailRows {
		t.trim(now, 1)
	}
	var h trailSample
	for i := 0; i < t.n; i++ {
		h.p[i] = mgl32.TransformCoordinate(t.local[i], weapon)
	}
	h.stamp = now
	t.samples = append(t.samples, trailSample{})
	copy(t.samples[1:], t.samples)
	t.samples[0] = h
	if len(t.samples) > 1 {
		nb := &t.samples[1]
		nn := nb
		if len(t.samples) > 2 {
			nn = &t.samples[2]
		}
		for i := 0; i < SlashTrailMaxPoints; i++ {
			nb.t[i] = catmullTangent(t.samples[0].p[i], nb.p[i], nn.p[i], 0)
		}
	}
	hd := &t.samples[0]
	older := hd
	if len(t.samples) > 1 {
		older = &t.samples[1]
	}
	for i := 0; i < SlashTrailMaxPoints; i++ {
		hd.t[i] = catmullTangent(hd.p[i], hd.p[i], older.p[i], 0)
	}
	t.dirty = true
}

// catmullTangent is 0x6898D0: (c - b) * (1 - k) / 2 + (b - a) * (1 + k) / 2.
func catmullTangent(a, b, c mgl32.Vec3, k float32) mgl32.Vec3 {
	return c.Sub(b).Mul((1 - k) / 2).Add(b.Sub(a).Mul((1 + k) / 2))
}

// trim is 0x688550(life): while the tail is older than now - life, a tail
// whose newer neighbour is still inside the window is moved toward it,
// tail = newer + f * (tail - newer) with f = (t_newer + life - now) /
// (t_newer - t_tail) (0x689A20), keeping its stamp, and the two tangents are
// recomputed; otherwise the tail is dropped. The clock compares are
// unsigned 32-bit like the original's.
func (t *SlashTrail) trim(now uint32, life uint32) {
	cut := now - life
	if len(t.samples) == 0 || !(t.samples[len(t.samples)-1].stamp < cut) {
		return
	}
	t.dirty = true
	if len(t.samples) == 1 {
		t.samples = t.samples[:0]
		return
	}
	for {
		ti := len(t.samples) - 1
		tail, newer := &t.samples[ti], &t.samples[ti-1]
		if cut <= newer.stamp {
			dt := int32(newer.stamp - tail.stamp)
			u := newer.stamp + life - now
			if dt == 0 || u == 0 {
				t.samples = t.samples[:ti]
				return
			}
			f := float32(u) / float32(dt)
			for i := 0; i < t.n; i++ {
				tail.p[i] = newer.p[i].Add(tail.p[i].Sub(newer.p[i]).Mul(f))
			}
			nn := newer
			if ti >= 2 {
				nn = &t.samples[ti-2]
			}
			for i := 0; i < t.n; i++ {
				newer.t[i] = catmullTangent(nn.p[i], newer.p[i], tail.p[i], 0)
			}
			for i := 0; i < t.n; i++ {
				tail.t[i] = catmullTangent(newer.p[i], tail.p[i], tail.p[i], 0)
			}
			return
		}
		t.samples = t.samples[:ti]
		if len(t.samples) <= 1 {
			return
		}
	}
}

// hermite is 0x688FD0: the cubic Hermite point at s between p0 (tangent t0)
// and p1 (tangent t1).
func hermite(p0, t0, p1, t1 mgl32.Vec3, s float32) mgl32.Vec3 {
	s2 := s * s
	s3 := s2 * s
	return p0.Mul(2*s3 - 3*s2 + 1).Add(t0.Mul(s3 - 2*s2 + s)).Add(p1.Mul(3*s2 - 2*s3)).Add(t1.Mul(s3 - s2))
}

// build is 0x6889C0: one row per sample from the newest; with the subdivide
// flag (+0x15 = 1) a pair whose largest point distance m exceeds slashSplit
// gets k = trunc(m/2) - 1 Hermite rows at s = 1/k, 2/k, ... below 1 (float
// accumulation); rows stop at SlashTrailRows. Row r has u = r / rows.
func (t *SlashTrail) build() {
	t.rows = 0
	t.ribbon = t.ribbon[:0]
	t.u = t.u[:0]
	t.dirty = false
	t.meshDirt = true
	if len(t.samples) == 0 {
		return
	}
	addRow := func(row func(i int) mgl32.Vec3) {
		for i := 0; i < t.n; i++ {
			t.ribbon = append(t.ribbon, row(i))
		}
		t.rows++
	}
outer:
	for c := range t.samples {
		cur := &t.samples[c]
		addRow(func(i int) mgl32.Vec3 { return cur.p[i] })
		if c+1 < len(t.samples) {
			nxt := &t.samples[c+1]
			var m float32
			for i := 0; i < t.n; i++ {
				m = max(m, cur.p[i].Sub(nxt.p[i]).Len())
			}
			if !(m > slashSplit) {
				continue // dis 0x688B57: back to the loop head, no cap test
			}
			k := int32(m/slashSplit) - 1 // __ftol(m / 2.0) - 1 (dis 0x688B5E..0x688B6C)
			if k <= 0 {
				continue
			}
			step := 1 / float32(k)
			for s := step; s < 1; s += step {
				addRow(func(i int) mgl32.Vec3 { return hermite(cur.p[i], cur.t[i], nxt.p[i], nxt.t[i], s) })
				if t.rows >= SlashTrailRows {
					break outer
				}
			}
		}
		if t.rows >= SlashTrailRows {
			break
		}
	}
	for r := 0; r < t.rows; r++ {
		t.u = append(t.u, float32(r)/float32(t.rows))
	}
}

// AppendPlane appends the ribbon plane (0x687CC0) to out when the trail is
// shown and has rows: vertices pos, white, u = row / rows, v = 1 - i/(n-1);
// per row r and column i the triangles (r,i), (r,i+1), (r+1,i) and (r,i+1),
// (r+1,i+1), (r+1,i). The material is SlashTrailMaterial with texture tex.
// [PORT] the original also draws the rows past the last one as copies of
// it (zero-area triangles, no pixel); the port leaves them out. RS 7 keeps
// Z writes on; the port's transparent pass draws without them (additive
// ribbon drawn after the opaque scene, so only later transparent planes
// could differ).
func (t *SlashTrail) AppendPlane(out []RenderPlane, sc *Scene, tex platform.TextureID) []RenderPlane {
	if t == nil || !t.active || t.rows < 2 || sc == nil {
		return out
	}
	if t.meshDirt || t.mesh == 0 {
		t.upload(sc)
	}
	m := SlashTrailMaterial()
	st, _ := DecodeRS(m.RS)
	return append(out, RenderPlane{
		Name:        "slash_trail",
		Type:        PlaneOther,
		Mesh:        t.mesh,
		Model:       mgl32.Ident4(),
		Diffuse:     [4]float32{1, 1, 1, 1},
		Tex0:        tex,
		Transparent: m.Layer == PassTransparent,
		AlphaTest:   st.AlphaTest,
		AlphaRef:    AlphaRef(m.Flags),
		DoubleSided: m.Flags&FlagCullNone != 0,
		Unlit:       !st.Lighting,
		Blend:       [2]uint8{uint8(st.SrcBlend), uint8(st.DstBlend)},
		Combine:     m.Combine,
	})
}

// upload writes the ribbon into the trail's dynamic mesh.
func (t *SlashTrail) upload(sc *Scene) {
	n := t.n
	t.verts = t.verts[:0]
	for r := 0; r < t.rows; r++ {
		for i := 0; i < n; i++ {
			p := t.ribbon[r*n+i]
			v := 1 - float32(i)/float32(n-1)
			t.verts = append(t.verts, p[0], p[1], p[2], 0, 0, 1, t.u[r], v, 1, 1, 1, 1)
		}
	}
	t.idx = t.idx[:0]
	for r := 0; r+1 < t.rows; r++ {
		for i := 0; i+1 < n; i++ {
			a, b := uint32(r*n+i), uint32(r*n+i+1)
			c, d := uint32((r+1)*n+i), uint32((r+1)*n+i+1)
			t.idx = append(t.idx, a, b, c, b, d, c)
		}
	}
	dev := sc.State.Device()
	vb := floatsToBytes(t.verts)
	if t.mesh == 0 {
		t.mesh = dev.CreateMesh(vb, StandardVertexLayout, t.idx, true)
		sc.TrackMesh(t.mesh)
	} else {
		dev.UpdateMesh(t.mesh, vb, t.idx)
	}
	t.meshDirt = false
}
