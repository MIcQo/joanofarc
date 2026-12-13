package engine

import (
	"math"
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/physics"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
)

// Projectiles in flight. The simulation (cb.shots) moves physics.Projectile
// records; this file gives each live one its ammo item model, drawn like a
// unit (opaque, lit). [C i58 Q4] the in-flight model is the item's second
// ModelName (SetLevel(2): ARROW flies as arrow01_hold.smo), the base Model
// when there are fewer than two. The orientation is fixed at launch for
// families 0, 3, 4, 5 and follows the velocity for 1 and 2. Local +X is the
// flight direction [C i63 Q5: 0x5AC6A0 / 0x5AC810 rebuild the rotation with
// 0x60BF40 = RotZ(yaw)·RotY(pitch)·RotX(roll), yaw = atan2(dy, dx), pitch =
// asin(-dz), so M·(1,0,0) = d; shotMatrix is the same matrix]. [H] that the
// shipped arrow01_hold.SMO has its tip on +X (no bbox check was run).

// shotFlightModel is the flight model name of an ammo item ("" for none).
func shotFlightModel(it resources.ItemDef) string {
	m := strings.TrimSpace(itemLevelModel(it, 2))
	if strings.EqualFold(m, "none") {
		return ""
	}
	return m
}

// shotAmmoItem is the ammo item a unit shoots: the equipped ammo slot, else
// the unit type's SRangeWeaponId default (units placed without an equipment
// header, the AI archers [H]).
func (cb *combatSim) shotAmmoItem(s *cunit) (resources.ItemDef, bool) {
	if it, ok := cb.slotItem(cb.equipment(s), eqAmmo); ok {
		return it.def, true
	}
	if cb.items == nil {
		return resources.ItemDef{}, false
	}
	var raw map[string]string
	switch {
	case s.act != nil:
		raw = s.act.unit.Raw
	case cb.ps != nil && cb.ps.hero != nil:
		raw = cb.ps.hero.unit.Raw
	}
	code := strings.TrimSpace(raw["srangeweaponid"])
	if code == "" || strings.EqualFold(code, "none") {
		return resources.ItemDef{}, false
	}
	return cb.items.ByCode(code)
}

// shotModelName is the flight model of the shot s fires.
func (cb *combatSim) shotModelName(s *cunit) string {
	if s == nil {
		return ""
	}
	if it, ok := cb.shotAmmoItem(s); ok {
		return shotFlightModel(it)
	}
	return ""
}

// shotMatrix places a projectile model: translation to the stage-local
// position, yaw to the velocity heading and pitch to its climb (+X forward,
// [C i63 Q5]).
func shotMatrix(pos, vel [3]float32) mgl32.Mat4 {
	yaw := math.Atan2(float64(vel[1]), float64(vel[0]))
	pitch := math.Atan2(float64(vel[2]), math.Hypot(float64(vel[0]), float64(vel[1])))
	return mgl32.Translate3D(pos[0], pos[1], pos[2]).
		Mul4(mgl32.HomogRotate3DZ(float32(yaw))).
		Mul4(mgl32.HomogRotate3DY(float32(-pitch)))
}

// shotPlanes appends the model planes of every live shot.
func (wo *worldObjects) shotPlanes(out []rendering.RenderPlane) []rendering.RenderPlane {
	ps := wo.pv.play
	if ps == nil || ps.cb == nil || len(ps.cb.shots) == 0 || wo.e == nil {
		return out
	}
	cache := wo.e.weaponsFor(wo.pv.stage)
	for _, sh := range ps.cb.shots {
		if sh.dead || sh.pr == nil || sh.model == "" {
			continue
		}
		m := cache.load(sh.model)
		if m == nil {
			continue
		}
		out = m.appendPlanes(out, "shot", shotMatrix(ps.cb.structLocal(sh.pr.Pos), sh.orient()))
	}
	return out
}

// orient is the direction the model points along (i58 Q4).
func (sh *shot) orient() [3]float32 {
	if sh.fam == physics.FamPROJ || sh.fam == physics.FamEXPL || sh.dir == ([3]float32{}) {
		return sh.pr.Velocity
	}
	return sh.dir
}
