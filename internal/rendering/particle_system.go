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
	// Visible is the last draw's visibility (0x5AB470 on the emitter plane);
	// set by the drawer, read by the next Tick.
	Visible bool
}

// NewPSystem makes the instances of def at pos; start and end are the
// absolute game-clock times of 0x41A740 (end 0 = runs until removed).
func NewPSystem(def *PSystemDef, pos [3]float32, follow uint8, startMs, endMs uint32, id int) *PSystem {
	s := &PSystem{Def: def, Pos: pos, prev: pos, Follow: follow, StartMs: startMs, EndMs: endMs, ID: id, Visible: true}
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

// Started reports whether the start time has passed.
func (s *PSystem) Started() bool { return s.started }

// Tick is 0x41AB50 for one world step of dtMs at game clock nowMs. It
// returns false when the emitter has ended and has no live particle (the
// caller drops it). An emitter that was not visible on the last draw is
// updated only every ID*100 + 10000 ms, with the elapsed time as one step
// when it has no end time (the original's own update cull).
func (s *PSystem) Tick(nowMs uint32, dtMs int, g Rand15) bool {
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
	case s.lastMs != 0 && !s.Visible:
		if uint32(s.ID*100+10000) < nowMs-s.lastMs {
			dt := frame
			if s.EndMs < nowMs {
				dt = float32(nowMs-s.lastMs) / 1000
			}
			s.step(dt, nowMs, g)
			s.lastMs = nowMs
		}
	case s.lastMs == 0 || int32(s.EndMs) < 1:
		s.step(frame, nowMs, g)
		s.lastMs = nowMs
	default:
		s.step(float32(nowMs-s.lastMs)/1000, nowMs, g)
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
