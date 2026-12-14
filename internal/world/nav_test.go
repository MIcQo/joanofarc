package world

import (
	"math"
	"testing"

	"joanofarc/internal/resources"
)

// gridPFD builds a navigation file of square cells on a shared point grid.
// cells lists the (i, j) cells that exist; size is the cell edge length.
func gridPFD(w, h int, size int32, cells [][2]int) *resources.PFD {
	f := &resources.PFD{}
	pt := func(i, j int) int32 { return int32(j*(w+1) + i + 1) }
	for j := 0; j <= h; j++ {
		for i := 0; i <= w; i++ {
			f.Points = append(f.Points, [3]int32{int32(i) * size, int32(j) * size, 0})
		}
	}
	id := map[[2]int]int32{}
	for _, c := range cells {
		i, j := c[0], c[1]
		f.Polys = append(f.Polys, resources.PFDPoly{
			BBox:  [6]int32{int32(i) * size, int32(j) * size, 0, int32(i+1) * size, int32(j+1) * size, 0},
			Verts: []int32{pt(i, j), pt(i+1, j), pt(i+1, j+1), pt(i, j+1)},
		})
		id[c] = int32(len(f.Polys))
	}
	for _, c := range cells {
		if r, ok := id[[2]int{c[0] + 1, c[1]}]; ok {
			f.Edges = append(f.Edges, resources.PFDEdge{PolyA: id[c], SideA: 2, PolyB: r, SideB: 4})
		}
		if u, ok := id[[2]int{c[0], c[1] + 1}]; ok {
			f.Edges = append(f.Edges, resources.PFDEdge{PolyA: id[c], SideA: 3, PolyB: u, SideB: 1})
		}
	}
	return f
}

func ring3x3() *NavMesh {
	var cells [][2]int
	for j := 0; j < 3; j++ {
		for i := 0; i < 3; i++ {
			if i == 1 && j == 1 {
				continue // hole in the middle
			}
			cells = append(cells, [2]int{i, j})
		}
	}
	return NewNavMesh(gridPFD(3, 3, 200, cells))
}

func TestFindPathAroundHole(t *testing.T) {
	m := ring3x3()
	start := m.FindPolygon(100, 300, 0, 0)
	if start == nil {
		t.Fatal("start polygon not found")
	}
	r := m.FindPath(start, 100, 300, 0, 500, 300, 0, DefaultSearch)
	if !r.Reached {
		t.Fatalf("not reached: %+v", r)
	}
	// goal, 4 portals, start
	if len(r.Points) != 6 || r.Points[0].Pos != [3]float32{500, 300, 0} || r.Points[5].Pos != [3]float32{100, 300, 0} {
		t.Fatalf("points = %+v", r.Points)
	}
	for _, p := range r.Points[1:5] {
		if !p.Portal {
			t.Fatalf("expected portal point, got %+v", p)
		}
		// Portal midpoints lie on cell boundaries (multiples of 200 on one axis, 100 off on the other).
		if math.Mod(float64(p.Pos[0]), 200) != 0 && math.Mod(float64(p.Pos[1]), 200) != 0 {
			t.Fatalf("portal point %v not on a cell boundary", p.Pos)
		}
	}
	walk := r.Walk()
	if walk[0] != [3]float32{100, 300, 0} || walk[len(walk)-1] != [3]float32{500, 300, 0} {
		t.Fatalf("walk = %v", walk)
	}
	if len(r.Polys) != 5 {
		t.Fatalf("polys = %v", r.Polys)
	}
	// Same answer on a second search: generation stamps, not clearing, reset state.
	r2 := m.FindPath(start, 100, 300, 0, 500, 300, 0, DefaultSearch)
	if len(r2.Points) != len(r.Points) {
		t.Fatalf("second search differs: %+v", r2.Points)
	}
	for i := range r.Points {
		if r.Points[i].Pos != r2.Points[i].Pos {
			t.Fatalf("second search differs at %d", i)
		}
	}
	if m.generation != 3 {
		t.Fatalf("generation = %d, want 3", m.generation)
	}

	// Smoothing keeps the end points and moves portal points along their portals.
	r.Smooth(15, 0, 0)
	if r.Points[0].Pos != [3]float32{500, 300, 0} || r.Points[len(r.Points)-1].Pos != [3]float32{100, 300, 0} {
		t.Fatalf("smoothed ends = %+v", r.Points)
	}
	for _, p := range r.Points {
		if !p.Portal {
			continue
		}
		if d := segDist2(p.Pos[0], p.Pos[1], p.A, p.B); d > 0.01 {
			t.Fatalf("smoothed point %v left its portal", p.Pos)
		}
	}
}

func TestFindPathTrivialAndPartial(t *testing.T) {
	m := ring3x3()
	start := m.FindPolygon(100, 100, 0, 0)
	r := m.FindPath(start, 100, 100, 0, 150, 150, 0, DefaultSearch)
	if !r.Reached || len(r.Points) != 2 || r.Expanded != 0 {
		t.Fatalf("trivial route = %+v", r)
	}

	// Block the goal cell: the goal can never be contained, so the search
	// exhausts and returns a partial route without a start point.
	goal := m.FindPolygon(500, 500, 0, 0)
	m.SetBlocked(goal.ID, true)
	r = m.FindPath(start, 100, 100, 0, 500, 500, 0, DefaultSearch)
	if r.Reached {
		t.Fatal("blocked goal reached")
	}
	if r.Points[0].Pos != [3]float32{500, 500, 0} {
		t.Fatalf("partial route must start with the goal: %+v", r.Points)
	}
	if last := r.Points[len(r.Points)-1]; !last.Portal {
		t.Fatalf("partial route should end with the first portal, got %+v", last)
	}
	// Best polygon is a neighbour of the blocked goal cell: its centroid is 300 away.
	ref := r.Points[1].Pos
	if d := math.Hypot(float64(ref[0]-500), float64(ref[1]-500)); d != 200 {
		t.Fatalf("best reference point %v is %.0f from the goal", ref, d)
	}
	// Each better side crossing towards the goal adds a point on the best polygon's boundary.
	if !(r.Points[2].Pos[0] == 400 || r.Points[2].Pos[1] == 400) {
		t.Fatalf("expected a boundary crossing point, got %+v", r.Points[2])
	}
	m.SetBlocked(goal.ID, false)
	if r = m.FindPath(start, 100, 100, 0, 500, 500, 0, DefaultSearch); !r.Reached {
		t.Fatal("unblocked goal not reached")
	}

	// Iteration budget: one expansion is not enough.
	r = m.FindPath(start, 100, 100, 0, 500, 500, 0, SearchOptions{Lane: -1, MaxIterations: 1})
	if r.Reached || r.Expanded != 1 {
		t.Fatalf("budget 1: %+v", r)
	}
}

func TestNarrowPolygonsAndRadius(t *testing.T) {
	// 100-unit cells: connected sides average 100 < 170, so every cell is narrow.
	m := NewNavMesh(gridPFD(4, 1, 100, [][2]int{{0, 0}, {1, 0}, {2, 0}, {3, 0}}))
	for _, p := range m.Polys {
		if p.State != PolyNarrow {
			t.Fatalf("polygon %d state %d, want narrow", p.ID, p.State)
		}
	}
	start := m.Poly(1)
	if r := m.FindPath(start, 50, 50, 0, 350, 50, 0, SearchOptions{Lane: -1, Radius: 150}); !r.Reached {
		t.Fatal("radius < 200 counts as 0 and must pass narrow polygons")
	}
	if r := m.FindPath(start, 50, 50, 0, 350, 50, 0, SearchOptions{Lane: -1, Radius: 250}); r.Reached {
		t.Fatal("radius ≥ 200 must avoid narrow polygons")
	}
	// 200-unit cells are not narrow.
	m = NewNavMesh(gridPFD(2, 1, 200, [][2]int{{0, 0}, {1, 0}}))
	if m.Poly(1).State != PolyOpen {
		t.Fatal("200-unit cell marked narrow")
	}
	// A polygon with no connected sides is never narrow (0 < 0 is false).
	m = NewNavMesh(gridPFD(1, 1, 10, [][2]int{{0, 0}}))
	if m.Poly(1).State != PolyOpen {
		t.Fatal("isolated polygon marked narrow")
	}
}

func TestOpenListOrder(t *testing.T) {
	a := &NavPoly{f: 10, classMax: 1}
	b := &NavPoly{f: 5, classMax: 2}
	if !precedes(a, b) || precedes(b, a) {
		t.Fatal("class maximum must order before f")
	}
	c := &NavPoly{f: 10, classMax: 1}
	if !precedes(a, c) || !precedes(c, a) {
		t.Fatal("equal keys precede each other (new nodes go in front of equals)")
	}
	o := SearchOptions{Lane: 1, SizeBias: 2}
	p := &NavPoly{ID: 4, BBox: [6]int32{0, 0, 0, 30, 20, 0}} // 4 mod 3 == 1 → ×6
	if got := o.bias(p); got != 50*6*2 {
		t.Fatalf("bias = %d", got)
	}
	p.ID = 5
	if got := o.bias(p); got != 50*4*2 {
		t.Fatalf("bias = %d", got)
	}
	if dist2D(0, 0, 3, 4) != 5 || dist2D(0, 0, 1, 1) != 1 {
		t.Fatal("dist2D must truncate")
	}
}

func TestHeights(t *testing.T) {
	f := gridPFD(1, 1, 64, [][2]int{{0, 0}})
	// 2×2 height grid (one cell): h00=0, h10=64, h01=0, h11=0.
	f.Grid = &resources.PFDGrid{Cols: 2, Rows: 2, CellW: 64, CellH: 64, Values: []int32{0, 64, 0, 0}}
	m := NewNavMesh(f)
	// Cell (0,0) is even: diagonal (0,0)–(1,1). At u=0.75, v=0.25 we are below
	// the diagonal (v−u ≤ 0): z = (h11−h10)·v + (1−u)·(h00−h10) + h10 = −16 −16 + 64 = 32.
	if z := m.GridHeight(48, 16); z != 32 {
		t.Fatalf("even cell height = %v, want 32", z)
	}
	if z := gridTriangle(m.Grid, 0.75, 0.25, false); z != 48 {
		// odd split: u+v = 1 → first triangle: (h01−h00)·v + (h10−h00)·u + h00 = 48
		t.Fatalf("odd cell height = %v, want 48", z)
	}
	// Outside the grid the cell index is clamped but the fraction is not, so
	// the edge triangle's plane extrapolates (0x4C7B70): x=1000 → u=15.625,
	// y=−50 → v=−0.78125 in the odd split → (1−v)·(h10−h11) = 1.78125·64 = 114.
	if z := m.GridHeight(1000, -50); z != 114 {
		t.Fatalf("extrapolated height = %v, want 114", z)
	}

	// Model polygon: plane through (0,0,10), (100,0,10), (0,100,110): z = 10 + y.
	pf := &resources.PFD{
		Points: [][3]int32{{0, 0, 10}, {100, 0, 10}, {0, 100, 110}},
		Polys:  []resources.PFDPoly{{Flag: 1, BBox: [6]int32{0, 0, 10, 100, 100, 110}, Verts: []int32{1, 2, 3}}},
		Grid:   f.Grid,
	}
	pm := NewNavMesh(pf)
	if z := pm.PolyHeight(pm.Poly(1), 20, 30); math.Abs(float64(z-40)) > 1e-4 {
		t.Fatalf("plane height = %v, want 40", z)
	}
	if p := pm.FindPolygon(20, 30, 50, 0); p == nil {
		t.Fatal("z within ±16 of 40 not found")
	}
	if p := pm.FindPolygon(20, 30, 60, 0); p != nil {
		t.Fatal("z 20 above the floor accepted")
	}
	if p := pm.NearestPolygon(500, 500); p == nil || p.ID != 1 {
		t.Fatal("nearest polygon fallback")
	}
}

// rectPFD builds one rectangle polygon per box {x0,x1,y0,y1} on flat ground.
func rectPFD(boxes [][4]int32) *resources.PFD {
	f := &resources.PFD{Grid: &resources.PFDGrid{Cols: 2, Rows: 2, CellW: 10000, CellH: 10000, Values: []int32{0, 0, 0, 0}}}
	for i, b := range boxes {
		base := int32(4*i + 1)
		f.Points = append(f.Points, [3]int32{b[0], b[2], 0}, [3]int32{b[1], b[2], 0}, [3]int32{b[1], b[3], 0}, [3]int32{b[0], b[3], 0})
		f.Polys = append(f.Polys, resources.PFDPoly{
			BBox:  [6]int32{b[0], b[2], 0, b[1], b[3], 0},
			Verts: []int32{base, base + 1, base + 2, base + 3},
		})
	}
	return f
}

// TestFindPolygonDFSOrder pins 0x66C020 / 0x6747A0: with overlapping
// polygons the winner is the last matching leaf in DFS order. Boxes
// A(id1) x 0..100, B(id2) x 0..20, C(id3) x 0..40: the swap partition (axis x,
// keep when 2·centroid − (min+max) < 0) yields leaves B, C, A, so A wins even
// though C has the highest id.
func TestFindPolygonDFSOrder(t *testing.T) {
	m := NewNavMesh(rectPFD([][4]int32{{0, 100, 0, 10}, {0, 20, 0, 10}, {0, 40, 0, 10}}))
	tr := m.spatialIndex()
	var leaves []int32
	var walk func(i int32)
	walk = func(i int32) {
		n := tr.nodes[i]
		if n.poly >= 0 {
			leaves = append(leaves, n.poly+1)
		}
		if n.c1 >= 0 {
			walk(n.c1)
			walk(n.c2)
		}
	}
	walk(0)
	if len(leaves) != 3 || leaves[0] != 2 || leaves[1] != 3 || leaves[2] != 1 {
		t.Fatalf("leaf order = %v, want [2 3 1]", leaves)
	}
	if p := m.FindPolygon(5, 5, 0, 0); p == nil || p.ID != 1 {
		t.Fatalf("FindPolygon winner = %v, want polygon 1 (last in DFS)", p)
	}
	if p := m.FindPolygon(30, 5, 0, 0); p == nil || p.ID != 1 {
		t.Fatalf("x=30 matches A and C: got %v", p)
	}
	if p := m.FindPolygon(500, 5, 0, 0); p != nil {
		t.Fatal("point outside every box matched")
	}
}

// TestNearestPolygonTree pins 0x66C710: squared point-to-side distance, strict
// improvement (the earlier-visited polygon wins ties), nearer child first.
func TestNearestPolygonTree(t *testing.T) {
	m := NewNavMesh(rectPFD([][4]int32{{0, 10, 0, 10}, {20, 30, 0, 10}}))
	if p := m.NearestPolygon(15, 5); p == nil || p.ID != 1 {
		t.Fatalf("tie at x=15 = %v, want polygon 1", p)
	}
	if p := m.NearestPolygon(500, 5); p == nil || p.ID != 2 {
		t.Fatalf("nearest to x=500 = %v, want polygon 2", p)
	}
	if p := m.NearestPolygon(-100, 5); p == nil || p.ID != 1 {
		t.Fatalf("nearest to x=-100 = %v, want polygon 1", p)
	}
	if (&NavMesh{}).NearestPolygon(0, 0) != nil {
		t.Fatal("empty mesh must return nil")
	}
}

// TestContainsRadius pins 0x6718C0 step 4: a wall side within the radius
// fails; a side shared with a passable neighbour does not (the walk into the
// neighbour checks that polygon's own sides); a blocked neighbour is a wall.
func TestContainsRadius(t *testing.T) {
	f := rectPFD([][4]int32{{0, 200, 0, 200}, {200, 400, 0, 200}})
	f.Edges = []resources.PFDEdge{{PolyA: 1, SideA: 2, PolyB: 2, SideB: 4}}
	m := NewNavMesh(f)
	p1 := m.Poly(1)
	if !m.Contains(p1, 100, 100, 15, false) {
		t.Fatal("centre with clearance rejected")
	}
	if m.Contains(p1, 100, 10, 15, false) {
		t.Fatal("wall side within radius accepted")
	}
	if !m.Contains(p1, 195, 100, 15, false) {
		t.Fatal("portal side within radius must pass into a roomy neighbour")
	}
	if m.Contains(p1, 195, 10, 30, false) {
		t.Fatal("neighbour's wall within radius must fail the walk")
	}
	if !m.Contains(p1, 195, 100, 0, false) || !m.Contains(p1, 200, 100, 0, false) {
		t.Fatal("radius 0 skips clearance; edge points are inside")
	}
	m.SetBlocked(2, true)
	if m.Contains(p1, 195, 100, 15, false) {
		t.Fatal("blocked neighbour must act as a wall")
	}
}

func TestWallPassThroughFootprint(t *testing.T) {
	// One square polygon 0..400 with all sides walls.
	m := &NavMesh{
		Points: [][3]int32{{0, 0, 0}, {400, 0, 0}, {400, 400, 0}, {0, 400, 0}},
		Polys: []NavPoly{{ID: 1, BBox: [6]int32{0, 0, 0, 400, 400, 0}, ModelRef: 7,
			Verts: []int32{0, 1, 2, 3}, Neighbors: []int32{-1, -1, -1, -1}}},
	}
	if m.Contains(&m.Polys[0], 200, 5, 10, false) {
		t.Fatal("no footprints: wall within radius must block")
	}
	if FindModel(m.Footprints, 0) != nil || FindModel(m.Footprints, 7) != nil {
		t.Fatal("FindModel on empty")
	}
	m.Footprints = []ModelRec{{IDA: 1, IDB: 7, BBox: [6]float32{0, 0, 0, 400, 400, 0}}}
	if m.Contains(&m.Polys[0], 200, 5, 10, false) {
		t.Fatal("the record is found by the mesh id (polygon +0x6C = nav object, 0x670980), not the file's model ref")
	}
	m.Ref = 7
	if FindModel(m.Footprints, 7) == nil {
		t.Fatal("match on id B")
	}
	// Near the south wall only (y = 0 edge lies on the footprint): passes.
	if !m.Contains(&m.Polys[0], 200, 5, 10, false) {
		t.Fatal("wall on footprint must pass")
	}
	m.Footprints[0].BBox[1] = 1 // footprint no longer matches the edge
	if m.Contains(&m.Polys[0], 200, 5, 10, false) {
		t.Fatal("off-footprint wall must block")
	}
}
