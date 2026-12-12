package engine

import (
	"encoding/binary"
	"math"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/entities"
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

// dropToGround is 0x512830 [C: i32 sec 3.3]: up to ten attempts, each putting
// the item at -(unit radius + item radius + 15) from the hero, rotated by a
// random whole angle (rand(360)) on top of the hero's heading; the first
// position on the walk mesh wins and z is the ground height + 0.2. All ten
// failing deletes the item and refuses the drop. The item radius is the
// collision sphere of its world model (itemPickRadius) and the unit radius is
// the cylinder radius [H]; the world item takes the type id and position
// only (nation, heading, the 0x52 pickup record and the stack count are not
// written [H]; the item cannot be picked up again yet). The tail record
// (+0xA2) marks it as lying on the floor, which is what the world drawer
// (world_objects.go) shows. The angle stream is private so the sim RNG order
// is untouched [H].
func (h *hudRuntime) dropToGround(ps *playSession, e ui.InvEntry) bool {
	if ps == nil || ps.mp == nil || ps.mp.ents == nil || ps.mp.stage == nil || ps.mp.stage.Nav == nil || e.ID <= 0 {
		return false
	}
	if h.sc.dropRNG == nil {
		h.sc.dropRNG = rng.New(h.e.RNG.Sim.Seed() ^ 0x44524F50)
	}
	nav := ps.mp.stage.Nav
	o := ps.mp.stage.Origin
	// The drop happens beside the unit the card shows (its feet position, stage-local).
	cu := h.cardUnit(ps)
	if cu == nil {
		return false
	}
	pos := [3]float32{cu.X - o[0], cu.Y - o[1], cu.Z}
	ru := float32(15)
	if ps.hero != nil {
		ru = radiusOf(ps.hero.unit)
	}
	d := float64(ru + ps.itemPickRadius(e.ID) + itemDropGap) // the item radius as the pick-up reach (ground_pickup.go)
	for i := 0; i < itemDropTry; i++ {
		a := float64(cu.Heading+float32(h.sc.dropRNG.Intn(360))) * math.Pi / 180
		x := pos[0] + float32(-d*math.Cos(a))
		y := pos[1] + float32(-d*math.Sin(a))
		if nav.FindPolygon(x, y, pos[2], 0) == nil {
			continue
		}
		z := nav.GroundHeight(x, y, pos[2]) + itemDropRise
		var rec int32
		if sc := ps.mp.script; sc != nil && sc.unitsHost != nil {
			rec = int32(sc.unitsHost.NewItem(e.ID)) // class from the item def, like script items
		}
		if rec == 0 {
			rec = ps.mp.ents.Items.Add(entities.Item{})
		}
		it, _ := ps.mp.ents.Items.Get(rec)
		binary.LittleEndian.PutUint16(it.Raw[0:], uint16(rec))
		binary.LittleEndian.PutUint16(it.Raw[0x0A:], uint16(e.ID))
		for k, v := range [3]float32{o[0] + x, o[1] + y, z} {
			binary.LittleEndian.PutUint32(it.Raw[itemOffPos+4*k:], math.Float32bits(v))
		}
		if it.Tail == nil {
			it.Tail = new(uint16)
			it.SyncToRaw()
		}
		return true
	}
	return false
}
