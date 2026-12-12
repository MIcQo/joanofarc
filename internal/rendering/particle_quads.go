package rendering

import "math"

// Particle quad builder of 0x67FAF0 (i35 2.6): the plane of a texture
// emitter (pscript sequence with IsSmo 0) is rebuilt every draw from the
// live particles. Emitter fields: mode E+0x69 = FollowCamera, axis E+0x6A =
// Orientation, spin flag E+0x8A = SelfRotation, spin axis E+0x8B =
// SelfRotAxis, frame count E+0x128 = TextureNumber (keyword setters
// 0x67C230 / 0x67C4E0 of the sequence parser 0x678320).

// Particle quad modes (E+0x69).
const (
	QuadFixed    = 0 // XY quad with +Z turned to the Orientation axis
	QuadCamera   = 1 // faces the camera
	QuadYaw      = 2 // YZ quad turned about Z by the camera yaw
	QuadVelocity = 3 // aligned to each particle's velocity
	QuadAxis     = 4 // locked to the Orientation axis, turned to the view
)

// ParticleQuadEmitter is the per-emitter part of the draw.
type ParticleQuadEmitter struct {
	Mode     uint8
	Axis     [3]float32 // E+0x6A (Orientation)
	Spin     bool       // E+0x8A (SelfRotation != 0)
	SpinAxis [3]float32 // E+0x8B (SelfRotAxis), used by mode 0 only
	Frames   int        // E+0x128 (TextureNumber)
	// EmitterInv is the rotation part of inverse(emitterMatrix); the corners
	// are built in emitter space (nil = identity, the usual translation-only
	// emitter). EmitterPos is the emitter translation (param_4 + 0x30).
	EmitterInv *[3][3]float32
	EmitterPos [3]float32
}

// ParticleQuadView is the camera input: R and U are the view matrix rows 0
// and 1 (view+0x58, +0x10), CamPos the eye, Yaw the camera pose[4].
type ParticleQuadView struct {
	R, U   [3]float32
	CamPos [3]float32
	Yaw    float32
}

// ParticleQuadIn is one live particle. Pos is in emitter space (P+0x54),
// Vel the velocity (P+0x60), Size P+0x1C, RGBA P+0x24..0x27, Frame P+0x7E,
// Angle the spin angle P+0x40 (advance it with SpinStep before the build).
type ParticleQuadIn struct {
	Pos, Vel [3]float32
	Size     float32
	RGBA     [4]uint8
	Frame    int16
	Angle    float32
}

// ParticleVertex is the 0x18-byte vertex {xyz, D3D ARGB colour, uv}.
type ParticleVertex struct {
	Pos  [3]float32
	ARGB uint32
	U, V float32
}

// SpinStep is the self-rotation update of 0x67FAF0: angle += dt * speed *
// 360 * 0.017453292 (speed in turns per second), wrapped once into [0, 2pi).
func SpinStep(angle, speed, dt float32) float32 {
	a := dt*speed*360.0*0.017453292 + angle
	twoPi := float32(2 * math.Pi)
	if a < 0 {
		a += twoPi
	}
	if twoPi <= a {
		a -= twoPi
	}
	return a
}

type v3 = [3]float32

func vAdd(a, b v3) v3           { return v3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func vSub(a, b v3) v3           { return v3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func vNeg(a v3) v3              { return v3{-a[0], -a[1], -a[2]} }
func vScale(a v3, s float32) v3 { return v3{a[0] * s, a[1] * s, a[2] * s} }
func vCross(a, b v3) v3 {
	return v3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func vLen(a v3) float32 { return float32(math.Sqrt(float64(a[0]*a[0] + a[1]*a[1] + a[2]*a[2]))) }

// vNorm is D3DXVec3Normalize: a zero vector stays zero.
func vNorm(a v3) v3 {
	l := vLen(a)
	if l == 0 {
		return v3{}
	}
	return vScale(a, 1/l)
}

// rowXform is vector_transform with a 3-row basis (row-vector convention):
// v' = v.x*r0 + v.y*r1 + v.z*r2.
func rowXform(v v3, r0, r1, r2 v3) v3 {
	return vAdd(vAdd(vScale(r0, v[0]), vScale(r1, v[1])), vScale(r2, v[2]))
}

// axisRot rotates v by angle about axis (D3DXMatrixRotationAxis, which
// normalises the axis; standard right-hand Rodrigues on the vector).
func axisRot(v, axis v3, angle float32) v3 {
	k := vNorm(axis)
	c, s := float32(math.Cos(float64(angle))), float32(math.Sin(float64(angle)))
	kv := k[0]*v[0] + k[1]*v[1] + k[2]*v[2]
	cr := vCross(k, v)
	return vAdd(vAdd(vScale(v, c), vScale(cr, s)), vScale(k, kv*(1-c)))
}

// baseCorners returns c0..c3 before the per-particle bases and the inverse
// emitter rotation is applied by the caller.
func baseCorners(e *ParticleQuadEmitter, view *ParticleQuadView) [4]v3 {
	c := [4]v3{{-1, 1, 0}, {1, 1, 0}, {-1, -1, 0}, {1, -1, 0}}
	switch e.Mode {
	case QuadCamera:
		R, U := view.R, view.U
		c = [4]v3{vSub(vNeg(R), U), vSub(R, U), vAdd(vNeg(R), U), vAdd(R, U)}
	case QuadYaw:
		c = [4]v3{{0, 1, 1}, {0, -1, 1}, {0, 1, -1}, {0, -1, -1}}
		// 0x60BC50 = D3DXMatrixRotationZ(pose[4]) (pose copy at -0xD0, angle -0xC0).
		for i := range c {
			c[i] = axisRot(c[i], v3{0, 0, 1}, view.Yaw)
		}
	case QuadVelocity, QuadAxis:
	default:
		dir := vNorm(e.Axis)
		e.Axis = dir // the original normalises E+0x6A in place
		cr := vCross(v3{0, 0, 1}, dir)
		if l := vLen(cr); float64(l) > 1e-5 {
			// 0x7B2564 on |z x dir|: asin (CRT: fpatan(x, sqrt((1-x)(1+x))),
			// 0x7B2564, i50), so
			// axes below the horizon tilt by less than 90 degrees.
			ang := float32(math.Asin(float64(l)))
			for i := range c {
				c[i] = axisRot(c[i], cr, ang)
			}
		}
	}
	return c
}

func applyInv(e *ParticleQuadEmitter, v v3) v3 {
	if e.EmitterInv == nil {
		return v
	}
	m := e.EmitterInv
	return v3{
		m[0][0]*v[0] + m[0][1]*v[1] + m[0][2]*v[2],
		m[1][0]*v[0] + m[1][1]*v[1] + m[1][2]*v[2],
		m[2][0]*v[0] + m[2][1]*v[1] + m[2][2]*v[2],
	}
}

// BuildParticleQuads appends four vertices and six indices per drawn
// particle. Indices are relative to the first appended vertex.
// Particles whose basis degenerates (mode 3 cross product exactly zero,
// mode 4 zero axis x view) are skipped, as in the original.
func BuildParticleQuads(e *ParticleQuadEmitter, view *ParticleQuadView, ps []ParticleQuadIn, verts []ParticleVertex, idx []uint16) ([]ParticleVertex, []uint16) {
	base := baseCorners(e, view)
	for i := range base {
		base[i] = applyInv(e, base[i])
	}
	R, U := applyInv(e, view.R), applyInv(e, view.U)

	var axisBasis [3]v3
	axisReady := false

	du := float32(1)
	if e.Frames > 1 {
		du = 1 / float32(e.Frames)
	}
	first := len(verts)
	for pi := range ps {
		p := &ps[pi]
		c := base
		switch e.Mode {
		case QuadVelocity:
			nv := vNorm(p.Vel)
			toCam := vSub(vSub(view.CamPos, p.Pos), e.EmitterPos)
			side := vCross(p.Vel, toCam)
			if side == (v3{}) {
				continue
			}
			side = vNorm(side)
			r2 := vCross(side, nv)
			for i := range c {
				c[i] = rowXform(c[i], side, nv, r2)
			}
		case QuadAxis:
			if !axisReady {
				ax := vNorm(e.Axis)
				// toCam = cam - (cam + (cos h, sin h, 0) * 100), normalised
				// (0x7B24B4 = cos, 0x7B2404 = sin). [C: dis 0x68035D-0x68038C, 0x6141A0 l.31] h is taken as the
				// camera yaw pose[4] (the pose copy target was not traced).
				yaw := float64(view.Yaw)
				toCam := vNorm(v3{-float32(math.Cos(yaw) * 100), -float32(math.Sin(yaw) * 100), 0})
				r0 := vCross(ax, toCam)
				if r0 == (v3{}) {
					continue
				}
				r2 := vCross(r0, ax)
				if r2 == (v3{}) {
					continue
				}
				axisBasis, axisReady = [3]v3{r0, ax, r2}, true
			}
			for i := range c {
				c[i] = rowXform(c[i], axisBasis[0], axisBasis[1], axisBasis[2])
			}
		}
		if e.Spin {
			sa := e.SpinAxis
			if e.Mode != QuadFixed {
				sa = vCross(R, U)
			}
			for i := range c {
				c[i] = axisRot(c[i], sa, p.Angle)
			}
		}
		half := p.Size * 0.5
		col := uint32(p.RGBA[2]) | uint32(p.RGBA[1])<<8 | uint32(p.RGBA[0])<<16 | uint32(p.RGBA[3])<<24
		var u0 float32
		if e.Frames > 1 {
			u0 = float32(p.Frame) * du
		}
		at := func(k int) v3 { return vAdd(vScale(c[k], half), p.Pos) }
		n := uint16(len(verts) - first)
		verts = append(verts,
			ParticleVertex{Pos: at(0), ARGB: col, U: u0, V: 0},
			ParticleVertex{Pos: at(2), ARGB: col, U: u0, V: 1},
			ParticleVertex{Pos: at(1), ARGB: col, U: u0 + du, V: 0},
			ParticleVertex{Pos: at(3), ARGB: col, U: u0 + du, V: 1},
		)
		idx = append(idx, n, n+1, n+2, n+2, n+1, n+3)
	}
	return verts, idx
}

// ParticleQuadMaterial is the emitter material of 0x67FAF0: RS = I+0x60 |
// 0x10000 | I+0x62 << 4, i.e. the custom-blend RS with the instance's
// source and destination D3DBLEND (CustomRS); combine = E+0x12C | 0x20000 |
// E+0x130; pass 2; alpha-ref nibble cleared.
func ParticleQuadMaterial(srcBlend, dstBlend uint16, combineA, combineB uint32, flags uint32) Material {
	return Material{
		RS:      uint32(srcBlend) | 0x10000 | uint32(dstBlend)<<4,
		Combine: combineA | 0x20000 | combineB,
		Flags:   flags &^ FlagAlphaRefMask,
		Layer:   PassTransparent,
	}
}
