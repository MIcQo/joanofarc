package world

import (
	"math"
	"os"
	"testing"

	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

// gridNav is a cols x rows grid of 100-unit squares starting at the local
// origin, linked side to side, flag 1 (height 0), registered as the mesh of
// a stage whose node box is the grid placed at world (ox, oy).
func gridNav(cols, rows int, ox, oy float32) *NavMesh {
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
	m := NewNavMesh(pfd)
	w, l := float32(cols*100), float32(rows*100)
	m.RegisterFootprint(ModelRec{IDA: 1, IDB: 1, OffI: [2]int32{int32(ox), int32(oy)}, OffF: [2]float32{ox, oy},
		BBox: [6]float32{ox, oy, -5000, ox + w, oy + l, 5000}})
	return m
}

func blockedIDs(m *NavMesh) []int32 {
	var out []int32
	for i := range m.Polys {
		if m.Polys[i].State == PolyBlocked {
			out = append(out, m.Polys[i].ID)
		}
	}
	return out
}

func sameIDs(a, b []int32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// 0x47AD40 / 0x6AD270: the record of S1L1 (centre 256, 256; 512 x 512 steps
// of 32.0; HD 0) and of a node turned by 90 degrees.
func TestStageFootprint(t *testing.T) {
	r := StageFootprint(resources.WorldNode{X: 256, Y: 256, Width: 512, Length: 512}, 3)
	want := ModelRec{IDA: 3, IDB: 3, BBox: [6]float32{0, 0, -5000, 16384, 16384, 5000}}
	if r != want {
		t.Fatalf("record %+v", r)
	}
	r = StageFootprint(resources.WorldNode{X: 100, Y: 440, Width: 100, Length: 200, HD: 90}, 1)
	// Turned by 90 degrees the half extents swap: x +- 3200, y +- 1600.
	for i, w := range []float32{0, 12480, -5000, 6400, 15680, 5000} {
		if math.Abs(float64(r.BBox[i]-w)) > 0.01 {
			t.Fatalf("rotated bbox %v", r.BBox)
		}
	}
	if r.OffI != [2]int32{int32(r.BBox[0]), int32(r.BBox[1])} || r.OffF != [2]float32{float32(r.OffI[0]), float32(r.OffI[1])} {
		t.Fatalf("origin %v %v", r.OffI, r.OffF)
	}
}

// 0x6718C0: with the stage's record a wall side on the stage rectangle is
// let through, an inner wall side is not.
func TestWallPassesOnStageRectangle(t *testing.T) {
	m := gridNav(3, 1, 3200, 6400)
	p := m.Poly(1)
	if !m.Contains(p, 50, 5, 10, false) || !m.Contains(p, 5, 50, 10, false) {
		t.Fatal("sides on the stage rectangle must pass")
	}
	m.SetBlocked(2, true) // the shared side becomes a wall inside the stage
	if m.Contains(p, 95, 50, 10, false) {
		t.Fatal("an inner wall within the radius must block")
	}
	if _, _, ok := m.BlockingSide(50, 50, 50, -20, 0); ok {
		t.Fatal("the stage edge is not a blocking side")
	}
	m.Footprints, m.Ref = nil, 0
	if m.Contains(p, 50, 5, 10, false) {
		t.Fatal("no record: every wall blocks")
	}
}

// 0x6AFB10 / 0x6AF710 write 0 when they open a polygon, also one the loader
// marked narrow.
func TestSetBlockedOpensToZero(t *testing.T) {
	m := gridNav(3, 1, 0, 0)
	if m.Poly(2).State != PolyNarrow {
		t.Fatalf("fixture: state %d", m.Poly(2).State)
	}
	m.SetBlocked(2, true)
	if m.Poly(1).Room == m.Poly(3).Room {
		t.Fatal("rooms not split")
	}
	m.SetBlocked(2, false)
	if m.Poly(2).State != PolyOpen || m.Poly(1).Room != m.Poly(3).Room {
		t.Fatalf("state %d", m.Poly(2).State)
	}
}

// 0x6AB4E0: any vertex / every vertex, world-aligned and oriented boxes, the
// integer origin added to the vertices.
func TestBoxPolys(t *testing.T) {
	m := gridNav(4, 3, 1000, 2000)
	// World box x 1150..1250, y 2150..2250: the grid points (200, 200) is the
	// only vertex inside; the four cells around it have it.
	any := NavBox{Min: [3]float32{1150, 2150, -10}, Max: [3]float32{1250, 2250, 10}}
	if got := m.boxPolys(any, false); !sameIDs(got, []int32{6, 7, 10, 11}) {
		t.Fatalf("any vertex: %v", got)
	}
	if got := m.boxPolys(any, true); got != nil {
		t.Fatalf("every vertex: %v", got)
	}
	// Every vertex of cells 6 and 7 (x 100..300, y 100..200, inclusive).
	all := NavBox{Min: [3]float32{1100, 2100, -10}, Max: [3]float32{1300, 2200, 10}}
	if got := m.boxPolys(all, true); !sameIDs(got, []int32{6, 7}) {
		t.Fatalf("every vertex: %v", got)
	}
	// The same box in an item frame at its centre, turned by 90 degrees: the
	// local box is 100 x 200.
	or := NavBox{Min: [3]float32{-50, -100, -10}, Max: [3]float32{50, 100, 10}, Oriented: true,
		Pos: [3]float32{1200, 2150, 0}, Yaw: math.Pi / 2, Scale: 1}
	if got := m.boxPolys(or, true); !sameIDs(got, []int32{6, 7}) {
		t.Fatalf("oriented: %v", got)
	}
	// Half the box at scale 2 is the same box.
	or.Min, or.Max, or.Scale = [3]float32{-25, -50, -5}, [3]float32{25, 50, 5}, 2
	if got := m.boxPolys(or, true); !sameIDs(got, []int32{6, 7}) {
		t.Fatalf("scaled: %v", got)
	}
	// Out of the z range nothing is inside.
	or.Pos[2] = 500
	if got := m.boxPolys(or, false); got != nil {
		t.Fatalf("z: %v", got)
	}
	// A box away from the record's bounding box is not searched.
	if got := m.boxPolys(NavBox{Min: [3]float32{0, 0, -10}, Max: [3]float32{500, 500, 10}}, false); got != nil {
		t.Fatalf("outside the record: %v", got)
	}
}

// 0x6AFB10: a body on a polygon about to be blocked refuses the whole write;
// opening only touches blocked polygons; layer -1 asks for both body sets.
func TestSetBoxState(t *testing.T) {
	m := gridNav(4, 3, 1000, 2000)
	box := NavBox{Min: [3]float32{1100, 2100, -10}, Max: [3]float32{1300, 2200, 10}}
	var asked []int
	on7 := func(p *NavPoly, layer int) bool {
		asked = append(asked, layer)
		return p.ID == 7 && layer == 1
	}
	if ok, ids := m.SetBoxState(box, -1, true, true, on7); ok || ids != nil || blockedIDs(m) != nil {
		t.Fatalf("refused write changed the mesh: %v %v %v", ok, ids, blockedIDs(m))
	}
	if !sameIDs([]int32{int32(asked[0]), int32(asked[1])}, []int32{0, 1}) {
		t.Fatalf("layer -1 asks both: %v", asked)
	}
	if ok, _ := m.SetBoxState(box, 0, true, true, on7); !ok || !sameIDs(blockedIDs(m), []int32{6, 7}) {
		t.Fatalf("layer 0 ignores the other bodies: %v", blockedIDs(m))
	}
	if m.Poly(2).Room == -1 || m.Poly(6).Room != -1 {
		t.Fatal("rooms not rebuilt")
	}
	// Blocking again writes nothing and is not refused by a body.
	if ok, ids := m.SetBoxState(box, -1, true, true, func(*NavPoly, int) bool { return true }); !ok || ids != nil {
		t.Fatalf("second block: %v %v", ok, ids)
	}
	if ok, ids := m.SetBoxState(box, -1, false, true, on7); !ok || !sameIDs(ids, []int32{6, 7}) || blockedIDs(m) != nil {
		t.Fatalf("open: %v %v", ok, ids)
	}
}

// 0x6AF710: the polygon under the point; a body on it refuses the write.
func TestSetPointState(t *testing.T) {
	m := gridNav(4, 3, 1000, 2000)
	if id := m.SetPointState(1250, 2150, 0, -1, true, nil); id != 7 || !sameIDs(blockedIDs(m), []int32{7}) {
		t.Fatalf("point write: %d %v", id, blockedIDs(m))
	}
	if p := m.GroundProbe(1250, 2150, 0); p == nil || p.ID != 7 || m.GlobalPolygon(250, 150, 0) != nil {
		t.Fatal("the probe finds a blocked polygon (0x6AAE70 last argument 1), the body search does not")
	}
	if id := m.SetPointState(1250, 2150, 0, -1, false, nil); id != 7 || blockedIDs(m) != nil {
		t.Fatalf("point open: %d %v", id, blockedIDs(m))
	}
	if id := m.SetPointState(1150, 2150, 0, 1, true, func(p *NavPoly, layer int) bool { return layer == 1 }); id != 0 || m.Poly(6).State == PolyBlocked {
		t.Fatal("occupied polygon written")
	}
	if id := m.SetPointState(50, 50, 0, -1, true, nil); id != 0 {
		t.Fatal("a point outside the record found a polygon")
	}
	if p := m.GroundProbe(1150, 2150, 40); p == nil || p.ID != 6 {
		t.Fatalf("ground probe %v", p)
	}
}

// The stage loader registers the record (0x4F2F80 -> 0x6AD270).
func TestLoadWorldRegistersFootprints(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	w, err := LoadMission(fsys, 1)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for i, st := range w.Stages {
		if st.Nav == nil {
			continue
		}
		n++
		r := st.Nav.record()
		if r == nil || st.Nav.Ref != int32(i+1) {
			t.Fatalf("stage %s: no footprint record", st.Node.Name)
		}
		if r.OffF != st.Origin || r.BBox[3]-r.BBox[0] != st.Size[0] || r.BBox[4]-r.BBox[1] != st.Size[1] {
			t.Fatalf("stage %s: record %+v origin %v size %v", st.Node.Name, *r, st.Origin, st.Size)
		}
		u := st.Units[0]
		if st.Nav.GroundProbe(st.Origin[0]+u.X, st.Origin[1]+u.Y, u.Z) == nil {
			t.Fatalf("stage %s: no ground under the first placed unit", st.Node.Name)
		}
	}
	if n == 0 {
		t.Fatal("no stage mesh")
	}
}

// BatchStates holds the room relabel of the state writers back to the end of
// the batch; the labels then equal those of per-write relabels.
func TestBatchStates(t *testing.T) {
	per, bat := gridNav(5, 1, 0, 0), gridNav(5, 1, 0, 0)
	per.SetBlocked(2, true)
	per.SetBlocked(4, true)
	bat.BatchStates(func() {
		bat.SetBlocked(2, true)
		bat.BatchStates(func() { bat.SetPointState(350, 50, 0, -1, true, nil) }) // nested
		if bat.Poly(2).State != PolyBlocked || bat.Poly(4).State != PolyBlocked {
			t.Fatal("states are written at once")
		}
		if bat.Poly(1).Room != bat.Poly(5).Room || bat.Poly(2).Room == -1 {
			t.Fatal("rooms relabelled inside the batch")
		}
	})
	for i := range per.Polys {
		if per.Polys[i].Room != bat.Polys[i].Room || per.Polys[i].State != bat.Polys[i].State {
			t.Fatalf("polygon %d: room %d / %d", i+1, per.Polys[i].Room, bat.Polys[i].Room)
		}
	}
	if bat.Poly(1).Room == bat.Poly(3).Room || bat.Poly(3).Room == bat.Poly(5).Room || bat.Poly(2).Room != -1 {
		t.Fatal("rooms not split after the batch")
	}
	// A batch without a write relabels nothing.
	bat.Poly(1).Room = 77
	bat.BatchStates(func() {})
	if bat.Poly(1).Room != 77 {
		t.Fatal("empty batch relabelled")
	}
}

// BlockedWithin: the blocked polygons behind sides closer than the radius,
// through open neighbours (0x6718C0 step 4 / 0x671CB0).
func TestBlockedWithin(t *testing.T) {
	m := gridNav(4, 3, 0, 0)
	m.SetBlocked(7, true) // cell x 200..300, y 100..200
	var got []int32
	collect := func(id int32) bool { got = append(got, id); return false }
	if m.BlockedWithin(m.Poly(6), 190, 150, 10, collect) || got != nil {
		t.Fatalf("at the radius (strict): %v", got)
	}
	if m.BlockedWithin(m.Poly(6), 190, 150, 11, collect); !sameIDs(got, []int32{7}) {
		t.Fatalf("inside the radius: %v", got)
	}
	// From the diagonal cell 2 (x 100..200, y 0..100) the blocked cell is
	// reached through the open cells 3 and 6.
	if !m.BlockedWithin(m.Poly(2), 195, 95, 9, func(id int32) bool { return id == 7 }) {
		t.Fatal("through an open neighbour")
	}
	if m.BlockedWithin(m.Poly(2), 150, 50, 30, func(int32) bool { return true }) ||
		m.BlockedWithin(nil, 190, 150, 50, func(int32) bool { return true }) ||
		m.BlockedWithin(m.Poly(6), 190, 150, 0, func(int32) bool { return true }) {
		t.Fatal("far point, no polygon or radius 0 must report nothing")
	}
}
