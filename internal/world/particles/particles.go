// Package particles simulates the particle systems of script\pscript\*.txt
// (doc 04 §4.5, doc 06 §6) inside the simulation tick: system → event
// sequences (emitters) → particles. All random values come from the caller's
// Cosmetic stream (doc 07 §4), so particles never disturb gameplay rolls and
// a fixed seed replays identically.
//
// The scripts' fields are decoded [C]; how the original engine applies them
// is mostly settled in i47 / i55 Q7. [PORT] the model used here:
//   - an event sequence starts TimeDelay seconds after the system;
//   - it emits EmitRate particles per second (rate sampled when it starts),
//     at most NumParticles alive at once; Loop 0 stops after NumParticles have
//     been emitted, Loop 1 (and scripts without a Loop line) keep emitting;
//   - a particle spawns at position + Offset + EmitRadius sample with the
//     Initial values, lives LifeTime seconds and is accelerated by Gravity;
//   - "Fade So At t" keyframes interpolate linearly over the normalised age
//     from the initial value (at t = 0 unless a key is given there);
//     velocity keys replace the integrated velocity;
//   - Has_Rotation orbits particles about position + Rotation_Center around
//     Rotation_Axis at Rotation_Speed rad/s; SelfRotation spins the sprite at
//     SelfRotSpeed rad/s; TextureNumber frames advance every TexturePeriod s.
package particles

import (
	"math"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/resources"
)

// Particle is one live particle.
type Particle struct {
	Pos, Vel  [3]float32
	Age, Life float32
	Size      float32
	Color     [4]float32 // 0–255
	Spin      float32    // sprite rotation, radians
	spinSpeed float32
	orbit     float32 // orbit speed, rad/s
	size0     float32
	color0    [4]float32
	vel0      [3]float32
	sizeKeys  []float32
	colorKeys [][4]float32
	velKeys   [][3]float32
}

type sequence struct {
	def     *resources.PEventSequence
	started bool
	stopped bool
	rate    float32
	pending float32
	emitted int
	elapsed float32
	live    []Particle
}

// System is one running particle-system instance.
type System struct {
	Def *resources.ParticleSystem
	// Position is the system's world position (the script's Position is an
	// offset added to it).
	Position [3]float32
	Time     float32
	seqs     []*sequence
	stopped  bool
}

// New starts an instance of def at pos.
func New(def *resources.ParticleSystem, pos [3]float32) *System {
	s := &System{Def: def, Position: pos}
	for i := range def.Sequences {
		s.seqs = append(s.seqs, &sequence{def: &def.Sequences[i]})
	}
	return s
}

// Stop ends emission; live particles finish their lives.
func (s *System) Stop() { s.stopped = true }

// Done reports whether the system has stopped emitting and has no live
// particles.
func (s *System) Done() bool {
	for _, q := range s.seqs {
		if len(q.live) > 0 || (!s.stopped && !q.stopped) {
			return false
		}
	}
	return true
}

// Count returns the number of live particles.
func (s *System) Count() int {
	n := 0
	for _, q := range s.seqs {
		n += len(q.live)
	}
	return n
}

func sample(sc resources.PScalar, r *rng.LCG) float32 {
	if sc.Const() {
		return sc.Min
	}
	return sc.Min + float32((sc.Max-sc.Min)*r.Float32())
}

func sampleVec(v resources.PVec3, r *rng.LCG) [3]float32 {
	return [3]float32{sample(v[0], r), sample(v[1], r), sample(v[2], r)}
}

func sampleColor(c resources.PColor, r *rng.LCG) [4]float32 {
	return [4]float32{sample(c[0], r), sample(c[1], r), sample(c[2], r), sample(c[3], r)}
}

func constVec(v resources.PVec3) [3]float32 { return [3]float32{v[0].Min, v[1].Min, v[2].Min} }

// Step advances the system by dt seconds, drawing random values from cos.
func (s *System) Step(dt float32, cos *rng.LCG) {
	s.Time += dt
	base := s.Position
	off := constVec(s.Def.Position)
	for k := range base {
		base[k] += off[k]
	}
	for _, q := range s.seqs {
		d := q.def
		if !q.started && !s.stopped && s.Time >= d.TimeDelay {
			q.started = true
			q.rate = sample(d.EmitRate, cos)
		}
		if q.started {
			q.elapsed += dt
		}
		// Update live particles.
		kept := q.live[:0]
		for _, p := range q.live {
			p.Age += dt
			if p.Age >= p.Life {
				continue
			}
			t := p.Age / p.Life
			if len(p.velKeys) > 0 {
				p.Vel = lerpVecKeys(d.VelocityKeys, p.velKeys, p.vel0, t)
			} else {
				g := constVec(d.Gravity)
				for k := range p.Vel {
					p.Vel[k] += float32(g[k] * dt)
				}
			}
			for k := range p.Pos {
				p.Pos[k] += float32(p.Vel[k] * dt)
			}
			if d.HasRotation != 0 && p.orbit != 0 {
				c := constVec(d.RotationCenter)
				for k := range c {
					c[k] += base[k]
				}
				p.Pos = rotateAbout(p.Pos, c, constVec(d.RotationAxis), p.orbit*dt)
			}
			if d.SelfRotation != 0 {
				p.Spin += float32(p.spinSpeed * dt)
			}
			p.Size = lerpScalarKeys(d.SizeKeys, p.sizeKeys, p.size0, t)
			p.Color = lerpColorKeys(d.ColorKeys, p.colorKeys, p.color0, t)
			kept = append(kept, p)
		}
		q.live = kept

		// Emit.
		if !q.started || q.stopped || s.stopped {
			continue
		}
		q.pending += float32(q.rate * dt)
		for q.pending >= 1 {
			q.pending--
			if d.NumParticles > 0 && len(q.live) >= d.NumParticles {
				q.pending = 0
				break
			}
			if d.HasLoop && d.Loop == 0 && d.NumParticles > 0 && q.emitted >= d.NumParticles {
				q.stopped = true
				break
			}
			q.live = append(q.live, spawn(d, base, cos))
			q.emitted++
		}
		if d.HasLoop && d.Loop == 0 && d.NumParticles > 0 && q.emitted >= d.NumParticles {
			q.stopped = true
		}
	}
}

func spawn(d *resources.PEventSequence, base [3]float32, cos *rng.LCG) Particle {
	p := Particle{Life: sample(d.LifeTime, cos)}
	if p.Life <= 0 {
		p.Life = 0.001
	}
	off := constVec(d.Offset)
	r := sampleVec(d.EmitRadius, cos)
	for k := range p.Pos {
		p.Pos[k] = base[k] + off[k] + r[k]
	}
	p.vel0 = sampleVec(d.InitialVelocity, cos)
	p.Vel = p.vel0
	p.size0 = sample(d.InitialSize, cos)
	p.Size = p.size0
	p.color0 = sampleColor(d.InitialColor, cos)
	p.Color = p.color0
	if d.SelfRotation != 0 {
		p.spinSpeed = sample(d.SelfRotSpeed, cos)
	}
	if d.HasRotation != 0 {
		p.orbit = sample(d.RotationSpeed, cos)
	}
	for _, k := range d.SizeKeys {
		p.sizeKeys = append(p.sizeKeys, sample(k.Scalar, cos))
	}
	for _, k := range d.ColorKeys {
		p.colorKeys = append(p.colorKeys, sampleColor(k.Color, cos))
	}
	for _, k := range d.VelocityKeys {
		p.velKeys = append(p.velKeys, sampleVec(k.Vec, cos))
	}
	return p
}

// keySpan finds the segment of keys around t, treating the initial value as
// a key at t = 0 when the first key starts later. It returns the indices
// (−1 = initial value) and the blend factor.
func keySpan(keys []resources.PKey, t float32) (a, b int, f float32) {
	a, b = -1, -1
	at := float32(0)
	for i, k := range keys {
		if k.T <= t {
			a, at = i, k.T
			continue
		}
		b = i
		if k.T > at {
			f = (t - at) / (k.T - at)
		}
		return a, b, f
	}
	return a, a, 0
}

func lerpScalarKeys(keys []resources.PKey, vals []float32, v0 float32, t float32) float32 {
	if len(keys) == 0 {
		return v0
	}
	a, b, f := keySpan(keys, t)
	va, vb := v0, v0
	if a >= 0 {
		va = vals[a]
	}
	if b >= 0 {
		vb = vals[b]
	} else {
		vb = va
	}
	return va + float32((vb-va)*f)
}

func lerpColorKeys(keys []resources.PKey, vals [][4]float32, v0 [4]float32, t float32) [4]float32 {
	if len(keys) == 0 {
		return v0
	}
	a, b, f := keySpan(keys, t)
	va, vb := v0, v0
	if a >= 0 {
		va = vals[a]
	}
	if b >= 0 {
		vb = vals[b]
	} else {
		vb = va
	}
	var out [4]float32
	for k := range out {
		out[k] = va[k] + float32((vb[k]-va[k])*f)
	}
	return out
}

func lerpVecKeys(keys []resources.PKey, vals [][3]float32, v0 [3]float32, t float32) [3]float32 {
	a, b, f := keySpan(keys, t)
	va, vb := v0, v0
	if a >= 0 {
		va = vals[a]
	}
	if b >= 0 {
		vb = vals[b]
	} else {
		vb = va
	}
	var out [3]float32
	for k := range out {
		out[k] = va[k] + float32((vb[k]-va[k])*f)
	}
	return out
}

// rotateAbout rotates p about the axis through c by angle radians (Rodrigues).
func rotateAbout(p, c, axis [3]float32, angle float32) [3]float32 {
	ax, ay, az := float64(axis[0]), float64(axis[1]), float64(axis[2])
	n := math.Sqrt(ax*ax + ay*ay + az*az)
	if n == 0 {
		return p
	}
	ax, ay, az = ax/n, ay/n, az/n
	vx, vy, vz := float64(p[0]-c[0]), float64(p[1]-c[1]), float64(p[2]-c[2])
	cs, sn := math.Cos(float64(angle)), math.Sin(float64(angle))
	dot := ax*vx + ay*vy + az*vz
	cx, cy, cz := ay*vz-az*vy, az*vx-ax*vz, ax*vy-ay*vx
	rx := vx*cs + cx*sn + ax*dot*(1-cs)
	ry := vy*cs + cy*sn + ay*dot*(1-cs)
	rz := vz*cs + cz*sn + az*dot*(1-cs)
	return [3]float32{c[0] + float32(rx), c[1] + float32(ry), c[2] + float32(rz)}
}

// Billboard is one particle prepared for drawing.
type Billboard struct {
	Pos      [3]float32
	Size     float32
	Color    [4]float32 // 0–1
	Rotation float32
	Texture  string // pscript texture name (texture\…), or Model for IsSmo sequences
	Model    bool
	Frame    int // texture-animation frame (0-based)
	// SrcBlend and DstBlend are the system's D3D blend enums.
	SrcBlend, DstBlend int
}

// Billboards appends the system's live particles to out.
func (s *System) Billboards(out []Billboard) []Billboard {
	for _, q := range s.seqs {
		d := q.def
		tex, model := d.Texture, false
		if d.IsSmo != 0 && d.Model != "" {
			tex, model = d.Model, true
		}
		for _, p := range q.live {
			b := Billboard{
				Pos: p.Pos, Size: p.Size, Rotation: p.Spin, Texture: tex, Model: model,
				SrcBlend: s.Def.SourceBlending, DstBlend: s.Def.DestBlending,
			}
			for k := range b.Color {
				b.Color[k] = clamp01(p.Color[k] / 255)
			}
			if d.TextureNumber > 1 && d.TexturePeriod > 0 {
				b.Frame = int(p.Age/d.TexturePeriod) % d.TextureNumber
			}
			out = append(out, b)
		}
	}
	return out
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
