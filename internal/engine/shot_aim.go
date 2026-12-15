package engine

import (
	"math"
	"strings"

	"joanofarc/internal/gameplay/structure"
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
// the vector compared is the shooter's facing (body +0x8C matrix _11/_12,
// the world X axis; the port's heading) [C i56 Q3a]. Item targets (s +0x2DD)
// take the same path through aimAtItem.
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

// aimAtItem is the item-target (s +0x2DD) branch of 0x5133E0 [C: dq 0x5133E0
// l.354-420 and l.502-530; i56 Q3a]. The target is the item position
// (0x499930) raised by:
//   - families 1/2 (PROJ, EXPL): the item model's bound (model +0x40, its
//     bounding sphere radius), or the type's short +0x26 (the footprint
//     depth, Proto.Height) without a model. Beyond 300 units (the distance
//     from the shooter's position, taken before the raise) x and y get the
//     aim noise; when the solved horizontal velocity and
//     the facing have dot < 0.9 the point becomes the shooter position with z
//     raised by the shooter's own model bound, plus |noisy target - that
//     base| along the facing, with fresh x / y noise;
//   - families 3-5: by the type's collision shape +0x1E9: sphere -> radius
//     (+0x1F9), box -> (max z - min z) / 2, cylinder -> height / 2, none ->
//     model bound / 4 or +0x26. No noise. No shipped .pro sets a collision
//     shape (ground_drop.go), so the port takes the "none" arm [S].
func (cb *combatSim) aimAtItem(s *cunit, it *structure.Structure, fam int) [3]float32 {
	tp := cb.structLocal(it.Pos)
	sp := cb.pos(s)
	bound, ok := cb.structBound(it)
	if fam != physics.FamPROJ && fam != physics.FamEXPL {
		if ok {
			tp[2] += bound / 4
		} else {
			tp[2] += float32(it.Proto.Height)
		}
		return tp
	}
	far := dist3(tp, sp) > physics.AimNoiseDistance
	if ok {
		tp[2] += bound
	} else {
		tp[2] += float32(it.Proto.Height)
	}
	if far {
		tp[0] += cb.aimNoise(s)
		tp[1] += cb.aimNoise(s)
	}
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
	base[2] += unitBound(s)
	d := dist3(tp, base)
	out := [3]float32{base[0] + float32(d*fx), base[1] + float32(d*fy), base[2]}
	out[0] += cb.aimNoise(s)
	out[1] += cb.aimNoise(s)
	return out
}

// unitBound is a unit's model bound (model +0x40: the skinned mesh's
// bounding sphere radius, the header radius halved, mesh.AM1.ModelSphere),
// 0 without a loaded model.
func unitBound(u *cunit) float32 {
	if u.char != nil && u.char.Model != nil && u.char.Model.Mesh != nil {
		_, r := u.char.Model.Mesh.ModelSphere()
		return r
	}
	return 0
}

// structBound is the bounding sphere radius of the structure's current level
// model (model +0x40); ok is false without a model file. Cached per path.
func (cb *combatSim) structBound(it *structure.Structure) (float32, bool) {
	name := it.Model()
	if name == "" || strings.EqualFold(name, "none") || cb.vf == nil {
		return 0, false
	}
	key := strings.ToLower(it.Proto.Dir + "|" + name)
	if r, ok := cb.bounds[key]; ok {
		return r, r > 0
	}
	r := modelSphereRadius(cb.vf, it.Proto.Dir+"/"+name)
	if r == 0 {
		r = modelSphereRadius(cb.vf, name)
	}
	if cb.bounds == nil {
		cb.bounds = map[string]float32{}
	}
	cb.bounds[key] = r
	return r, r > 0
}
