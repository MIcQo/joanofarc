package engine

import (
	"math"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
	"joanofarc/internal/ui"
)

// Projectile hits by collision shape and by family (docs/ghidra/i34 3.6,
// i30d G5, i31 1.3; 0x514C40, 0x4FCC00, 0x507FC0).
//
// Unit hits use the unit type's CollisionType block (Cylinder or Box3d in the
// shipped unit.res; physics.Shape): the earliest segment parameter wins, as
// in 0x68DE40. A type without a block keeps the radius test.
//
// Families: the 0x507FC0 key is the ammo item class its only caller 0x4EA700
// (from SHTOUT in 0x7C7AB0) passes: 0xD/0x10 ARW, 0xE/0x11 PROJ, 0xF/0x12
// EXPL, 0x13 CAN, 0x14 STC (i51). The port keys it on the launch action;
// siege engines that shoot without one use their Special kind [H: the
// engines' own fire path was not found]. 0x4EEF00 takes the target table as
// its second argument (1 = units, routed by 0x4EF090 to 0x75D540; 2 =
// items) and the source kind as its fourth (1 = a unit source, the
// structure events' Sub). Structure events of a hit (0x514C40 item branch):
// EXPL (2) posts 0x2000 (fire) and STM / STC / CAN (3-5) post 0x40 to the
// items within 150 units of the impact plus a post aimed at the hit item.
// Ground impact (0x4FCC00 l.139-210): EXPL posts 0x2000 to units and to
// items, STM / STC post 0x40 to units only, CAN posts nothing.
// 0x4000 (sub 2) comes only from exploding kegs (0x48FA50), which the
// structure set already chains; siege shots do not post it.

// shotSphere is the collision sphere of the flight item a shot of s shows
// (0x507FC0: factory 0x49EA90, SetLevel(2), show 0x4227C0 -> 0x41E850)
// [C: i71 Q1, dq 0x507FC0]: an ammo item type 0x0D..0x12 is a sphere of
// radius 10 at the model origin, any other type the geometry sphere of its
// level-2 model; a Sphere CollisionType on the item replaces it (item.res
// ships none). The flight item has no .stg scale, so +0x28 is 1. Families
// 0-2 show the shooter's ammo item (0x497580, shotAmmoItem); families 3-5
// (STM, STC, CAN) show the unit type's SRangeWeaponId item (type +0x177,
// typeRangeItem). Without an item, families 0-2 keep the ammo radius 10.
// Every shipped type that fires families 3-5 names an item (CANNON
// CANNONBALL, TREBUCHET TREB_ROCK; TestRealSiegeShotSphere), so the radius 0
// of a type naming none is not reached with shipped data.
func (cb *combatSim) shotSphere(s *cunit, fam int) ([3]float32, float32) {
	var it resources.ItemDef
	ok := false
	if s != nil {
		switch fam {
		case physics.FamSTM, physics.FamSTC, physics.FamCAN:
			it, ok = cb.typeRangeItem(s)
		default:
			it, ok = cb.shotAmmoItem(s)
		}
	}
	if ok {
		if sh, ok := physics.ShapeFromRaw(it.Raw); ok && sh.Kind == physics.ShapeSphere {
			return sh.Center, sh.Radius
		}
		if t := ui.ItemTypeID(it.ItemType); t >= ui.ItemTypeArrowMin && t <= ui.ItemTypeAmmoMax {
			return [3]float32{}, pickupAmmoR
		}
		if c, r, ok := modelBoundSphere(cb.vf, shotFlightModel(it)); ok {
			return c, r
		}
		return [3]float32{}, 0
	}
	switch fam {
	case physics.FamARW, physics.FamPROJ, physics.FamEXPL:
		return [3]float32{}, pickupAmmoR
	}
	return [3]float32{}, 0
}

// hitCentre is the world (stage-local) centre of the shot's collision
// sphere with the flight model at p, oriented as it is drawn (shotMatrix).
func (sh *shot) hitCentre(p [3]float32) [3]float32 {
	if sh.hitC == ([3]float32{}) || sh.pr == nil {
		return p
	}
	v := shotMatrix(p, sh.orient()).Mul4x1(mgl32.Vec4{sh.hitC[0], sh.hitC[1], sh.hitC[2], 1})
	return [3]float32{v[0], v[1], v[2]}
}

// shotAreaRadius is the 150.0 (0x43160000) radius of the impact events.
const shotAreaRadius = 150

// unitShape caches a unit type's collision shape; ok is false when the type
// has no CollisionType block.
type unitShape struct {
	s  physics.Shape
	ok bool
}

// shapeOf reads the unit type's CollisionType block once.
func (cb *combatSim) shapeOf(cu *cunit) *unitShape {
	if cu.shape != nil {
		return cu.shape
	}
	var raw map[string]string
	switch {
	case cu.hero && cb.ps != nil && cb.ps.hero != nil:
		raw = cb.ps.hero.unit.Raw
	case cu.act != nil:
		raw = cu.act.unit.Raw
	}
	s, ok := physics.ShapeFromRaw(raw)
	cu.shape = &unitShape{s: s, ok: ok}
	return cu.shape
}

// shotHitsUnit tests a projectile step against unit v and returns the
// segment parameter of the hit. The damage gate of 0x514C40 (projectile z
// below the unit top, action not in the down set) applies at the hit point.
func (cb *combatSim) shotHitsUnit(v *cunit, from, to [3]float32) (float32, bool) {
	p := cb.pos(v)
	var t float32
	if sh := cb.shapeOf(v); sh.ok {
		var ok bool
		if t, ok = sh.s.SegmentHit(p, cb.heading(v), from, to); !ok {
			return 0, false
		}
	} else {
		dx, dy := to[0]-from[0], to[1]-from[1]
		if l2 := dx*dx + dy*dy; l2 > 0 {
			t = min(max(((p[0]-from[0])*dx+(p[1]-from[1])*dy)/l2, 0), 1)
		}
		cx, cy := from[0]+dx*t-p[0], from[1]+dy*t-p[1]
		if cx*cx+cy*cy > v.radius*v.radius {
			return 0, false
		}
		if z := from[2] + (to[2]-from[2])*t; z < p[2]-10 {
			return 0, false
		}
	}
	z := from[2] + (to[2]-from[2])*t
	if !physics.CanHitUnit(false, true, 0, v.action, z, p[2], v.height) {
		return 0, false
	}
	return t, true
}

// familyForAction is the 0x507FC0 switch: 0xD/0x10 ARW, 0xE/0x11 PROJ,
// 0xF/0x12 EXPL, 0x13 CAN, 0x14 STC [C]; -1 for other actions.
func familyForAction(action int) int {
	switch action {
	case 0xD, 0x10:
		return physics.FamARW
	case 0xE, 0x11:
		return physics.FamPROJ
	case 0xF, 0x12:
		return physics.FamEXPL
	case 0x13:
		return physics.FamCAN
	case 0x14:
		return physics.FamSTC
	}
	return -1
}

// Special kinds (unit type +0x118) of the shooting engines.
const (
	specialCannon     = 4
	specialFauconneau = 5
	specialBombard    = 9
	specialTrebuchet  = 0xA
)

// shotFamily reads the released item's type. The unit action during a
// release is a bow animation, independent of the projectile family.
func (cb *combatSim) shotFamily(s *cunit) int {
	if f := familyForAction(s.action); f >= 0 {
		return f
	}
	switch specialKind(s.special) {
	case specialCannon, specialFauconneau, specialBombard:
		return physics.FamCAN
	case specialTrebuchet:
		return physics.FamSTC
	}
	if ammo, ok := cb.shotAmmoItem(s); ok {
		if f := familyForAction(ui.ItemTypeID(ammo.ItemType)); f >= 0 {
			return f
		}
	}
	return physics.FamARW
}

// Launch origin offsets from 0x7C7AB0 l.529-535 (AI crossbowman caller offset)
// and 0x5133E0 l.195-220 (cannon / fauconneau muzzle offset).
const (
	crossbowOffsetX float32 = 5.337  // 0x40AAC8B4
	crossbowOffsetZ float32 = 7.5    // 0x40F00000
	cannonForward   float32 = 68.695 // 0x428963D7
	cannonSide      float32 = 12.0   // 0x41400000
	cannonUp        float32 = 10.122 // 0x4121F3B6
)

// shotOrigin takes the release pose of the hand item (0x5134C6–0x513554) plus
// the caller offset (0x7C7AB0 l.529-535) and cannon/fauconneau muzzle offset
// (0x5133E0 l.195-220). The hero is hidden in aim mode, so sample the animator
// directly instead of depending on the previous render frame's attachment matrix.
func (cb *combatSim) shotOrigin(s *cunit, fam int) [3]float32 {
	var p [3]float32
	hasBone := false
	if ammo, ok := cb.shotAmmoItem(s); ok {
		bone, _ := itemAttachBone(ammo.AttachBoneName)
		actor := s.act
		if s.hero {
			actor = &missionActor{char: s.char, anim: s.anim, pos: cb.pos(s), heading: cb.heading(s)}
		}
		p, hasBone = boneWorld(actor, bone)
	}
	if !hasBone {
		p = physics.LaunchPoint(cb.projs[physics.FamilyNames[fam]], cb.pos(s))
	}
	// 0x7C7AB0 l.529-535: AI crossbowman (equipped weapon type 0xC) passes
	// caller offset (5.337, 0, 7.5) into 0x5133E0.
	if !s.hero {
		if bow, ok := cb.slotItem(cb.equipment(s), eqBow); ok && ui.ItemTypeID(bow.def.ItemType) == 0xC {
			p[0] += crossbowOffsetX
			p[2] += crossbowOffsetZ
		}
	}
	// 0x5133E0 l.195-220: cannon (special 4) and fauconneau (special 5) add
	// row0*68.695 + row1*12.0 + (0, 0, 10.122).
	if sk := specialKind(s.special); sk == specialCannon || sk == specialFauconneau {
		rad := float64(cb.heading(s)) * math.Pi / 180
		c, sn := float32(math.Cos(rad)), float32(math.Sin(rad))
		p[0] += c*cannonForward - sn*cannonSide
		p[1] += sn*cannonForward + c*cannonSide
		p[2] += cannonUp
	}
	return p
}

// launchShot fires a non-arrow family from s toward to with the family's
// THROWI row. A family without a row (TL 0) falls back to the arrow.
func (cb *combatSim) launchShot(s *cunit, fam int, to [3]float32) bool {
	name := physics.FamilyNames[fam]
	prm, ok := cb.projs[name]
	if !ok || prm.TL == 0 {
		cb.launchArrow(s, to)
		return true
	}
	from := cb.shotOrigin(s, fam)
	l := physics.Solve(name, prm, from, to)
	cb.emitShot(s, fam, from, l)
	return true
}

func (cb *combatSim) emitShot(s *cunit, fam int, from [3]float32, l physics.Launch) {
	name := physics.FamilyNames[fam]
	pr := physics.NewProjectile(name, cb.projs[name], from, l)
	sh := &shot{pr: pr, shooter: s.rec, origin: cb.pos(s), fam: fam, model: cb.shotModelName(s), dir: pr.Velocity}
	cb.addShot(sh)
	cb.shotTrail(s, sh)
	cb.Shots++
	if s.hero && (fam == physics.FamPROJ || fam == physics.FamEXPL) {
		cb.useAmmo(s)
	}
}

// familyEvent is the structure event kind a family posts (0 = the arrow
// path of arrowStructure).
func familyEvent(fam int) int {
	switch fam {
	case physics.FamEXPL:
		return structure.EvFire
	case physics.FamSTM, physics.FamSTC, physics.FamCAN:
		return structure.EvArrow
	}
	return 0
}

// shotStructure tests a projectile step against the structures; stepShots
// calls it only when no unit hit (0x68DE40 tests its unit list first).
// Arrows (families 0/1) keep arrowStructure. Fire and siege families hit a
// structure through the same 0x68DE40 item loop (structFirstHit: the first
// structure hit in list order) and post their sub-1 event once to every
// structure whose footprint grown by 150 holds the hit point (0x4EF090 ->
// 0x41C5E0, planar, rotated by the item yaw [C: i52]); the struck structure
// is always included, the impact lying in its footprint [C: i53].
func (cb *combatSim) shotStructure(sh *shot, from, to [3]float32) bool {
	kind := familyEvent(sh.fam)
	if kind == 0 {
		return cb.arrowStructure(sh, from, to)
	}
	set := cb.structs
	best, bestT := cb.structFirstHit(sh, from, to)
	if best == nil {
		return false
	}
	a := cb.units[sh.shooter]
	if a == nil {
		return true // 0x514C40: attacker +0x2A gone (0x428B70): the record is finished (0x4E6FB0), no event
	}
	hit := cb.structWorld([3]float32{from[0] + (to[0]-from[0])*bestT, from[1] + (to[1]-from[1])*bestT, from[2] + (to[2]-from[2])*bestT})
	ev := structure.Event{Kind: kind, Sub: 1, Att: cb.structAttacker(a, 0, nil), Pos: hit}
	set.Clock, set.HeroNation = cb.clock, cb.structHeroNation()
	for _, s := range set.All() {
		if s != best && !s.InFootprint(hit, shotAreaRadius) {
			continue
		}
		r := set.Post(s, ev)
		cb.structHit(s, r) // 0x6FE340 by the main character's shot
		if r.Damage != 0 || r.Stepped {
			cb.StructHits++
		}
	}
	return true
}

// shotLanded is the ground impact of 0x4FCC00 (l.139-210, once per shot,
// radius 150.0 = 0x43160000): EXPL posts 0x2000 to the units and then to the
// items; STM / STC post 0x40 to the units only; other families nothing. The
// EXPLOSIVEHIT1-3 rand(3) sound pick is not drawn [H: sound only, from the
// gameplay stream in the original].
func (cb *combatSim) shotLanded(sh *shot, at [3]float32) {
	a := cb.units[sh.shooter]
	if a == nil {
		return
	}
	switch sh.fam {
	case physics.FamEXPL:
		cb.shotAreaUnits(sh, a, at, rules.KindExplosive)
		if cb.structs == nil {
			return
		}
		cb.structs.Clock, cb.structs.HeroNation = cb.clock, cb.structHeroNation()
		w := cb.structWorld(at)
		cb.structs.Area(w, shotAreaRadius, structure.Event{Kind: structure.EvFire, Sub: 1, Att: cb.structAttacker(a, 0, nil), Pos: w})
	case physics.FamSTM, physics.FamSTC:
		cb.shotAreaUnits(sh, a, at, rules.KindSiege)
	}
}

// shotAreaUnits is the unit half of an area event (0x4EF090 l.180-245):
// recnos from the highest down, skipping the source, units whose type mask
// +0x11C lacks the event bit (0x40 TRIGGER_STONE_ATTACK, 0x2000
// TRIGGER_EXPLOSIVE_ARROW_ATTACK), and units outside the volume: planar
// d^2 <= r^2 and |dz| <= r. Types with collision kind 2 test a box instead
// [H: the port uses the cylinder for every type]. A unit in 0x40-0x42
// (0x508FB0) is still hit when the event has no hit script (+0x10 == 0),
// which siege events never carry.
func (cb *combatSim) shotAreaUnits(sh *shot, a *cunit, at [3]float32, kind int) {
	for i := len(cb.order) - 1; i >= 0; i-- {
		v := cb.units[cb.order[i]]
		if v == nil || v == a || !cb.alive(v) || cb.trigMask(v)&uint32(kind) == 0 {
			continue
		}
		p := cb.pos(v)
		dx, dy, dz := p[0]-at[0], p[1]-at[1], p[2]-at[2]
		if dx*dx+dy*dy > shotAreaRadius*shotAreaRadius || dz > shotAreaRadius || dz < -shotAreaRadius {
			continue
		}
		cb.areaHit(sh, a, v, kind)
	}
}

// trigMask is the victim type's +0x11C mask (unit.res TriggerType).
func (cb *combatSim) trigMask(v *cunit) uint32 {
	switch {
	case v.hero && cb.ps != nil && cb.ps.hero != nil:
		return cb.ps.hero.unit.TriggerMask
	case v.act != nil:
		return v.act.unit.TriggerMask
	}
	return 0
}

// areaHit is 0x75D540 for an area event 0x40 / 0x2000 from a unit source:
//   - the prisoner gate (hitRefused); 0x2000 draws the deflect roll first
//     (rand(100) < 0x497E10(10), l.225-229), 0x40 draws nothing;
//   - damage 0x5051E0(src, kind, kind == 0x2000): no damage on the source
//     itself, on actions 0x2A / 0x1E-0x21 / 0x53, with invincibility, from a
//     non-hostile source; a guard facing the source blocks; 0x40 also spares
//     victims in 0x29 / 0x40-0x42 / 0x4E; zero damage ends the event;
//   - target writes (retaliate, before the death test);
//   - 0x2000: explosiveReaction when not in 0x40-0x42, else DNATKED 0x29;
//     0x40: unless the victim is idle (+0x2E1), the 0x509000 knock-down when
//     not mounted, else the angle flinch (l.395-440);
//   - the 3000 / 500 launch from the source (x3 on H_DROP, x0.7 on 0x29).
func (cb *combatSim) areaHit(sh *shot, a, v *cunit, kind int) {
	if cb.hitRefused(v) {
		return
	}
	if kind == rules.KindExplosive && int(cb.rng.Range(100)) < cb.guarded(v, rules.EnhArrowDeflect) {
		return
	}
	if rules.UntouchableAction(v.action) || v.action == rules.ActionDie || rules.Invulnerable(v.invinc, 0) || !cb.hostile(v, a) {
		return
	}
	if kind == rules.KindSiege && (rules.InDownState(v.action) || v.action == rules.ActionDownAttacked || v.action == rules.ActionHDrop) {
		return
	}
	rel := cb.relAngle(v, a)
	if cb.dc.Blocked(v.action, rel) {
		cb.Blocks++
		cb.ps.audio.playCodeAt("GUARDARR", cb.pos(v))
		cb.blockReact(v) // 0x5051E0 l.64-73
		return
	}
	p := cb.pos(v)
	dist := float32(math.Hypot(float64(p[0]-sh.origin[0]), float64(p[1]-sh.origin[1])))
	dmg := cb.dc.RangedDamage(cb.fighter(a, 0), cb.fighter(v, 0), dist, kind, cb.diffD, rules.PierceFor(rel, 0, 0))
	if dmg == 0 {
		cb.targetHit(a, v) // 0x5051E0 sets the target even for zero damage
		return
	}
	cb.AreaHits++
	cb.applyDamage(v, dmg)
	cb.targetHit(a, v) // 0x5051E0: HUD target 0x6FE280 (after the HP write)
	cb.retaliate(v, a, dmg, 5, true)
	if cb.afterDamage(v, a) {
		return
	}
	fk := rules.ForceArrow
	if kind == rules.KindExplosive {
		fk = rules.ForceExplosive
		if v.action >= rules.ActionKnockDn && v.action <= rules.ActionKnockDn+2 {
			v.downHit = true
			v.action = rules.ActionDownAttacked
			cb.play(v, "DNATKED", false)
		} else {
			cb.explosiveReaction(v, sh.origin, 0)
		}
	} else if !cb.idleMode(v) {
		if !cb.mounted(v) {
			cb.knockDown(v, sh.origin, 0)
		} else if !rules.InDownState(v.action) {
			cb.angleFlinch(v, sh.origin)
		}
	}
	cb.knockBack(v, sh.origin, 3000, 500, rules.KnockScaleFor(v.action, fk))
}

// structWorld converts a combat (stage-local) position into the structure
// (world) frame.
func (cb *combatSim) structWorld(p [3]float32) [3]float32 {
	if cb.ps != nil && cb.ps.mp != nil && cb.ps.mp.stage != nil {
		o := cb.ps.mp.stage.Origin
		return [3]float32{p[0] + o[0], p[1] + o[1], p[2]}
	}
	return p
}
