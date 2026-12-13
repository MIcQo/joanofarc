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
