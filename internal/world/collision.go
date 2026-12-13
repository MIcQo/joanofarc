package world

import "math"

// Cylinder is a vertical collision cylinder: units use their unit.res
// CylinderRadius (15 for most) and Height; GAMEPLAY.RES BODY_R (32) is the
// body radius used for melee reach (S07 §4.1, S09).
type Cylinder struct {
	X, Y, Z float32 // base centre
	Radius  float32
	Height  float32
	// WallRadius is the navmesh wall clearance of the per-frame body move
	// (0x6A45A0 l.462-486 -> 0x6718C0 / 0x6A9570): max(body +0x27E, +0x282)
	// for body types 9, 0xA, 0xB, 0xE, 0xF, 0x11, a third of it for types 6/7,
	// and 0 for the hero (type 0), AI units on foot (type 1) and projectiles
	// [C i58 Q5]. Radius stays the unit-to-unit separation radius.
	WallRadius float32
}

// MoveRadius is the wall clearance rule of the body move for body type bt
// with shape half-extents sx, sy [C i58 Q5; S: types 6/7 are mounts].
func MoveRadius(bt int, sx, sy float32) float32 {
	switch bt {
	case 9, 0xA, 0xB, 0xE, 0xF, 0x11:
		return max(sx, sy)
	case 6, 7:
		return max(sx, sy) / 3
	}
	return 0
}

// Overlaps reports whether two cylinders intersect (strictly: touching
// cylinders do not overlap).
func (c Cylinder) Overlaps(o Cylinder) bool {
	if c.Z+c.Height <= o.Z || o.Z+o.Height <= c.Z {
		return false
	}
	dx, dy := float64(o.X-c.X), float64(o.Y-c.Y)
	r := float64(c.Radius + o.Radius)
	return dx*dx+dy*dy < r*r
}

// Separation returns the horizontal displacement that moves c out of o along
// the line between their centres (zero when they do not overlap). Coincident
// centres separate along +X [H: the original response was not decoded; this
// is a symmetric push-out].
func (c Cylinder) Separation(o Cylinder) (dx, dy float32) {
	if !c.Overlaps(o) {
		return 0, 0
	}
	ex, ey := float64(c.X-o.X), float64(c.Y-o.Y)
	d := math.Hypot(ex, ey)
	need := float64(c.Radius+o.Radius) - d
	if d == 0 {
		return float32(need), 0
	}
	return float32(ex / d * need), float32(ey / d * need)
}

// CylinderHits returns the indices of cylinders in others that overlap c.
func CylinderHits(c Cylinder, others []Cylinder) []int {
	var out []int
	for i, o := range others {
		if c.Overlaps(o) {
			out = append(out, i)
		}
	}
	return out
}

// SegmentHitsCylinder reports whether the segment p0→p1 passes through c, and
// the segment parameter t ∈ [0,1] of the first contact (projectile hits).
func SegmentHitsCylinder(p0, p1 [3]float32, c Cylinder) (float32, bool) {
	ox, oy := float64(p0[0]-c.X), float64(p0[1]-c.Y)
	dx, dy := float64(p1[0]-p0[0]), float64(p1[1]-p0[1])
	r := float64(c.Radius)
	a := dx*dx + dy*dy
	b := 2 * (ox*dx + oy*dy)
	cc := ox*ox + oy*oy - r*r
	var t float64
	switch {
	case cc <= 0:
		t = 0 // starts inside the circle
	case a == 0:
		return 0, false
	default:
		disc := b*b - 4*a*cc
		if disc < 0 {
			return 0, false
		}
		t = (-b - math.Sqrt(disc)) / (2 * a)
		if t < 0 || t > 1 {
			return 0, false
		}
	}
	z := float64(p0[2]) + t*float64(p1[2]-p0[2])
	if z < float64(c.Z) || z > float64(c.Z+c.Height) {
		return 0, false
	}
	return float32(t), true
}
