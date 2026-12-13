package rendering

import (
	"encoding/binary"
	"math"
)

// PSystem is one running emitter object of the emitter manager (0xA3-byte
// object of 0x41BAF0 / 0x41A2A0, initialised by 0x41A740 and stepped by
// 0x41AB50): the instances of every sequence of a script, the emitter
// position (system +0x44) and its start and end times.
type PSystem struct {
	Def  *PSystemDef
	Seqs []*PEmitter
	// Pos is the emitter world position; Follow the system follow mode
	// (0 = particles integrate in world space).
	Pos    [3]float32
	prev   [3]float32
	Follow uint8
	// ID is the manager handle (*local_8 of 0x41AB50), used by the lazy
	// update period of invisible emitters.
	ID int
	// StartMs is +0x1B (now + delay); EndMs +0x23 (now + duration, 0 = none).
	StartMs, EndMs uint32
	started        bool
	lastMs         uint32 // +0x27, 0 = never updated
	// quads is the vertex count of the emitter plane (plane+0x90 mesh
	// +0x10) as a flag: set when the last full step built quads, cleared by
	// a lazy step, which passes camera 0 to 0x675E90 and so builds none
	// (0x5CD2D0 zeroes the count at the start of every 0x675E90) [S: the
	// zeroed mesh is taken to be the plane's].
	quads bool
	// Hidden keeps the planes undrawn (weather emitters while their kind is
	// off or the hero shelters, 0x68A010 / 0x42CF20(0)).
	Hidden bool
}

// NewPSystem makes the instances of def at pos; start and end are the
// absolute game-clock times of 0x41A740 (end 0 = runs until removed).
func NewPSystem(def *PSystemDef, pos [3]float32, follow uint8, startMs, endMs uint32, id int) *PSystem {
	s := &PSystem{Def: def, Pos: pos, prev: pos, Follow: follow, StartMs: startMs, EndMs: endMs, ID: id}
	for i := range def.Seqs {
		s.Seqs = append(s.Seqs, NewPEmitter(&def.Seqs[i]))
	}
	return s
}

// Live returns the live particle count (0x6772F0).
func (s *PSystem) Live() int {
	n := 0
	for _, q := range s.Seqs {
		n += q.Live()
	}
	return n
}

// Stop ends emission of every sequence (0x6771C0).
func (s *PSystem) Stop() {
	for _, q := range s.Seqs {
		q.Stop()
	}
}

// Clear is 0x677120: the render batch is reset (no quads) and every live
// particle is deleted, so the system vanishes in one frame (the weather stop,
// i63 Q2.4).
func (s *PSystem) Clear() {
	for _, q := range s.Seqs {
		q.Clear()
	}
	s.quads = false
}

// Started reports whether the start time has passed.
func (s *PSystem) Started() bool { return s.started }

// Tick is 0x41AB50 for one world update of dtMs (the scaled frame time
// DAT_00A500BE) at game clock nowMs. It returns false when the emitter has
// ended and has no live particle (the caller drops it).
//
// inView is the camera test of 0x5AB470 on the emitter plane (frustum and
// occluders, camera of the last update). The emitter is visible when it is
// in view AND its plane holds quads (0x5AB620 -> 0x5D0480 vertex count).
// Only an emitter that is not visible while its plane still holds quads
// takes the lazy path: stepped every ID*100 + 10000 ms, with the whole
// elapsed time as dt when it has no end time, and without building quads.
// Every other emitter takes the full step, so an emitter out of view
// alternates: a lazy catch-up, then one full step on the next update (the
// plane is empty after the lazy step) [C 0x41AB50 at 0x41ADC5..0x41ADD4].
func (s *PSystem) Tick(nowMs uint32, dtMs int, inView bool, g Rand15) bool {
	if !s.started {
		if nowMs < s.StartMs {
			return true
		}
		s.started = true
		for _, q := range s.Seqs {
			q.Start(nowMs)
		}
	}
	if s.EndMs < nowMs && s.EndMs != 0 {
		if s.Live() == 0 {
			return false
		}
		s.Stop()
	}
	frame := float32(dtMs) / 1000
	switch {
	case s.lastMs != 0 && s.quads && !inView:
		if uint32(s.ID*100+10000) < nowMs-s.lastMs {
			dt := frame
			if s.EndMs < nowMs {
				dt = float32(nowMs-s.lastMs) / 1000
			}
			s.step(dt, nowMs, g)
			s.quads = false // camera 0: no quads built
			s.lastMs = nowMs
		}
	case s.lastMs == 0 || int32(s.EndMs) < 1:
		s.step(frame, nowMs, g)
		s.quads = s.hasQuads()
		s.lastMs = nowMs
	default:
		s.step(float32(nowMs-s.lastMs)/1000, nowMs, g)
		s.quads = s.hasQuads()
		s.lastMs = nowMs
	}
	if s.EndMs < nowMs && s.EndMs != 0 {
		if s.Live() == 0 {
			return false
		}
		s.Stop()
	}
	return true
}

// StepDirect is a direct 0x675E90(dt, camera) call on a system outside the
// emitter manager (the weather rain, snow and ripple objects of 0x68A170):
// no start or end time, no lazy path. The sequences start on the first call.
func (s *PSystem) StepDirect(dtMs int, nowMs uint32, g Rand15) {
	if !s.started {
		s.started = true
		for _, q := range s.Seqs {
			q.Start(nowMs)
		}
	}
	s.step(float32(dtMs)/1000, nowMs, g)
	s.quads = s.hasQuads()
	s.lastMs = nowMs
}

// Restart is 0x677250: every sequence emits again from nowMs (the ripple
// object calls it every update while the hero stands in water).
func (s *PSystem) Restart(nowMs uint32) {
	s.started = true
	for _, q := range s.Seqs {
		q.Start(nowMs)
	}
}

// HasQuads reports whether the last step built quads (the plane is drawn).
func (s *PSystem) HasQuads() bool { return s.quads }

// hasQuads is the quad build of 0x67FAF0 after a full step: any non-model
// sequence with a live particle adds vertices to the plane.
func (s *PSystem) hasQuads() bool {
	for _, q := range s.Seqs {
		if !q.Def.IsSmo && q.Live() > 0 {
			return true
		}
	}
	return false
}

func (s *PSystem) step(dt float32, nowMs uint32, g Rand15) {
	at := s.Pos
	for k := range at {
		at[k] += s.Def.Position[k]
	}
	delta := vSub(s.Pos, s.prev)
	s.prev = s.Pos
	// 0x675E90 runs the sequences from the last to the first.
	for i := len(s.Seqs) - 1; i >= 0; i-- {
		q := s.Seqs[i]
		q.Update(dt, nowMs, at, delta, s.Follow, g)
		q.SpinAll(dt)
	}
}

// Bounds is the box of every live particle; ok false when none.
func (s *PSystem) Bounds() (lo, hi [3]float32, ok bool) {
	for _, q := range s.Seqs {
		l, h, k := q.Bounds()
		if !k {
			continue
		}
		if !ok {
			lo, hi, ok = l, h, true
			continue
		}
		for i := range lo {
			lo[i], hi[i] = min(lo[i], l[i]), max(hi[i], h[i])
		}
	}
	return lo, hi, ok
}

// ParticleView returns the quad builder's camera input for cam: R the
// camera right, U the camera down [H: the corner order c0 = -R-U at v = 0
// with the port's top-row v = 0 textures needs U pointing down to keep the
// strips upright], CamPos the eye and Yaw the heading in radians.
func ParticleView(cam Camera) ParticleQuadView {
	fwd, up := cam.Forward(), cam.Up()
	r := fwd.Cross(up).Normalize()
	eye := cam.EyePosition()
	return ParticleQuadView{
		R:      [3]float32{r[0], r[1], r[2]},
		U:      [3]float32{-up[0], -up[1], -up[2]},
		CamPos: [3]float32{eye[0], eye[1], eye[2]},
		Yaw:    float32(float64(cam.Pose.HDirDeg) * math.Pi / 180),
	}
}

// QuadEmitter returns the quad builder's emitter input of sequence def
// (world-space particles: identity emitter matrix).
func QuadEmitter(def *PEmitterDef) ParticleQuadEmitter {
	return ParticleQuadEmitter{Mode: def.Mode, Axis: def.Axis, Spin: def.Spin, SpinAxis: def.SpinAxis, Frames: def.Frames}
}

// PackParticleVertices appends v in StandardVertexLayout (position, normal
// +Z, uv, RGBA floats) to dst.
func PackParticleVertices(dst []byte, v []ParticleVertex) []byte {
	var rec [48]byte
	put := func(o int, f float32) { binary.LittleEndian.PutUint32(rec[o:], math.Float32bits(f)) }
	put(20, 1) // normal (0, 0, 1)
	for i := range v {
		x := &v[i]
		put(0, x.Pos[0])
		put(4, x.Pos[1])
		put(8, x.Pos[2])
		put(24, x.U)
		put(28, x.V)
		put(32, float32(x.ARGB>>16&0xFF)/255)
		put(36, float32(x.ARGB>>8&0xFF)/255)
		put(40, float32(x.ARGB&0xFF)/255)
		put(44, float32(x.ARGB>>24)/255)
		dst = append(dst, rec[:]...)
	}
	return dst
}
