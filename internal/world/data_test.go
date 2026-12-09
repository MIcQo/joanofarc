package world

import (
	"math"
	"os"
	"testing"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/entities"
	"joanofarc/internal/resources/vfs"
)

func openData(t *testing.T) *vfs.FS {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	return fsys
}

// TestShippedMissions loads all eight campaign steps, populates their units
// and checks placements against the navigation data (T1).
func TestShippedMissions(t *testing.T) {
	fsys := openData(t)
	for n := 1; n <= 8; n++ {
		w, err := LoadMission(fsys, n)
		if err != nil {
			t.Fatalf("mission %d: %v", n, err)
		}
		ents := entities.NewWorldEntities()
		spawns := w.Populate(ents, nil)
		placed := 0
		for _, s := range w.Stages {
			placed += len(s.Units)
			if s.Nav == nil {
				t.Errorf("mission %d: stage %s has no navigation", n, s.Node.Name)
			}
		}
		if len(spawns) != placed || ents.Units.LiveCount() != placed {
			t.Fatalf("mission %d: %d spawns, %d live, %d placements", n, len(spawns), ents.Units.LiveCount(), placed)
		}
		// Every unit stands on (or within 16 units above/below) a navigation
		// polygon of its stage, or at least near the ground.
		inPoly, nearGround := 0, 0
		var worst float64
		for _, sp := range spawns {
			u, _ := ents.Units.Get(sp.Recno)
			if sp.Stage != w.StageAt(u.X, u.Y) {
				t.Fatalf("mission %d: unit %d at (%.0f, %.0f) is not on its stage %s", n, sp.Recno, u.X, u.Y, sp.Stage.Node.Name)
			}
			lx, ly := sp.Stage.ToLocal(u.X, u.Y)
			if sp.Stage.Nav.FindPolygon(lx, ly, u.Z, 0) != nil {
				inPoly++
			}
			gz, _ := w.GroundHeight(u.X, u.Y, u.Z)
			d := math.Abs(float64(gz - u.Z))
			if d <= 16 {
				nearGround++
			}
			worst = math.Max(worst, d)
		}
		t.Logf("mission %d (%s, %d stages): %d units; %d on a polygon floor, %d within 16 of the ground (worst %.0f)",
			n, w.Step.Code, len(w.Stages), placed, inPoly, nearGround, worst)
		if float64(inPoly) < 0.9*float64(placed) {
			t.Errorf("mission %d: only %d of %d units on a polygon", n, inPoly, placed)
		}

		// The day cycle and weather run on any schedule.
		day := w.Day
		if day == nil && len(w.Stages) > 0 {
			day = w.Stages[0].Day
		}
		env := NewEnvironment(day, rng.New(1))
		for i := 0; i < 30*60; i++ {
			env.Tick(33, rng.New(uint32(i)))
		}
		if day != nil && env.Day.Stage() < 0 {
			t.Errorf("mission %d: no active day stage at minute %.0f", n, env.Day.Minute)
		}
	}
}

// TestShippedPaths runs searches between unit placements on every Mission 1–2
// stage and checks the routes' structure: reached routes run goal → portals →
// start, and consecutive route polygons are neighbours (T1).
func TestShippedPaths(t *testing.T) {
	fsys := openData(t)
	for _, n := range []int{1, 2} {
		w, err := LoadMission(fsys, n)
		if err != nil {
			t.Fatal(err)
		}
		for _, st := range w.Stages {
			reached, total, portals := 0, 0, 0
			units := st.Units
			for i := 0; i < len(units); i += 3 {
				for j := i + 1; j < len(units); j += 7 {
					a, b := units[i], units[j]
					from := [3]float32{st.Origin[0] + a.X, st.Origin[1] + a.Y, a.Z}
					to := [3]float32{st.Origin[0] + b.X, st.Origin[1] + b.Y, b.Z}
					r, err := w.FindPath(from, to, DefaultSearch)
					if err != nil {
						t.Fatal(err)
					}
					total++
					if r.Points[0].Pos != [3]float32{float32(int32(to[0])), float32(int32(to[1])), float32(int32(to[2]))} {
						t.Fatalf("route does not start with the goal: %+v", r.Points[0])
					}
					if !r.Reached {
						continue
					}
					reached++
					portals += len(r.Points) - 2
					for k := 0; k+1 < len(r.Polys); k++ {
						p := st.Nav.Poly(r.Polys[k])
						ok := false
						for _, nb := range p.Neighbors {
							if nb == r.Polys[k+1]-1 {
								ok = true
							}
						}
						if !ok {
							t.Fatalf("%s: route polygons %d and %d are not neighbours", st.Node.Name, r.Polys[k], r.Polys[k+1])
						}
					}
				}
			}
			t.Logf("%s: %d of %d searches reached the goal polygon (%d portals crossed)", st.Node.Name, reached, total, portals)
			if total > 0 && reached == 0 {
				t.Errorf("%s: no search succeeded", st.Node.Name)
			}
		}
	}
}
