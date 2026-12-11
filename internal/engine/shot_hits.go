package engine

import (
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/physics"
)

// Projectile hits by collision shape and by family (docs/ghidra/i34 3.6,
// i30d G5, i31 1.3; 0x514C40, 0x4FCC00, 0x507FC0).
//
// Unit hits use the unit type's CollisionType block (Cylinder or Box3d in the
// shipped unit.res; physics.Shape): the earliest segment parameter wins, as
// in 0x68DE40. A type without a block keeps the radius test.
//
// Families: the launch action picks the family (0x507FC0 [C]); siege engines
// that shoot without such an action use their Special kind [H]. Structure
// events by family [C: 0x514C40 item branch and 0x4FCC00 ground impact]:
// EXPL (2) posts 0x2000 (fire) and STM / STC / CAN (3-5) post 0x40 to the
// items within 150 units of the impact (sub 1, the structure side) plus a
// sub-2 post aimed at the hit item, which the structure handlers ignore
// (they take 0x40 / 0x2000 as sub 1 only); the ground impact posts the
// 150-unit events for EXPL and STM / STC only (CAN has none in 0x4FCC00).
// 0x4000 (sub 2) comes only from exploding kegs (0x48FA50), which the
// structure set already chains; siege shots do not post it. The unit-side
// area events (sub 1 to units) of fire and siege shots are not posted [H].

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
	cb.shots = append(cb.shots, &shot{pr: physics.NewProjectile(name, prm, from, l), shooter: s.rec, origin: cb.pos(s), fam: fam})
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
// and siege families hit any live structure footprint (an open gate lets
// them through [H], as arrows) and post their sub-1 event once to every
// structure within 150 units of the hit point (3-D distance to the item
// position, as the keg blast [H]), the hit structure always included [H: a
// long wall's position can lie farther than 150 from the impact].
func (cb *combatSim) shotStructure(sh *shot, from, to [3]float32, limit float32) bool {
	kind := familyEvent(sh.fam)
	if kind == 0 {
		return cb.arrowStructure(sh, from, to, limit)
	}
	set := cb.structs
	a := cb.units[sh.shooter]
	if set == nil || a == nil {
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
	hit := cb.structWorld([3]float32{from[0] + (to[0]-from[0])*bestT, from[1] + (to[1]-from[1])*bestT, from[2] + (to[2]-from[2])*bestT})
	ev := structure.Event{Kind: kind, Sub: 1, Att: cb.structAttacker(a, 0, nil), Pos: hit}
	set.Clock, set.HeroNation = cb.clock, cb.structHeroNation()
	for _, s := range set.All() {
		dx, dy, dz := s.Pos[0]-hit[0], s.Pos[1]-hit[1], s.Pos[2]-hit[2]
		if s != best && dx*dx+dy*dy+dz*dz > shotAreaRadius*shotAreaRadius {
			continue
		}
		if r := set.Post(s, ev); r.Damage != 0 || r.Stepped {
			cb.StructHits++
		}
	}
	return true
}

// shotLanded is the ground impact of 0x4FCC00: EXPL posts the 0x2000 area
// event and STM / STC the 0x40 one, radius 150 [C]; other families nothing.
func (cb *combatSim) shotLanded(sh *shot, at [3]float32) {
	var kind int
	switch sh.fam {
	case physics.FamEXPL:
		kind = structure.EvFire
	case physics.FamSTM, physics.FamSTC:
		kind = structure.EvArrow
	default:
		return
	}
	a := cb.units[sh.shooter]
	if cb.structs == nil || a == nil {
		return
	}
	cb.structs.Clock, cb.structs.HeroNation = cb.clock, cb.structHeroNation()
	w := cb.structWorld(at)
	cb.structs.Area(w, shotAreaRadius, structure.Event{Kind: kind, Sub: 1, Att: cb.structAttacker(a, 0, nil), Pos: w})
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
