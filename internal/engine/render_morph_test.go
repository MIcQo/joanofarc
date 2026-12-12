package engine

import (
	"os"
	"testing"

	"joanofarc/internal/format/mesh"
)

// TestDecorMorphGrass: the shipped Grass01_B decoration morphs: its .MA
// weight curves move the morph vertices over time, looping at 8 s.
func TestDecorMorphGrass(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	dir := root + "/item/Object/Models_Items/Vegetation/Grass/"
	mb, err := os.ReadFile(dir + "Grass01_B.MDA")
	if err != nil {
		t.Skip(err)
	}
	mda, err := mesh.ParseMDA(mb)
	if err != nil {
		t.Fatal(err)
	}
	ab, err := os.ReadFile(dir + "anim/Grass01_B.MA")
	if err != nil {
		t.Fatal(err)
	}
	ma, err := mesh.ParseMA(ab, mda)
	if err != nil {
		t.Fatal(err)
	}
	m, vmap := decorObjectMorph(mda, 0, int(mda.Objects[0].NumVerts))
	m.MA = decorMorphAnim(mda, ma)
	if len(vmap) != 4 || vmap[1] != 2 {
		t.Fatalf("vmap %v", vmap)
	}
	if !m.Step(1) {
		t.Fatal("no write-out at t 1")
	}
	a := m.Cur[0]
	if !m.Step(2000) {
		t.Fatal("no write-out at t 2000")
	}
	if b := m.Cur[0]; a == b {
		t.Fatalf("vertex 0 did not move: %v", a)
	}
	m.Step(8001) // loops: back near t 1
	if c := m.Cur[0]; (c[1]-a[1])*(c[1]-a[1]) > 0.5 {
		t.Fatalf("loop: %v vs %v", c, a)
	}
}
