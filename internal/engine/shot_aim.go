package engine

import (
	"math"

	"joanofarc/internal/physics"
)

// unitClassSiege is unit type +2 == 8 (SIEGE_WEAPON).
const unitClassSiege = 8

// aimNoise is 0x512130 on the shooter: 0 for the controlled hero and for a
// siege weapon (type +2 == 8); otherwise rand(ARR_ACCU) from the sim stream,
// negated when a second draw rand(2) is non-zero [C: dq 0x512130, ECX = the
// shooter at dis 0x513B08].
func (cb *combatSim) aimNoise(s *cunit) float32 {
	if s.hero || s.class == unitClassSiege || cb.arrAccu <= 0 {
		return 0
	}
	v := int(cb.rng.Range(uint32(cb.arrAccu)))
	if cb.rng.Range(2) != 0 {
		v = -v
	}
	return float32(int16(v))
}

// aimAtUnit is the target point 0x5133E0 hands its solver 0x496D40 for a
// unit target (s +0x2DB) of families 1-5 [C: dq 0x5133E0 cases 1/2 and 3-5]:
//   - every family raises the target z by the target type's height (+0x109)
//     x 0.8;
//   - PROJ / EXPL only, when the shooter-target distance (before the noise)
//     is above 300: x and y each get the shooter's aim noise first; then, when
//     the solved horizontal direction and the shooter's facing (unit +0x2F5
//     body +0x8C, +0x58/+0x5C) have dot < 0.9, the shot is re-aimed at the
//     shooter's position (z raised the same) plus the noisy target distance
//     along the facing, with fresh noise on x and y.
//
// The re-aim is not a lead on the target's velocity, as h2 Q2.21 reads it:
// the vector compared is the shooter's own [H: read as its facing; the port
// uses the heading]. Item targets (s +0x2DD) keep the caller's point [H].
func (cb *combatSim) aimAtUnit(s, t *cunit, fam int) [3]float32 {
	sp, tp := cb.pos(s), cb.pos(t)
	raise := float32(t.height) * physics.AimHeightFactor
	if fam != physics.FamPROJ && fam != physics.FamEXPL {
		tp[2] += raise
		return tp
	}
	far := dist3(tp, sp) > physics.AimNoiseDistance
	if far {
		tp[0] += cb.aimNoise(s)
		tp[1] += cb.aimNoise(s)
	}
	tp[2] += raise
	if !far {
		return tp
	}
	prm := cb.projs[physics.FamilyNames[fam]]
	from := physics.LaunchPoint(prm, sp)
	dx, dy := float64(tp[0]-from[0]), float64(tp[1]-from[1])
	n := math.Hypot(dx, dy)
	rad := float64(cb.heading(s)) * math.Pi / 180
	fx, fy := math.Cos(rad), math.Sin(rad)
	if n == 0 || float32((dx*fx+dy*fy)/n) >= physics.LeadDot {
		return tp
	}
	base := sp
	base[2] += raise
	d := dist3(tp, base)
	out := [3]float32{base[0] + float32(d*fx), base[1] + float32(d*fy), base[2]}
	out[0] += cb.aimNoise(s)
	out[1] += cb.aimNoise(s)
	return out
}
