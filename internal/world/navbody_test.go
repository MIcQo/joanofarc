package world

import "testing"

// 0x6AE8E0 relocation from the previous body polygon [C i68 Q3].
func TestRelocateBodyPolygon(t *testing.T) {
	m := strip(5)
	p1 := m.Poly(1)
	// Two rings away: found by the neighbour DFS.
	if p, h := m.Relocate(p1, 0, 250, 50, 0); p == nil || p.ID != 3 || h != 0 {
		t.Fatalf("ring 2: %v %v", p, h)
	}
	// Four rings away: beyond d = 3, the global search stand-in finds it.
	if p, _ := m.Relocate(p1, 0, 450, 50, 0); p == nil || p.ID != 5 {
		t.Fatalf("global: %v", p)
	}
	// Staying inside: ring 0.
	if p, _ := m.Relocate(m.Poly(2), 0, 150, 60, 0); p == nil || p.ID != 2 {
		t.Fatalf("ring 0: %v", p)
	}
	// Blocked polygons never match (0x6718C0 with includeBlocked 0).
	m.SetBlocked(3, true)
	if p, _ := m.Relocate(p1, 0, 250, 50, 0); p != nil {
		t.Fatalf("blocked: %v", p)
	}
	// Off the mesh: polygon 0.
	if p, h := m.Relocate(p1, 0, -50, 50, 0); p != nil || h != 0 {
		t.Fatalf("off mesh: %v %v", p, h)
	}
	if p, _ := m.Relocate(nil, 0, 150, 50, 0); p == nil || p.ID != 2 {
		t.Fatalf("from none: %v", p)
	}
}
