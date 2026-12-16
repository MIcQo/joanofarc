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
	return cb.typeRangeItem(s)
}

// typeRangeItem is the item of the unit type's SRangeWeaponId (type +0x177):
// the item 0x507FC0 creates as the flight item of families 3-5 (STM, STC,
// CAN; 0x49EA90(type +0x177)) [C dq 0x507FC0 l.99-151]. ok is false when the
// type names none.
func (cb *combatSim) typeRangeItem(s *cunit) (resources.ItemDef, bool) {
	if cb.items == nil || s == nil {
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
		// sh.pr.Pos is already in stage-local coordinates (cb.pos / shotOrigin).
		mat := shotMatrix(sh.pr.Pos, sh.orient())
		out = m.appendPlanes(out, "shot", mat)
		out = wo.pv.fx.trailPlane(out, sh.trail, mat, sh.trailTex)
	}
	return out
}

// shotTrail is the trail of 0x5133E0 families 0, 1 and 2 (cases 0 and
// 1 / 2): a new trail object (0x687130) on the flight item (0x6871F0, its
// type's BlurVertexCtr points) started with the record's lifetime +0x32
// (0x687500(TL); 0 falls back to 1300 ms). The trail is sampled through the
// flight model's matrix while the shot is drawn (0x687880 from the actor
// draw) and deleted with the record on a hit or its end (0x687410 from
// 0x4FCC00 / 0x4551F0), so a finished shot draws no ribbon.
func (cb *combatSim) shotTrail(s *cunit, sh *shot) {
	if sh.fam > physics.FamEXPL || cb.ps == nil {
		return
	}
	if it, ok := cb.shotAmmoItem(s); ok {
		cb.startShotTrail(sh, it)
	}
}

// startShotTrail builds and starts the trail of shot sh from its flight
// item it (no trail for families past EXPL or an item without blur points).
func (cb *combatSim) startShotTrail(sh *shot, it resources.ItemDef) {
	if sh.fam > physics.FamEXPL || cb.ps == nil {
		return
	}
	if sh.trail = rendering.NewSlashTrail(it.BlurVertices); sh.trail == nil {
		return
	}
	sh.trailTex = it.BlurTexture
	sh.trail.Start(uint32(cb.ps.mm.clock), uint32(int32(sh.pr.Params.TL)))
}

// orient is the direction the model points along (i58 Q4).
func (sh *shot) orient() [3]float32 {
	if sh.fam == physics.FamPROJ || sh.fam == physics.FamEXPL || sh.dir == ([3]float32{}) {
		return sh.pr.Velocity
	}
	return sh.dir
}
