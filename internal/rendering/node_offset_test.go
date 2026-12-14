package rendering

import (
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/resources"
)

func TestShiftedNodeAddRemove(t *testing.T) {
	src := &Scene{}
	sec := &Sector{Name: "scene_sector_1", Min: [3]float32{0, 0, 0}, Max: [3]float32{10, 10, 5},
		Planes: []RenderPlane{{Model: mgl32.Ident4(), HasBounds: true, Max: [3]float32{1, 1, 1}, Prop: 3}},
		Lights: []SectorLight{{PointLight: PointLight{Position: [3]float32{1, 2, 3}}}}}
	src.Sectors = []*Sector{sec}
	src.Terrain = &Terrain{Batches: []TerrainBatch{{SectorName: "scene_sector_1", Mesh: 7, Max: [3]float32{10, 10, 0}},
		{Mesh: 8}}} // no sector (.gri sector 0)
	src.AntiPortals = []resources.AntiPortal{{Center: [3]float32{5, 5, 0}}}
	part := ShiftedNode(src, 100, 200)
	c := part.Sectors[0]
	if c == sec || c.Min != [3]float32{100, 200, 0} || c.Max != [3]float32{110, 210, 5} {
		t.Fatalf("sector box %v %v", c.Min, c.Max)
	}
	if p := c.Planes[0]; p.Model[12] != 100 || p.Model[13] != 200 || p.Max != [3]float32{101, 201, 1} || p.Prop != 0 {
		t.Fatalf("plane %v %v %d", p.Model, p.Max, p.Prop)
	}
	if c.Lights[0].Position != [3]float32{101, 202, 3} || sec.Lights[0].Position != [3]float32{1, 2, 3} {
		t.Fatal("light not moved on the copy only")
	}
	if b := part.Batches[0]; b.Offset != [2]float32{100, 200} || b.Sector != c || b.Max != [3]float32{110, 210, 0} {
		t.Fatalf("batch %+v", b)
	}
	if part.AntiPortals[0].Center != [3]float32{105, 205, 0} {
		t.Fatal("anti-portal not moved")
	}

	dst := &Scene{Sectors: []*Sector{{Name: "scene_sector_1"}}, Terrain: &Terrain{Batches: []TerrainBatch{{SectorName: "scene_sector_1", Mesh: 1}}}}
	own := dst.Sectors[0]
	dst.AddNode(part)
	if len(dst.Sectors) != 2 || len(dst.Terrain.Batches) != 3 || len(dst.AntiPortals) != 1 {
		t.Fatal("part not added")
	}
	if dst.SectorByName("scene_sector_1") != own {
		t.Fatal("name lookup not the scene's own sector")
	}
	dst.RemoveNode(part)
	if len(dst.Sectors) != 1 || dst.Sectors[0] != own || len(dst.Terrain.Batches) != 1 || dst.Terrain.Batches[0].Mesh != 1 || len(dst.AntiPortals) != 0 {
		t.Fatal("part not removed")
	}
}
