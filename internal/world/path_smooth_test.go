package world

import "testing"

// smoothRoute builds a reached route start -> one portal A..B -> goal in the
// list layout of FindPath (goal first, the header last).
func smoothRoute(start, goal [3]float32, a, b [3]int32) *Route {
	mid := [3]float32{float32(a[0]+b[0]) / 2, float32(a[1]+b[1]) / 2, float32(a[2]+b[2]) / 2}
	r := &Route{Reached: true}
	r.Points = []RoutePoint{
		{Pos: goal},
		{Pos: mid, Portal: true, A: a, B: b},
		{Pos: start},
	}
	r.header = r.Points[2]
	return r
}

// 0x66ECE0 with the goal inside the window: the portal point moves to where
// the straight line start -> goal crosses the portal.
func TestSmoothStraightThroughPortal(t *testing.T) {
	r := smoothRoute([3]float32{0, 0, 0}, [3]float32{200, 0, 0}, [3]int32{100, 150, 0}, [3]int32{100, -50, 0})
	r.Smooth(10, 0, 0)
	if got := r.Points[1].Pos; got != [3]float32{100, 0, 0} {
		t.Fatalf("portal point = %v, want (100, 0, 0)", got)
	}
	if r.Points[0].Pos != [3]float32{200, 0, 0} || r.Points[2].Pos != [3]float32{0, 0, 0} {
		t.Fatalf("ends moved: %+v", r.Points)
	}
}

// A goal right of the window ends the scan with t = 0 (the shrunk left end
// L); width 8 (x 2.5 = 20) with offset 0 then takes f = 0.5 and
// t = 0.5 * 20 / |R - L| = 10 / 180 from L, 10 units inside the shrunk end.
func TestSmoothWidthOffsetFromLeftEnd(t *testing.T) {
	r := smoothRoute([3]float32{0, 0, 0}, [3]float32{200, 300, 0}, [3]int32{100, 150, 0}, [3]int32{100, -50, 0})
	r.Smooth(10, 0, 0)
	if got := r.Points[1].Pos; got != [3]float32{100, 140, 0} {
		t.Fatalf("width 0: portal point = %v, want the shrunk end (100, 140, 0)", got)
	}
	r = smoothRoute([3]float32{0, 0, 0}, [3]float32{200, 300, 0}, [3]int32{100, 150, 0}, [3]int32{100, -50, 0})
	r.Smooth(10, 0, 8)
	if got := r.Points[1].Pos; got != [3]float32{100, 130, 0} {
		t.Fatalf("width 8: portal point = %v, want (100, 130, 0)", got)
	}
	// A positive offset (formation slot to the right) moves the point right:
	// f = clamp(0.5 - 10 / 20) = 0, t = 0.
	r = smoothRoute([3]float32{0, 0, 0}, [3]float32{200, 300, 0}, [3]int32{100, 150, 0}, [3]int32{100, -50, 0})
	r.Smooth(10, 4, 8)
	if got := r.Points[1].Pos; got != [3]float32{100, 140, 0} {
		t.Fatalf("offset 4: portal point = %v, want (100, 140, 0)", got)
	}
}

// The tail of 0x66ECE0 (i = count-1 down to 1) drops node i when it lies
// within 0.5 in x and y of node i-1, or (i = count-1 only) of the goal:
// here the node on the goal goes first, then (100, 0), which sits on its
// predecessor (100.4, -0.4).
func TestSmoothDropsCoincidentNodes(t *testing.T) {
	r := &Route{Reached: true}
	r.Points = []RoutePoint{
		{Pos: [3]float32{300, 0, 0}},
		{Pos: [3]float32{300.2, 0.3, 0}}, // on the goal
		{Pos: [3]float32{100, 0, 0}},
		{Pos: [3]float32{100.4, -0.4, 0}}, // element 1
		{Pos: [3]float32{0, 0, 0}},        // header
	}
	r.header = r.Points[4]
	r.Smooth(0, 0, 0)
	var got [][3]float32
	for _, p := range r.Points {
		got = append(got, p.Pos)
	}
	want := [][3]float32{{300, 0, 0}, {100.4, -0.4, 0}, {0, 0, 0}}
	if len(got) != len(want) {
		t.Fatalf("points = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("points = %v, want %v", got, want)
		}
	}
}

// clampD is 0x590B00: lo when !(lo <= x) (NaN included), else min(x, hi).
func TestClampD(t *testing.T) {
	for _, c := range []struct{ x, lo, hi, want float64 }{
		{-1, 0, 1, 0}, {2, 0, 1, 1}, {0.25, 0, 1, 0.25}, {-0.75, -0.5, 0.5, -0.5},
	} {
		if got := clampD(c.x, c.lo, c.hi); got != c.want {
			t.Errorf("clampD(%v, %v, %v) = %v, want %v", c.x, c.lo, c.hi, got, c.want)
		}
	}
}
