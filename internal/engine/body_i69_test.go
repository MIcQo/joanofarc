package engine

import (
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/physics"
	"joanofarc/internal/world"
)

// An AI body on foot keeps its stored polygon while it moves within a frame;
// 0x6ADFD0 re-derives it at frame end only (0x6A45A0 l.569-580) [C i69 Q1].
// A frame that ends more than three rings away leaves it off-mesh, and the
// next frame end finds it with the global search.
func TestBodyPolygonFrameEndCadence(t *testing.T) {
	mp := &missionPreview{stage: &world.Stage{Size: [2]float32{1000, 100}, Nav: stripMesh(10)}}
	a := &missionActor{recno: 1, pos: [3]float32{10, 50, 0}}
	mp.actors = []*missionActor{a}
	if p := mp.bodyPolygon(a); p == nil || p.ID != 1 {
		t.Fatalf("seed %v", p)
	}
	a.pos = [3]float32{150, 50, 0} // moved by an executor: not relocated yet
	if p := mp.bodyPolygon(a); p == nil || p.ID != 1 {
		t.Fatalf("mid-frame read %v, want the stored polygon 1", p)
	}
	mp.relocateBody(a)
	if a.bodyPoly == nil || a.bodyPoly.ID != 2 {
		t.Fatalf("frame end %v, want 2", a.bodyPoly)
	}
	a.pos = [3]float32{750, 50, 0} // five rings away within one frame
	mp.relocateBody(a)
	if a.bodyPoly != nil {
		t.Fatalf("beyond ring 3: %v, want off-mesh", a.bodyPoly)
	}
	mp.relocateBody(a) // poly == 0: relocated every frame, globally
	if a.bodyPoly == nil || a.bodyPoly.ID != 8 {
		t.Fatalf("retry %v, want 8", a.bodyPoly)
	}
	// A sub-unit move inside the same int cell is not relocated (+0x2AC).
	a.bodyPoly = mp.stage.Nav.Poly(7)
	a.pos = [3]float32{750.5, 50.25, 0}
	mp.relocateBody(a)
	if a.bodyPoly == nil || a.bodyPoly.ID != 7 {
		t.Fatalf("same int cell relocated: %v", a.bodyPoly)
	}
}

// A walking unit ends on the same polygon with 2 ms and 33 ms frames, and the
// frame-end cadence keeps it on the mesh with slow walkers [C i69 Q1].
func TestBodyPolygonFrameEndFrameLength(t *testing.T) {
	var ids [2]int32
	for k, dt := range []int{2, 33} {
		mp := &missionPreview{stage: &world.Stage{Size: [2]float32{1000, 100}, Nav: stripMesh(10)}}
		a := &missionActor{recno: 1, pos: [3]float32{10, 50, 0}}
		mp.actors = []*missionActor{a}
		a.mover = &physics.Mover{Pos: a.pos, Speed: 30}
		a.mover.Follow([][3]float32{{990, 50, 0}})
		for ms := 0; ms < 990; ms += dt {
			mp.stepOrders(dt)
			if a.bodyPoly == nil {
				t.Fatalf("dt %d: off-mesh at %v", dt, a.pos)
			}
		}
		ids[k] = a.bodyPoly.ID
	}
	if ids[0] != ids[1] {
		t.Fatalf("2 ms ends on polygon %d, 33 ms on %d", ids[0], ids[1])
	}
}

// set_unit_pos on an awake body more than three rings away is refused and
// clears the polygon; a sleeping body takes any position; a set within the
// rings is stored [C i69 Q1; awake = walking is H].
func TestSetUnitPosRefusal(t *testing.T) {
	mp := &missionPreview{stage: &world.Stage{Size: [2]float32{1000, 100}, Nav: stripMesh(10)}}
	a := &missionActor{recno: 3, pos: [3]float32{10, 50, 0}}
	mp.actors = []*missionActor{a}
	mp.bodyPolygon(a)
	a.mover = &physics.Mover{Pos: a.pos, Speed: 30}
	if !mp.setPosGate(3, 350, 50, 0) || a.bodyPoly.ID != 4 {
		t.Fatalf("ring 3 set refused (%v)", a.bodyPoly)
	}
	floor := a.bodyFloor
	if mp.setPosGate(3, 850, 50, 0) {
		t.Fatal("set five rings away accepted")
	}
	if a.bodyPoly != nil || a.bodyFloor != floor {
		t.Fatalf("refused set: polygon %v floor %v", a.bodyPoly, a.bodyFloor)
	}
	a.mover = nil // standing: asleep [H]
	if !mp.setPosGate(3, 850, 50, 0) {
		t.Fatal("sleeping body refused")
	}
	if !mp.setPosGate(99, 850, 50, 0) {
		t.Fatal("a unit without an actor is not gated")
	}
	// The script call leaves the record untouched when refused.
	a.mover = &physics.Mover{Pos: a.pos, Speed: 30}
	a.bodyPoly = mp.stage.Nav.Poly(1)
	m := &missionScript{posGate: mp.setPosGate, changes: map[int32]bool{}}
	m.SetUnitPos(3, 850, 50, 0) // refused before the host is touched
	if len(m.changes) != 0 {
		t.Fatal("refused set marked the unit moved")
	}
}

// legged src[0] sits on the /32 grid, +16, z 0 [C i69 Q4].
func TestLeggedPlanStart(t *testing.T) {
	for _, c := range []struct{ x, y, wx, wy float32 }{
		{100, 31.9, 112, 16}, {-10, 64, 16, 80}, {-40, 1000.5, -16, 1008},
	} {
		if got := leggedPlanStart(c.x, c.y); got != [3]float32{c.wx, c.wy, 0} {
			t.Errorf("(%v, %v): %v", c.x, c.y, got)
		}
	}
}

// 0x717A90 returns 0 when the bound hero record is invalid [C i69 Q8].
func TestHeroRecordValid(t *testing.T) {
	ents := entities.NewWorldEntities()
	rec := ents.Units.Add(stripUnit(1, 1, 50, 4))
	ps := &playSession{mp: &missionPreview{ents: ents}, recno: rec}
	if !ps.heroRecordValid() {
		t.Fatal("valid hero record")
	}
	ps.recno = rec + 5
	if ps.heroRecordValid() {
		t.Fatal("missing record counted valid")
	}
}

// The combat sim takes the armour level from the unit record (+0x15D, read
// by 0x509E90 at hit time), refreshes it from there and never writes it back
// [C i69 Q8].
func TestCombatArmourFromRecord(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	if ps.mp.script == nil {
		t.Skip("no script host")
	}
	u, ok := ps.mp.ents.Units.Get(ps.recno)
	cu := ps.cb.get(int(ps.recno))
	if !ok || cu == nil {
		t.Fatal("no hero")
	}
	if cu.armour != int(u.ArmorLevel) {
		t.Fatalf("seed %d, record %d", cu.armour, u.ArmorLevel)
	}
	u.ArmorLevel = 7 // an equip upgrade or carry-over value
	ps.cb.refreshStats(cu)
	if cu.armour != 7 {
		t.Fatalf("refresh %d, want 7", cu.armour)
	}
	cu.armour = 2
	ps.cb.syncRecord(cu)
	if u.ArmorLevel != 7 {
		t.Fatalf("sync wrote armour %d over the record", u.ArmorLevel)
	}
}
