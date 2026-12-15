package engine

import (
	"encoding/binary"
	"math"
	"strings"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/entities"
	"joanofarc/internal/resources"
	"joanofarc/internal/ui"
)

// Item record fields the drop writes: type id at +0x0A (as units_host.NewItem)
// and the position at +0x56 (f32 x, y, z; i6 / FACTS "item position +0x56").
const (
	itemOffPos   = 0x56
	itemDropTry  = 10   // 0x512830: at most 10 attempts
	itemDropGap  = 15.0 // the constant added to the two radii
	itemDropRise = 0.2  // z = ground height + 0.2
)

// dropToGround is 0x512830 [C: i32 sec 3.3, i50]: up to ten attempts, each
// drawing random(360) from the gameplay generator (0x590540) and putting the
// item at x = -(Ru + Ri + 15) (y and z from the zero vector 0xA69CD8 [H: 0])
// rotated by that angle, then by the unit's heading; the first position on
// the walk mesh wins and z is the ground height + 0.2. All ten failing deletes
// the item and refuses the drop.
//   - Ru by the unit type's CollisionType (+0x1C3, 0x527D20: Sphere 1, Box3d
//     2, Cylinder 3): Sphere -> the radius (+0x1D3), Box3d -> -Box3dInfX
//     (+0x1D7 taken as the offset itself), Cylinder -> CylinderRadius
//     (+0x1FB), None -> 0; the values are atoi'd (0x525080).
//   - Ri by the item model's collision kind (+0xB8): 0x41E850 sets kind 1
//     (sphere, +0xC8) and no shipped .pro / item.res overrides it (+0x1E9),
//     so Ri is the collision sphere radius (itemPickRadius).
//
// On success the world item takes the unit's nation (+8) and heading (+0x62
// through 0x499FD0, radians), the 0x52 pick-up record is created and linked
// at +0xA2 (the port's floor record: level and count of the entry), and the
// model's collision kind is cleared (+0xB8 = 0: the port's ground items
// have no collision body, so nothing else changes).
func (h *hudRuntime) dropToGround(ps *playSession, e ui.InvEntry) bool {
	if ps == nil || ps.mp == nil || ps.mp.ents == nil || ps.mp.stage == nil || e.ID <= 0 {
		return false
	}
	o := ps.mp.stage.Origin
	// The drop happens beside the unit the card shows (its feet position, stage-local).
	cu := h.cardUnit(ps)
	if cu == nil {
		return false
	}
	pos := [3]float32{cu.X - o[0], cu.Y - o[1], cu.Z}
	_, ok := ps.dropBeside(int(h.cardRec(ps)), pos, cu.Heading, int(cu.NationID), e, h.e.RNG.Sim)
	return ok
}

// dropBeside is the placement and spawn of 0x512830 for unit rec0 standing
// at pos (stage-local) with heading headingDeg (see dropToGround). It returns
// the new world item's recno (0 when the port has no script host and only
// writes a bare record) and false when every try failed or the unit's node
// has no mesh.
func (ps *playSession) dropBeside(rec0 int, pos [3]float32, headingDeg float32, nation int, e ui.InvEntry, sim *rng.LCG) (int, bool) {
	if ps == nil || ps.mp == nil || ps.mp.ents == nil || ps.mp.stage == nil || e.ID <= 0 || sim == nil {
		return 0, false
	}
	o := ps.mp.stage.Origin
	if nav, _ := ps.mp.navAt(pos); nav == nil {
		return 0, false // the unit's node is not loaded: no mesh record
	}
	ru := unitDropRadius(ps.unitDefOf(rec0))
	d := float64(ru + ps.itemPickRadius(e.ID) + itemDropGap)
	for i := 0; i < itemDropTry; i++ {
		a := float64(headingDeg+float32(sim.Range(360))) * math.Pi / 180
		x := pos[0] + float32(-d*math.Cos(a))
		y := pos[1] + float32(-d*math.Sin(a))
		nav, st := ps.mp.navAt([3]float32{x, y, pos[2]}) // the mesh records of the loaded nodes
		if nav == nil {
			continue
		}
		lx, ly := st.ToLocal(x, y)
		if nav.FindPolygon(lx, ly, pos[2], 0) == nil {
			continue
		}
		z := nav.GroundHeight(lx, ly, pos[2]) + itemDropRise
		world := [3]float32{o[0] + x, o[1] + y, z}
		heading := float32(float64(headingDeg) * math.Pi / 180)
		if sc := ps.mp.script; sc != nil && sc.unitsHost != nil {
			rec := sc.spawnFloorItem(e.ID, e.Level, max(e.Count, 1), world, nation, rec0)
			if it, ok := ps.mp.ents.Items.Get(int32(rec)); ok && rec != 0 {
				binary.LittleEndian.PutUint32(it.Raw[itemOffYaw:], math.Float32bits(heading))
				return rec, true
			}
		}
		rec := ps.mp.ents.Items.Add(entities.Item{})
		it, _ := ps.mp.ents.Items.Get(rec)
		binary.LittleEndian.PutUint16(it.Raw[0:], uint16(rec))
		binary.LittleEndian.PutUint16(it.Raw[0x0A:], uint16(e.ID))
		binary.LittleEndian.PutUint16(it.Raw[itemOffNation:], uint16(nation))
		for k, v := range world {
			binary.LittleEndian.PutUint32(it.Raw[itemOffPos+4*k:], math.Float32bits(v))
		}
		binary.LittleEndian.PutUint32(it.Raw[itemOffYaw:], math.Float32bits(heading))
		if it.Tail == nil {
			it.Tail = new(uint16)
			it.SyncToRaw()
		}
		return 0, true
	}
	return 0, false
}

// itemOffYaw is the world item heading (+0x62, radians; 0x499FD0 writes it).
const itemOffYaw = 0x62

// unitDropRadius is Ru of 0x512830 for a unit type (see dropToGround).
func unitDropRadius(def resources.UnitDef) float32 {
	at := func(k string) float32 { return float32(atoiC(strings.TrimSpace(def.Raw[k]))) }
	switch strings.ToLower(strings.TrimSpace(def.Raw["collisiontype"])) {
	case "sphere":
		return at("sphereradius") // key SphereRadius [C i34 3.6]; no shipped type uses Sphere
	case "box3d":
		return -at("box3dinfx")
	case "cylinder":
		return at("cylinderradius")
	}
	return 0
}

// unitDefOf is the unit.res type of unit record rec (the hero's, or a drawn
// mission unit's); the zero type when neither.
func (ps *playSession) unitDefOf(rec int) resources.UnitDef {
	if rec == int(ps.recno) && ps.hero != nil {
		return ps.hero.unit
	}
	if a := ps.mp.actorByRecno(int32(rec)); a != nil {
		return a.unit
	}
	return resources.UnitDef{}
}
