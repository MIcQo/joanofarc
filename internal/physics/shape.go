package physics

import (
	"math"
	"strconv"
	"strings"
)

// Collision shapes of unit types and items [C: 0x6A1BB0, docs/ghidra/i34 3.6,
// i30d G5]: the CollisionType block of unit.res / .pro (unit type +0x1C3,
// item type +0x1E9, copied to model +0xB8). The projectile unit test
// 0x68DE40 dispatches on the shape kind and keeps the earliest hit t in
// [0, 1].

// Shape kinds (+0x00 of the 0x40-byte shape block).
const (
	ShapeNone     = 0
	ShapeSphere   = 1
	ShapeBox      = 2
	ShapeCylinder = 3
)

// Shape is one collision shape in the owner's frame (x forward along the
// heading, z up from the feet), world units.
type Shape struct {
	Kind int
	// Center is the sphere or cylinder centre; Radius its radius; Height the
	// cylinder height.
	Center         [3]float32
	Radius, Height float32
	// Min / Max are the Box3d Inf / Sup corners.
	Min, Max [3]float32
}

// ShapeFromRaw reads the CollisionType block from a unit.res / .pro key map
// (lower-case keys, as resources.UnitDef.Raw). ok is false when the type has
// no CollisionType (the caller keeps its fallback test). Keys: Box3dInfX/Y/Z,
// Box3dSupX/Y/Z; CylinderCenterX/Y/Z, CylinderRadius, CylinderHeight
// [C: i34 3.6]. The shipped data has no Sphere; its keys SphereCenterX/Y/Z and
// SphereRadius are [C: i34 §3.6] (the parser reads the four values positionally). The
// model scale (+0x28) is 1 for units (no scale key) [C i53]; items use the .stg Scale.
func ShapeFromRaw(raw map[string]string) (Shape, bool) {
	kind, ok := raw["collisiontype"]
	if !ok {
		return Shape{}, false
	}
	f := func(k string) float32 {
		v, err := strconv.ParseFloat(strings.TrimSpace(raw[k]), 32)
		if err != nil {
			return 0
		}
		return float32(v)
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "sphere":
		return Shape{Kind: ShapeSphere, Center: [3]float32{f("spherecenterx"), f("spherecentery"), f("spherecenterz")}, Radius: f("sphereradius")}, true
	case "box3d":
		return Shape{Kind: ShapeBox,
			Min: [3]float32{f("box3dinfx"), f("box3dinfy"), f("box3dinfz")},
			Max: [3]float32{f("box3dsupx"), f("box3dsupy"), f("box3dsupz")}}, true
	case "cylinder":
		return Shape{Kind: ShapeCylinder, Center: [3]float32{f("cylindercenterx"), f("cylindercentery"), f("cylindercenterz")},
			Radius: f("cylinderradius"), Height: f("cylinderheight")}, true
	}
	return Shape{Kind: ShapeNone}, true
}

// SegmentHit tests the projectile step from -> to against the shape of a
// body at pos with heading headingDeg (degrees, counter-clockwise about +Z)
// and returns the earliest segment parameter t in [0, 1] [C: earliest t of
// 0x68DE40]. The projectile is a point [H: the original sweeps the
// projectile's own shape]. A cylinder spans Center.z +- Height/2 [S: the
// shipped foot units have centre z 40 and height 80, feet to head]. A start
// point inside the shape hits at t = 0. ShapeNone never hits.
func (s Shape) SegmentHit(pos [3]float32, headingDeg float32, from, to [3]float32) (float32, bool) {
	a := toShapeFrame(pos, headingDeg, from)
	b := toShapeFrame(pos, headingDeg, to)
	switch s.Kind {
	case ShapeBox:
		return segBox(a, b, s.Min, s.Max)
	case ShapeCylinder:
		return segCylinder(a, b, s.Center, s.Radius, s.Height)
	case ShapeSphere:
		return segSphere(a, b, s.Center, s.Radius)
	}
	return 0, false
}

func toShapeFrame(pos [3]float32, headingDeg float32, p [3]float32) [3]float64 {
	dx, dy := float64(p[0]-pos[0]), float64(p[1]-pos[1])
	sn, cs := math.Sincos(-float64(headingDeg) * math.Pi / 180)
	return [3]float64{cs*dx - sn*dy, sn*dx + cs*dy, float64(p[2] - pos[2])}
}

// segBox is the slab test of the segment a -> b against [lo, hi].
func segBox(a, b [3]float64, lo, hi [3]float32) (float32, bool) {
	t0, t1 := 0.0, 1.0
	for i := range 3 {
		d := b[i] - a[i]
		l, h := float64(lo[i]), float64(hi[i])
		if d == 0 {
			if a[i] < l || a[i] > h {
				return 0, false
			}
			continue
		}
		ta, tb := (l-a[i])/d, (h-a[i])/d
		if ta > tb {
			ta, tb = tb, ta
		}
		t0, t1 = math.Max(t0, ta), math.Min(t1, tb)
		if t0 > t1 {
			return 0, false
		}
	}
	return float32(t0), true
}

// segCylinder tests the segment against the upright cylinder around c.
func segCylinder(a, b [3]float64, c [3]float32, r, h float32) (float32, bool) {
	if r <= 0 {
		return 0, false
	}
	zlo, zhi := float64(c[2])-float64(h)/2, float64(c[2])+float64(h)/2
	ax, ay := a[0]-float64(c[0]), a[1]-float64(c[1])
	dx, dy, dz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	rr := float64(r) * float64(r)
	t0, t1 := 0.0, 1.0
	qa := dx*dx + dy*dy
	qc := ax*ax + ay*ay - rr
	if qa == 0 {
		if qc > 0 {
			return 0, false
		}
	} else {
		qb := 2 * (ax*dx + ay*dy)
		disc := qb*qb - 4*qa*qc
		if disc < 0 {
			return 0, false
		}
		sq := math.Sqrt(disc)
		t0, t1 = math.Max(t0, (-qb-sq)/(2*qa)), math.Min(t1, (-qb+sq)/(2*qa))
		if t0 > t1 {
			return 0, false
		}
	}
	if dz == 0 {
		if a[2] < zlo || a[2] > zhi {
			return 0, false
		}
		return float32(t0), true
	}
	ta, tb := (zlo-a[2])/dz, (zhi-a[2])/dz
	if ta > tb {
		ta, tb = tb, ta
	}
	t0, t1 = math.Max(t0, ta), math.Min(t1, tb)
	if t0 > t1 {
		return 0, false
	}
	return float32(t0), true
}

// segSphere tests the segment against the sphere around c.
func segSphere(a, b [3]float64, c [3]float32, r float32) (float32, bool) {
	if r <= 0 {
		return 0, false
	}
	var ac, d [3]float64
	for i := range 3 {
		ac[i], d[i] = a[i]-float64(c[i]), b[i]-a[i]
	}
	qa := d[0]*d[0] + d[1]*d[1] + d[2]*d[2]
	qb := 2 * (ac[0]*d[0] + ac[1]*d[1] + ac[2]*d[2])
	qc := ac[0]*ac[0] + ac[1]*ac[1] + ac[2]*ac[2] - float64(r)*float64(r)
	if qc <= 0 {
		return 0, true
	}
	if qa == 0 {
		return 0, false
	}
	disc := qb*qb - 4*qa*qc
	if disc < 0 {
		return 0, false
	}
	t := (-qb - math.Sqrt(disc)) / (2 * qa)
	if t < 0 || t > 1 {
		return 0, false
	}
	return float32(t), true
}
