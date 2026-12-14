package rendering

import (
	"math"
	"sort"
	"strings"

	"joanofarc/internal/resources"
)

// Particle simulation of the pscript emitters (i47, i30c Gap 2): the
// per-sequence definition E, the per-sequence instance I and the particle P
// of 0x681070 (spawn), 0x662F60 (particle update), 0x681B10 (event walk) and
// 0x67F380 (emitter update). Random values come from the caller's Rand15.
// The original passes the gameplay generator 0xA45FA8 at every site; the
// port passes a private cosmetic stream (see i47 section 1).

// PEventKind is the event class of 0x677730 used by the shipped scripts.
type PEventKind uint8

const (
	PEvSize PEventKind = iota
	PEvColor
	PEvVelocity
)

// PEvent is one compiled "Initial" / "Fade So At t" statement.
type PEvent struct {
	Kind PEventKind
	T    float32 // event+0x11, seconds of particle event time (P+0x10)
	Fade bool    // event+0x8: a fade event does not snap the value
	// Next is the index of the first later event of the same kind with the
	// fade flag (0x680F70), -1 for none.
	Next int
	// Min, Max: Size uses [0]; Velocity [0..2]; Color the bytes R, G, B, A.
	Min, Max [4]float32
}

// PEmitterDef is one EventSequence compiled to the fields the original
// reads (E+offset in the comments).
type PEmitterDef struct {
	Name        string
	Life        [2]float32    // E+0x01 / +0x05
	Rate        [2]float32    // E+0x09 / +0x0D
	Radius      [2][3]float32 // E+0x31.. min, E+0x3D.. max
	Gravity     [2][3]float32 // E+0x49.. min, E+0x55.. max (per-frame velocity noise)
	Mode        uint8         // E+0x69 FollowCamera (quad mode)
	Axis        [3]float32    // E+0x6A Orientation
	OriR        float32       // E+0x76
	Offset      [3]float32    // E+0x7A
	DelayMs     float32       // E+0x86 = TimeDelay * 1000
	Spin        bool          // E+0x8A SelfRotation
	SpinAxis    [3]float32    // E+0x8B
	SpinSpeed   [2]float32    // E+0x97 / +0x9B
	Orbit       bool          // E+0x9F Has_Rotation
	OrbitSpeed  [2]float32    // E+0xA0 / +0xA4
	OrbitCenter [3]float32    // E+0xA8
	OrbitAxis   [3]float32    // E+0xB4
	Texture     string        // E+0xE1
	RChange     bool          // E+0x123
	Period      float32       // E+0x124
	Frames      int           // E+0x128
	MaxLive     int           // E+0x134 NumParticles
	Loop        bool          // E+0x138: counts spawns and stops at MaxLive
	IsSmo       bool          // E+0x13C model particles
	Model       string        // E+0x141
	// SmoYaw is the yaw (+0xFE) the spawn 0x681070 gives each model
	// particle actor from Axis and OriR (SmoAngles); only read when IsSmo.
	SmoYaw float32
	Events []PEvent
}

// PSystemDef is one compiled script\pscript file.
type PSystemDef struct {
	Name     string
	Position [3]float32 // [H] added to the spawn origin (i57 r16)
	Src, Dst uint8      // D3DBLEND of SourceBlending / DestBlending
	Seqs     []PEmitterDef
}

func scal(s resources.PScalar) [2]float32 { return [2]float32{s.Min, s.Max} }

func vecMinMax(v resources.PVec3) (lo, hi [3]float32) {
	for i := range v {
		lo[i], hi[i] = v[i].Min, v[i].Max
	}
	return lo, hi
}

func vecConst(v resources.PVec3) [3]float32 { lo, _ := vecMinMax(v); return lo }

// CompileParticleSystem converts a parsed script. Events are ordered by
// time, stable within the file order Velocity, Size, Color initials then the
// colour, size and velocity fades [H: the original sorts with qsort on
// 0x681C50, whose order for equal times is not reproduced].
func CompileParticleSystem(ps *resources.ParticleSystem) *PSystemDef {
	d := &PSystemDef{Name: ps.Name, Position: vecConst(ps.Position),
		Src: uint8(ps.SourceBlending), Dst: uint8(ps.DestBlending)}
	for i := range ps.Sequences {
		q := &ps.Sequences[i]
		e := PEmitterDef{
			Name: q.Name, Life: scal(q.LifeTime), Rate: scal(q.EmitRate),
			Mode: uint8(q.FollowCamera), Axis: vecConst(q.Orientation), OriR: q.OriR,
			Offset: vecConst(q.Offset), DelayMs: q.TimeDelay * 1000,
			Spin: q.SelfRotation != 0, SpinAxis: vecConst(q.SelfRotAxis), SpinSpeed: scal(q.SelfRotSpeed),
			Orbit: q.HasRotation != 0, OrbitSpeed: scal(q.RotationSpeed),
			OrbitCenter: vecConst(q.RotationCenter), OrbitAxis: vecConst(q.RotationAxis),
			Texture: strings.TrimSpace(q.Texture), RChange: q.RChange != 0, Period: q.TexturePeriod,
			Frames: q.TextureNumber, MaxLive: q.NumParticles, Loop: q.Loop != 0,
			IsSmo: q.IsSmo != 0, Model: strings.TrimSpace(q.Model),
		}
		if e.IsSmo {
			e.SmoYaw, _, _ = SmoAngles(e.Axis, e.OriR)
		}
		e.Radius[0], e.Radius[1] = vecMinMax(q.EmitRadius)
		e.Gravity[0], e.Gravity[1] = vecMinMax(q.Gravity)
		ev := []PEvent{vecEvent(q.InitialVelocity, 0, false), scalarEvent(q.InitialSize, 0, false), colorEvent(q.InitialColor, 0, false)}
		for _, k := range q.ColorKeys {
			ev = append(ev, colorEvent(k.Color, k.T, true))
		}
		for _, k := range q.SizeKeys {
			ev = append(ev, scalarEvent(k.Scalar, k.T, true))
		}
		for _, k := range q.VelocityKeys {
			ev = append(ev, vecEvent(k.Vec, k.T, true))
		}
		sort.SliceStable(ev, func(a, b int) bool { return ev[a].T < ev[b].T })
		// 0x680F70: next = first later event of the same kind with the fade
		// flag (same-kind non-fade events in between are skipped).
		for a := range ev {
			ev[a].Next = -1
			for b := a + 1; b < len(ev); b++ {
				if ev[b].Kind == ev[a].Kind && ev[b].Fade {
					ev[a].Next = b
					break
				}
			}
		}
		e.Events = ev
		d.Seqs = append(d.Seqs, e)
	}
	return d
}

func scalarEvent(s resources.PScalar, t float32, fade bool) PEvent {
	return PEvent{Kind: PEvSize, T: t, Fade: fade, Min: [4]float32{s.Min}, Max: [4]float32{s.Max}}
}

func vecEvent(v resources.PVec3, t float32, fade bool) PEvent {
	e := PEvent{Kind: PEvVelocity, T: t, Fade: fade}
	for i := range v {
		e.Min[i], e.Max[i] = v[i].Min, v[i].Max
	}
	return e
}

func colorEvent(c resources.PColor, t float32, fade bool) PEvent {
	e := PEvent{Kind: PEvColor, T: t, Fade: fade}
	for i := range c {
		// The event stores bytes (0x67D050); out-of-range script values wrap
		// like the original's byte store [H: the parser's clamp not read].
		e.Min[i], e.Max[i] = float32(uint8(int32(c[i].Min))), float32(uint8(int32(c[i].Max)))
	}
	return e
}

// Particle is one live particle (P+offset in the comments).
type Particle struct {
	Life, Age float32    // +0x04, +0x08
	Pre       float32    // +0x0C pre-warm time
	EvT       float32    // +0x10 event time
	Size      float32    // +0x1C
	SizeRate  float32    // +0x20
	RGBA      [4]uint8   // +0x24..+0x27
	CRate     [4]float32 // +0x28..+0x34
	Orbit     float32    // +0x38
	OrbitRate float32    // +0x3C
	Angle     float32    // +0x40 quad spin
	AngleRate float32    // +0x44
	Off       [3]float32 // +0x48
	Pos       [3]float32 // +0x54
	Vel       [3]float32 // +0x60
	Acc       [3]float32 // +0x6C
	Ev        int        // +0x78 next event index
	TexT      float32    // +0x7A
	Frame     int16      // +0x7E
	live      bool
}

// PEmitter is one sequence instance: the particle slot pool (capacity
// MaxLive) and the emission state I. The pool is the dynarray of spawn
// 0x663800 -> 0x5857A0: a new particle pops the most recently freed slot
// from the free stack (+0x1D, depth +0x25), else takes slot ++count; the
// free 0x663850 -> 0x5858C0 pushes the slot [C i56 D32]. Slots are reused
// last freed first.
type PEmitter struct {
	Def      *PEmitterDef
	slots    []Particle
	free     []int32 // freed slots, the last pushed on top
	used     int     // slots handed out so far (the dynarray count)
	live     int
	finished bool    // I+0x2E
	count    int     // I+0x32 spawns of a Loop sequence
	startMs  uint32  // I+0x36
	frac     float32 // I+0x3A
}

// NewPEmitter makes an instance of def with its pool preallocated.
func NewPEmitter(def *PEmitterDef) *PEmitter {
	n := max(def.MaxLive, 0)
	return &PEmitter{Def: def, slots: make([]Particle, n), free: make([]int32, 0, n)}
}

// Start is 0x677250: emission (re)starts at nowMs.
func (m *PEmitter) Start(nowMs uint32) { m.finished, m.startMs = false, nowMs }

// Stop is 0x6771C0: no more emission; live particles finish their lives.
func (m *PEmitter) Stop() { m.finished = true }

// Clear is the instance part of 0x677120: every live particle is deleted
// (0x663740, slots freed in index order [H: the list walk order]) and
// emission stops (+0x2E = 1).
func (m *PEmitter) Clear() {
	for i := range m.slots {
		if m.slots[i].live {
			m.slots[i].live = false
			m.free = append(m.free, int32(i))
		}
	}
	m.live, m.finished = 0, true
}

// Live returns the number of live particles.
func (m *PEmitter) Live() int { return m.live }

// Slots returns the pool (check Alive).
func (m *PEmitter) Slots() []Particle { return m.slots }

// Alive reports whether the slot holds a live particle.
func (p *Particle) Alive() bool { return p.live }

func randV3(g Rand15, lo, hi [3]float32) [3]float32 {
	return [3]float32{float32(randF(g, lo[0], hi[0])), float32(randF(g, lo[1], hi[1])), float32(randF(g, lo[2], hi[2]))}
}

// spawn is 0x681070 for a particle at (x, y, z); dt is the frame step (the
// pre-warm range). follow is the system follow mode (3 and 4 put the spawn
// point into the offset).
func (m *PEmitter) spawn(at [3]float32, dt float32, follow uint8, g Rand15) {
	var slot int
	switch {
	case len(m.free) > 0:
		slot = int(m.free[len(m.free)-1])
		m.free = m.free[:len(m.free)-1]
	case m.used < len(m.slots):
		slot = m.used
		m.used++
	default:
		return
	}
	e := m.Def
	p := &m.slots[slot]
	*p = Particle{live: true}
	m.live++
	p.Life = float32(randF(g, e.Life[0], e.Life[1]))
	r := randV3(g, e.Radius[0], e.Radius[1])
	for k := range p.Off {
		p.Off[k] = r[k] + e.Offset[k]
	}
	if follow == 3 || follow == 4 {
		for k := range p.Off {
			p.Off[k] += at[k]
		}
		p.Pos = p.Off
	} else {
		for k := range p.Pos {
			p.Pos[k] = at[k] + p.Off[k]
		}
	}
	// E+0x19..+0x2D: a sequence velocity range no shipped key sets (zero);
	// drawn for the stream order, then overwritten by the Initial event.
	p.Vel = randV3(g, [3]float32{}, [3]float32{})
	p.OrbitRate = float32(randF(g, e.OrbitSpeed[0], e.OrbitSpeed[1]))
	p.AngleRate = float32(randF(g, e.SpinSpeed[0], e.SpinSpeed[1]))
	if p.Life != 0 {
		// FUN_007B2920 is the CRT two-argument math dispatcher: fmod [S].
		p.Pre = float32(math.Mod(randF(g, 0, dt), float64(p.Life)))
	}
	i := 0
	for i < len(e.Events) && e.Events[i].T <= p.EvT {
		applyEvent(e, i, p, g)
		i++
	}
	p.Ev = i
}

func eventSize(ev *PEvent, g Rand15) float32 { return float32(randF(g, ev.Min[0], ev.Max[0])) }

func eventVel(ev *PEvent, g Rand15) [3]float32 {
	return [3]float32{float32(randF(g, ev.Min[0], ev.Max[0])), float32(randF(g, ev.Min[1], ev.Max[1])), float32(randF(g, ev.Min[2], ev.Max[2]))}
}

// eventColor is the colour draw of 0x67DAA0: one weight w = rand(256)
// shared by R, G and B, (min*w + max*(256-w)) >> 8, alpha randInt(min, max).
func eventColor(ev *PEvent, g Rand15) [4]uint8 {
	w := randRange(g, 0x100)
	var c [4]uint8
	for k := 0; k < 3; k++ {
		c[k] = uint8((uint32(ev.Min[k])*w + uint32(ev.Max[k])*(0x100-w)) >> 8)
	}
	c[3] = uint8(randInt(g, int32(ev.Min[3]), int32(ev.Max[3])))
	return c
}

// applyEvent is the vtable+4 apply of the SIZE (0x67D9A0), COLOR (0x67DAA0)
// and VELOCITY (0x67E210) events: a non-fade event snaps the value, then the
// rate is set toward a fresh draw of the next fade event of the kind over
// the time between the two events (a zero span counts as 1 s).
func applyEvent(e *PEmitterDef, i int, p *Particle, g Rand15) {
	ev := &e.Events[i]
	var nx *PEvent
	span := float32(1)
	if ev.Next >= 0 {
		nx = &e.Events[ev.Next]
		if s := nx.T - ev.T; s != 0 {
			span = s
		}
	}
	switch ev.Kind {
	case PEvSize:
		if !ev.Fade {
			p.Size = eventSize(ev, g)
		}
		p.SizeRate = 0
		if nx != nil {
			p.SizeRate = (eventSize(nx, g) - p.Size) / span
		}
	case PEvColor:
		if !ev.Fade {
			p.RGBA = eventColor(ev, g)
		}
		p.CRate = [4]float32{}
		if nx != nil {
			c := eventColor(nx, g)
			for k := range c {
				p.CRate[k] = float32(int32(c[k])-int32(p.RGBA[k])) / span
			}
		}
	case PEvVelocity:
		if !ev.Fade {
			p.Vel = eventVel(ev, g)
		}
		p.Acc = [3]float32{}
		if nx != nil {
			v := eventVel(nx, g)
			for k := range v {
				p.Acc[k] = (v[k] - p.Vel[k]) / span
			}
		}
	}
}

// walkEvents is 0x681B10: apply every pending event whose time has come.
func walkEvents(e *PEmitterDef, p *Particle, g Rand15) {
	i := p.Ev
	for i < len(e.Events) && e.Events[i].T <= p.EvT {
		applyEvent(e, i, p, g)
		i++
	}
	p.Ev = i
}

// isqrt is 0x590340 (integer square root, floor).
func isqrt(n int32) int32 {
	if n <= 0 {
		return 0
	}
	r := int32(math.Sqrt(float64(n)))
	for r*r > n {
		r--
	}
	for (r+1)*(r+1) <= n {
		r++
	}
	return r
}

func colourStep(b uint8, rate, dt float32) uint8 {
	v := dt*rate + float32(b)
	switch {
	case v >= 255:
		return 255
	case v > 0:
		return uint8(int32(v))
	}
	return 0
}

// updateParticle is 0x662F60; it returns false when the particle died. smo
// marks a model particle (IsSmo) whose actor has the yaw yaw.
func updateParticle(p *Particle, dt float32, at, delta [3]float32, follow uint8, smo bool, yaw float32) bool {
	if p.Pre > 0 {
		dt += p.Pre
		p.Pre = 0
	}
	p.Age += dt
	p.EvT += dt
	if !(p.Age < p.Life) {
		return false
	}
	for k := range p.Off {
		p.Off[k] += dt * p.Vel[k]
	}
	if follow == 0 {
		for k := range p.Pos {
			p.Pos[k] += dt * p.Vel[k]
		}
	} else {
		d := float32(1)
		if follow != 3 {
			sq := delta[0]*delta[0] + delta[1]*delta[1] + delta[2]*delta[2]
			d = float32(min(max(float64(float32(isqrt(ftol(float64(sq)))))*10, 1), 40))
		}
		for k := range p.Off {
			p.Off[k] += delta[k] / d
		}
		off := p.Off
		if smo {
			// A model particle (actor +0x18 set) places its actor at the
			// offset turned by RotZ(actor yaw +0xFE) (0x5AC7E0, 0x60BC50 =
			// RotZ 0x767085, point_transform); the stored offset stays
			// unturned (0x662F60 l.74-95) [C i55 Q7].
			s, c := math.Sincos(float64(yaw))
			sn, cs := float32(s), float32(c)
			off = [3]float32{off[0]*cs - off[1]*sn, off[0]*sn + off[1]*cs, off[2]}
		}
		for k := range p.Pos {
			p.Pos[k] = at[k] + off[k]
		}
	}
	p.Size += dt * p.SizeRate
	for k := range p.RGBA {
		p.RGBA[k] = colourStep(p.RGBA[k], p.CRate[k], dt)
	}
	for k := range p.Vel {
		p.Vel[k] += dt * p.Acc[k]
	}
	return true
}

const twoPi32 = float32(2 * math.Pi)

// Update is 0x67F380 for one tick: dt seconds, nowMs the game clock, at the
// emitter position, delta its movement this tick, follow the system follow
// mode (0 free: particles integrate in world space).
func (m *PEmitter) Update(dt float32, nowMs uint32, at, delta [3]float32, follow uint8, g Rand15) {
	e := m.Def
	for i := len(m.slots) - 1; i >= 0; i-- {
		p := &m.slots[i]
		if !p.live {
			continue
		}
		if !updateParticle(p, dt, at, delta, follow, e.IsSmo, e.SmoYaw) {
			p.live = false
			m.live--
			m.free = append(m.free, int32(i))
			continue
		}
		if e.Frames > 1 && !e.IsSmo {
			if dt+p.TexT < e.Period {
				p.TexT += dt
			} else {
				if e.RChange {
					p.Frame = int16(randRange(g, uint32(e.Frames)))
				} else {
					p.Frame = int16((int(p.Frame) + 1) % e.Frames)
				}
				p.TexT = 0
			}
		}
		n := randV3(g, e.Gravity[0], e.Gravity[1])
		for k := range p.Vel {
			p.Vel[k] += dt * n[k]
		}
		if e.Orbit {
			p.Orbit += dt * p.OrbitRate * 360.0 * 0.017453292
			if p.Orbit <= -twoPi32 {
				p.Orbit += twoPi32
			}
			if twoPi32 <= p.Orbit {
				p.Orbit -= twoPi32
			}
			// The cumulative angle is applied to the current position every
			// frame (0x60BCA0 with P+0x38), about E+0xB4 through at + E+0xA8.
			pv := vAdd(e.OrbitCenter, at)
			p.Pos = vAdd(axisRot(vSub(p.Pos, pv), e.OrbitAxis, p.Orbit), pv)
		}
		walkEvents(e, p, g)
	}
	if m.finished || float32(m.startMs)+e.DelayMs > float32(nowMs) {
		return
	}
	rate := float32(randF(g, e.Rate[0], e.Rate[1]))
	n := ftol(float64(rate * dt))
	m.frac += rate*dt - float32(n)
	if m.frac > 1 {
		k := ftol(float64(m.frac))
		n += k
		m.frac -= float32(k)
	}
	for i := int32(0); i < n; i++ {
		if m.live >= e.MaxLive {
			return
		}
		pos := at
		if follow == 3 || follow == 4 {
			for k := range pos {
				pos[k] = float32(i)*delta[k]/float32(n) + at[k]
			}
		}
		m.spawn(pos, dt, follow, g)
		if e.Loop {
			m.count++
		}
		if m.count >= e.MaxLive && e.Loop && !m.finished {
			m.finished = true
			return
		}
	}
}

// Bounds returns the box of the live particle centres grown by the largest
// half size; ok is false without live particles.
func (m *PEmitter) Bounds() (lo, hi [3]float32, ok bool) {
	var half float32
	for i := range m.slots {
		p := &m.slots[i]
		if !p.live {
			continue
		}
		if !ok {
			lo, hi, ok = p.Pos, p.Pos, true
		}
		for k := range p.Pos {
			lo[k] = min(lo[k], p.Pos[k])
			hi[k] = max(hi[k], p.Pos[k])
		}
		half = max(half, p.Size*0.5)
	}
	for k := range lo {
		lo[k] -= half
		hi[k] += half
	}
	return lo, hi, ok
}

// QuadIns appends the live particles as quad builder input in slot order,
// ascending like the draw loop of 0x67FAF0 (l.258 walks 1..count) [S i55 Q8].
func (m *PEmitter) QuadIns(out []ParticleQuadIn) []ParticleQuadIn {
	for i := range m.slots {
		p := &m.slots[i]
		if !p.live {
			continue
		}
		out = append(out, ParticleQuadIn{Pos: p.Pos, Vel: p.Vel, Size: p.Size, RGBA: p.RGBA, Frame: p.Frame, Angle: p.Angle})
	}
	return out
}

// SpinAll advances the quad spin of every live particle (the spin step of
// 0x675E90 runs in the draw, E+0x8A).
func (m *PEmitter) SpinAll(dt float32) {
	if !m.Def.Spin {
		return
	}
	for i := range m.slots {
		if p := &m.slots[i]; p.live {
			p.Angle = SpinStep(p.Angle, p.AngleRate, dt)
		}
	}
}
