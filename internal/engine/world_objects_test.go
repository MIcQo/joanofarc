package engine

import (
	"encoding/binary"
	"math"
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
	"joanofarc/internal/world/particles"
)

// testSMO is a one-triangle rigid model.
func testSMO() *resources.SMO {
	return &resources.SMO{Objects: []resources.SMOObject{{
		TextureIndex: -1, Triangles: []uint16{0, 1, 2},
		Vertices: []resources.SMOVertex{{Position: [3]float32{0, 0, 0}}, {Position: [3]float32{1, 0, 0}}, {Position: [3]float32{0, 1, 40}}},
	}}}
}

// worldObjectsFixture builds a preview with one tower structure matched to a
// baked prop at stage-local (500, 600) on a stage at origin (1000, 2000).
func worldObjectsFixture(t *testing.T) (*worldObjects, *structure.Set, *structure.Structure) {
	t.Helper()
	dev := platform.NewNullRenderDevice()
	sc := rendering.NewScene(dev)
	prop := resources.StageProp{ObjectName: "tower1", X: 500, Y: 600, Z: 10, Scale: 1}
	sc.Sectors = []*rendering.Sector{{Planes: []rendering.RenderPlane{
		{Name: "tower1", HasBounds: true, Min: [3]float32{400, 500, 0}, Max: [3]float32{600, 700, 20}},
		{Name: "tree", HasBounds: true, Min: [3]float32{0, 0, 0}, Max: [3]float32{2, 2, 2}},
	}}}
	pv := &stagePreview{stage: &rendering.StaticStage{Scene: sc, Stage: &resources.Stage{Props: []resources.StageProp{prop}}}}
	st := &world.Stage{Origin: [2]float32{1000, 2000}}
	ps := &playSession{pv: pv, mp: &missionPreview{stage: st, ents: entities.NewWorldEntities()}}
	set := structure.NewSet()
	p := &structure.Proto{Class: structure.ClassWall, Struction: structure.StructTower, HP: 1000, Model: "base.smo", Dir: "item/x",
		Levels: []resources.ObjectLevel{{Margin: 0, Kind: 1, Model: "tower.smo"}}}
	s := structure.New(9, p, [3]float32{1500, 2600, 10}, 0, 0)
	s.Name = "tower1"
	set.Add(s)
	ps.cb = &combatSim{ps: ps, structs: set}
	pv.play = ps
	wo := &worldObjects{pv: pv, models: map[string]*weaponModel{}, fires: map[int][]*particles.System{}}
	for _, n := range []string{"base.smo", "tower.smo"} {
		wo.models["item/x|"+n] = &weaponModel{rigid: rendering.UploadRigidModel(dev, sc, testSMO(), nil)}
	}
	pv.objs = wo
	return wo, set, s
}

func TestStructurePlanesModelSwapAndFade(t *testing.T) {
	wo, set, s := worldObjectsFixture(t)
	out := wo.planes(nil)
	if len(out) != 1 || out[0].Model[12] != 500 || out[0].Model[13] != 600 {
		t.Fatalf("level 1 tower: %+v", out)
	}
	if pl := wo.pv.stage.Scene.Sectors[0].Planes; len(pl) != 1 || pl[0].Name != "tree" {
		t.Fatalf("baked prop not removed: %+v", pl)
	}
	// Destroy at clock 1000: base model opaque plus the old model as a ghost
	// fading at -0.3 (3333 ms).
	set.Clock = 1000
	set.Post(s, structure.Event{Kind: structure.EvSiege, Sub: 2, ProjDamage: 5000})
	set.Tick(2000)
	out = wo.planes(nil)
	if len(out) != 2 || out[0].Transparent || !out[1].Transparent {
		t.Fatalf("after destruction: %d planes", len(out))
	}
	if a := out[1].Diffuse[3]; math.Abs(float64(a-float32(255-76)/255)) > 1e-5 {
		t.Fatalf("ghost alpha %v", a)
	}
	set.Tick(1000 + 3334)
	if out = wo.planes(nil); len(out) != 1 {
		t.Fatalf("ghost past its fade: %d planes", len(out))
	}
}

// TestStructureFadeFrameLength: the drawn alpha at the same clock is the same
// whether the set was ticked in 2 ms or 33 ms frames.
func TestStructureFadeFrameLength(t *testing.T) {
	alphas := func(dt uint32) []float32 {
		wo, set, s := worldObjectsFixture(t)
		set.Clock = 1000
		set.Post(s, structure.Event{Kind: structure.EvSiege, Sub: 2, ProjDamage: 5000})
		var got []float32
		for c := uint32(1000); c <= 1000+66*60; {
			c += dt
			set.Tick(c)
			if (c-1000)%66 == 0 {
				out := wo.planes(nil)
				a := float32(-1)
				if len(out) == 2 {
					a = out[1].Diffuse[3]
				}
				got = append(got, a)
			}
		}
		return got
	}
	a, b := alphas(2), alphas(33)
	if len(a) != len(b) || len(a) == 0 {
		t.Fatalf("samples %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("sample %d: %v vs %v", i, a[i], b[i])
		}
	}
}

func TestGroundItemPlanes(t *testing.T) {
	wo, _, _ := worldObjectsFixture(t)
	ents := wo.pv.play.mp.ents
	put := func(id uint16, p [3]float32) int32 {
		rec := ents.Items.Add(entities.Item{})
		it, _ := ents.Items.Get(rec)
		binary.LittleEndian.PutUint16(it.Raw[0x0A:], id)
		for k, v := range p {
			binary.LittleEndian.PutUint32(it.Raw[itemOffPos+4*k:], math.Float32bits(v))
		}
		it.Tail = new(uint16)
		return rec
	}
	put(1, [3]float32{1100, 2100, 5}) // present at mission start: baked by the stage
	wo.items = &resources.ItemCatalogue{Items: []resources.ItemDef{{Raw: map[string]string{"model": "potion.smo"}}}}
	wo.models["item|potion.smo"] = wo.models["item/x|base.smo"]
	// Prime the initial set (no catalogue load without a VFS).
	wo.itemsLoaded = false
	items := wo.items
	n0 := len(wo.planes(nil))
	wo.items = items
	if n := len(wo.planes(nil)); n != n0 {
		t.Fatalf("initial floor item drawn: %d planes, want %d", n, n0)
	}
	put(1, [3]float32{1200, 2300, 7})
	out := wo.planes(nil)
	if len(out) != n0+1 {
		t.Fatalf("dropped item not drawn: %d planes", len(out))
	}
	last := out[len(out)-1]
	if last.Model[12] != 200 || last.Model[13] != 300 || last.Model[14] != 7 {
		t.Fatalf("item at %v,%v,%v, want stage-local 200,300,7", last.Model[12], last.Model[13], last.Model[14])
	}
}
