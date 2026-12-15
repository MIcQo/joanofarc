package minimap

import "testing"

func TestPlaceRotations(t *testing.T) {
	const W = 1024
	// Hero at (5000,5000), window 1000 x 1000 world units.
	v := NewView(5000, 5000, 1000, 1000)
	if v.X0 != 4500 || v.YTop != 5500 {
		t.Fatalf("%+v", v)
	}
	// The hero is at the panel centre.
	sx, sy := v.Place(5000, 5000, W, 0)
	if sx != W-211+99.5 || sy != 10+99.5 {
		t.Fatalf("centre %v,%v", sx, sy)
	}
	// A point 250 east, 250 north: lx = 199*750/1000, ly = 199*250/1000.
	lx, ly := float32(199*750)/1000, float32(199*250)/1000
	cases := []struct {
		rot    int
		wx, wy float32
	}{
		{0, W - 211 + lx, 10 + ly},
		{1, W - 211 + ly, 10 + 200 - lx},
		{2, W - 11 - lx, 210 - ly},
		{3, W - 211 + 199.5 - ly, 10 + lx},
		{4, W - 211 + lx, 10 + ly},
	}
	for _, c := range cases {
		x, y := v.Place(5250, 5250, W, c.rot)
		if x != c.wx || y != c.wy {
			t.Errorf("rot %d = %v,%v want %v,%v", c.rot, x, y, c.wx, c.wy)
		}
	}
}

func TestRoundingAndClip(t *testing.T) {
	v := NewView(100.5, 100.5, 11, 11) // x0 = round(95) = 95, yTop = round(106) = 106
	if v.X0 != 95 || v.YTop != 106 {
		t.Fatalf("%+v", v)
	}
	if round(-2.5) != -3 || round(2.5) != 3 {
		t.Fatal("round half away from zero")
	}
	if !Inside(W0-100, 100, 5, W0) || Inside(W0-11, 100, 5, W0) || Inside(W0-100, 12, 5, W0) {
		t.Fatal("Inside")
	}
	if Radius(0, 20, 20) != 7 || Radius(1, 6, 8) != 5 {
		t.Fatal("Radius")
	}
}

const W0 = 1024

func TestPulse(t *testing.T) {
	p := 0
	if a := PulseAlpha(&p, 250); p != 128 || a != 128 {
		t.Fatalf("%d %d", p, a)
	}
	if a := PulseAlpha(&p, 250); p != 256 || a != 255 {
		t.Fatalf("%d %d", p, a)
	}
	if a := PulseAlpha(&p, 250); p != 384 || a != uint8(256-128) {
		t.Fatalf("%d %d", p, a)
	}
	PulseAlpha(&p, 750)
	if p != (384+384)%512 {
		t.Fatalf("wraps mod 512: %d", p)
	}
}

// The ping centre turns with the rotation (0x71A3B0 jump table 0x71A9E4):
// r2 is the original's (-x, -y) quirk, off the panel.
func TestPingCentreRotation(t *testing.T) {
	v := View{X0: 1000, YTop: 2000, Ex: 400, Ey: 400}
	// (1100, 1900): x = 100*0.5 = 50, y = 100*0.5 = 50; (1150, 1960): 75, 20.
	for _, c := range []struct {
		rot    int
		wx, wy int32
	}{{0, 75, 20}, {1, 20, 125}, {2, -75, -20}, {3, 180, 75}} {
		if x, y := PingCentre(v, 1150, 1960, c.rot); x != c.wx || y != c.wy {
			t.Errorf("rot %d: (%d,%d), want (%d,%d)", c.rot, x, y, c.wx, c.wy)
		}
	}
	if x0, y0, x1, y1, ok := PingSprite(75, 20, 16, 16, 1); !ok || x0 != 67 || y0 != 12 || x1 != 83 || y1 != 28 {
		t.Errorf("sprite %d %d %d %d %v", x0, y0, x1, y1, ok)
	}
	if _, _, _, _, ok := PingSprite(-75, -20, 16, 16, 1); ok {
		t.Error("the r2 quirk centre is off the panel")
	}
}

// TestNeighbourBlitTable pins blocks of 0x7141A0 where the generic shifted
// window was wrong: right/down offsets use the neighbour's sprite size and
// left/up offsets hard-code 200 (W-11+u, u+210).
func TestNeighbourBlitTable(t *testing.T) {
	const L = 1024 - 211
	w := Window{U4: 150, U5: 160, U6: 349, U7: 359} // leaves a 256x256 tile right and down
	dr := Neighbour{1, 1}
	// Down-right r3 (l.737-739): x = W-211, y = 10 + nb width - u4.
	if x, y, sx0, sy0, sx1, sy1 := w.NeighbourBlit(dr, 3, L, 300, 280); x != L || y != 10+300-150 || sx0 != 0 || sy0 != 0 || sx1 != 349-300 || sy1 != 359-280 {
		t.Fatalf("down-right r3: (%d,%d) src %d,%d-%d,%d", x, y, sx0, sy0, sx1, sy1)
	}
	// Down-right r0 and r1 use the neighbour's size too.
	if x, y, _, _, _, _ := w.NeighbourBlit(dr, 0, L, 300, 280); x != L+300-150 || y != 10+280-160 {
		t.Fatalf("down-right r0: (%d,%d)", x, y)
	}
	if x, y, _, _, _, _ := w.NeighbourBlit(dr, 1, L, 300, 280); x != L+280-160 || y != 10 {
		t.Fatalf("down-right r1: (%d,%d)", x, y)
	}
	// Up-right r2/r3 (l.619-626) are anchored to the 200-px panel edge.
	up := Window{U4: 150, U5: -40, U6: 349, U7: 159}
	if x, y, _, sy0, _, _ := up.NeighbourBlit(Neighbour{1, -1}, 3, L, 300, 280); x != L+200-40 || y != 210-150 || sy0 != 280-40 {
		t.Fatalf("up-right r3: (%d,%d) sy0 %d", x, y, sy0)
	}
	if x, y, _, _, _, _ := up.NeighbourBlit(Neighbour{1, -1}, 2, L, 300, 280); x != L || y != 210-40 {
		t.Fatalf("up-right r2: (%d,%d)", x, y)
	}
	// The right/down gates read the last sprite looked up, not the hero tile.
	if !w.NeighbourGate(Neighbour{1, 0}, 256, 256) || w.NeighbourGate(Neighbour{1, 0}, 400, 256) {
		t.Fatal("right gate by last sprite width")
	}
}

func TestViewWindowHolds(t *testing.T) {
	v := View{X0: 100, YTop: 500, Ex: 400, Ey: 400}
	if lx, ly := v.Local(150.4, 449.6); lx != 50 || ly != 50 {
		t.Fatalf("local %v %v", lx, ly)
	}
	cases := []struct {
		x, y float32
		want bool
	}{
		{100, 500, true}, {500, 100, true}, {99, 300, false}, {501, 300, false}, {300, 501, false}, {300, 99, false},
	}
	for _, c := range cases {
		if got := v.WindowHolds(c.x, c.y, 400, 400); got != c.want {
			t.Errorf("(%v, %v): %v, want %v", c.x, c.y, got, c.want)
		}
	}
}
