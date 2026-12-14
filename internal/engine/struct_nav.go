package engine

import (
	"math"
	"path"
	"strings"

	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/world"
)

// Structure blockers on the walk mesh and the body list of the clear-ground
// probe (GAPS section 6; gameplay/structure/blockers.go, world/navbox.go,
// physics/overlap.go).

// attachStructNav hooks the structure set's walk-mesh writers 0x6AFB10 /
// 0x6AF710 to the stage mesh and runs the structures' show path (closed
// gates, obstacles and walls take their polygons). The occupied test of both
// writers is navOccupied.
func (cb *combatSim) attachStructNav(set *structure.Set) {
	// The writers take world coordinates and every mesh tests its own
	// footprint record (world.NavMesh.SetBoxState / SetPointState); the
	// records are those of the loaded nodes (an unloaded node's record is
	// removed, 0x6AD450). [PORT] A box is written into the first loaded mesh
	// that has polygons under it (or refuses it): the structure keeps one
	// mesh's polygon ids, and no shipped structure straddles two nodes.
	set.NavBox = func(b world.NavBox, layer int, blocked, allVerts bool) (bool, []int32) {
		for _, nav := range cb.loadedMeshes() {
			if ok, ids := nav.SetBoxState(b, layer, blocked, allVerts, cb.navOccupied); !ok || len(ids) > 0 {
				return ok, ids
			}
		}
		return true, nil // no footprint record: nothing found, the write "succeeds"
	}
	set.NavPoint = func(pos [3]float32, layer int, blocked bool) int32 {
		for _, nav := range cb.loadedMeshes() {
			if id := nav.SetPointState(pos[0], pos[1], pos[2], layer, blocked, cb.navOccupied); id != 0 {
				return id
			}
		}
		return 0
	}
	cb.itemBodies = stageItemBodies(cb.vf, cb.ps.mp.world)
	cb.syncStructNav()
}

// syncStructNav runs the structures' show path (structure.Set.SyncNav) with
// one room relabel for the whole pass (world.NavMesh.BatchStates).
func (cb *combatSim) syncStructNav() {
	if cb.structs == nil {
		return
	}
	batchNavStates(cb.ps.mp.world, cb.structs.SyncNav)
}

// batchNavStates runs fn with the room relabel of every stage mesh of w held
// back to its end (world.NavMesh.BatchStates).
func batchNavStates(w *world.World, fn func()) {
	if w != nil {
		for _, st := range w.Stages {
			if st.Nav != nil {
				inner, nav := fn, st.Nav
				fn = func() { nav.BatchStates(inner) }
			}
		}
	}
	fn()
}

// bodyEpoch is the generation of the physics bodies: a save load rebuilds
// every body asleep (structure.Set.Reshow counts the loads), so a polygon
// placed before it no longer counts.
func (cb *combatSim) bodyEpoch() uint32 {
	if cb.structs == nil {
		return 0
	}
	return cb.structs.Generation
}

// stageItemBodies are the physics bodies of the stage objects outside the
// structure set: the object loader 0x4F3DF0 creates an item for every
// CreateObject line except ItemType row 6 (grass terrain) and class 12
// (WAVE) - gameplay classes in the mission build pass, the others (TERRAIN,
// ...) in the stage pass (`0x4A4050() == pass` skips) - and the base show
// 0x4227C0 gives an item whose type has NeedCollision (T+0x1C2) a body
// (0x6ADBF0), which puts its model in the list the clear-ground probe
// 0x693170 walks. Shipped: the MISC and TERRAIN tents. The shape is the
// .pro CollisionType block in the model matrix (position, HD, Scale);
// positions are world coordinates like the structures'. A NeedCollision
// type without the block has kind none here (blockers.go Solid).
func stageItemBodies(vf *vfs.FS, w *world.World) []physics.Solid {
	if vf == nil || w == nil {
		return nil
	}
	types, err := loadObjectTypes(vf)
	if err != nil {
		return nil
	}
	std, err := resources.LoadSTDSet(vf)
	if err != nil {
		return nil
	}
	cls := map[string]int{}
	for i, r := range std.ItemClas {
		cls[strings.ToUpper(r.Code)] = i + 1
	}
	var out []physics.Solid
	for _, st := range w.Stages {
		objs, err := resources.LoadStageObjects(vf, path.Join("map", w.MapDir, st.Node.Name+".stg"))
		if err != nil {
			continue
		}
		for _, o := range objs {
			ty, ok := types.Lookup(o.Path, o.ObjectFile)
			if !ok || !ty.Proto.NeedCollision || ty.Proto.Collision == nil {
				continue
			}
			class := cls[strings.ToUpper(ty.ItemClass)]
			if structureClass(class) || class == itemClassWave || itemTypeRow(std, ty) == itemTypeGrass {
				continue // in the structure set, or never created
			}
			sh, ok := physics.ShapeFromRaw(ty.Proto.Collision)
			if !ok {
				continue
			}
			out = append(out, physics.Solid{Shape: sh, Pose: physics.Pose{
				Pos: [3]float32{o.X + float32(int32(st.Origin[0])), o.Y + float32(int32(st.Origin[1])), o.Z},
				Yaw: float32(o.HD * math.Pi / 180), Scale: o.Scale,
			}})
		}
	}
	return out
}

// Item classes / types the object loader 0x4F3DF0 never creates (l.113-114:
// `type[1] == 6 || type[0] == 0xC`): STD.SET ITEMCLASS row 12 WAVE and
// ITEMTYPE row 6 "Grass Terrain object".
const (
	itemClassWave = 12
	itemTypeGrass = 6
)

// itemTypeRow is the type word T+2: the 1-based STD.SET ITEMTYPE row of the
// .pro ItemType, 0 when unknown.
func itemTypeRow(std *resources.STDSet, ty resources.ObjectType) int {
	for i, r := range std.ItemType {
		if strings.EqualFold(r.Type, ty.Proto.ItemType) || strings.EqualFold(r.Type, ty.ItemType) {
			return i + 1
		}
	}
	return 0
}

// meshOf is the loaded mesh that owns polygon p (nil when none does).
func (cb *combatSim) meshOf(p *world.NavPoly) *world.NavMesh {
	if p == nil {
		return nil
	}
	for _, nav := range cb.loadedMeshes() {
		if nav.Poly(p.ID) == p {
			return nav
		}
	}
	return nil
}

// navAt is the walk mesh under the play-frame point p and its node frame
// (missionPreview.navAt): nil while that node is unloaded.
func (cb *combatSim) navAt(p [3]float32) (*world.NavMesh, *world.Stage) {
	if cb.ps == nil || cb.ps.mp == nil {
		return nil, nil
	}
	return cb.ps.mp.navAt(p)
}

// loadedMeshes are the walk meshes of the loaded world nodes in node order
// (the mesh records of the physics world); the stage in play alone without
// a node stream.
func (cb *combatSim) loadedMeshes() []*world.NavMesh {
	if cb.ps == nil || cb.ps.mp == nil || cb.ps.mp.stage == nil {
		return nil
	}
	w := cb.ps.mp.playWorld()
	if w == nil {
		return nil
	}
	var out []*world.NavMesh
	for _, st := range w.Stages {
		if st.Nav != nil {
			out = append(out, st.Nav)
		}
	}
	return out
}

// clearBodiesOn is 0x6AD450 for the mesh nav on the combat units (the main
// character and the units without a mission actor): a body on that mesh
// record loses its polygon and mesh (+0x20E, +0x212), so the hero's substep
// check (heroBody, physics.DisplaceBody) runs off the mesh until stepBodies
// places it again.
func (cb *combatSim) clearBodiesOn(nav *world.NavMesh) {
	if cb == nil || nav == nil {
		return
	}
	for _, u := range cb.units {
		if u != nil && u.bodyNav == nav {
			u.bodyPoly, u.bodyNav, u.bodyFloor, u.bodyPlaced = nil, nil, 0, false
		}
	}
}

// Offset of the script collision switch 0x5102A0 (0x65D070): unit +0x3B8 =
// 1 puts the body to sleep and keeps the per-unit update from waking it.
const unitOffBodyOff = 0x3B8

// stepBodies is the body side of the per-unit update 0x52C490 (l.309-318,
// dis 0x52D08E..0x52D0F9) and of the physics frame end 0x6A45A0 for the
// polygon the state writers 0x6AFB10 / 0x6AF710 look at. Every shown unit
// owns a physics body from its show (0x442820 -> 0x6ADBF0 with wake 0), but
// a body that never woke has no polygon (+0x20E = 0: 0x6B0830 clears the
// body and 0x6B08E0 only places it when created awake). The update wakes
// the body (0x6AD980(body, 1)) of a unit with distance class +0x22 == 1
// that is not mounted (+0x1E2), not linked to a host (+0x1F5), not seated
// in an engine (+0x384 invalid), not in action 0x51 / 0x52, not on a ladder
// (+0x1FD) and whose script switch +0x3B8 is clear; an awake body is
// relocated at the frame end. A body put back to sleep keeps its polygon
// (0x6AD980(body, 0) does not touch +0x20E), so placed stays set.
//
// Mission actors keep their polygon in missionActor.bodyPoly
// (missionPreview.relocateBody); the main character and units without an
// actor keep it here, relocated from the stored polygon (0x6AE8E0 rings,
// world.NavMesh.Relocate). The main character's moves already relocate it on
// every substep (physics.DisplaceBody, heroBody), so for a hero that moved
// that way the frame-end call finds the same polygon at ring 0. [PORT] It
// still relocates every frame, which covers the hero position writes the
// port does not route through the position set 0x6AEE40 (which relocates
// in the original).
func (cb *combatSim) stepBodies() {
	for _, rec := range cb.order {
		u := cb.units[rec]
		if u == nil {
			continue
		}
		r := cb.record(u)
		if r == nil {
			continue
		}
		raw := r.Raw[:]
		if rdI32(raw, unitOffDistClass) != 1 || rdI32(raw, unitOffMount) != 0 || rdI32(raw, unitOffLinkHost) != 0 ||
			rdI32(raw, unitOffAttEngine) >= 1 || u.action == 0x51 || u.action == 0x52 ||
			rdI32(raw, unitOffLadder) != 0 || rdI32(raw, unitOffBodyOff) != 0 {
			continue
		}
		at := cb.pos(u)
		nav, st := cb.navAt(at) // the mesh under the body (a node change places it again)
		if nav == nil {
			continue
		}
		if u.act != nil && !u.hero {
			cb.ps.mp.relocateBody(u.act)
		} else {
			if u.bodyNav != nav || u.bodyEpoch != cb.bodyEpoch() {
				u.bodyPoly = nil
			}
			lx, ly := st.ToLocal(at[0], at[1])
			u.bodyPoly, u.bodyFloor = nav.Relocate(u.bodyPoly, lx, ly, at[2])
		}
		u.bodyPlaced, u.bodyNav, u.bodyEpoch = true, nav, cb.bodyEpoch()
	}
}

// bodyPolygon is the body polygon +0x20E of u on mesh nav (+0x212), nil for
// a body that was never placed or stands off the mesh.
func (cb *combatSim) bodyPolygon(u *cunit, nav *world.NavMesh) *world.NavPoly {
	switch {
	case !u.bodyPlaced || u.bodyNav != nav || u.bodyEpoch != cb.bodyEpoch():
		return nil
	case u.act != nil && !u.hero:
		if u.act.bodyNav != nav {
			return nil
		}
		return u.act.bodyPoly
	}
	return u.bodyPoly
}

// bodyFloorOf is the body floor +0x218 that the unique death drop 0x50AFE0
// reads for unit rec when its body has a stored polygon (+0x20E != 0). The
// main character's body (type 0) keeps its polygon and floor from the
// relocation of every physics substep (0x6A45A0 -> 0x6AE610) [C i69 Q1], so
// it is read here (stepBodies) like the bodies of units without a mission
// actor; a mission actor's comes from missionPreview.bodyFloorOf.
func (cb *combatSim) bodyFloorOf(rec int32) (float32, bool) {
	u := cb.units[int(rec)]
	if u == nil || (u.act != nil && !u.hero) {
		return cb.ps.mp.bodyFloorOf(rec)
	}
	if nav, _ := cb.navAt(cb.pos(u)); cb.bodyPolygon(u, nav) == nil {
		return 0, false
	}
	return u.bodyFloor, true
}

// heroBody is the stored body polygon of the main character for the
// substep check of its moves (physics.DisplaceBody): body type 0 relocates
// from +0x20E on every substep of 0x6A45A0 (0x6AE610) [C i69 Q1]. The state
// lives in the hero's combat unit (cunit.bodyPoly / bodyFloor), the one
// stepBodies and bodyFloorOf read. nil without a combat sim or a stage mesh.
func (ps *playSession) heroBody() *physics.BodyPoly {
	cb := ps.cb
	if cb == nil {
		return nil
	}
	nav, st := cb.navAt(ps.pos)
	u := cb.units[cb.hero]
	if u == nil || nav == nil {
		return nil
	}
	b := &physics.BodyPoly{Poly: cb.bodyPolygon(u, nav)}
	if b.Poly != nil {
		b.Floor = u.bodyFloor
		// [PORT] Hero position writes outside the substep check (script
		// placement, tests, ride and jump code) do not run the relocation
		// of the position set 0x6AEE40; a stored polygon that no longer
		// holds the hero is relocated from here first, as that set would.
		z := ps.navZ // navPos without its write
		if ps.body.OnGround {
			z = ps.pos[2]
		}
		lx, ly := st.ToLocal(ps.pos[0], ps.pos[1])
		if !nav.Contains(b.Poly, lx, ly, 0, false) {
			b.Poly, b.Floor = nav.Relocate(b.Poly, lx, ly, z)
		}
	}
	return b
}

// storeHeroBody writes the polygon and floor the substep check left in b
// back to the hero's combat unit (b from heroBody; nil is ignored).
//
// at is the position the move left the hero at: the polygon is on the mesh
// under it.
func (ps *playSession) storeHeroBody(b *physics.BodyPoly, at [3]float32) {
	cb := ps.cb
	if b == nil || cb == nil {
		return
	}
	nav, _ := cb.navAt(at)
	u := cb.units[cb.hero]
	if u == nil || nav == nil {
		return
	}
	u.bodyPoly, u.bodyFloor = b.Poly, b.Floor
	u.bodyPlaced, u.bodyNav, u.bodyEpoch = true, nav, cb.bodyEpoch()
}

// heroBodyPoly is the main character's stored body polygon (+0x20E) and
// floor (+0x218); poly is nil when the body stands off the mesh or was never
// placed (floor 0 then: 0x6ADFD0 writes 0 for no polygon). While the node
// is unloaded 0x6AD450 has cleared +0x20E/+0x212 but not +0x218, so the
// stored floor of the combat unit is returned with no polygon [C dq 6AD450].
func (ps *playSession) heroBodyPoly() (poly *world.NavPoly, floor float32) {
	if b := ps.heroBody(); b != nil {
		return b.Poly, b.Floor
	}
	if cb := ps.cb; cb != nil {
		if u := cb.units[cb.hero]; u != nil {
			return nil, u.bodyFloor
		}
	}
	return nil, 0
}

// navOccupied is the body scan of 0x6AFB10 / 0x6AF710: a unit body of the
// layer stands on polygon p (body +0x20E == p, +0x212 == the mesh). Layer 0
// bodies are the main character's and the mount it rides (0x6B1DD0 == 0),
// layer 1 every other unit's. Item bodies are created asleep (0x4227C0 ->
// 0x6ADBF0 with wake 0) and never get a polygon; a unit body has one once
// stepBodies placed it, so the blockers written by the show path of a
// freshly loaded stage are not refused by the units standing there.
func (cb *combatSim) navOccupied(p *world.NavPoly, layer int) bool {
	nav := cb.meshOf(p)
	if nav == nil {
		return false
	}
	heroMount := 0
	if h := cb.units[cb.hero]; h != nil {
		if r := cb.record(h); r != nil {
			heroMount = int(rdI16(r.Raw[:], unitOffMount))
		}
	}
	for _, rec := range cb.order {
		u := cb.units[rec]
		if u == nil {
			continue
		}
		bodyLayer := 1
		if u.hero || rec == heroMount && heroMount != 0 {
			bodyLayer = 0
		}
		if bodyLayer == layer && cb.bodyPolygon(u, nav) == p {
			return true
		}
	}
	return false
}

// unitSolid is unit u's entry for the model overlap 0x6A31D0: the shape of
// the type's CollisionType block (type +0x1C3 -> model +0xB8, scale 1) at
// the unit's position and heading. The kind is none (0) for a type without
// the block, for a ghosted mount (0x48B460 / 0x5174E0 write +0xB8 = 0), for
// a unit set dead by script (0x656410) and for a killed unit (deadKeepsShape
// names the two exceptions); typed forces the type's kind, as 0x5174E0 does
// before it probes for a ghosted mount.
func (cb *combatSim) unitSolid(u *cunit, typed bool) physics.Solid {
	b := physics.Solid{Pose: physics.Pose{Pos: cb.pos(u), Yaw: cb.heading(u) * math.Pi / 180, Scale: 1}}
	if sh := cb.shapeOf(u); sh.ok && (typed || !u.ghost && !u.noColl && (cb.alive(u) || cb.deadKeepsShape(u))) {
		b.Shape = sh.s
	}
	return b
}

// deadKeepsShape is the guard of the death routine's collision clear
// (0x7C6240 l.505-509): model +0xB8 = 0 is skipped for a unit whose +0x114
// is -2 and, in training mode (0x4CD510() == 2), for a unit whose +0x10C is
// 1; such a corpse keeps its collision kind.
func (cb *combatSim) deadKeepsShape(u *cunit) bool {
	r := cb.record(u)
	if r == nil {
		return false
	}
	if rdI32(r.Raw[:], unitOffNoDelete) == -2 {
		return true
	}
	return cb.ps != nil && cb.ps.mp != nil && cb.ps.mp.script.scenarioMode() == scenarioTrainingMode &&
		rdI32(r.Raw[:], unitOff10C) == 1
}

// bodiesOverlap is the body walk of the probe 0x693170 for unit v: every
// entry of the physics body list (highest index down; the walk only answers
// yes or no, so the order does not matter) except v's own goes through
// 0x6A31D0(v, other) with no alive filter and no awake filter. The list
// holds a body for every shown unit (the unit show 0x442820 creates it,
// asleep, when the model has none; it lives until the unit is deleted) and
// for every shown item whose type has NeedCollision (0x4227C0): the
// structures of the set and the other stage objects (itemBodies). skip
// leaves a unit out (ghostClear).
func (cb *combatSim) bodiesOverlap(v *cunit, self physics.Solid, skip func(o *cunit) bool) bool {
	if self.Shape.Kind == physics.ShapeNone {
		return false // 0x6A31D0 case 0 on the first model
	}
	for _, o := range cb.units {
		if o == nil || o == v || skip != nil && skip(o) {
			continue
		}
		if physics.Overlap(self, cb.unitSolid(o, false)) {
			return true
		}
	}
	if cb.structs != nil {
		for _, s := range cb.structs.All() {
			b, ok := s.Solid()
			if !ok {
				continue
			}
			b.Pose.Pos = cb.structLocal(b.Pose.Pos)
			if physics.Overlap(self, b) {
				return true
			}
		}
	}
	for _, b := range cb.itemBodies {
		b.Pose.Pos = cb.structLocal(b.Pose.Pos)
		if physics.Overlap(self, b) {
			return true
		}
	}
	return false
}

// groundUnder is the first half of 0x693170: the unit position truncated to
// integers (three __ftol) goes through the global polygon search 0x6AAE70;
// no polygon (or no footprint record, so no stage mesh) fails the probe.
func (cb *combatSim) groundUnder(v *cunit) bool {
	nav, _ := cb.navAt(cb.pos(v))
	if nav == nil {
		return false
	}
	p := cb.structWorld(cb.pos(v))
	return nav.GroundProbe(float32(int32(p[0])), float32(int32(p[1])), float32(int32(p[2]))) != nil
}
