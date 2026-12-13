package world

import (
	"testing"

	"joanofarc/internal/resources"
)

// strip is a row of n unit squares (100 wide) linked side to side.
func strip(n int) *NavMesh {
	pfd := &resources.PFD{}
	for i := 0; i <= n; i++ {
		pfd.Points = append(pfd.Points, [3]int32{int32(i * 100), 0, 0}, [3]int32{int32(i * 100), 100, 0})
	}
	for i := 0; i < n; i++ {
		a, b := int32(2*i+1), int32(2*i+3) // bottom-left, bottom-right (1-based)
		pfd.Polys = append(pfd.Polys, resources.PFDPoly{
			Flag: 1, BBox: [6]int32{int32(i * 100), 0, 0, int32(i*100 + 100), 100, 0},
			Verts: []int32{a, b, b + 1, a + 1},
		})
		if i > 0 {
			// side 4 (left: a+1 -> a) of i links side 2 (right) of i-1
			pfd.Edges = append(pfd.Edges, resources.PFDEdge{PolyA: int32(i + 1), SideA: 4, PolyB: int32(i), SideB: 2})
		}
	}
	return NewNavMesh(pfd)
}

// 0x675660: one label per connected component of non-blocked polygons; a
// blocked polygon splits the strip and unblocking joins it again.
func TestRoomsFloodFillI55(t *testing.T) {
	m := strip(5)
	for i := range m.Polys {
		if m.Polys[i].Room != m.Polys[0].Room {
			t.Fatalf("one strip, rooms %d / %d", m.Polys[i].Room, m.Polys[0].Room)
		}
	}
	m.SetBlocked(3, true)
	if m.Polys[2].Room != -1 || m.Polys[0].Room != m.Polys[1].Room || m.Polys[3].Room != m.Polys[4].Room ||
		m.Polys[0].Room == m.Polys[4].Room {
		t.Fatalf("split: %d %d %d %d %d", m.Polys[0].Room, m.Polys[1].Room, m.Polys[2].Room, m.Polys[3].Room, m.Polys[4].Room)
	}
	// Ids downward: the highest polygon seeds label 0.
	if m.Polys[4].Room != 0 || m.Polys[0].Room != 1 {
		t.Fatalf("numbering %d %d", m.Polys[4].Room, m.Polys[0].Room)
	}
	m.SetBlocked(3, false)
	if m.Polys[0].Room != m.Polys[4].Room {
		t.Fatal("unblock did not join")
	}
}

// 0x66C710 has no state test: a blocked polygon can be the nearest.
func TestNearestKeepsBlockedI55(t *testing.T) {
	m := strip(3)
	m.SetBlocked(1, true)
	if p := m.NearestPolygon(-30, 50); p == nil || p.ID != 1 {
		t.Fatalf("nearest %v", p)
	}
}

// 0x66C020: the query box is x/y +- 1 truncated; a point 0.5 outside a
// polygon box still reaches it through the box, the radius does not widen
// the box.
func TestFindPolygonBoxI55(t *testing.T) {
	m := strip(2)
	if p := m.FindPolygon(50, 50, 0, 0); p == nil || p.ID != 1 {
		t.Fatalf("inside: %v", p)
	}
	if p := m.FindPolygon(50, 50, 40, 0); p != nil {
		t.Fatal("ground test must still bound z")
	}
	// Far outside: no box overlap, even with a radius.
	if p := m.FindPolygon(-50, 50, 0, 60); p != nil {
		t.Fatal("radius widened the query box")
	}
}

// 0x6747A0: the split compares against the centroid box; both halves are
// never empty and the build terminates for a polygon much larger than the
// rest (its box used to dominate the node box).
func TestNavTreeCentroidSplitI55(t *testing.T) {
	m := strip(6)
	m.Polys[5].BBox = [6]int32{500, 0, 0, 100000, 100, 0}
	tr := buildNavTree(m)
	leaves := 0
	for _, n := range tr.nodes {
		if n.poly >= 0 {
			leaves++
		}
	}
	if leaves != len(m.Polys) {
		t.Fatalf("%d leaves for %d polygons", leaves, len(m.Polys))
	}
}
