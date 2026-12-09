package world

import (
	"testing"

	"joanofarc/internal/resources"
)

func flatGRI(w int, tex string) *resources.GRI {
	g := &resources.GRI{W: w, H: w, Textures: [][2]string{{tex, "none"}}}
	n := (w + 1) * (w + 1)
	for i := range g.Planes {
		g.Planes[i] = make([]byte, n)
	}
	for x := 0; x < w; x++ {
		for y := 0; y < w; y++ {
			g.Planes[0][g.Index(x, y)] = 1 // cell present, base texture 0
			g.Planes[7][g.Index(x, y)] = 10
		}
	}
	return g
}

func TestGrassField(t *testing.T) {
	defs := []resources.GrassDef{{Code: "DRYGRASS_L01", Models: []resources.GrassModel{{Path: "grass01_M", Count: 120, Percent: 100}, {Path: "flowers", Count: 20, Percent: 0}}}}
	f := NewGrassField(flatGRI(32, "drygrass_L01"), defs, 7)
	if f.Textures() != 1 {
		t.Fatal("texture match is case-insensitive")
	}
	a := f.Sector(0, 0)
	if len(a) != 120 {
		t.Fatalf("%d instances, want 120 (percent 0 lines place nothing)", len(a))
	}
	for _, in := range a {
		if in.Pos[0] < 0 || in.Pos[0] >= 1024 || in.Pos[1] < 0 || in.Pos[1] >= 1024 || in.Model != "grass01_M" {
			t.Fatalf("instance %+v outside sector 0", in)
		}
	}
	// Rebuilding a dropped sector gives the same instances, regardless of order.
	g := NewGrassField(flatGRI(32, "drygrass_L01"), defs, 7)
	g.Sector(1, 1)
	b := g.Sector(0, 0)
	for i := range a {
		if a[i] != b[i] {
			t.Fatal("sector generation depends on visit order")
		}
	}
	vis := f.Update(512, 512, nil)
	if len(vis) == 0 || f.Cached() != 4 {
		t.Fatalf("update: %d visible, %d sectors", len(vis), f.Cached())
	}
	for _, in := range vis {
		if in.Alpha <= 0 || in.Alpha > 1 {
			t.Fatalf("alpha %v", in.Alpha)
		}
	}
	// Far away (off the 2048 map): everything is dropped.
	if vis = f.Update(100000, 100000, nil); len(vis) != 0 || f.Cached() != 0 {
		t.Fatalf("far update kept %d sectors", f.Cached())
	}
}
