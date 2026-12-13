package world

import "testing"

// 0x6736E0 on a row of three 100-wide squares (strip, nav_i55_test.go).
func TestWalkI67(t *testing.T) {
	m := strip(3)
	p1 := m.Poly(1)
	// Leaves poly 1 through its right side into poly 2 at x = 100.
	r, next, cx, cy := m.Walk(p1, 10, 50, 250, 50)
	if r != WalkExit || next != 2 || cx != 100 || cy != 50 {
		t.Fatalf("exit: %d %d (%d,%d)", r, next, cx, cy)
	}
	// B inside the polygon.
	if r, next, _, _ = m.Walk(p1, 10, 50, 90, 60); r != WalkInside || next != 0 {
		t.Fatalf("inside: %d %d", r, next)
	}
	// Segment entirely past the polygon: a miss, not "blocked".
	if r, _, _, _ = m.Walk(p1, 150, 50, 250, 50); r != WalkMiss {
		t.Fatalf("miss: %d", r)
	}
	// Leaving through the top wall: exit with no neighbour.
	r, next, cx, cy = m.Walk(p1, 50, 50, 50, 300)
	if r != WalkExit || next != 0 || cx != 50 || cy != 100 {
		t.Fatalf("wall: %d %d (%d,%d)", r, next, cx, cy)
	}
}
