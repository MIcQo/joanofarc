package minimap

import "testing"

// A 2000x2000 window at (0, 2000) on a 200-pixel panel: one cell = 10 units.
func testFog() *Fog {
	f := &Fog{}
	f.Reset(View{X0: 0, YTop: 2000, Ex: 2000, Ey: 2000}, 2000, 2000, 200, 200)
	return f
}

func TestFogUnitCircle(t *testing.T) {
	f := testFog()
	f.RevealUnit(1000, 1000, 300)
	if !f.Cell(100, 100) || !f.Cell(129, 100) || !f.Cell(100, 71) {
		t.Fatal("centre and edges of a 300-unit circle must be visible")
	}
	if f.Cell(132, 100) || f.Cell(100, 132) || f.Cell(125, 125) {
		t.Fatal("outside the circle must stay hidden")
	}
	if !f.VisibleWorld(1100, 1100) || f.VisibleWorld(1400, 1000) {
		t.Fatal("world test")
	}
	if f.VisibleWorld(-10, 1000) || f.VisibleWorld(1000, 2100) {
		t.Fatal("outside the window is hidden")
	}
	f.Clear()
	if f.Cell(100, 100) {
		t.Fatal("no explored state: a rebuild starts dark")
	}
}

func TestFogCircleCulledOutsideWindow(t *testing.T) {
	f := testFog()
	f.RevealUnit(-2100, 1000, 2000) // dx + r < 0
	f.RevealUnit(1000, 5000, 2000)  // dy + r < 0
	for _, r := range f.HiddenRuns() {
		if r[1] != 0 || r[2] != FogN-1 {
			t.Fatalf("culled circles revealed cells: run %v", r)
		}
	}
	// A circle partly outside is clipped to the panel.
	f.RevealUnit(0, 2000, 2000)
	if !f.Cell(0, 0) || !f.Cell(199, 0) || !f.Cell(0, 199) {
		t.Fatal("a VISION_R circle at the corner covers the panel edges")
	}
}

func TestFogShapes(t *testing.T) {
	f := testFog()
	f.Reveal(Shape{Kind: 0, P: [8]int{100, 1500, 300, 1900}})
	// cols ftol(10 + .5)=10 .. ftol(30)=30, rows ftol(10 + .5)=10 .. 50.
	if !f.Cell(10, 10) || !f.Cell(30, 50) || f.Cell(31, 20) || f.Cell(9, 20) || f.Cell(20, 51) {
		t.Fatal("rect bounds")
	}
	// 0x719900 does not normalise: swapped x corners give c1 < c0.
	f.Clear()
	f.Reveal(Shape{Kind: 0, P: [8]int{300, 1500, 100, 1900}})
	if f.Cell(20, 20) || len(f.HiddenRuns()) != FogN {
		t.Fatal("reversed rect revealed cells")
	}
	f.Clear()
	f.Reveal(Shape{Kind: 1, P: [8]int{1000, 1000, 100}})
	if !f.Cell(100, 100) || f.Cell(115, 100) {
		t.Fatal("circle")
	}
	f.Clear()
	// 0x719E60 scanline: the rising edge (yi < yj in mask space) bounds the
	// left side with trunc, the other edges the right side with trunc(+0.5).
	// Mask points (50,50) (50,70) (70,70) (70,50): left 50, right 70, rows
	// trunc(50+0.5)..trunc(70).
	f.Reveal(Shape{Kind: 2, P: [8]int{500, 1500, 500, 1300, 700, 1300, 700, 1500}})
	if !f.Cell(50, 50) || !f.Cell(70, 70) || !f.Cell(60, 60) || f.Cell(49, 60) || f.Cell(71, 60) || f.Cell(60, 71) || f.Cell(60, 49) {
		t.Fatal("quad")
	}
	// The same quad wound the other way gives right < left: nothing.
	f.Clear()
	f.Reveal(Shape{Kind: 2, P: [8]int{500, 1500, 700, 1500, 700, 1300, 500, 1300}})
	if n := len(f.HiddenRuns()); n != FogN || f.Cell(60, 60) {
		t.Fatal("reversed quad revealed cells")
	}
}

func TestFogHiddenRuns(t *testing.T) {
	f := testFog()
	f.Reveal(Shape{Kind: 0, P: [8]int{0, 0, 2000, 2000}})
	if n := len(f.HiddenRuns()); n != 0 {
		t.Fatalf("all visible: %d runs", n)
	}
	f.Clear()
	if n := len(f.HiddenRuns()); n != FogN {
		t.Fatalf("all hidden: %d runs", n)
	}
}

func TestPingAnimation(t *testing.T) {
	cases := []struct {
		age  int64
		want []int
	}{{0, []int{1}}, {124, []int{1}}, {125, []int{1, 2}}, {250, []int{1, 2, 3}}, {375, []int{2, 3}},
		{500, []int{3}}, {624, []int{3}}, {625, nil}, {1124, nil}, {1125, []int{1}}, {60000, []int{2, 3}}, {60001, nil}}
	for _, c := range cases {
		got := PingRings(10000+c.age, 10000)
		if len(got) != len(c.want) {
			t.Fatalf("age %d: %v want %v", c.age, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("age %d: %v want %v", c.age, got, c.want)
			}
		}
	}
	if PingPrefix(0, 1) != "N_" || PingPrefix(1, 1) != "F_" || PingPrefix(2, 1) != "E_" {
		t.Fatal("prefix")
	}
	if PingScale(4, 4000, 2000) != 8 || PingScale(2, 2000, 2000) != 1 {
		t.Fatal("scale")
	}
}
