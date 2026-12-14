package physics

import "math"

// Model overlap 0x6A31D0 and its pair tests [C: dq.py f / dis.sh of
// 0x6A31D0, 0x69D540, 0x69D5D0, 0x69D210, 0x69D160, 0x69D390, 0x69E4E0,
// 0x69D7D0, 0x68D760, 0x68D690, 0x6A30C0, 0x6A2B80].
//
// 0x6A31D0(a, b) switches on both models' collision kind +0xB8 (0 none,
// 1 sphere, 2 box, 3 cylinder); kind 0 on either side never overlaps. The
// nine pairs share six tests:
//
//	sphere / sphere    0x69D540  both in world space
//	sphere / box       0x69D5D0  sphere in the box's local frame
//	sphere / cylinder  0x69D210  both in world space
//	box / box          0x69E4E0  box a as an oriented box in b's frame
//	cylinder / box     0x69D390  cylinder in the box's local frame
//	cylinder / cylinder 0x69D160 both in world space
//
// World space is the model matrix (0x60EF80 of model +0x8C); radii and
// heights are multiplied by the model scale +0x28, and a shape moved into a
// box's frame is divided by that box's scale.

// Pose is a model's world matrix as the port places models: a translation, a
// rotation about +Z (D3DXMatrixRotationZ 0x767085: x' = x cos - y sin,
// y' = x sin + y cos) and the uniform scale +0x28.
type Pose struct {
	Pos   [3]float32
	Yaw   float32 // radians
	Scale float32
}

// Solid is one entry of the overlap test: a collision shape and its pose.
type Solid struct {
	Shape Shape
	Pose  Pose
}

func (p Pose) rot(v [3]float32, yaw float32) [3]float32 {
	sn, cs := math.Sincos(float64(yaw))
	s, c := float32(sn), float32(cs)
	return [3]float32{float32(v[0]*c) - float32(v[1]*s), float32(v[0]*s) + float32(v[1]*c), v[2]}
}

// vecToWorld is vector_transform by the model matrix (no translation).
func (p Pose) vecToWorld(v [3]float32) [3]float32 {
	r := p.rot(v, p.Yaw)
	return [3]float32{r[0] * p.Scale, r[1] * p.Scale, r[2] * p.Scale}
}

// ToWorld is point_transform by the model matrix.
func (p Pose) ToWorld(v [3]float32) [3]float32 {
	r := p.vecToWorld(v)
	return [3]float32{r[0] + p.Pos[0], r[1] + p.Pos[1], r[2] + p.Pos[2]}
}

// vecToLocal is vector_transform by the inverse model matrix.
func (p Pose) vecToLocal(v [3]float32) [3]float32 {
	r := p.rot(v, -p.Yaw)
	return [3]float32{r[0] / p.Scale, r[1] / p.Scale, r[2] / p.Scale}
}

// ToLocal is point_transform by the inverse model matrix.
func (p Pose) ToLocal(v [3]float32) [3]float32 {
	return p.vecToLocal([3]float32{v[0] - p.Pos[0], v[1] - p.Pos[1], v[2] - p.Pos[2]})
}

// Overlap is 0x6A31D0(a, b).
func Overlap(a, b Solid) bool {
	sa, sb := a.Pose.Scale, b.Pose.Scale
	switch a.Shape.Kind {
	case ShapeSphere:
		c, r := a.Pose.ToWorld(a.Shape.Center), a.Shape.Radius*sa
		switch b.Shape.Kind {
		case ShapeSphere:
			return sphereSphere(c, r, b.Pose.ToWorld(b.Shape.Center), b.Shape.Radius*sb)
		case ShapeBox:
			return sphereBox(b.Pose.ToLocal(c), r/sb, b.Shape.Min, b.Shape.Max)
		case ShapeCylinder:
			return cylinderSphere(b.Pose.ToWorld(b.Shape.Center), b.Shape.Radius*sb, b.Shape.Height*sb, c, r)
		}
	case ShapeBox:
		switch b.Shape.Kind {
		case ShapeSphere:
			c := a.Pose.ToLocal(b.Pose.ToWorld(b.Shape.Center))
			return sphereBox(c, b.Shape.Radius*sb/sa, a.Shape.Min, a.Shape.Max)
		case ShapeBox:
			// 0x6A30C0 with M = Wa * inverse(Wb): a's box as full-extent
			// axis vectors and a centre in b's frame.
			lo, hi := a.Shape.Min, a.Shape.Max
			var o obb
			for i := range 3 {
				var e [3]float32
				e[i] = hi[i] - lo[i]
				o.axis[i] = b.Pose.vecToLocal(a.Pose.vecToWorld(e))
			}
			o.centre = b.Pose.ToLocal(a.Pose.ToWorld([3]float32{(hi[0] + lo[0]) * 0.5, (hi[1] + lo[1]) * 0.5, (hi[2] + lo[2]) * 0.5}))
			return boxBox(o, b.Shape.Min, b.Shape.Max)
		case ShapeCylinder:
			c := a.Pose.ToLocal(b.Pose.ToWorld(b.Shape.Center))
			return cylinderBox(c, b.Shape.Radius*sb/sa, b.Shape.Height*sb/sa, a.Shape.Min, a.Shape.Max)
		}
	case ShapeCylinder:
		c, r, h := a.Pose.ToWorld(a.Shape.Center), a.Shape.Radius*sa, a.Shape.Height*sa
		switch b.Shape.Kind {
		case ShapeSphere:
			return cylinderSphere(c, r, h, b.Pose.ToWorld(b.Shape.Center), b.Shape.Radius*sb)
		case ShapeBox:
			return cylinderBox(b.Pose.ToLocal(c), r/sb, h/sb, b.Shape.Min, b.Shape.Max)
		case ShapeCylinder:
			return cylinderCylinder(c, r, h, b.Pose.ToWorld(b.Shape.Center), b.Shape.Radius*sb, b.Shape.Height*sb)
		}
	}
	return false
}

// sphereSphere is 0x69D540: (ra + rb)^2 >= d^2. The third difference of the
// original is a.x - b.z (dis 0x69D55B: fld 0x8(%ebp); fsub 0x20(%ebp)), not
// a.z - b.z; kept as built.
func sphereSphere(a [3]float32, ra float32, b [3]float32, rb float32) bool {
	d0, d1, d2 := a[0]-b[0], a[1]-b[1], a[0]-b[2]
	r := ra + rb
	return !(r*r < float32(d0*d0)+float32(d1*d1)+float32(d2*d2))
}

// sphereBox is 0x69D5D0 (sphere centre c, radius r against lo..hi): outside
// the box grown by r on any axis is a miss. Then per axis in x, y, z order
// the nearest box coordinate is taken when c is below lo or above hi; the
// first axis on which c lies inside its slab returns a hit at once (dis
// 0x69D69F / 0x69D6D0 / 0x69D701: mov al, 1), so the corner distance is
// tested only when c is outside on all three.
func sphereBox(c [3]float32, r float32, lo, hi [3]float32) bool {
	for i := range 3 {
		if lo[i]-r > c[i] || c[i] > hi[i]+r {
			return false
		}
	}
	var n [3]float32
	for i := range 3 {
		switch {
		case c[i] < lo[i]:
			n[i] = lo[i]
		case hi[i] < c[i]:
			n[i] = hi[i]
		default:
			return true
		}
	}
	d0, d1, d2 := c[0]-n[0], c[1]-n[1], c[2]-n[2]
	return !(r*r < float32(d0*d0)+float32(d1*d1)+float32(d2*d2))
}

// cylinderSphere is 0x69D210 (cylinder centre c, radius cr, height ch; sphere
// centre s, radius sr): the sphere's planar radius at the cylinder is sr
// inside the height span, sqrt(sr^2 - dz^2) within sr above the top
// (top < s.z < top + sr) or below the bottom (bottom - sr < s.z < bottom),
// else a miss; then (cr + that)^2 >= planar d^2.
func cylinderSphere(c [3]float32, cr, ch float32, s [3]float32, sr float32) bool {
	lo, hi := c[2]-float32(ch*0.5), float32(ch*0.5)+c[2]
	var rr float32
	switch {
	case lo <= s[2] && s[2] <= hi:
		rr = sr
	case hi < s[2] && hi+sr > s[2]:
		d := s[2] - hi
		rr = float32(math.Sqrt(float64(float32(sr*sr) - float32(d*d))))
	case lo-sr < s[2] && s[2] < lo:
		d := lo - s[2]
		rr = float32(math.Sqrt(float64(float32(sr*sr) - float32(d*d))))
	default:
		return false
	}
	dx, dy := c[0]-s[0], c[1]-s[1]
	r := cr + rr
	return !(r*r < float32(dx*dx)+float32(dy*dy))
}

// cylinderCylinder is 0x69D160: (ra + rb)^2 >= planar d^2 and
// (ha + hb) * 0.5 >= |a.z - b.z|.
func cylinderCylinder(a [3]float32, ra, ha float32, b [3]float32, rb, hb float32) bool {
	dx, dy := a[0]-b[0], a[1]-b[1]
	r := ra + rb
	if r*r < float32(dx*dx)+float32(dy*dy) {
		return false
	}
	dz := float32(math.Abs(float64(a[2] - b[2])))
	return !((ha+hb)*0.5 < dz)
}

// cylinderBox is 0x69D390 (cylinder centre c, radius r, height h against
// lo..hi): the height span must reach the box (top >= lo.z, hi.z >= bottom),
// then the planar circle / rectangle test with the same early hit as
// sphereBox on x and y.
func cylinderBox(c [3]float32, r, h float32, lo, hi [3]float32) bool {
	bottom, top := c[2]-float32(h*0.5), float32(h*0.5)+c[2]
	if top < lo[2] || hi[2] < bottom {
		return false
	}
	for i := range 2 {
		if lo[i]-r > c[i] || c[i] > hi[i]+r {
			return false
		}
	}
	var n [2]float32
	for i := range 2 {
		switch {
		case c[i] < lo[i]:
			n[i] = lo[i]
		case hi[i] < c[i]:
			n[i] = hi[i]
		default:
			return true
		}
	}
	dx, dy := c[0]-n[0], c[1]-n[1]
	return !(r*r < float32(dx*dx)+float32(dy*dy))
}

// obb is the oriented box of 0x6A30C0: three axis vectors of full extent and
// the centre.
type obb struct {
	axis   [3][3]float32
	centre [3]float32
}

// boxBox is 0x69E4E0: the edges of a against b's box (0x69D7D0), and when
// that misses, b's box moved into a's own frame (0x6A2B80: unit axes, origin
// at the corner centre - (e0 + e1 + e2) / 2, box 0..|e_i|) and its edges
// tested against a.
func boxBox(a obb, lo, hi [3]float32) bool {
	if obbEdgesHit(a, lo, hi) {
		return true
	}
	var u [3][3]float32
	var l [3]float32
	for i := range 3 {
		e := a.axis[i]
		l[i] = float32(math.Sqrt(float64(float32(e[0]*e[0]) + float32(e[1]*e[1]) + float32(e[2]*e[2]))))
		inv := 1 / l[i]
		u[i] = [3]float32{e[0] * inv, e[1] * inv, e[2] * inv}
	}
	var org [3]float32
	for k := range 3 {
		org[k] = a.centre[k] - float32(0.5*(a.axis[0][k]+a.axis[1][k]+a.axis[2][k]))
	}
	dot := func(p, q [3]float32) float32 { return float32(p[0]*q[0]) + float32(p[1]*q[1]) + float32(p[2]*q[2]) }
	var o obb
	for i := range 3 {
		var e [3]float32
		e[i] = hi[i] - lo[i]
		o.axis[i] = [3]float32{dot(e, u[0]), dot(e, u[1]), dot(e, u[2])}
	}
	c := [3]float32{(hi[0] + lo[0]) * 0.5, (hi[1] + lo[1]) * 0.5, (hi[2] + lo[2]) * 0.5}
	for k := range 3 {
		o.centre[k] = dot(c, u[k]) - dot(org, u[k])
	}
	return obbEdgesHit(o, [3]float32{}, l)
}

// obbEdgesHit is 0x69D7D0: the box centre inside lo..hi (0x60D5F0,
// inclusive), else any of the twelve box edges crossing lo..hi (0x68D760).
func obbEdgesHit(o obb, lo, hi [3]float32) bool {
	c := o.centre
	if lo[0] <= c[0] && c[0] <= hi[0] && lo[1] <= c[1] && c[1] <= hi[1] && lo[2] <= c[2] && c[2] <= hi[2] {
		return true
	}
	var corner [8][3]float32
	for k := range 8 {
		var s [3]float32
		for i := range 3 {
			s[i] = 1
			if k&(4>>i) != 0 {
				s[i] = -1
			}
		}
		for d := range 3 {
			corner[k][d] = c[d] - float32(0.5*(float32(s[0]*o.axis[0][d])+float32(s[1]*o.axis[1][d])+float32(s[2]*o.axis[2][d])))
		}
	}
	for i := range 2 {
		for j := range 2 {
			for l := range 2 {
				if i == 0 && segBoxHit(corner[l+2*j], corner[l+4+2*j], lo, hi) {
					return true
				}
				if j == 0 && segBoxHit(corner[l+4*i], corner[l+2+4*i], lo, hi) {
					return true
				}
				if l == 0 && segBoxHit(corner[2*j+4*i], corner[2*j+1+4*i], lo, hi) {
					return true
				}
			}
		}
	}
	return false
}

// outcode is 0x68D690: 0x10 below lo.x, 0x20 above hi.x, 4 below lo.y,
// 8 above hi.y, 2 below lo.z, 1 above hi.z (bounds inclusive).
func outcode(p, lo, hi [3]float32) uint32 {
	var c uint32
	if p[0] < lo[0] {
		c = 0x10
	} else if hi[0] < p[0] {
		c = 0x20
	}
	if p[1] < lo[1] {
		c |= 4
	} else if hi[1] < p[1] {
		c |= 8
	}
	if p[2] < lo[2] {
		c |= 2
	} else if hi[2] < p[2] {
		c |= 1
	}
	return c
}

// segBoxHit is 0x68D760, the Cohen-Sutherland clip of the segment p-q
// against lo..hi: both codes 0 is a hit, a shared bit a miss, otherwise the
// outside end is moved to the plane of its first set bit in the order
// hi.z, lo.z, lo.y, hi.y, lo.x, hi.x and the test repeats.
func segBoxHit(p, q, lo, hi [3]float32) bool {
	cp, cq := outcode(p, lo, hi), outcode(q, lo, hi)
	// Each pass clears one plane bit of one end, so twelve passes bound the
	// original's open loop for finite input.
	for range 12 {
		if cp == 0 && cq == 0 {
			return true
		}
		if cp&cq != 0 {
			return false
		}
		c := cp
		if c == 0 {
			c = cq
		}
		var n [3]float32
		switch {
		case c&1 != 0:
			t := (hi[2] - p[2]) / (q[2] - p[2])
			n = [3]float32{float32((q[0]-p[0])*t) + p[0], float32((q[1]-p[1])*t) + p[1], hi[2]}
		case c&2 != 0:
			t := (lo[2] - p[2]) / (q[2] - p[2])
			n = [3]float32{float32((q[0]-p[0])*t) + p[0], float32((q[1]-p[1])*t) + p[1], lo[2]}
		case c&4 != 0:
			t := (lo[1] - p[1]) / (q[1] - p[1])
			n = [3]float32{float32((q[0]-p[0])*t) + p[0], lo[1], float32((q[2]-p[2])*t) + p[2]}
		case c&8 != 0:
			t := (hi[1] - p[1]) / (q[1] - p[1])
			n = [3]float32{float32((q[0]-p[0])*t) + p[0], hi[1], float32((q[2]-p[2])*t) + p[2]}
		case c&0x10 != 0:
			t := (lo[0] - p[0]) / (q[0] - p[0])
			n = [3]float32{lo[0], float32((q[1]-p[1])*t) + p[1], float32((q[2]-p[2])*t) + p[2]}
		case c&0x20 != 0:
			t := (hi[0] - p[0]) / (q[0] - p[0])
			n = [3]float32{hi[0], float32((q[1]-p[1])*t) + p[1], float32((q[2]-p[2])*t) + p[2]}
		}
		if c == cp {
			p, cp = n, outcode(n, lo, hi)
		} else {
			q, cq = n, outcode(n, lo, hi)
		}
	}
	return false
}
