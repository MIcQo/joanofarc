package world

import (
	"fmt"
	"path"
	"strings"

	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

// Stage is one world node: a stage with its own stage-local data. World
// coordinates = stage-local + Origin.
type Stage struct {
	Node   resources.WorldNode
	Origin [2]float32
	// Size is the stage's world extent (WIDTH, LENGTH in node steps × 32).
	Size   [2]float32
	Nav    *NavMesh // nil when the stage has no .pfd
	Units  []resources.UnitPlacement
	Places []resources.PlaceDef
	Day    *resources.DaySchedule // per-stage .day, nil if none
	// Sectors are the member boxes +0x20 of the stage's .stg
	// CreateSceneSector blocks in file order, in world coordinates: 0x551440
	// reads X1, Y1, Z1, X2, Y2, Z2 with atoi and adds the stage origin on x
	// and y. The unit -> node lookup 0x54A2C0 tests them (0x60D5F0).
	Sectors []SectorBox
	// AntiPortals are the stage's .por quads in stage-local coordinates
	// (the node's sight obstacles with its gate quads, 0x560D80).
	AntiPortals []resources.AntiPortal
}

// SectorBox is a scene sector member box (min X1, Y1, Z1; max X2, Y2, Z2).
type SectorBox struct{ Min, Max [3]float32 }

// sectorBoxes are the member boxes of stg's scene sectors for a stage at
// origin o (0x551440: atoi, plus the origin on x and y).
func sectorBoxes(stg *resources.Stage, o [2]float32) []SectorBox {
	if stg == nil {
		return nil
	}
	out := make([]SectorBox, 0, len(stg.Sectors))
	for _, s := range stg.Sectors {
		atoi := func(v float32) float32 { return float32(int32(v)) }
		out = append(out, SectorBox{
			Min: [3]float32{atoi(s.X1) + o[0], atoi(s.Y1) + o[1], atoi(s.Z1)},
			Max: [3]float32{atoi(s.X2) + o[0], atoi(s.Y2) + o[1], atoi(s.Z2)},
		})
	}
	return out
}

// Contains reports whether world point (x, y) lies on this stage.
func (s *Stage) Contains(x, y float32) bool {
	return x >= s.Origin[0] && y >= s.Origin[1] && x < s.Origin[0]+s.Size[0] && y < s.Origin[1]+s.Size[1]
}

// ToLocal converts world coordinates to stage-local ones.
func (s *Stage) ToLocal(x, y float32) (float32, float32) { return x - s.Origin[0], y - s.Origin[1] }

// World is a loaded scenario world: the .wor node list with each stage's
// navigation and placement data, the world map's territories and the
// world-level day schedule.
type World struct {
	// Mission is the campaign mission number (1..8, DAT_00A58FA7) when the
	// world was loaded by LoadMission; Step.StepNo is the stage index inside it.
	Mission     int
	Step        *resources.ScenarioStep
	Name        string // map-relative world name, e.g. scenario3\S3L1w
	MapDir      string // e.g. scenario3
	Def         *resources.WorldDef
	Stages      []*Stage
	Territories []resources.TerritoryDef
	// MapNav is the world's coarse planning mesh (world element +0x6A, read
	// by the world loader 0x442D30 from MAP\<world>.PFD with 0x670980, i.e.
	// …w.pfd), if any. Its coordinates are world units / 32: the coarse
	// branch of the path request 0x505DD0 plans on it from (x/32, y/32, 0)
	// to (gx/32, gy/32, 0) and scales the nodes back by 32 to the cell
	// centre (engine/path_coarse.go).
	MapNav *NavMesh
	Day    *resources.DaySchedule // …w.day
}

// LoadMission loads campaign step n (scenario\scenario_0N.scr) and its world.
func LoadMission(fsys *vfs.FS, n int) (*World, error) {
	step, err := resources.LoadScenarioStep(fsys, resources.ScenarioStepPath(n))
	if err != nil {
		return nil, err
	}
	w, err := LoadWorld(fsys, step.WorldFileName)
	if err != nil {
		return nil, err
	}
	w.Step = step
	w.Mission = n
	return w, nil
}

// LoadWorld loads a world by its map-relative name (e.g. scenario3\S3L1w):
// every CreateNode stage's .pfd, .uni, .pla and .day, plus the world's .ter,
// .pfd and .day.
func LoadWorld(fsys *vfs.FS, name string) (*World, error) {
	def, err := resources.LoadWorld(fsys, name)
	if err != nil {
		return nil, err
	}
	rel := strings.TrimPrefix(resources.MapPath(name, ""), "map/")
	w := &World{Name: name, MapDir: path.Dir(rel), Def: def}
	for _, node := range def.Nodes {
		st := &Stage{
			Node:   node,
			Origin: node.Origin(),
			Size:   [2]float32{float32(node.Width) * resources.WorldNodeUnit, float32(node.Length) * resources.WorldNodeUnit},
		}
		base := path.Join("map", w.MapDir, node.Name)
		if fsys.Exists(base + ".pfd") {
			pfd, err := resources.LoadPFD(fsys, base+".pfd")
			if err != nil {
				return nil, fmt.Errorf("world: %s: %w", node.Name, err)
			}
			st.Nav = NewNavMesh(pfd)
			// 0x4F2F80: the stage's footprint record (0x6AD270), with the
			// mesh as both ids (no "m" .PFD ships).
			st.Nav.RegisterFootprint(StageFootprint(node, int32(len(w.Stages)+1)))
		}
		if st.Units, err = resources.LoadUnitPlacements(fsys, w.MapDir, node.Name); err != nil {
			return nil, fmt.Errorf("world: %s.uni: %w", node.Name, err)
		}
		if st.Places, err = resources.LoadPlaces(fsys, w.MapDir, node.Name); err != nil {
			return nil, fmt.Errorf("world: %s.pla: %w", node.Name, err)
		}
		if fsys.Exists(base + ".por") {
			if st.AntiPortals, err = resources.LoadPOR(fsys, base+".por"); err != nil {
				return nil, fmt.Errorf("world: %s.por: %w", node.Name, err)
			}
		}
		if stg, err := resources.LoadSTG(fsys, base); err == nil {
			st.Sectors = sectorBoxes(stg, st.Origin)
		}
		if fsys.Exists(base + ".day") {
			if st.Day, err = resources.LoadDay(fsys, base+".day"); err != nil {
				return nil, fmt.Errorf("world: %s.day: %w", node.Name, err)
			}
		}
		w.Stages = append(w.Stages, st)
	}
	if w.Territories, err = resources.LoadTerritories(fsys, name); err != nil {
		return nil, fmt.Errorf("world: territories: %w", err)
	}
	if p := resources.MapPath(name, ".pfd"); fsys.Exists(p) {
		pfd, err := resources.LoadPFD(fsys, p)
		if err != nil {
			return nil, fmt.Errorf("world: %s: %w", p, err)
		}
		w.MapNav = NewNavMesh(pfd)
	}
	if p := resources.MapPath(name, ".day"); fsys.Exists(p) {
		if w.Day, err = resources.LoadDay(fsys, p); err != nil {
			return nil, fmt.Errorf("world: %s: %w", p, err)
		}
	}
	return w, nil
}

// StageAt returns the stage containing world point (x, y), or nil.
func (w *World) StageAt(x, y float32) *Stage {
	for _, s := range w.Stages {
		if s.Contains(x, y) {
			return s
		}
	}
	return nil
}

// StageByName returns the stage with the given node name (case-insensitive).
func (w *World) StageByName(name string) *Stage {
	for _, s := range w.Stages {
		if strings.EqualFold(s.Node.Name, name) {
			return s
		}
	}
	return nil
}

// GroundHeight returns the gameplay ground height at world (x, y) for a unit
// currently at height z (the floor within ±16 is preferred, so units on wall
// walks stay on them). ok is false off every stage.
func (w *World) GroundHeight(x, y, z float32) (float32, bool) {
	s := w.StageAt(x, y)
	if s == nil || s.Nav == nil {
		return 0, false
	}
	lx, ly := s.ToLocal(x, y)
	return s.Nav.GroundHeight(lx, ly, z), true
}

// FindPath searches a path between two world points on the same stage and
// returns it in world coordinates. Paths across stage borders are not
// supported (the original loads one stage's navigation at a time).
func (w *World) FindPath(from, to [3]float32, o SearchOptions) (*Route, error) {
	s := w.StageAt(from[0], from[1])
	if s == nil || s.Nav == nil {
		return nil, fmt.Errorf("world: start (%.0f, %.0f) is not on a stage with navigation", from[0], from[1])
	}
	if !s.Contains(to[0], to[1]) {
		return nil, fmt.Errorf("world: goal (%.0f, %.0f) is on another stage", to[0], to[1])
	}
	fx, fy := s.ToLocal(from[0], from[1])
	tx, ty := s.ToLocal(to[0], to[1])
	start := s.Nav.FindPolygon(fx, fy, from[2], 0)
	if start == nil {
		start = s.Nav.NearestPolygon(fx, fy)
	}
	r := s.Nav.FindPath(start, fx, fy, from[2], tx, ty, to[2], o)
	ox, oy := s.Origin[0], s.Origin[1]
	oix, oiy := int32(ox), int32(oy)
	for i := range r.Points {
		p := &r.Points[i]
		p.Pos[0] += ox
		p.Pos[1] += oy
		if p.Portal {
			p.A[0] += oix
			p.A[1] += oiy
			p.B[0] += oix
			p.B[1] += oiy
		}
	}
	return r, nil
}
