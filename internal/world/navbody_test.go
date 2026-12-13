package world

import (
	"testing"

	"joanofarc/internal/resources"
)

// 0x6AE8E0 relocation from the previous body polygon [C i69 Q1].
func TestRelocateBodyPolygon(t *testing.T) {
	m := strip(5)
	p1 := m.Poly(1)
	// Two rings away: found by the neighbour DFS.
	if p, h := m.Relocate(p1, 250, 50, 0); p == nil || p.ID != 3 || h != 0 {
		t.Fatalf("ring 2: %v %v", p, h)
	}
	// Four rings away: beyond d = 3 the same-record global result is
	// dropped, so the body is off-mesh for this relocation.
	if p, h := m.Relocate(p1, 450, 50, 0); p != nil || h != 0 {
		t.Fatalf("beyond ring 3: %v %v", p, h)
	}
	// Staying inside: ring 0.
	if p, _ := m.Relocate(m.Poly(2), 150, 60, 0); p == nil || p.ID != 2 {
		t.Fatalf("ring 0: %v", p)
	}
	// A ring hit is accepted whatever its height (slope clause always passes).
	if p, _ := m.Relocate(p1, 150, 50, -1000); p == nil || p.ID != 2 {
		t.Fatalf("ring hit above z: %v", p)
	}
	// Blocked polygons never match (0x6718C0 with includeBlocked 0).
	m.SetBlocked(3, true)
	if p, _ := m.Relocate(p1, 250, 50, 0); p != nil {
		t.Fatalf("blocked: %v", p)
	}
	// Off the mesh: polygon 0.
	if p, h := m.Relocate(p1, -50, 50, 0); p != nil || h != 0 {
		t.Fatalf("off mesh: %v %v", p, h)
	}
	// No previous polygon: the global search, whatever the distance.
	if p, _ := m.Relocate(nil, 450, 50, 0); p == nil || p.ID != 5 {
		t.Fatalf("from none: %v", p)
	}
}

// stack builds one 100x100 square per height, all over the same xy area, in
// the given order (ids 1..n), unlinked.
func stack(z ...int32) *NavMesh {
	pfd := &resources.PFD{}
	for i, h := range z {
		b := int32(4*i + 1)
		pfd.Points = append(pfd.Points, [3]int32{0, 0, h}, [3]int32{100, 0, h}, [3]int32{100, 100, h}, [3]int32{0, 100, h})
		pfd.Polys = append(pfd.Polys, resources.PFDPoly{
			Flag: 1, BBox: [6]int32{0, 0, h, 100, 100, h},
			Verts: []int32{b, b + 1, b + 2, b + 3},
		})
	}
	return NewNavMesh(pfd)
}

// 0x6AAE70: highest floor at or below z, else the lowest above; the floor
// above wins only when less than 4.0 above z and closer [C i69 Q1].
func TestGlobalPolygon(t *testing.T) {
	m := stack(0, 100, 200)
	id := func(z float32) int32 {
		p := m.GlobalPolygon(50, 50, z)
		if p == nil {
			return 0
		}
		return p.ID
	}
	cases := []struct {
		z    float32
		want int32
	}{
		{150, 2},  // below 100 kept, above 200 too far
		{98, 2},   // above 100 within 4 and closer than 0
		{96.5, 2}, // 3.5 above: within 4, closer than 96.5 below
		{96, 1},   // exactly 4.0 above: not < 4
		{-500, 1}, // only floors above: the lowest
		{1000, 3}, // highest below, no z window
		{100, 2},  // h == z counts as below
		{1.5, 1},  // above 100 is not within 4
		{199, 3},  // 1 above, closer than 100
		{-3, 1},   // only above
	}
	for _, c := range cases {
		if got := id(c.z); got != c.want {
			t.Errorf("z %v: polygon %d, want %d", c.z, got, c.want)
		}
	}
	if m.GlobalPolygon(150, 50, 0) != nil {
		t.Fatal("outside every polygon")
	}
	// A blocked polygon is never a candidate.
	m.SetBlocked(2, true)
	if got := id(150); got != 1 {
		t.Fatalf("blocked: %d", got)
	}
}

// Ties keep the first visited (from the last spatial candidate down).
func TestGlobalPolygonTie(t *testing.T) {
	m := stack(10, 10)
	cand := m.spatialIndex().candidates([3]int32{49, 49, -1 << 31}, [3]int32{51, 51, 1<<31 - 1})
	first := m.Polys[cand[len(cand)-1]].ID
	if p := m.GlobalPolygon(50, 50, 20); p == nil || p.ID != first {
		t.Fatalf("tie: %v, want %d", p, first)
	}
}
