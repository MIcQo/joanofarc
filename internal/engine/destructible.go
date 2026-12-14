package engine

import (
	"math"
	"path"
	"strings"

	"joanofarc/internal/animation"
	meshfmt "joanofarc/internal/format/mesh"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/rules"
	"joanofarc/internal/world"
)

// Destructible structures in play (docs/ghidra/i31 1 and 4): the GATE,
// OBSTACLE, HOUSE, WALL, BOX and KEG objects of the stage files become a
// structure.Set whose recnos are the item recnos of the mission build (every
// gameplay object of the stage files in order, stageObjectItems; the fresh
// save renumbers around the classes it cannot write, so the two differ on
// maps with walls or kegs [PORT]). Melee swings and
// arrows of the combat sim post their events to it; the gate and wall script
// built-ins read and write the same structures through the script host.
//
// Not wired yet: the model swap, clips and fades are state only (the stage
// renderer draws the .stg models), box contents are counted but not spawned
// (no item spawn path) and the unit half of a keg blast is counted only. The
// gate and wall save tails (section 10) are written and restored through
// snapshot_entities.go (exportStructureTails / restoreStructureTails). The
// interact key (interact_play.go) and the AI GATE_OPEN orders
// (facility_play.go) post their events to the same set.

// structureClass maps a STD.SET ITEMCLASS index to the classes the structure
// runtime handles.
func structureClass(class int) bool {
	switch class {
	case structure.ClassGate, structure.ClassObstacle, structure.ClassHouse, structure.ClassWall, structure.ClassBox, structure.ClassKeg,
		structure.ClassSwitch:
		return true
	}
	return false
}

// buildStructures makes the structure set of a mission world.
func buildStructures(vf *vfs.FS, w *world.World) *structure.Set {
	set := structure.NewSet()
	set.ClipMs = structClipLengths(vf)
	if vf == nil || w == nil {
		return set
	}
	objs, _, ok := stageObjectItems(vf, w)
	if !ok {
		return set
	}
	for _, o := range objs {
		cls := int(o.spec.Class)
		if !structureClass(cls) {
			continue
		}
		p := structure.NewProto(o.ty, cls)
		s := structure.New(o.build, p, [3]float32{o.spec.X, o.spec.Y, o.spec.Z}, float32(o.spec.HD*math.Pi/180), int(o.spec.Nation))
		s.Name = o.spec.Name
		s.Scale = o.obj.Scale // item +0x6E -> model +0x28
		if o.obj.HasTriggerType {
			s.Trigger = resources.StageTriggerBit(o.obj.TriggerType) // 0x4F3DF0: item +0x7E
		}
		if cls == structure.ClassBox {
			s.Content, s.ContentLevel = o.spec.Treasure, o.spec.Level
		}
		if cls == structure.ClassGate {
			s.FinalState = structure.GateState(o.obj.FinalState)
		}
		if cls == structure.ClassSwitch {
			s.TargetName = o.obj.TriggerItemName // 0x4F3DF0: switch +0xC2
		}
		set.Add(s)
	}
	return set
}

var _ gscript.StructureHost = (*missionScript)(nil)

// Structure / StructureByName make the script host a gscript.StructureHost.
func (h *unitsHost) Structure(item int) *structure.Structure { return h.structs.Get(item) }

// StructureByName finds a structure by its .stg ObjectName.
func (h *unitsHost) StructureByName(name string) *structure.Structure {
	if h.structs == nil {
		return nil
	}
	return h.structs.ByName(name)
}

// attachStructures builds the session's structures and hooks them to the
// combat sim and the script host.
func (cb *combatSim) attachStructures(vf *vfs.FS) {
	if cb.ps == nil || cb.ps.mp == nil {
		return
	}
	var set *structure.Set
	sc := cb.ps.mp.script
	if sc != nil && sc.unitsHost.structs != nil {
		set = sc.unitsHost.structs // built before the script's init{}
	} else {
		set = buildStructures(vf, cb.ps.mp.world)
	}
	cb.structs, cb.vf = set, vf
	cb.ladders = buildLadders(vf, cb.ps.mp.world)        // ladder_play.go
	cb.animTrigs = buildAnimTriggers(vf, cb.ps.mp.world) // trigger_tick.go
	cb.scene, cb.unitCell = buildSceneCells(vf, cb.ps.mp.world), map[int]int{}
	set.MissionID = cb.ps.scenario
	set.GatewayBlocked = cb.gatewayBlocked
	set.Sound = func(code string, pos [3]float32) {
		if cb.ps.audio != nil {
			cb.ps.audio.playCodeAt(code, cb.structLocal(pos))
		}
	}
	set.Drop = func(*structure.Structure) { cb.BoxDrops++ }
	set.UnitBlast = func(pos [3]float32, r float32, src int) {
		cb.KegBlasts++
		dmg := 0
		if k := set.Get(src); k != nil {
			dmg = int(k.Proto.Damage)
		}
		cb.kegUnitBlast(cb.structLocal(pos), r, dmg)
	}
	cb.attachDrops()        // treasure and box content to the floor (ground_pickup.go)
	cb.attachStructNav(set) // blockers on the walk mesh (struct_nav.go)
	if sc != nil {
		sc.unitsHost.structs = set
	}
}

// kegUnitBlast is the unit half of a keg explosion: 0x4EEF00(0x4000, units,
// source kind 2 = the keg item, radius 200) reaches the event walk 0x4EF090,
// which takes units by recno from the highest down, only those whose type
// mask +0x11C has 0x4000 (TRIGGER_EXPLOSIVE_KEG_ATTACK), inside planar
// d^2 <= r^2 and |dz| <= r, and runs 0x75D540's 0x4000 branch 0x505650(keg)
// on each [C: i56 D12; dq 0x48FA50, 0x75D540 l.201, 0x505650]. 0x505650
// returns 0 for a dead victim, actions 0x2A, 0x1E-0x21, 0x53, 0x29,
// 0x40-0x42, 0x4E, a running invincibility timer or a keg item with +0x82
// == 0; otherwise a non-zero item damage 0x49D5F0 = +0x72 x factor (1.0
// without equipment, else (100 - 0x497E10(0x16)) x 0.01) adds 10 to +0x2DF.
// Only that bump is modelled: the HP loss of 0x49D5F0, the knock-down / 0x4E
// reaction and the auto-heal that follow stay with the counted KegBlasts
// [PORT]. Not modelled [PORT]: the box test of collision kind 2 types
// (0x60D6B0, as shotAreaUnits), the walk's stop when 0x75D540 returns 2,
// and the keg's +0x82 flag (taken as set).
func (cb *combatSim) kegUnitBlast(pos [3]float32, r float32, dmg int) {
	if dmg <= 0 || cb.onBlast == nil {
		return
	}
	for i := len(cb.order) - 1; i >= 0; i-- {
		v := cb.units[cb.order[i]]
		if v == nil || !cb.alive(v) || v.invinc > 0 || kegImmuneAction(v.action) || cb.trigMask(v)&kegTrigger == 0 {
			continue
		}
		p := cb.pos(v)
		dx, dy, dz := p[0]-pos[0], p[1]-pos[1], p[2]-pos[2]
		if dx*dx+dy*dy > r*r || dz > r || dz < -r {
			continue
		}
		if float32(dmg)*cb.kegFactor(v) == 0 {
			continue
		}
		cb.onBlast(v)
	}
}

// kegTrigger is TRIGGER_EXPLOSIVE_KEG_ATTACK, the event bit of a keg blast.
const kegTrigger = 0x4000

// kegFactor is the 0x510F10 factor of 0x49D5F0 for a keg: 1.0 without an
// equipment object (+0x1C1 == 0), else (100 - DAMAGE_SUSTAIN fold) x 0.01.
func (cb *combatSim) kegFactor(v *cunit) float32 {
	if cb.equipment(v) == nil {
		return 1
	}
	return float32(100-cb.guarded(v, rules.EnhDamageSustain)) * 0.01
}

// kegImmuneAction are the actions 0x505650 answers 0 for.
func kegImmuneAction(a int) bool {
	switch a {
	case 0x2A, 0x1E, 0x1F, 0x20, 0x21, 0x53, 0x29, 0x40, 0x41, 0x42, 0x4E:
		return true
	}
	return false
}

// structLocal converts a world position into the combat (stage-local) frame.
func (cb *combatSim) structLocal(p [3]float32) [3]float32 {
	if st := cb.ps.mp.stage; st != nil {
		return [3]float32{p[0] - st.Origin[0], p[1] - st.Origin[1], p[2]}
	}
	return p
}

// gatewayBlocked is the occupied test of 0x48D4B0(1): a class-8 engine, a
// mounted unit or a BodyShape-2 (HORSE) unit inside the +-300 box around the
// gate and within planar distance^2 90000. Foot soldiers never block.
func (cb *combatSim) gatewayBlocked(s *structure.Structure) bool {
	g := cb.structLocal(s.Pos)
	for _, rec := range cb.order {
		u := cb.units[rec]
		if !cb.alive(u) {
			continue
		}
		if u.class != 8 && !cb.mounted(u) && specialKind(u.special) != 2 {
			continue
		}
		p := cb.pos(u)
		dx, dy := p[0]-g[0], p[1]-g[1]
		if dx < -structure.BlockBox || dx > structure.BlockBox || dy < -structure.BlockBox || dy > structure.BlockBox {
			continue
		}
		if float64(dx*dx+dy*dy) <= structure.BlockRangeSq {
			return true
		}
	}
	return false
}

// structAttacker builds the attacker view of a unit for a structure event.
func (cb *combatSim) structAttacker(a *cunit, meleePower float32, hs *animation.HitScript) *structure.Attacker {
	at := &structure.Attacker{
		ID: a.rec, Nation: int(cb.nation(a)), Valid: cb.alive(a),
		Lahire: strings.EqualFold(a.code, "LAHIRE"), BodyShape: specialKind(a.special),
		MeleePower: meleePower, RangedPower: cb.dc.RangedPower(cb.fighter(a, 0)),
		Main: a.hero,
	}
	if hs != nil {
		at.Reach = func(s *structure.Structure, mode int) bool {
			return structure.ReachItem(s, cb.structLocal(s.Pos), structure.Reach{
				Shown: true, Hostile: cb.itemHostile(s, a),
				Range: int(hs.Range), Weapon: int(a.wrange), Pos: cb.pos(a), HeadingDeg: cb.heading(a),
				A1: hs.StartHorizontalAngle, A2: hs.EndHorizontalAngle,
			}, mode)
		}
	}
	return at
}

// itemHostile is 0x4B6860(item nation, attacker nation).
func (cb *combatSim) itemHostile(s *structure.Structure, a *cunit) bool {
	n := cb.nation(a)
	if int(n) == s.Nation {
		return false
	}
	if s.Nation == 0 || n == 0 {
		return true
	}
	return cb.ps.nationsHostile(int16(s.Nation), n)
}

func (cb *combatSim) structHeroNation() int {
	if h := cb.units[cb.hero]; h != nil {
		return int(cb.nation(h))
	}
	return 0
}

// meleeStructures posts the swing's melee event (kind 1, sub 1) to every
// structure, ascending recno; each handler runs its own reach test
// [H: the order between the unit victims and the items of 0x4EEF00].
func (cb *combatSim) meleeStructures(a *cunit, hs *animation.HitScript) {
	set := cb.structs
	if set == nil || len(set.All()) == 0 || a.sw == nil {
		return
	}
	set.Clock, set.HeroNation = cb.clock, cb.structHeroNation()
	at := cb.structAttacker(a, cb.dc.MeleePower(cb.fighter(a, a.sw.dmg)), hs)
	for _, s := range set.All() {
		if s.Removed {
			continue
		}
		r := set.Post(s, structure.Event{Kind: structure.EvMelee, Sub: 1, Att: at, Pos: s.Pos})
		cb.structHit(s, r) // 0x6FE340 by the main character's hit
		if r.Damage != 0 || r.Stepped {
			cb.StructHits++
		}
	}
}

// arrowZBand is the height above a structure in which an arrow hits it [H]
// (i57 r21: WRONG, not ported). The original 0x68DE40 has no band: items
// with an actor, class not 8..12, 0x4A4050(type) or NeedCollision, within a
// planar 1000, go through the shape test 0x6A1BB0 by model +0xB8 kind x
// model +0x28 scale. The kind is the .pro CollisionType (32 shipped .pro,
// all Box3d) over the default sphere 0x41E850 sets (model header centre
// +0x34 and radius +0x40); which structure models get that default is not
// read, so a .pro-only shape would drop arrow hits on every wall.
const arrowZBand = 300

// arrowStructure tests an arrow step against the structures that react to
// arrows (GATE, OBSTACLE, WALL, BOX): the step segment crosses the footprint
// rectangle 0..arrowZBand above the item [H: the original collides the arrow
// with the item model; gates absorb arrows only while closed]. The nearest
// crossing before the segment parameter limit (the nearest unit hit) posts
// event 0x40 sub 1 and consumes the arrow.
func (cb *combatSim) arrowStructure(sh *shot, from, to [3]float32, limit float32) bool {
	set := cb.structs
	if set == nil {
		return false
	}
	a := cb.units[sh.shooter]
	var best *structure.Structure
	bestT := limit
	for _, s := range set.All() {
		switch s.Proto.Class {
		case structure.ClassGate:
			if s.State != structure.GateClosed {
				continue
			}
		case structure.ClassObstacle, structure.ClassWall, structure.ClassBox:
		default:
			continue
		}
		if s.Removed || s.CollisionOff {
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
	set.Clock, set.HeroNation = cb.clock, cb.structHeroNation()
	r := set.Post(best, structure.Event{Kind: structure.EvArrow, Sub: 1, Att: cb.structAttacker(a, 0, nil), Pos: to})
	cb.structHit(best, r) // 0x6FE340 by the main character's arrow
	if r.Damage != 0 || r.Stepped {
		cb.StructHits++
	}
	return true
}

// tickStructures runs the per-frame structure methods on the combat clock.
func (cb *combatSim) tickStructures() {
	if cb.structs != nil {
		cb.structs.HeroNation = cb.structHeroNation()
		cb.structs.Tick(cb.clock)
	}
}

// structClipLengths times gate, break and box clips by the clip of the
// structure model's .AM2 library (<dir>/anim/<model>.am2): EndMs - StartMs of
// the clip whose name matches (case-insensitive); a missing model, library or
// clip is 0 ms (structure.DefaultClipMs) [C: 0x41D280, 0x48C890, 0x48A070;
// i53]. The library is that of the current level's model (Structure.Model,
// 0x4A3F20): 0x48A070 looks the clip up on the item's model object +0x86
// (0x5B4A00(name, 1, +0x86)), which a ModelName level swap replaces before
// the clip is started (setLevel then play).
func structClipLengths(vf *vfs.FS) func(*structure.Structure, string) uint32 {
	find := structClipFind(vf)
	return func(s *structure.Structure, clip string) uint32 {
		ms, _ := find(s, clip)
		return ms
	}
}

// structClipFind is structClipLengths with the lookup result: found is false
// when the model has no library or the library has no clip of that name
// (0x5B4A60 then leaves the clip id 0).
func structClipFind(vf *vfs.FS) func(*structure.Structure, string) (ms uint32, found bool) {
	libs := map[string]*meshfmt.AM2{}
	lib := func(s *structure.Structure) *meshfmt.AM2 {
		m := strings.TrimSpace(s.Model())
		if vf == nil || m == "" || strings.EqualFold(m, "none") {
			return nil
		}
		base := strings.TrimSuffix(m, path.Ext(m))
		key := strings.ToLower(s.Proto.Dir + "|" + base)
		if l, ok := libs[key]; ok {
			return l
		}
		var l *meshfmt.AM2
		for _, rel := range []string{s.Proto.Dir + "/anim/" + base + ".am2", s.Proto.Dir + "/" + base + ".am2"} {
			e, ok := vf.Resolve(rel)
			if !ok {
				continue
			}
			if b, err := vf.ReadFile(e.RelPath); err == nil {
				if a, err := meshfmt.ParseAM2(b); err == nil {
					l = a
					break
				}
			}
		}
		libs[key] = l
		return l
	}
	return func(s *structure.Structure, clip string) (uint32, bool) {
		l := lib(s)
		if l == nil {
			return 0, false
		}
		for _, c := range l.Clips {
			if strings.EqualFold(strings.TrimSpace(c.Name), clip) {
				if d := c.EndMs - c.StartMs; d > 0 {
					return uint32(d), true
				}
				return 0, true
			}
		}
		return 0, false
	}
}
