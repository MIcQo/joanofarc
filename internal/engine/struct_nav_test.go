package engine

import (
	"math"
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// footCylShape is the shipped foot unit shape (unit.res: Cylinder centre
// (0, 0, 40), radius 15, height 80); horseBoxShape the shipped horse box
// (Box3d -15, -12, 0 .. 80, 12, 70).
func footCylShape() *unitShape {
	return &unitShape{ok: true, s: physics.Shape{Kind: physics.ShapeCylinder, Center: [3]float32{0, 0, 40}, Radius: 15, Height: 80}}
}

func horseBoxShape() *unitShape {
	return &unitShape{ok: true, s: physics.Shape{Kind: physics.ShapeBox, Min: [3]float32{-15, -12, 0}, Max: [3]float32{80, 12, 70}}}
}

// groundRig gives a synthetic session a stage at the world origin whose walk
// mesh is a grid of 100-unit squares over x 0..8000, y 0..400 (height 0)
// with its footprint record, and the foot cylinder to every unit without a
// shape.
func groundRig(cb *combatSim) *world.NavMesh {
	const cols, rows = 80, 4
	pfd := &resources.PFD{}
	for y := 0; y <= rows; y++ {
		for x := 0; x <= cols; x++ {
			pfd.Points = append(pfd.Points, [3]int32{int32(x * 100), int32(y * 100), 0})
		}
	}
	pt := func(x, y int) int32 { return int32(y*(cols+1) + x + 1) }
	id := func(x, y int) int32 { return int32(y*cols + x + 1) }
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			pfd.Polys = append(pfd.Polys, resources.PFDPoly{Flag: 1,
				BBox:  [6]int32{int32(x * 100), int32(y * 100), 0, int32(x*100 + 100), int32(y*100 + 100), 0},
				Verts: []int32{pt(x, y), pt(x+1, y), pt(x+1, y+1), pt(x, y+1)}})
			if x > 0 {
				pfd.Edges = append(pfd.Edges, resources.PFDEdge{PolyA: id(x, y), SideA: 4, PolyB: id(x-1, y), SideB: 2})
			}
			if y > 0 {
				pfd.Edges = append(pfd.Edges, resources.PFDEdge{PolyA: id(x, y), SideA: 1, PolyB: id(x, y-1), SideB: 3})
			}
		}
	}
	nav := world.NewNavMesh(pfd)
	nav.RegisterFootprint(world.ModelRec{IDA: 1, IDB: 1, BBox: [6]float32{0, 0, -5000, cols * 100, rows * 100, 5000}})
	cb.ps.mp.stage = &world.Stage{Size: [2]float32{cols * 100, rows * 100}, Nav: nav}
	for _, u := range cb.units {
		if u.shape == nil {
			u.shape = footCylShape()
		}
	}
	return nav
}

// cellID is the polygon id of the groundRig cell that holds (x, y).
func cellID(x, y float32) int32 { return int32(int(y/100)*80 + int(x/100) + 1) }

func addUnit(cb *combatSim, pos [3]float32, sh *unitShape) *cunit {
	rec := cb.ps.mp.ents.Units.Add(entities.Unit{NationID: 2})
	u := &cunit{rec: int(rec), nation: 2, hp: 50, maxH: 50, radius: 15, stability: 100, shape: sh,
		anim: cb.units[cb.hero].anim, act: &missionActor{recno: rec, pos: pos}}
	cb.units[int(rec)] = u
	cb.order = append(cb.order, int(rec))
	cb.ps.mp.actors = append(cb.ps.mp.actors, u.act)
	return u
}

// TestClearGroundByCollisionKindLive drives the 0x5174E0 probe through the
// combat tick: a ghosted mount (Box3d) stays translucent while a body
// overlaps its box by the 0x6A31D0 pair tests and ends once the place is
// free. Each case differs from a planar radius test.
func TestClearGroundByCollisionKindLive(t *testing.T) {
	rig := func() (*combatSim, *cunit, *cunit) {
		cb, v, horse := ghostRig(t, 300)
		horse.act.pos[1], v.act.pos = 200, [3]float32{1000, 200, 0}
		cb.hDrop(v)
		for el := 0; el <= ghostMs; el += 33 {
			cb.tick(33)
		}
		return cb, v, horse
	}
	stays := func(cb *combatSim, horse *cunit, why string) {
		t.Helper()
		for i := 0; i < 30; i++ {
			cb.tick(33)
		}
		if !horse.ghost {
			t.Fatalf("%s: the ghost ended", why)
		}
	}
	ends := func(cb *combatSim, horse *cunit, why string) {
		t.Helper()
		cb.tick(33)
		if horse.ghost {
			t.Fatalf("%s: the ghost stayed", why)
		}
	}

	// Free place: over as soon as the 3000 ms have passed.
	cb, _, horse := rig()
	if horse.ghost {
		t.Fatal("free place: the ghost stayed")
	}

	// A foot unit 90 ahead along the box (box reaches 80, radius 15): the
	// planar distance 90 is beyond the two radii, the box test hits.
	cb, v, horse := ghostRig(t, 300)
	horse.act.pos[1], v.act.pos = 200, [3]float32{1000, 200, 0}
	blk := addUnit(cb, [3]float32{390, 200, 0}, footCylShape())
	cb.hDrop(v)
	for el := 0; el <= ghostMs; el += 33 {
		cb.tick(33)
	}
	stays(cb, horse, "unit at the box's far end")
	// Beside the box, 30 off its axis: nearer than the far end, yet clear
	// (half width 12 + radius 15 < 30).
	blk.act.pos = [3]float32{330, 230, 0}
	ends(cb, horse, "unit beside the box")

	// The box turns with the heading: the same unit is hit again once the
	// horse faces +Y, and is clear above the box (cylinder bottom 71 > 70).
	cb, v, horse = ghostRig(t, 300)
	horse.act.pos[1], v.act.pos = 200, [3]float32{1000, 200, 0}
	horse.act.heading = 90
	blk = addUnit(cb, [3]float32{300, 270, 0}, footCylShape())
	cb.hDrop(v)
	for el := 0; el <= ghostMs; el += 33 {
		cb.tick(33)
	}
	stays(cb, horse, "unit ahead of the turned box")
	blk.act.pos[2] = 71
	ends(cb, horse, "unit above the box")

	// No alive filter, but a killed unit's model has kind 0 (0x7C6240).
	cb, v, horse = ghostRig(t, 300)
	horse.act.pos[1], v.act.pos = 200, [3]float32{1000, 200, 0}
	blk = addUnit(cb, [3]float32{320, 200, 0}, footCylShape())
	cb.hDrop(v)
	for el := 0; el <= ghostMs; el += 33 {
		cb.tick(33)
	}
	stays(cb, horse, "living unit in the box")
	blk.hp = 0
	ends(cb, horse, "dead unit in the box")

	// An item body: a NeedCollision crate (Box3d) on the horse's place
	// blocks until its collision kind is cleared.
	cb, v, horse = ghostRig(t, 300)
	horse.act.pos[1], v.act.pos = 200, [3]float32{1000, 200, 0}
	crate := structure.New(7, &structure.Proto{Class: structure.ClassBox, NeedCollision: true, HasShape: true,
		Shape: physics.Shape{Kind: physics.ShapeBox, Min: [3]float32{-30, -30, 0}, Max: [3]float32{30, 30, 60}}},
		[3]float32{400, 200, 0}, 0, 0)
	cb.structs = structure.NewSet()
	cb.structs.Add(crate)
	cb.hDrop(v)
	for el := 0; el <= ghostMs; el += 33 {
		cb.tick(33)
	}
	stays(cb, horse, "crate at the box's far end")
	crate.CollisionOff = true
	ends(cb, horse, "crate without collision")

	// No walk polygon under the mount: the probe fails whatever the bodies.
	cb, v, horse = ghostRig(t, 300)
	horse.act.pos, v.act.pos = [3]float32{300, 900, 0}, [3]float32{1000, 200, 0}
	cb.hDrop(v)
	for el := 0; el <= ghostMs; el += 33 {
		cb.tick(33)
	}
	stays(cb, horse, "mount off the walk mesh")
	horse.act.pos[1] = 200
	ends(cb, horse, "mount back on the mesh")
}

// TestGhostEndFrameIndependenceBlocked: a blocker that leaves at a fixed
// game time ends the ghost at the same time at 2 ms and at 33 ms frames
// (within one frame).
func TestGhostEndFrameIndependenceBlocked(t *testing.T) {
	end := func(step int) int {
		cb, v, horse := ghostRig(t, 300)
		horse.act.pos[1], v.act.pos = 200, [3]float32{1000, 200, 0}
		blk := addUnit(cb, [3]float32{390, 200, 0}, footCylShape())
		cb.hDrop(v)
		for el := 0; el < 8000; el += step {
			if el >= 4500 {
				blk.act.pos[0] = 2000
			}
			if !horse.ghost {
				return el
			}
			cb.tick(step)
		}
		return -1
	}
	a, b := end(2), end(33)
	if a < 4500 || a > 4500+2*2 || b < 4500 || b > 4500+2*33 {
		t.Fatalf("ghost end %d ms at 2 ms frames, %d ms at 33 ms frames", a, b)
	}
}

// navGate is a GATE without a bounding box at the stage-local point (x, y):
// its blocker is the walk polygon under it (0x6AF710).
func navGate(id int, x, y float32) *structure.Structure {
	p := &structure.Proto{Class: structure.ClassGate, HP: 1500, Width: 10, Height: 240,
		Levels: []resources.ObjectLevel{{Margin: 0, Kind: 1}}}
	return structure.New(id, p, [3]float32{x, y, 0}, 0, 0)
}

// TestGateBlocksWalkPolygonLive: the show path blocks the polygon under a
// closed gate, the open clip's end frees it (combat tick -> gate tick), and
// a close is held back while a unit body stands on the polygon.
func TestGateBlocksWalkPolygonLive(t *testing.T) {
	cb, a, v, _ := pathWorld(t)
	nav := groundRig(cb)
	a.act.pos, v.act.pos = [3]float32{350, 250, 0}, [3]float32{3000, 250, 0}
	g := navGate(1, 450, 250)
	cb.structs = structure.NewSet()
	cb.structs.Add(g)
	cb.attachStructNav(cb.structs)
	gate := nav.Poly(cellID(450, 250))
	if gate.State != world.PolyBlocked || !g.Blockers {
		t.Fatalf("closed gate: polygon state %d blockers %v", gate.State, g.Blockers)
	}
	walk := func() (physics.MoveResult, bool) {
		pos, hit := a.act.pos, false
		var r physics.MoveResult
		for i := 0; i < 30; i++ {
			r = cb.ps.blockedMove(a.act, pos, [2]float32{5, 0})
			hit = hit || r.Blocked
			pos = r.Pos
		}
		return r, hit
	}
	if r, hit := walk(); !hit || r.Pos[0] > 400 {
		t.Fatalf("walked onto the blocked polygon: %+v", r)
	}
	if !cb.ps.structBlocks([3]float32{450, 250, 0}, 0) || cb.ps.structBlocks([3]float32{350, 250, 0}, 0) {
		t.Fatal("structBlocks does not name the gate's polygon")
	}
	// Open: the polygon is freed when the open clip ends.
	cb.structs.Clock = cb.clock
	cb.structs.Order(g)
	cb.tick(33)
	if g.State != structure.GateOpen || gate.State != world.PolyOpen || g.Blockers {
		t.Fatalf("open gate: state %d polygon %d", g.State, gate.State)
	}
	if r, hit := walk(); hit || r.Pos[0] != 500 {
		t.Fatalf("open gate blocked the walk: %+v", r)
	}
	// Close with an awake body on the polygon: pending, retried every tick.
	// The unit loop's distance class (0x51E280) wakes the body of a unit
	// near the main character; the frame end relocates it.
	a.act.pos = [3]float32{450, 250, 0}
	cb.ps.storeDistClasses()
	cb.tick(33)
	cb.structs.Order(g)
	for i := 0; i < 20; i++ {
		cb.tick(33)
	}
	if g.State != structure.GateClosePending || gate.State == world.PolyBlocked {
		t.Fatalf("close under a unit: state %d polygon %d", g.State, gate.State)
	}
	a.act.pos = [3]float32{350, 250, 0}
	cb.tick(33)
	cb.tick(33)
	if g.State != structure.GateClosed || gate.State != world.PolyBlocked {
		t.Fatalf("close after the unit left: state %d polygon %d", g.State, gate.State)
	}
}

// navWall is a WALL with HasBoundingBox whose box covers the four cells
// around the grid point (x, y); its one level is an AddModelName level, so
// its destruction ends with the add-model fade.
func navWall(id int, x, y float32) *structure.Structure {
	p := &structure.Proto{Class: structure.ClassWall, HP: 100, HasBox: true,
		NavBox: [6]float32{-100, -100, -10, 100, 100, 10},
		Levels: []resources.ObjectLevel{{Margin: 0, Kind: 3}}}
	return structure.New(id, p, [3]float32{x, y, 0}, 0, 0)
}

func wallCells(nav *world.NavMesh, x, y float32) (blocked int) {
	for _, d := range [][2]float32{{-50, -50}, {50, -50}, {-50, 50}, {50, 50}} {
		if nav.Poly(cellID(x+d[0], y+d[1])).State == world.PolyBlocked {
			blocked++
		}
	}
	return blocked
}

// TestWallNavBoxLive: the wall tick 0x4A9180 blocks the polygons wholly in
// the wall's box and the destroyed wall's add-model fade end frees them; a
// unit body in the box at the first tick leaves the flag set without a
// block. The lift time is the same at 2 ms and 33 ms frames.
func TestWallNavBoxLive(t *testing.T) {
	lift := func(step int) int {
		cb, a, v, _ := pathWorld(t)
		nav := groundRig(cb)
		a.act.pos, v.act.pos = [3]float32{250, 250, 0}, [3]float32{3000, 250, 0}
		w := navWall(1, 500, 200)
		cb.structs = structure.NewSet()
		cb.structs.Add(w)
		cb.attachStructNav(cb.structs)
		if wallCells(nav, 500, 200) != 0 || w.NavApplied {
			t.Fatal("the show hook must not block: the tick does")
		}
		cb.tick(step)
		if wallCells(nav, 500, 200) != 4 || !w.NavApplied || len(nav.Poly(cellID(650, 150)).Neighbors) == 0 ||
			nav.Poly(cellID(650, 150)).State == world.PolyBlocked {
			t.Fatalf("standing wall: %d of 4 cells blocked", wallCells(nav, 500, 200))
		}
		if r := cb.ps.blockedMove(a.act, [3]float32{395, 150, 0}, [2]float32{10, 0}); !r.Blocked {
			t.Fatalf("stepped into the wall's box: %+v", r)
		}
		// A siege shot destroys the wall (level 1 -> 0, AddModelName).
		cb.structs.Clock = cb.clock
		cb.structs.Post(w, structure.Event{Kind: structure.EvSiege, Sub: 2, ProjDamage: 1000})
		if !w.Destroyed() || wallCells(nav, 500, 200) != 4 {
			t.Fatalf("destroyed %v, cells %d: the block stays until the fade ends", w.Destroyed(), wallCells(nav, 500, 200))
		}
		for el := 0; el < 8000; el += step {
			cb.tick(step)
			if wallCells(nav, 500, 200) == 0 {
				if w.NavApplied {
					t.Fatal("flag +0xE4 not cleared")
				}
				for i := 0; i < 5; i++ { // level 0: not requested again
					cb.tick(step)
				}
				if wallCells(nav, 500, 200) != 0 {
					t.Fatal("destroyed wall blocked again")
				}
				return el + step
			}
		}
		t.Fatal("the block was never lifted")
		return -1
	}
	a, b := lift(2), lift(33)
	want := int(math.Ceil(structure.FadeMs(structure.RateGate))) // 3333.3 ms after the fade starts
	if a < want || a > want+3*2 || b < want || b > want+3*33 {
		t.Fatalf("lift after %d ms at 2 ms frames, %d ms at 33 ms frames, fade %d ms", a, b, want)
	}

	// A body standing in the box: the request is refused, the flag is set
	// and nothing retries.
	cb, u, v, _ := pathWorld(t)
	nav := groundRig(cb)
	u.act.pos, v.act.pos = [3]float32{450, 150, 0}, [3]float32{3000, 250, 0}
	cb.ps.storeDistClasses() // u is near the main character: its body wakes
	w := navWall(1, 500, 200)
	cb.structs = structure.NewSet()
	cb.structs.Add(w)
	cb.attachStructNav(cb.structs)
	for i := 0; i < 10; i++ {
		cb.tick(33)
	}
	if wallCells(nav, 500, 200) != 0 || !w.NavApplied {
		t.Fatalf("occupied box: %d cells blocked, flag %v", wallCells(nav, 500, 200), w.NavApplied)
	}
}

// TestObstacleNavBoxLive: an obstacle's box (any vertex, world-aligned at
// the item position) is blocked by the show path and freed by 0x493060(0)
// when the obstacle is destroyed, with its collision.
func TestObstacleNavBoxLive(t *testing.T) {
	cb, a, v, _ := pathWorld(t)
	nav := groundRig(cb)
	a.act.pos, v.act.pos = [3]float32{250, 250, 0}, [3]float32{3000, 250, 0}
	p := &structure.Proto{Class: structure.ClassObstacle, HP: 10, NavBox: [6]float32{-20, -20, -10, 20, 20, 10},
		Levels: []resources.ObjectLevel{{Margin: 0, Kind: 0, Anim: "f_broken"}}}
	o := structure.New(1, p, [3]float32{500, 200, 0}, 0, 0)
	cb.structs = structure.NewSet()
	cb.structs.Add(o)
	cb.attachStructNav(cb.structs)
	// One grid point in the box: the four cells that share it.
	if wallCells(nav, 500, 200) != 4 || o.CollisionOff || len(o.NavPolys) != 4 {
		t.Fatalf("standing obstacle: %d cells, polys %v", wallCells(nav, 500, 200), o.NavPolys)
	}
	cb.structs.Clock = cb.clock
	cb.structs.Post(o, structure.Event{Kind: structure.EvSiege, Sub: 2, ProjDamage: 1000})
	cb.tick(33)
	if !o.Destroyed() || wallCells(nav, 500, 200) != 0 || !o.CollisionOff || !o.NavRemoved {
		t.Fatalf("destroyed obstacle: destroyed %v cells %d", o.Destroyed(), wallCells(nav, 500, 200))
	}
}

// TestLiveStageBlockers: in mission 1 the stage mesh carries its footprint
// record and the closed Castle Bridge gate (HasBoundingBox) holds walk
// polygons blocked; the hero's ground probe finds the mesh.
func TestLiveStageBlockers(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	nav := ps.mp.stage.Nav
	if nav == nil || nav.Ref == 0 || len(nav.Footprints) != 1 {
		t.Fatal("stage mesh without a footprint record")
	}
	held := 0
	for _, s := range ps.cb.structs.All() {
		for _, id := range s.NavPolys {
			if nav.Poly(id).State != world.PolyBlocked {
				t.Fatalf("structure %d lists polygon %d, state %d", s.ID, id, nav.Poly(id).State)
			}
			held++
		}
		if s.Proto.Class == structure.ClassGate && s.Proto.HasBox && s.State == structure.GateClosed && len(s.NavPolys) == 0 {
			t.Fatalf("closed box gate %q blocks nothing", s.Name)
		}
	}
	if held == 0 {
		t.Fatal("no structure holds a walk polygon")
	}
	runTicks(ps, 5)
	if !ps.cb.groundUnder(ps.cb.units[ps.cb.hero]) {
		t.Fatal("no walk polygon under the hero")
	}
}

// TestBodyPlacementLive: which unit bodies hold a walk polygon for the state
// writers (0x52C490 wake rule, dis 0x52D08E..0x52D0F9). A gate closes over
// a unit whose body never woke (far from the main character, mounted, or
// switched off by script) and is held back by an awake one, the main
// character included; a save load puts every body back to sleep.
func TestBodyPlacementLive(t *testing.T) {
	type rig struct {
		cb   *combatSim
		a    *cunit
		g    *structure.Structure
		poly *world.NavPoly
	}
	mk := func(at [3]float32, prep func(cb *combatSim, a *cunit)) rig {
		cb, a, v, _ := pathWorld(t)
		nav := groundRig(cb)
		a.act.pos, v.act.pos = at, [3]float32{7000, 350, 0}
		g := navGate(1, at[0], at[1])
		g.State = structure.GateOpen
		cb.structs = structure.NewSet()
		cb.structs.Add(g)
		cb.attachStructNav(cb.structs)
		if prep != nil {
			prep(cb, a)
		}
		cb.ps.storeDistClasses()
		cb.tick(33)
		cb.structs.Order(g) // close
		for i := 0; i < 5; i++ {
			cb.tick(33)
		}
		return rig{cb, a, g, nav.Poly(cellID(at[0], at[1]))}
	}
	raw := func(cb *combatSim, u *cunit) []byte { return cb.record(u).Raw[:] }

	near := mk([3]float32{450, 250, 0}, nil)
	if near.g.State != structure.GateClosePending || !near.a.bodyPlaced || near.cb.bodyPolygon(near.a, func() *world.NavMesh { n, _ := near.cb.navAt(near.cb.pos(near.a)); return n }()) != near.poly {
		t.Fatalf("awake body on the polygon: gate state %d, placed %v", near.g.State, near.a.bodyPlaced)
	}
	// 2500 units from the main character: distance class 2, the body sleeps.
	far := mk([3]float32{2550, 250, 0}, nil)
	if far.g.State != structure.GateClosed || far.poly.State != world.PolyBlocked || far.a.bodyPlaced {
		t.Fatalf("sleeping body (class 2): gate state %d, placed %v", far.g.State, far.a.bodyPlaced)
	}
	for name, prep := range map[string]func(cb *combatSim, a *cunit){
		"mounted +0x1E2":       func(cb *combatSim, a *cunit) { wrI32(raw(cb, a), unitOffMount, 99) },
		"linked +0x1F5":        func(cb *combatSim, a *cunit) { wrI32(raw(cb, a), unitOffLinkHost, 99) },
		"seated +0x384":        func(cb *combatSim, a *cunit) { wrI32(raw(cb, a), unitOffAttEngine, 3) },
		"ladder +0x1FD":        func(cb *combatSim, a *cunit) { wrI32(raw(cb, a), unitOffLadder, 4) },
		"script switch +0x3B8": func(cb *combatSim, a *cunit) { wrI32(raw(cb, a), unitOffBodyOff, 1) },
	} {
		if r := mk([3]float32{450, 250, 0}, prep); r.g.State != structure.GateClosed || r.a.bodyPlaced {
			t.Fatalf("%s: gate state %d, placed %v", name, r.g.State, r.a.bodyPlaced)
		}
	}

	// The main character's body (layer 0) holds its own stored polygon.
	cb, a, v, _ := pathWorld(t)
	nav := groundRig(cb)
	hero := cb.units[cb.hero]
	a.act.pos, v.act.pos = [3]float32{7000, 150, 0}, [3]float32{7000, 350, 0}
	cb.ps.pos = [3]float32{650, 250, 0}
	g := navGate(1, 650, 250)
	g.State = structure.GateOpen
	cb.structs = structure.NewSet()
	cb.structs.Add(g)
	cb.attachStructNav(cb.structs)
	cb.ps.storeDistClasses()
	cb.tick(33)
	poly := nav.Poly(cellID(650, 250))
	if !hero.bodyPlaced || hero.bodyPoly != poly || !cb.navOccupied(poly, 0) || cb.navOccupied(poly, 1) {
		t.Fatalf("main character body: placed %v polygon %v", hero.bodyPlaced, hero.bodyPoly)
	}
	cb.structs.Order(g)
	for i := 0; i < 5; i++ {
		cb.tick(33)
	}
	if g.State != structure.GateClosePending {
		t.Fatalf("gate closed over the main character: state %d", g.State)
	}
	// She walks on: the stored polygon follows (0x6AE8E0 rings) and the
	// pending close goes through.
	cb.ps.pos = [3]float32{750, 250, 0}
	cb.tick(33)
	cb.tick(33)
	if hero.bodyPoly != nav.Poly(cellID(750, 250)) || g.State != structure.GateClosed {
		t.Fatalf("after the step: polygon %v gate state %d", hero.bodyPoly, g.State)
	}
	// A load rebuilds the bodies asleep: the show path is not refused by
	// the polygon she held before it.
	g.State = structure.GateClosed
	cb.ps.pos = [3]float32{650, 250, 0}
	g.State = structure.GateOpen
	cb.structs.SyncNav()
	cb.tick(33) // her body is on the gate polygon again
	if !cb.navOccupied(poly, 0) {
		t.Fatal("fixture: main character not on the gate polygon")
	}
	g.State = structure.GateClosed
	batchNavStates(cb.ps.mp.world, cb.structs.Reshow)
	if poly.State != world.PolyBlocked || cb.navOccupied(poly, 0) {
		t.Fatalf("show after a load refused: polygon state %d", poly.State)
	}
}

// TestDeadUnitCollisionKindLive: a killed unit's model has collision kind 0
// (0x7C6240 l.505-509) unless its +0x114 is -2, or +0x10C is 1 in training
// mode; such a corpse still fails the clear-ground probe of a ghosted mount.
func TestDeadUnitCollisionKindLive(t *testing.T) {
	run := func(prep func(raw []byte)) bool {
		cb, v, horse := ghostRig(t, 300)
		horse.act.pos[1], v.act.pos = 200, [3]float32{1000, 200, 0}
		blk := addUnit(cb, [3]float32{320, 200, 0}, footCylShape())
		blk.hp = 0
		prep(cb.record(blk).Raw[:])
		cb.hDrop(v)
		for el := 0; el <= ghostMs+200; el += 33 {
			cb.tick(33)
		}
		return horse.ghost
	}
	if run(func([]byte) {}) {
		t.Fatal("plain corpse kept its collision kind")
	}
	if !run(func(raw []byte) { wrI32(raw, unitOffNoDelete, -2) }) {
		t.Fatal("+0x114 == -2 corpse lost its collision kind")
	}
	if run(func(raw []byte) { wrI32(raw, unitOff10C, 1) }) {
		t.Fatal("+0x10C == 1 outside training mode kept the kind")
	}
}

// TestStructBlocksWallRadius: a body with a wall clearance radius is refused
// within that radius of a blocked polygon's side, also through an open
// neighbour (0x6718C0 step 4, 0x671CB0); a body on foot (radius 0) only on
// the polygon itself.
func TestStructBlocksWallRadius(t *testing.T) {
	cb, a, v, _ := pathWorld(t)
	nav := groundRig(cb)
	a.act.pos, v.act.pos = [3]float32{250, 250, 0}, [3]float32{3000, 250, 0}
	g := navGate(1, 450, 250) // blocks the cell x 400..500, y 200..300
	cb.structs = structure.NewSet()
	cb.structs.Add(g)
	cb.attachStructNav(cb.structs)
	if nav.Poly(cellID(450, 250)).State != world.PolyBlocked {
		t.Fatal("fixture: gate polygon open")
	}
	ps := cb.ps
	for _, c := range []struct {
		p    [3]float32
		r    float32
		want bool
		why  string
	}{
		{[3]float32{450, 250, 0}, 0, true, "on the polygon"},
		{[3]float32{390, 250, 0}, 0, false, "10 from the side, radius 0"},
		{[3]float32{390, 250, 0}, 10, false, "at the radius (strict)"},
		{[3]float32{390, 250, 0}, 12, true, "inside the radius"},
		{[3]float32{380, 250, 0}, 12, false, "outside the radius"},
		{[3]float32{395, 195, 0}, 12, true, "from the diagonal cell, through an open neighbour"},
		{[3]float32{250, 250, 0}, 60, false, "two cells away"},
	} {
		if got := ps.structBlocks(c.p, c.r); got != c.want {
			t.Fatalf("%s: structBlocks(%v, %v) = %v", c.why, c.p, c.r, got)
		}
	}
	// The gate opens: nothing is attributed to it any more.
	cb.structs.Order(g)
	cb.tick(33)
	if ps.structBlocks([3]float32{390, 250, 0}, 12) || ps.structBlocks([3]float32{450, 250, 0}, 0) {
		t.Fatal("open gate still blocks")
	}
}

// TestStageItemBodiesLive: the NeedCollision stage objects outside the
// structure set (the MISC / TERRAIN tents) are in the clear-ground body
// list; a unit standing in one fails the probe.
func TestStageItemBodiesLive(t *testing.T) {
	t.Parallel()
	for _, mission := range []int{1, 2, 3, 4, 5, 6, 7, 8} {
		_, ps := bootPlay(t, mission, true)
		cb := ps.cb
		if len(cb.itemBodies) == 0 {
			continue
		}
		for _, b := range cb.itemBodies {
			if b.Shape.Kind != physics.ShapeBox || b.Pose.Scale <= 0 {
				t.Fatalf("mission %d: item body %+v", mission, b)
			}
		}
		runTicks(ps, 2)
		// A foot unit standing at the centre of a tent's box overlaps it.
		var u *cunit
		for _, rec := range cb.order {
			if c := cb.units[rec]; c != nil && !c.hero && c.act != nil && cb.shapeOf(c).ok {
				u = c
				break
			}
		}
		if u == nil {
			t.Fatalf("mission %d: no unit with a collision shape", mission)
		}
		b := cb.itemBodies[0]
		mid := [3]float32{(b.Shape.Min[0] + b.Shape.Max[0]) / 2, (b.Shape.Min[1] + b.Shape.Max[1]) / 2, b.Shape.Min[2]}
		at := cb.structLocal(b.Pose.ToWorld(mid))
		lone := [3]float32{at[0], at[1], at[2] + 100000} // nothing else up there
		u.act.pos = lone
		if cb.bodiesOverlap(u, cb.unitSolid(u, true), nil) {
			t.Fatalf("mission %d: fixture: overlap far above the stage", mission)
		}
		u.act.pos = at
		if !cb.bodiesOverlap(u, cb.unitSolid(u, true), nil) || cb.clearGround(u) {
			t.Fatalf("mission %d: unit inside the tent %+v passes the probe", mission, b.Pose)
		}
		t.Logf("mission %d: %d item bodies", mission, len(cb.itemBodies))
		return
	}
	t.Fatal("no mission places a NeedCollision MISC / TERRAIN object")
}
