package structure

import "math"

// Reach is the attacker side of ReachItem (0x49A010, i40 1.2). Positions are
// in the frame of the itemPos passed to ReachItem.
type Reach struct {
	Shown bool // att +0x2ED
	// Hostile is 0x4B6860(item nation, attacker nation): same nation never,
	// nation 0 on either side always.
	Hostile bool
	// Range is the action's anim group +0x30 and Weapon the weapon item type
	// +0x32 (the second hand slot overrides the first; negative counts 0).
	Range, Weapon int
	Pos           [3]float32 // attacker position (0x4FEDB0)
	HeadingDeg    float32    // att +0x1A, degrees (0 = +X, counter-clockwise)
	// A1, A2 are the action's angle window (anim group +0x40/+0x44, degrees).
	A1, A2 float32
}

// ReachItem is 0x49A010(item, attacker, mode): mode 0 (OBSTACLE, BOX, WALL)
// tests the bearing of the item inside the action's angle window; mode 1
// (GATE) casts up to five rays of length reach against the footprint
// rectangle.
func ReachItem(s *Structure, itemPos [3]float32, r Reach, mode int) bool {
	if !r.Shown || !r.Hostile {
		return false
	}
	w := r.Weapon
	if w < 0 {
		w = 0
	}
	reach := r.Range + w
	if !footprint(s, itemPos, r.Pos, reach) {
		return false
	}
	if math.Abs(float64(r.Pos[2]-itemPos[2])) > float64(reach) {
		return false
	}
	a1, a2 := r.A1, r.A2
	if mode == 0 {
		b := relBearing(r.HeadingDeg, r.Pos, itemPos)
		return min(a1, a2) <= b && b <= max(a1, a2)
	}
	h := float64(r.HeadingDeg) * math.Pi / 180
	hit := func(ang float64) bool { return rayHits(s, itemPos, r.Pos, ang, float64(reach)) }
	const deg = 0.017453292
	if hit(h) || hit(h+float64(a1)*deg) || hit(h+float64(a2)*deg) {
		return true
	}
	if a1 > 90 || a1 < -90 {
		if hit(h + sign(a1)*1.5707964) {
			return true
		}
	}
	if a2 > 90 || a2 < -90 {
		if hit(h + sign(a2)*1.5707964) {
			return true
		}
	}
	return false
}

func sign(v float32) float64 {
	if v > 0 {
		return 1
	}
	return -1
}

// relBearing is the attacker heading minus the bearing of p from the attacker,
// in degrees wrapped to [-180, 180] (the 0x505960 convention, [S] for
// 0x5059B0).
func relBearing(headingDeg float32, from, p [3]float32) float32 {
	if from[0] == p[0] && from[1] == p[1] {
		return 0
	}
	b := math.Atan2(float64(p[1]-from[1]), float64(p[0]-from[0])) * 180 / math.Pi
	d := float64(headingDeg) - b
	for d > 180 {
		d -= 360
	}
	for d < -180 {
		d += 360
	}
	return float32(d)
}

// toLocal rotates a point into the item frame (rotation by -yaw about the
// item position).
func toLocal(s *Structure, itemPos [3]float32, x, y float32) (float64, float64) {
	dx, dy := float64(x-itemPos[0]), float64(y-itemPos[1])
	c, sn := math.Cos(-float64(s.Yaw)), math.Sin(-float64(s.Yaw))
	return c*dx - sn*dy, sn*dx + c*dy
}

// footprint is 0x41C5E0: the point lies in the footprint rectangle
// |x| <= Width/2 + margin, |y| <= Height/2 + margin (integer halves) of the
// item frame.
func footprint(s *Structure, itemPos, p [3]float32, margin int) bool {
	lx, ly := toLocal(s, itemPos, p[0], p[1])
	hw, hh := s.Proto.Width/2, s.Proto.Height/2
	return float64(-hw-margin) <= lx && lx <= float64(hw+margin) && float64(-hh-margin) <= ly && ly <= float64(hh+margin)
}

// rayHits is 0x444A20: the segment from the attacker along ang (radians) of
// length reach crosses one of the four rectangle edges.
func rayHits(s *Structure, itemPos, from [3]float32, ang, reach float64) bool {
	ax, ay := toLocal(s, itemPos, from[0], from[1])
	ex := from[0] + float32(math.Cos(ang)*reach)
	ey := from[1] + float32(math.Sin(ang)*reach)
	bx, by := toLocal(s, itemPos, ex, ey)
	hw, hh := float64(s.Proto.Width/2), float64(s.Proto.Height/2)
	edges := [4][4]float64{
		{-hw, -hh, hw, -hh}, {hw, -hh, hw, hh}, {hw, hh, -hw, hh}, {-hw, hh, -hw, -hh},
	}
	for _, e := range edges {
		if segCross(ax, ay, bx, by, e[0], e[1], e[2], e[3]) {
			return true
		}
	}
	return false
}

// segCross: segments p1-p2 and p3-p4 intersect with both parameters in [0, 1]
// [S: the helper 0x664C60 is not opened].
func segCross(x1, y1, x2, y2, x3, y3, x4, y4 float64) bool {
	d := (x2-x1)*(y4-y3) - (y2-y1)*(x4-x3)
	if d == 0 {
		return false
	}
	t := ((x3-x1)*(y4-y3) - (y3-y1)*(x4-x3)) / d
	u := ((x3-x1)*(y2-y1) - (y3-y1)*(x2-x1)) / d
	return t >= 0 && t <= 1 && u >= 0 && u <= 1
}

// CanOperate is 0x428600(unit): may the unit open or close the gate? Refused
// in a cut scene or when the unit is hidden; a foreign gate (nation set and
// different) only from outside the (-90, 90) degree bearing window of the gate
// frame, with max HP >= 1 and not a WOODDOOR; a destroyed gate never; then the
// unit must stand within 200 units of the gate.
func CanOperate(s *Structure, u Operator) bool {
	if u.InCutScene || !u.Shown {
		return false
	}
	if s.Nation != 0 && s.Nation != u.Nation {
		if s.Proto.Class != ClassGate {
			return false
		}
		b := GateBearing(s, u.Pos)
		if b > -90 && b < 90 {
			return false
		}
		if s.MaxHP < 1 || s.Proto.Struction == StructWoodDoor {
			return false
		}
	}
	if s.Proto.Class == ClassGate && s.MaxHP > 0 && s.HP == 0 {
		return false
	}
	dx, dy, dz := float64(u.Pos[0]-s.Pos[0]), float64(u.Pos[1]-s.Pos[1]), float64(u.Pos[2]-s.Pos[2])
	return dx*dx+dy*dy+dz*dz <= InteractRangeSq // 0x428600: 3-D length_sq to item +0x56 <= 40000 (inclusive)
}

// GateBearing is 0x41AF80: the bearing of p in the gate frame, degrees in
// [-180, 180] (0 = the gate's +X axis) [S for the side convention].
func GateBearing(s *Structure, p [3]float32) float32 {
	b := math.Atan2(float64(p[1]-s.Pos[1]), float64(p[0]-s.Pos[0]))*180/math.Pi - float64(s.Yaw)*180/math.Pi
	for b > 180 {
		b -= 360
	}
	for b < -180 {
		b += 360
	}
	return float32(b)
}

// SegmentHits reports whether the segment from-to passes through the
// footprint rectangle (Width x Height in the item frame) at a height of 0..zBand
// above the item, and the segment parameter of the entry point
// [H: the original collides projectiles with the item model].
func SegmentHits(s *Structure, itemPos, from, to [3]float32, zBand float32) (float32, bool) {
	if s.Proto.Width <= 0 || s.Proto.Height <= 0 {
		return 0, false
	}
	ax, ay := toLocal(s, itemPos, from[0], from[1])
	bx, by := toLocal(s, itemPos, to[0], to[1])
	hw, hh := float64(s.Proto.Width/2), float64(s.Proto.Height/2)
	t0, t1 := 0.0, 1.0
	clip := func(p, q float64) bool { // Liang-Barsky
		if p == 0 {
			return q >= 0
		}
		r := q / p
		if p < 0 {
			if r > t1 {
				return false
			}
			t0 = max(t0, r)
		} else {
			if r < t0 {
				return false
			}
			t1 = min(t1, r)
		}
		return true
	}
	dx, dy := bx-ax, by-ay
	if !clip(-dx, ax+hw) || !clip(dx, hw-ax) || !clip(-dy, ay+hh) || !clip(dy, hh-ay) || t0 > t1 {
		return 0, false
	}
	for _, t := range [2]float64{t0, t1} {
		z := float64(from[2]) + float64(to[2]-from[2])*t - float64(itemPos[2])
		if z >= 0 && z <= float64(zBand) {
			return float32(t), true
		}
	}
	return 0, false
}
