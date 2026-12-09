package animation

import (
	"math"

	"joanofarc/internal/resources"
)

// HitScript is an animscr.res entry (doc 04 §10b, S05 §3c) referenced by an
// action table's SCRIPT column. Times are ms since the action started.
type HitScript struct {
	resources.AnimScript
}

// Window returns the hit window [start, end] in ms. An EndTime that is not
// after StartTime (EndTime 0 on the energy attacks, e.g. JOAN_ATK_ENERGY_A
// 1150/0) keeps the window open until the end of the clip [S].
func (h *HitScript) Window(clipMs int) (start, end int) {
	start, end = h.StartTime, h.EndTime
	if end <= start {
		end = max(clipMs, start)
	}
	return start, end
}

// Active reports whether tMs lies inside the hit window (inclusive).
func (h *HitScript) Active(tMs, clipMs int) bool {
	s, e := h.Window(clipMs)
	return tMs >= s && tMs <= e
}

// InCone reports whether target lies in the hit volume of an attacker at
// attacker facing headingDeg (0° = +X, 90° = +Y; Z up):
//   - horizontal distance ≤ Range [S: a cylinder, not a sphere];
//   - the bearing to the target relative to the heading, in degrees and
//     counter-clockwise positive [S], lies in [StartHorizontalAngle,
//     EndHorizontalAngle], measured counter-clockwise from the start so that
//     wrapped spans (-260, 180/-10) work; a span of 360° or more is a full
//     circle;
//   - the elevation atan2(dz, horizontal distance) lies in
//     [StartVerticalAngle, EndVerticalAngle].
//
// A target at the attacker's exact position is always in the cone.
func (h *HitScript) InCone(attacker [3]float32, headingDeg float32, target [3]float32) bool {
	dx := float64(target[0] - attacker[0])
	dy := float64(target[1] - attacker[1])
	dz := float64(target[2] - attacker[2])
	horiz := math.Hypot(dx, dy)
	if horiz > float64(h.Range) {
		return false
	}
	if horiz == 0 && dz == 0 {
		return true
	}
	elev := math.Atan2(dz, horiz) * 180 / math.Pi
	if elev < float64(h.StartVerticalAngle) || elev > float64(h.EndVerticalAngle) {
		return false
	}
	if horiz == 0 {
		return true
	}
	bearing := math.Atan2(dy, dx)*180/math.Pi - float64(headingDeg)
	return angleInSpan(bearing, float64(h.StartHorizontalAngle), float64(h.EndHorizontalAngle))
}

// InSwingVolume is the melee test of 0x5048B0 [i4 section 3]: the 3D distance
// is at most Range+extraRange (weapon range), then only the horizontal cone
// is checked; the vertical angles are not used.
func (h *HitScript) InSwingVolume(attacker [3]float32, headingDeg float32, target [3]float32, extraRange float32) bool {
	dx := float64(target[0] - attacker[0])
	dy := float64(target[1] - attacker[1])
	dz := float64(target[2] - attacker[2])
	r := float64(h.Range) + float64(extraRange)
	if dx*dx+dy*dy+dz*dz > r*r {
		return false
	}
	if dx == 0 && dy == 0 {
		return true
	}
	bearing := math.Atan2(dy, dx)*180/math.Pi - float64(headingDeg)
	return angleInSpan(bearing, float64(h.StartHorizontalAngle), float64(h.EndHorizontalAngle))
}

// angleInSpan reports whether angle a (degrees) lies on the counter-clockwise
// arc from start to end.
func angleInSpan(a, start, end float64) bool {
	span := end - start
	if span >= 360 {
		return true
	}
	span = math.Mod(span, 360)
	if span < 0 {
		span += 360
	}
	d := math.Mod(a-start, 360)
	if d < 0 {
		d += 360
	}
	const eps = 1e-9
	return d <= span+eps || d >= 360-eps
}
