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
