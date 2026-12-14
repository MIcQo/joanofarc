package engine

import (
	"math"

	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/physics"
	"joanofarc/internal/rules"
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

// shotFamily is the family a unit's shot uses: the launch action's
// (0x507FC0) when the unit runs one, else by Special kind [H: the AI shoot
// order does not set the launch action; CANNON, FAUCONNEAU and BOMBARD fire
// CAN (action 0x13), TREBUCHET STC (action 0x14)], else ARW.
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
	return physics.FamARW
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
	from := physics.LaunchPoint(prm, cb.pos(s))
	l := physics.Solve(name, prm, from, to)
	pr := physics.NewProjectile(name, prm, from, l)
	sh := &shot{pr: pr, shooter: s.rec, origin: cb.pos(s), fam: fam, model: cb.shotModelName(s), dir: pr.Velocity}
	cb.addShot(sh)
	cb.shotTrail(s, sh)
	cb.Shots++
	return true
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

// shotStructure tests a projectile step against the structures before the
// nearest unit hit (limit). Arrows (families 0/1) keep arrowStructure. Fire
// and siege families hit any live structure footprint (an open gate has
// collision kind 0 and lets them through, as arrows [C: 0x48D4B0(0) from
// 0x48C4D0 state 3; i53]) and post their sub-1 event once to every
// structure whose footprint grown by 150 holds the hit point (0x4EF090 ->
// 0x41C5E0, planar, rotated by the item yaw [C: i52]); the struck structure
// is always included, the impact lying in its footprint [C: i53].
func (cb *combatSim) shotStructure(sh *shot, from, to [3]float32, limit float32) bool {
	kind := familyEvent(sh.fam)
	if kind == 0 {
		return cb.arrowStructure(sh, from, to, limit)
	}
	set := cb.structs
	a := cb.units[sh.shooter]
	if set == nil {
		return false
	}
	var best *structure.Structure
	bestT := limit
	for _, s := range set.All() {
		if s.Removed || s.CollisionOff || s.Proto.Class == structure.ClassGate && s.State != structure.GateClosed {
			continue
		}
		if t, ok := structure.SegmentHits(s, cb.structLocal(s.Pos), from, to, arrowZBand); ok && t < bestT {
			best, bestT = s, t
		}
	}
	if best == nil {
		return false
	}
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
