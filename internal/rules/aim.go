package rules

import "math"

// Bow aim assist [C i23 section 2, 0x42C260 / 0x42C830].

// AimConsts are AIM_R, AIM_MXD and AIM_HA ({CHARMOVE} of GAMEPLAY.RES).
type AimConsts struct {
	R, MaxDist, HalfAngle float32 // 25.0, 2500.0, 60.0 degrees
}

// AimCandidate is one potential target; Pos already carries the body-half-
// height lift (type +0x109 * 0.5).
type AimCandidate struct {
	ID  int
	Pos [3]float32
}

// AimView is the camera pose and the controller aim angles (degrees).
type AimView struct {
	Eye        [3]float32
	H, V       float32 // camera heading and pitch
	AimH, AimV float32 // controller aim angles (ctl +0xB1 / +0xB5)
	FPS        bool    // scheme 3: no heading limit
}

// wrapNear brings h (degrees) into [ref-180, ref+180].
func wrapNear(h, ref float32) float32 {
	for h < ref-180 {
		h += 360
	}
	for h > ref+180 {
		h -= 360
	}
	return h
}

// AimGate reports whether the camera pose lies within the aim limits: pitch
// always within HalfAngle of the controller angle, heading only outside FPS.
func (c AimConsts) AimGate(v AimView) bool {
	dh := absf(wrapNear(v.H, v.AimH) - v.AimH)
	dv := absf(v.V - v.AimV)
	return (v.FPS || dh <= c.HalfAngle) && dv <= c.HalfAngle
}

func absf(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

// AimRay is the unit forward vector of camera heading h and pitch v (degrees;
// positive pitch looks down, heading 0 = +X).
func AimRay(h, v float32) [3]float32 {
	hr, vr := float64(h)*math.Pi/180, float64(v)*math.Pi/180
	return [3]float32{float32(math.Cos(vr) * math.Cos(hr)), float32(math.Cos(vr) * math.Sin(hr)), float32(-math.Sin(vr))}
}

// FindAimTarget is 0x42C260: the nearest candidate (within MaxDist of the
// eye) whose perpendicular distance from the aim ray is at most
// R + distance/100. No front/back test (the dot product is squared); 0 = none.
// cands are in scan order (recno descending); the strict compare keeps the
// first of equally distant candidates.
func (c AimConsts) FindAimTarget(v AimView, cands []AimCandidate) int {
	if !c.AimGate(v) {
		return 0
	}
	ray := AimRay(v.H, v.V)
	best, res := c.MaxDist, 0
	for _, n := range cands {
		e := [3]float32{n.Pos[0] - v.Eye[0], n.Pos[1] - v.Eye[1], n.Pos[2] - v.Eye[2]}
		d2 := e[0]*e[0] + e[1]*e[1] + e[2]*e[2]
		dot := e[0]*ray[0] + e[1]*ray[1] + e[2]*ray[2]
		rl2 := ray[0]*ray[0] + ray[1]*ray[1] + ray[2]*ray[2]
		proj2 := dot * dot / rl2
		perp := float32(math.Sqrt(float64(max(d2-proj2, 0))))
		dist := float32(math.Sqrt(float64(d2)))
		if perp <= dist/100+c.R && dist < best {
			res, best = n.ID, dist
		}
	}
	return res
}

// AimLockHeld is 0x42C830: the lock survives while the target is within
// MaxDist of the hero and the camera pose is inside the gate.
func (c AimConsts) AimLockHeld(v AimView, hero, target [3]float32) bool {
	dx, dy, dz := target[0]-hero[0], target[1]-hero[1], target[2]-hero[2]
	if float32(math.Sqrt(float64(dx*dx+dy*dy+dz*dz))) > c.MaxDist {
		return false
	}
	return c.AimGate(v)
}
