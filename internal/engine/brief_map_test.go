package engine

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/entities"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/ui"
)

// The fit of 0x72D6F0 is clamped to [250, 1000]; a mid-size map lands in
// between with the picked corner on screen.
func TestMapCameraFitClamp(t *testing.T) {
	if p := mapCameraFit([4]float32{0, 0, 10, 10}, 0); p.Distance != mapMinDist {
		t.Fatalf("small map distance %v", p.Distance)
	}
	if p := mapCameraFit([4]float32{0, 0, 1500, 1500}, 2); p.Distance != mapMaxDist {
		t.Fatalf("large map distance %v", p.Distance)
	}
	b := [4]float32{0, 0, 400, 200}
	for rot := 0; rot < 4; rot++ {
		p := mapCameraFit(b, rot)
		if p.Distance <= mapMinDist || p.Distance >= mapMaxDist {
			t.Fatalf("rot %d distance %v", rot, p.Distance)
		}
		if p.PivotX != 200 || p.PivotY != 100 || math.Abs(float64(p.HDirDeg-(90-90*float32(rot)))) > 1e-3 ||
			math.Abs(float64(p.VDirDeg-40)) > 1e-3 {
			t.Fatalf("rot %d pose %+v", rot, p)
		}
		cam := rendering.Camera{Pose: p, FOVDeg: rendering.DefaultFOVDeg, Aspect: 1024.0 / 768, Near: 1, Far: 8193}
		corner := [4][2]float32{{0, 0}, {0, 200}, {400, 200}, {400, 0}}[rot]
		sx, sy := mapProject(cam, corner[0], corner[1], 0)
		if sx < 0 || sx >= 1024 || sy < 0 || sy >= 768 {
			t.Fatalf("rot %d corner at %d,%d", rot, sx, sy)
		}
	}
	if p := mapCameraFit(b, 5); p.Distance != mapStartDist {
		t.Fatalf("rot 5 distance %v", p.Distance)
	}
}

// bmApply: the ambient light sums into the ambient term, the point lights go
// through BMPointLight (Range = Radius, ATT copied, colour / 255), the
// actor rectangles make the bounds.
func TestMapLightWiring(t *testing.T) {
	s := &resources.BMScene{
		Lights: []resources.BMLight{
			{Type: resources.BMLightAmbient, Red: 90, Green: 90, Blue: 51},
			{Type: resources.BMLightPoint, Red: 255, Green: 0, Blue: 51, X: 100, Y: 300, Z: 90, Att: [3]float32{1, 0, 0}, Radius: 2000},
		},
		Actors: []resources.BMActor{{X1: 10, Y1: 20, X2: 30, Y2: 40, Scale: 1}, {X1: 0, Y1: 25, X2: 50, Y2: 35, Scale: 1}},
	}
	var m briefMap
	m.bmApply(s, nil)
	if m.lights != 2 || math.Abs(float64(m.ambient[0]-90.0/255)) > 1e-6 || math.Abs(float64(m.ambient[2]-0.2)) > 1e-6 {
		t.Fatalf("ambient %v lights %d", m.ambient, m.lights)
	}
	want := rendering.BMPointLight([3]float32{100, 300, 90}, 255, 0, 51, 1, [3]float32{1, 0, 0}, 2000)
	if len(m.points) != 1 || m.points[0] != want || want.Range != 2000 || want.Color[0] != 1 {
		t.Fatalf("points %+v", m.points)
	}
	if m.bounds != [4]float32{0, 20, 50, 40} {
		t.Fatalf("bounds %v", m.bounds)
	}
	v := m.subView()
	if v.X1 != 0 || v.Y1 != 0 || v.X2 != 1023 || v.Y2 != 767 || len(v.Points) != 1 || v.Light.AmbientColor != m.ambient {
		t.Fatalf("subview %+v", v)
	}
}

// 0x60E810 is single-sided: a downward segment hits a triangle whose normal
// e1 x e2 points up, not the reversed one; 0x730BE0 drops a marker on the
// last actor hit, scaled by 0.012207031.
func TestMapMarkerDrop(t *testing.T) {
	up := [3][3]float32{{-100, -100, 5}, {100, -100, 5}, {0, 100, 5}}
	down := [3][3]float32{up[0], up[2], up[1]}
	a, b := mgl32.Vec3{0, 0, 50}, mgl32.Vec3{0, 0, -50}
	if f, ok := mapSegTri(a, b, up); !ok || math.Abs(float64(f-0.45)) > 1e-6 {
		t.Fatalf("up %v %v", f, ok)
	}
	if _, ok := mapSegTri(a, b, down); ok {
		t.Fatal("back face hit")
	}
	m := &briefMap{actors: []mapActor{
		{model: mapActorMatrix(0, 0, 0, 0, 1), tris: [][3][3]float32{up}},
		{model: mapActorMatrix(0, 0, 10, 0, 2), tris: [][3][3]float32{up}}, // tested first: z 10 + 2*5
	}}
	if z := m.mapDrop(0, 0, 0); math.Abs(float64(z-20)) > 1e-3 {
		t.Fatalf("drop z %v", z)
	}
	if z := m.mapDrop(5000, 0, 3); z != 3 {
		t.Fatalf("miss z %v", z)
	}
	mat := m.place(mapMarker{x: 1000, y: -2000, z: 0, heading: 0.5})
	pos := mat.Col(3)
	if pos[0] != 1000*mapMarkerScale || pos[1] != -2000*mapMarkerScale || math.Abs(float64(pos[2]-20)) > 1e-3 {
		t.Fatalf("placed at %v", pos)
	}
}

// The hero loop of 0x730BE0: same nation, tier > 3, +0x30 clear, not the
// controlled hero; _H for task 0 with a task word, else _M; dead heroes
// stay; a type outside the name chain reuses the previous name.
func TestMapHeroMarkers(t *testing.T) {
	mk := func(code string, id int) entities.UnitType {
		ut := entities.UnitType{Code: code, Def: resources.UnitDef{Code: code}}
		ut.ID = id
		return ut
	}
	types := &entities.UnitTypeTable{Types: []entities.UnitType{mk("JOAN_OF_ARC", 1), mk("LaHire", 2), mk("FOOTMAN", 3), mk("Alencon", 4)}}
	ents := entities.NewWorldEntities()
	joan := ents.Units.Add(stripUnit(1, 1, 100, 4))
	la := stripUnit(2, 1, 0, 4) // dead: still marked
	binary.LittleEndian.PutUint32(la.Raw[entities.UnitOffTask+5:], 7)
	la.X, la.Y, la.Heading = 50, 60, 90
	ents.Units.Add(la)
	ents.Units.Add(stripUnit(3, 1, 100, 4)) // FOOTMAN: reuses the name of the higher recno before it
	ents.Units.Add(stripUnit(4, 2, 100, 4)) // other nation
	ents.Units.Add(stripUnit(4, 1, 100, 3)) // tier 3
	gated := stripUnit(4, 1, 100, 4)
	gated.Raw[unitOffStripGate] = 1
	ents.Units.Add(gated)
	ents.Units.Add(stripUnit(4, 1, 100, 5)) // Alencon, highest recno: first
	got := mapHeroMarkers(ents, types, joan)
	if len(got) != 3 || got[0].model != "!alen_M" || got[1].model != "!alen_M" || got[2].model != "!lahi_H" {
		t.Fatalf("markers %+v", got)
	}
	if g := got[2]; g.x != 50 || g.y != 60 || math.Abs(float64(g.heading)-math.Pi/2) > 1e-6 {
		t.Fatalf("lahire %+v", g)
	}
}

// The minimap records: hidden or pulsing records are skipped, type 1
// follows the named unit (none: skipped), type 2 the controlled hero.
func TestMapRecordMarkers(t *testing.T) {
	ents := entities.NewWorldEntities()
	h := stripUnit(1, 1, 100, 4)
	h.X, h.Y = 7, 8
	hero := ents.Units.Add(h)
	n := stripUnit(1, 1, 100, 4)
	copy(n.Raw[unitOffLongName:], "Bob")
	n.X = 99
	ents.Units.Add(n)
	recs := []mapRecord{
		{Icon: "!capt", Type: 1, Label: "BOB", Enabled: true},
		{Icon: "!capt", Type: 1, Label: "nobody", Enabled: true},
		{Icon: "x", Type: 1, Label: "Bob", Enabled: false},
		{Icon: "x", Type: 1, Label: "Bob", Enabled: true, Pulse: true},
		{Icon: "x", Type: 0, Enabled: true},
		{Icon: "CURSOR", Type: 2, Enabled: true},
	}
	got := mapRecordMarkers(ents, recs, hero)
	if len(got) != 2 || got[0].model != "!capt" || got[0].x != 99 || got[1].model != "CURSOR" || got[1].x != 7 || got[1].y != 8 {
		t.Fatalf("%+v", got)
	}
}

// Data check of the single-sided test: straight-down rays over the shipped
// map models hit their top faces with the SMO triangle winding and (almost)
// never with the reversed winding (s6 / s7 have open areas no ray hits).
func TestMapDropShipped(t *testing.T) {
	dir := os.Getenv("JOA_DATA_DIR")
	if dir == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fs, err := vfs.OpenDir(dir)
	if err != nil {
		t.Skip(err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "script", "scenario", "*.bm"))
	for _, f := range files {
		b, _ := os.ReadFile(f)
		var m briefMap
		m.bmApply(resources.ParseBM(b), func(name string) (*rendering.RigidMesh, [][3][3]float32) {
			smo, _, err := resources.LoadSMO(fs, "model/"+name)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			return nil, smoTriangles(smo)
		})
		rev := briefMap{actors: append([]mapActor(nil), m.actors...)}
		for i := range rev.actors {
			var tr [][3][3]float32
			for _, q := range rev.actors[i].tris {
				tr = append(tr, [3][3]float32{q[0], q[2], q[1]})
			}
			rev.actors[i].tris = tr
		}
		hits, back := 0, 0
		for i := 1; i < 10; i++ {
			for j := 1; j < 10; j++ {
				x := m.bounds[0] + (m.bounds[2]-m.bounds[0])*float32(i)/10
				y := m.bounds[1] + (m.bounds[3]-m.bounds[1])*float32(j)/10
				if m.mapDrop(x, y, -500) != -500 {
					hits++
				}
				if rev.mapDrop(x, y, -500) != -500 {
					back++
				}
			}
		}
		if hits < 30 || back*10 > hits {
			t.Fatalf("%s: %d front hits, %d reversed", filepath.Base(f), hits, back)
		}
		t.Logf("%s: %d/81 hits (%d reversed), fit %+v", filepath.Base(f), hits, back, mapCameraFit(m.bounds, 0))
	}
}

// Wiring: the menu open loads the step's .BM (0x72D6F0), page 5 adds the
// markers (0x730BE0) and queues camera +0x1CC, leaving the page removes the
// markers (0x731930) and keeps the map.
func TestBriefMapPageWiring(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 1)
	sc := ps.mp.script
	h.pages.Current = ui.PageBrief
	h.sc.page = ui.PageBrief
	h.sc.brief = h.briefModel(sc.State(), false)
	h.briefOpen()
	h.mapSceneLoad(sc)
	m := h.sc.mapScene
	if m == nil || len(m.actors) != 1 || len(m.actors[0].tris) == 0 || m.lights == 0 || len(m.points) == 0 {
		t.Fatalf("scene %+v", m)
	}
	if m.pose.Distance < mapMinDist || m.pose.Distance > mapMaxDist {
		t.Fatalf("pose %+v", m.pose)
	}
	if !h.openBriefPage(5, sc) {
		t.Fatal("page 5")
	}
	if len(m.markers) == 0 && m.actors[0].mesh != nil {
		t.Fatal("no marker planes (the controlled hero's Cursor at least)")
	}
	for _, p := range m.markers {
		if p.Combine != rendering.CombineMinimapMarker {
			t.Fatalf("marker combine %#x", p.Combine)
		}
	}
	h.briefDraw()
	h.briefInput(keys(), ui.BriefBack, true, false, sc)
	if h.sc.nav.page != 0 || len(m.markers) != 0 || len(m.actors) != 1 {
		t.Fatalf("leave: page %d markers %d", h.sc.nav.page, len(m.markers))
	}
	h.mapSceneLoad(sc) // loaded once: no second actor
	if len(h.sc.mapScene.actors) != 1 {
		t.Fatalf("reloaded: %d actors", len(h.sc.mapScene.actors))
	}
}
