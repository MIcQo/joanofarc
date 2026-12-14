package physics

import (
	"testing"

	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// bodyStrip is a stage of n 100-wide squares linked side to side.
func bodyStrip(n int) *world.World {
	pfd := &resources.PFD{}
	for i := 0; i <= n; i++ {
		pfd.Points = append(pfd.Points, [3]int32{int32(i * 100), 0, 0}, [3]int32{int32(i * 100), 100, 0})
	}
	for i := 0; i < n; i++ {
		a, b := int32(2*i+1), int32(2*i+3)
		pfd.Polys = append(pfd.Polys, resources.PFDPoly{
			Flag: 1, BBox: [6]int32{int32(i * 100), 0, 0, int32(i*100 + 100), 100, 0},
			Verts: []int32{a, b, b + 1, a + 1},
		})
		if i > 0 {
			pfd.Edges = append(pfd.Edges, resources.PFDEdge{PolyA: int32(i + 1), SideA: 4, PolyB: int32(i), SideB: 2})
		}
	}
	st := &world.Stage{Size: [2]float32{float32(n * 100), 100}, Nav: world.NewNavMesh(pfd)}
	return &world.World{Stages: []*world.Stage{st}}
}

// A type-0 body relocates from its stored polygon on every step (0x6A45A0 ->
// 0x6AE610) and keeps the saved polygon when the step is refused [C i69 Q1].
func TestDisplaceBodyRelocatesFromStoredPolygon(t *testing.T) {
	w := bodyStrip(3)
	nav := w.Stages[0].Nav
	body := &BodyPoly{Poly: nav.Poly(1), Floor: 0}
	self := world.Cylinder{Radius: 15, Height: 78}
	r := DisplaceBody(w, [3]float32{90, 50, 0}, [2]float32{20, 0}, self, nil, body)
	if !r.Moving || body.Poly != nav.Poly(2) {
		t.Fatalf("step into the next polygon: moving %v poly %v", r.Moving, body.Poly)
	}
	// Five polygons away is beyond ring 3: the relocation from the stored
	// polygon misses and the move is refused, the saved polygon kept.
	far := bodyStrip(6)
	fnav := far.Stages[0].Nav
	fb := &BodyPoly{Poly: fnav.Poly(1)}
	if r := DisplaceBody(far, [3]float32{50, 50, 0}, [2]float32{500, 0}, self, nil, fb); r.Pos[0] == 550 {
		t.Fatalf("a jump past ring 3 was accepted: %v", r.Pos)
	}
	if fb.Poly != fnav.Poly(1) {
		t.Fatalf("refused step changed the stored polygon: %v", fb.Poly)
	}
	// Off the mesh (no stored polygon) the global search finds it again.
	off := &BodyPoly{}
	DisplaceBody(w, [3]float32{150, 50, 0}, [2]float32{10, 0}, self, nil, off)
	if off.Poly != nav.Poly(2) {
		t.Fatalf("global search: %v", off.Poly)
	}
}

// The stored polygon after the same simulated drive time is the same at 2 ms
// and 33 ms frames.
func TestDriveBodyPolygonFrameRateIndependent(t *testing.T) {
	def := resources.UnitDef{RunSpeed: 5, WalkSpeed: 3, ShiftBackSpeed: 2}
	run := func(dt int) ([3]float32, *world.NavPoly) {
		w := bodyStrip(10)
		body := &BodyPoly{Poly: w.Stages[0].Nav.Poly(1)}
		pos := [3]float32{10, 50, 0}
		for elapsed := 0; elapsed < dtTestMs; elapsed += dt {
			r := DriveDT(w, def, pos, 0, DriveInput{Forward: 1, Body: body}, world.Cylinder{Radius: 15, Height: 78}, nil, dt)
			pos = r.Pos
		}
		return pos, body.Poly
	}
	pa, a := run(33)
	pb, b := run(2)
	if a == nil || b == nil || a.ID != b.ID {
		t.Fatalf("30 Hz poly %v vs 500 Hz poly %v", a, b)
	}
	if !near(float64(pa[0]), float64(pb[0]), 0.01) || pa[0] < 200 {
		t.Fatalf("30 Hz %v vs 500 Hz %v", pa, pb)
	}
	if g := bodyStrip(10).Stages[0].Nav.GlobalPolygon(pa[0], pa[1], pa[2]); g == nil || g.ID != a.ID {
		t.Fatalf("stored polygon %d does not hold the body at %v", a.ID, pa)
	}
}
