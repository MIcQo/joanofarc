package physics

import "math"

// SweptSphere is the moving-sphere half of the projectile shape test
// 0x6A1BB0 (0x68DE40 -> 0x6A1BB0(projectile model, item model)): a sphere of
// radius r whose centre moves from -> to (world) against a solid whose sizes
// are multiplied by its model scale +0x28 [C: i71 Q1, i53]. It returns the
// earliest segment parameter t in [0, 1] at which the sphere touches the
// solid; a start already in contact is t = 0. Kind 0 (no shape) never hits.
//
// The pair routines (sphere-sphere 0x6A0D80, sphere-box 0x697140 with the
// sphere moved into the box frame, sphere-cylinder 0x699A20) are standard
// continuous collision [C: i30d section 0, i34 3.6]; the port computes the
// exact first contact: sphere / sphere analytically (the segment against
// the sphere of radius r + R), box and cylinder by the first root of the
// distance from the centre path to the shape, which is convex along the
// path. A cylinder spans its centre z +- height / 2 (0x69D210 / 0x69D390).
func SweptSphere(b Solid, from, to [3]float32, r float32) (float32, bool) {
	sc := b.Pose.Scale
	switch b.Shape.Kind {
	case ShapeSphere:
		c := b.Pose.ToWorld(b.Shape.Center)
		a := [3]float64{float64(from[0]), float64(from[1]), float64(from[2])}
		e := [3]float64{float64(to[0]), float64(to[1]), float64(to[2])}
		return segSphere(a, e, c, r+float32(b.Shape.Radius*sc))
	case ShapeBox:
		if sc == 0 {
			return 0, false
		}
		a, e := b.Pose.ToLocal(from), b.Pose.ToLocal(to)
		lo, hi, rr := b.Shape.Min, b.Shape.Max, float64(r/sc)
		return firstContact(func(p [3]float64) float64 {
			var d2 float64
			for i := range 3 {
				switch {
				case p[i] < float64(lo[i]):
					d2 += (float64(lo[i]) - p[i]) * (float64(lo[i]) - p[i])
				case p[i] > float64(hi[i]):
					d2 += (p[i] - float64(hi[i])) * (p[i] - float64(hi[i]))
				}
			}
			return math.Sqrt(d2) - rr
		}, a, e)
	case ShapeCylinder:
		c := b.Pose.ToWorld(b.Shape.Center)
		cr, h := float64(b.Shape.Radius*sc), float64(b.Shape.Height*sc)
		zlo, zhi := float64(c[2])-h/2, float64(c[2])+h/2
		return firstContact(func(p [3]float64) float64 {
			dr := math.Max(0, math.Hypot(p[0]-float64(c[0]), p[1]-float64(c[1]))-cr)
			dz := math.Max(0, math.Max(zlo-p[2], p[2]-zhi))
			return math.Hypot(dr, dz) - float64(r)
		}, from, to)
	}
	return 0, false
}

// firstContact is the smallest t in [0, 1] with f(a + t (b - a)) <= 0 for a
// function convex along the segment: t = 0 when the start is in contact,
// else the minimum is located by golden-section search and the crossing
// before it by bisection (fixed iteration counts, deterministic).
func firstContact(f func([3]float64) float64, a32, b32 [3]float32) (float32, bool) {
	a := [3]float64{float64(a32[0]), float64(a32[1]), float64(a32[2])}
	d := [3]float64{float64(b32[0]) - a[0], float64(b32[1]) - a[1], float64(b32[2]) - a[2]}
	at := func(t float64) float64 {
		return f([3]float64{a[0] + d[0]*t, a[1] + d[1]*t, a[2] + d[2]*t})
	}
	if at(0) <= 0 {
		return 0, true
	}
	const g = 0.6180339887498949
	lo, hi := 0.0, 1.0
	x1, x2 := hi-g*(hi-lo), lo+g*(hi-lo)
	f1, f2 := at(x1), at(x2)
	for range 80 {
		if f1 <= 0 || f2 <= 0 {
			break
		}
		if f1 < f2 {
			hi, x2, f2 = x2, x1, f1
			x1 = hi - g*(hi-lo)
			f1 = at(x1)
		} else {
			lo, x1, f1 = x1, x2, f2
			x2 = lo + g*(hi-lo)
			f2 = at(x2)
		}
	}
	var in float64
	switch {
	case f1 <= 0:
		in = x1
	case f2 <= 0:
		in = x2
	case at(1) <= 0:
		in = 1
	default:
		return 0, false
	}
	lo, hi = 0, in
	for range 60 {
		m := (lo + hi) / 2
		if at(m) <= 0 {
			hi = m
		} else {
			lo = m
		}
	}
	return float32(hi), true
}
