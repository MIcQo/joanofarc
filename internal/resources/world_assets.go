package resources

import (
	"fmt"
	"math"
	"path"
	"strconv"
	"strings"

	lvlfmt "joanofarc/internal/format/level"
	"joanofarc/internal/format/res"
	"joanofarc/internal/format/text"
	"joanofarc/internal/resources/vfs"
)

// Navigation and particle data re-exported for world and physics (doc 07 §3:
// those packages read formats only through resources).
type (
	PFD      = lvlfmt.PFD
	PFDPoly  = lvlfmt.PFDPoly
	PFDEdge  = lvlfmt.PFDEdge
	PFDGrid  = lvlfmt.PFDGrid
	PFDModel = lvlfmt.PFDModel

	ParticleSystem = text.ParticleSystem
	PEventSequence = text.PEventSequence
	PScalar        = text.PScalar
	PVec3          = text.PVec3
	PColor         = text.PColor
	PKey           = text.PKey
)

// WorldNodeUnit is the size of one world-grid step in world units. CreateNode
// X/Y/WIDTH/LENGTH are counted in these steps (S07 §1): a 256-cell stage is
// 512 steps wide, and a stage's world origin is (X − WIDTH/2, Y − LENGTH/2) steps.
const WorldNodeUnit = 32

// WorldNode is one CreateNode block of a .wor file: a stage placed in the world.
type WorldNode struct {
	SceneName     string
	Name          string // stage name, e.g. S3L1_2
	File          string // e.g. S3L1_2.stg
	Path          string
	X, Y, Z       float32 // node centre in WorldNodeUnit steps
	HD            float32
	Width, Length int // in WorldNodeUnit steps
	Height        int
}

// Origin returns the stage's world-space origin. Stage files (.uni, .pfd, .gri,
// .stg) use stage-local coordinates; world = local + origin. Checked against the
// Mission 2 autosave, where S3L1_2 units sit at local + (0, 14080).
func (n WorldNode) Origin() [2]float32 {
	return [2]float32{
		(n.X - float32(n.Width)/2) * WorldNodeUnit,
		(n.Y - float32(n.Length)/2) * WorldNodeUnit,
	}
}

// WorldDef is a parsed .wor file.
type WorldDef struct {
	GridX, GridY int
	Nodes        []WorldNode
	// OtherKinds counts blocks other than CreateGrid/CreateNode, by kind.
	OtherKinds map[string]int
	// Waters are the CreateWater blocks in world coordinates (water.cpp
	// 0x4F5210 [C i24 s8]); they also count in OtherKinds.
	Waters []WaterRegion
}

// UnitPlacement is one CreateUnit block of a stage .uni file (S06, S07 §1).
type UnitPlacement struct {
	SceneName     string
	Name          string
	ShortName     string
	UnitFile      string // unit.res code, e.g. english_archer
	Path          string
	X, Y, Z       float32 // stage-local
	HD            float32 // degrees
	Width         int
	Length        int
	Height        int
	Kingdom       string
	Group         int
	Task          string
	Range         int
	Treasure      string
	TreasureLevel int
	UnitLevel     int
}

// PlaceDef is one CreatePlace or CreateFacility block of a .pla file: a named
// region or camp (CreatePlace), or a facility footprint inside a place
// (CreateFacility: barracks, challenge spawns, workshops).
type PlaceDef struct {
	Facility      bool // CreateFacility block
	ModelName     string
	Name          string
	Scale         string
	FacilityName  string
	FacilityClass string
	Kingdom       string
	X, Y, Z       float32 // stage-local centre
	HD            float32
	Width, Length float32
	Height        float32
	HasParking    bool
	Parking       [3]float32
	ParkingDir    float32
	// Parkings lists every parking x, y, z + PARKING_DIR group up to
	// PARKING_END in file order (0x55A090: the place slots 0x438420, at
	// most 13).
	Parkings     []PlaceParking
	RecruitList  string
	WorkshopType string
	WorkshopRes  string
}

// TerritoryArea is one area of a territory: a circle (centre + radius) or a
// polygon/rectangle given by its corner points.
type TerritoryArea struct {
	Type   string // circle, rectangle, polygon, …
	Center [2]float32
	Radius float32
	Points [][2]float32
}

// TerritoryDef is one CreateTerritory block of a world .ter file.
type TerritoryDef struct {
	Name       string
	Center     [2]float32
	Coordinate [2]float32
	Kingdom    string
	ScrName    string
	Type       string
	Scale      string
	Areas      []TerritoryArea
	Flags      map[string]string // e.g. DisableBeingAttacked
}

// GrassModel is one model line of a DynGrass.res entry:
// "path : count : percent : a : b" [H: count per grid cell, placement chance %].
type GrassModel struct {
	Path    string
	Count   int
	Percent int
	A, B    int
}

// GrassDef lists the grass models scattered on one terrain texture (Code =
// the .gri texture name, e.g. DRYGRASS_L01).
type GrassDef struct {
	Code   string
	Models []GrassModel
}

// ScenarioStepPath returns the VFS path of campaign step n (1…8). The file
// number is the campaign order; the step's Code names the scenario data
// directory, which can differ (scenario_02.scr is SCENARIO_03).
func ScenarioStepPath(n int) string { return fmt.Sprintf("scenario/scenario_%02d.scr", n) }

// MapPath turns a map-relative name such as scenario3\S3L1w into a VFS path
// under map/ with the given extension.
func MapPath(name, ext string) string {
	n := strings.ReplaceAll(strings.TrimSpace(name), "\\", "/")
	n = strings.TrimSuffix(n, path.Ext(n))
	return path.Join("map", n+ext)
}

func blockGetter(b *text.CreateBlock) (str func(string) string, f32 func(string) float32, num func(string) int) {
	str = func(k string) string { v, _ := b.Get(k); return strings.TrimSpace(v) }
	f32 = func(k string) float32 {
		v, err := strconv.ParseFloat(str(k), 32)
		if err != nil {
			return 0
		}
		return float32(v)
	}
	num = func(k string) int {
		s := str(k)
		if v, err := strconv.Atoi(s); err == nil {
			return v
		}
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0
		}
		return int(math.Trunc(v))
	}
	return
}

func readCreateBlocks(fsys *vfs.FS, p string) ([]text.CreateBlock, error) {
	b, err := fsys.ReadFile(p)
	if err != nil {
		return nil, fmt.Errorf("resources: read %s: %w", p, err)
	}
	blocks, err := text.ParseCreateBlocks(b)
	if err != nil {
		return nil, fmt.Errorf("resources: %s: %w", p, err)
	}
	return blocks, nil
}

// LoadWorld reads a .wor file (map-relative name such as scenario3\S3L1w).
func LoadWorld(fsys *vfs.FS, name string) (*WorldDef, error) {
	blocks, err := readCreateBlocks(fsys, MapPath(name, ".wor"))
	if err != nil {
		return nil, err
	}
	return worldFromBlocks(blocks), nil
}

// ParseWorld decodes .wor text.
func ParseWorld(b []byte) (*WorldDef, error) {
	blocks, err := text.ParseCreateBlocks(b)
	if err != nil {
		return nil, err
	}
	return worldFromBlocks(blocks), nil
}

func worldFromBlocks(blocks []text.CreateBlock) *WorldDef {
	w := &WorldDef{OtherKinds: map[string]int{}}
	for i := range blocks {
		blk := &blocks[i]
		str, f32, num := blockGetter(blk)
		switch blk.Kind {
		case "CreateGrid":
			w.GridX, w.GridY = num("X"), num("Y")
		case "CreateNode":
			w.Nodes = append(w.Nodes, WorldNode{
				SceneName: str("scene_name"), Name: str("NodeName"), File: str("NodeFile"), Path: str("Path"),
				X: f32("X"), Y: f32("Y"), Z: f32("Z"), HD: f32("HD"),
				Width: num("WIDTH"), Length: num("LENGTH"), Height: num("HEIGHT"),
			})
		default:
			w.OtherKinds[blk.Kind]++
			if blk.Kind == "CreateWater" {
				sound := str("WaterSoundCode")
				if strings.EqualFold(sound, "none") {
					sound = ""
				}
				var fx []string // 0x553AA0 -> 0x546BF0: non-empty ParticleEffect names
				for _, k := range [2]string{"ParticleEffect1", "ParticleEffect2"} {
					if n := strings.TrimSpace(str(k)); n != "" {
						fx = append(fx, n)
					}
				}
				w.Waters = append(w.Waters, WaterRegion{Name: str("WaterName"), SoundCode: sound,
					X: f32("X"), Y: f32("Y"), Z: f32("Z"), Width: f32("WIDTH"), Length: f32("LENGTH"), Particles: fx})
			}
		}
	}
	return w
}

// LoadUnitPlacements reads map/<dir>/<stage>.uni. A missing file yields no
// placements and no error (world maps have none).
func LoadUnitPlacements(fsys *vfs.FS, mapDir, stage string) ([]UnitPlacement, error) {
	p := path.Join("map", mapDir, stage+".uni")
	if !fsys.Exists(p) {
		return nil, nil
	}
	b, err := fsys.ReadFile(p)
	if err != nil {
		return nil, err
	}
	return ParseUnitPlacements(b)
}

// ParseUnitPlacements decodes .uni text; CreateUnit blocks keep file order,
// which is the order units are created in (save slot order, S07 §1).
func ParseUnitPlacements(b []byte) ([]UnitPlacement, error) {
	blocks, err := text.ParseCreateBlocks(b)
	if err != nil {
		return nil, err
	}
	var out []UnitPlacement
	for i := range blocks {
		blk := &blocks[i]
		if blk.Kind != "CreateUnit" {
			continue
		}
		str, f32, num := blockGetter(blk)
		out = append(out, UnitPlacement{
			SceneName: str("scene_name"), Name: str("UnitName"), ShortName: str("UnitShortName"),
			UnitFile: str("UnitFile"), Path: str("Path"),
			X: f32("X"), Y: f32("Y"), Z: f32("Z"), HD: f32("HD"),
			Width: num("WIDTH"), Length: num("LENGTH"), Height: num("HEIGHT"),
			Kingdom: str("Kingdom"), Group: num("Group"), Task: str("Task"), Range: num("Range"),
			Treasure: str("Treasure"), TreasureLevel: num("TreasureLevel"), UnitLevel: num("UnitLevel"),
		})
	}
	return out, nil
}

// PlaceParking is one parking slot of a place: stage position and the
// PARKING_DIR value in degrees.
type PlaceParking struct {
	Pos [3]float32
	Dir float32
}

// LoadPlaces reads map/<dir>/<stage>.pla (missing file → none).
func LoadPlaces(fsys *vfs.FS, mapDir, stage string) ([]PlaceDef, error) {
	p := path.Join("map", mapDir, stage+".pla")
	if !fsys.Exists(p) {
		return nil, nil
	}
	b, err := fsys.ReadFile(p)
	if err != nil {
		return nil, err
	}
	return ParsePlaces(b)
}

// ParsePlaces decodes .pla text.
func ParsePlaces(b []byte) ([]PlaceDef, error) {
	blocks, err := text.ParseCreateBlocks(b)
	if err != nil {
		return nil, err
	}
	var out []PlaceDef
	for i := range blocks {
		blk := &blocks[i]
		if blk.Kind != "CreatePlace" && blk.Kind != "CreateFacility" {
			continue
		}
		str, f32, _ := blockGetter(blk)
		pl := PlaceDef{
			Facility:  blk.Kind == "CreateFacility",
			ModelName: str("MODEL_NAME"), Name: str("PLACE_NAME"), Scale: str("PLACE_SCALE"),
			FacilityName: str("FACILITY_NAME"), FacilityClass: str("FACILITY_CLASS"), Kingdom: str("KINGDOM"),
			X: f32("X"), Y: f32("Y"), Z: f32("Z"), HD: f32("HD"),
			Width: f32("WIDTH"), Length: f32("LENGTH"), Height: f32("HEIGHT"),
			RecruitList: str("RECRUIT_LIST"), WorkshopType: str("WORKSHOP_TYPE"), WorkshopRes: str("WORKSHOP_RESOURCE"),
		}
		if _, ok := blk.Get("PARKING_X"); ok {
			pl.HasParking = true
			pl.Parking = [3]float32{f32("PARKING_X"), f32("PARKING_Y"), f32("PARKING_Z")}
			pl.ParkingDir = f32("PARKING_DIR")
		}
		for _, it := range blk.Items {
			v, err := strconv.ParseFloat(strings.TrimSpace(it.Value), 32)
			if err != nil {
				v = 0
			}
			n := len(pl.Parkings)
			switch {
			case it.Marker:
			case it.Key == "PARKING_X":
				pl.Parkings = append(pl.Parkings, PlaceParking{Pos: [3]float32{float32(v)}})
			case n > 0 && it.Key == "PARKING_Y":
				pl.Parkings[n-1].Pos[1] = float32(v)
			case n > 0 && it.Key == "PARKING_Z":
				pl.Parkings[n-1].Pos[2] = float32(v)
			case n > 0 && it.Key == "PARKING_DIR":
				pl.Parkings[n-1].Dir = float32(v)
			}
		}
		out = append(out, pl)
	}
	return out, nil
}

// LoadTerritories reads a world .ter file (map-relative world name + "…w").
func LoadTerritories(fsys *vfs.FS, worldName string) ([]TerritoryDef, error) {
	p := MapPath(worldName, ".ter")
	if !fsys.Exists(p) {
		return nil, nil
	}
	b, err := fsys.ReadFile(p)
	if err != nil {
		return nil, err
	}
	return ParseTerritories(b)
}

// ParseTerritories decodes .ter text. Each TerritoryAreaType starts a new
// area; the following TerritroyArea* [sic] keys fill it.
func ParseTerritories(b []byte) ([]TerritoryDef, error) {
	blocks, err := text.ParseCreateBlocks(b)
	if err != nil {
		return nil, err
	}
	var out []TerritoryDef
	for i := range blocks {
		blk := &blocks[i]
		if blk.Kind != "CreateTerritory" {
			continue
		}
		str, f32, _ := blockGetter(blk)
		t := TerritoryDef{
			Name:       str("TerritoryName"),
			Center:     [2]float32{f32("CenterX"), f32("CenterY")},
			Coordinate: [2]float32{f32("CoordinateX"), f32("CoordinateY")},
			Kingdom:    str("Kingdom"), ScrName: str("ScrName"), Type: str("Type"), Scale: str("Scale"),
		}
		if t.Scale == "" {
			t.Scale = str("scale")
		}
		var area *TerritoryArea
		for _, it := range blk.Items {
			if it.Marker {
				continue
			}
			v64, _ := strconv.ParseFloat(strings.TrimSpace(it.Value), 32)
			v := float32(v64)
			switch {
			case it.Key == "TerritoryAreaType":
				t.Areas = append(t.Areas, TerritoryArea{Type: strings.ToLower(strings.TrimSpace(it.Value))})
				area = &t.Areas[len(t.Areas)-1]
			case area != nil && it.Key == "TerritroyAreaX":
				area.Center[0] = v
			case area != nil && it.Key == "TerritroyAreaY":
				area.Center[1] = v
			case area != nil && it.Key == "TerritroyAreaRadius":
				area.Radius = v
			case area != nil && (strings.HasPrefix(it.Key, "TerritroyAreaX") || strings.HasPrefix(it.Key, "TerritroyAreaY")):
				n, err := strconv.Atoi(it.Key[len("TerritroyAreaX"):])
				if err != nil || n < 1 {
					continue
				}
				for len(area.Points) < n {
					area.Points = append(area.Points, [2]float32{})
				}
				axis := 0
				if it.Key[len("TerritroyArea")] == 'Y' {
					axis = 1
				}
				area.Points[n-1][axis] = v
			case strings.HasPrefix(it.Key, "Territ") || it.Key == "CenterX" || it.Key == "CenterY" ||
				it.Key == "CoordinateX" || it.Key == "CoordinateY" || it.Key == "Kingdom" ||
				it.Key == "ScrName" || it.Key == "Type" || it.Key == "Scale" || it.Key == "scale":
			default:
				if t.Flags == nil {
					t.Flags = map[string]string{}
				}
				t.Flags[it.Key] = strings.TrimSpace(it.Value)
			}
		}
		out = append(out, t)
	}
	return out, nil
}

// LoadPFD reads and decodes a .pfd path-finding file.
func LoadPFD(fsys *vfs.FS, relPath string) (*PFD, error) {
	b, err := fsys.ReadFile(relPath)
	if err != nil {
		return nil, fmt.Errorf("resources: read %s: %w", relPath, err)
	}
	return lvlfmt.ParsePFD(b)
}

// LoadParticleSystems parses every script\pscript\*.txt file, keyed by the
// upper-cased file base name (the name action tables and scripts refer to).
func LoadParticleSystems(fsys *vfs.FS) (map[string]*ParticleSystem, error) {
	out := map[string]*ParticleSystem{}
	for _, e := range fsys.Glob(".txt") {
		dir := strings.ToLower(path.Dir(strings.ReplaceAll(e.RelPath, "\\", "/")))
		if dir != "script/pscript" {
			continue
		}
		b, err := fsys.ReadFile(e.RelPath)
		if err != nil {
			return nil, err
		}
		ps, err := text.ParseParticleSystem(b)
		if err != nil {
			return nil, fmt.Errorf("resources: %s: %w", e.RelPath, err)
		}
		base := path.Base(strings.ReplaceAll(e.RelPath, "\\", "/"))
		out[strings.ToUpper(strings.TrimSuffix(base, path.Ext(base)))] = ps
	}
	return out, nil
}

// LoadGrassDefs reads item\DynGrass.res (RES38 of per-texture grass lists).
func LoadGrassDefs(fsys *vfs.FS) ([]GrassDef, error) {
	b, err := fsys.ReadFile("item/DynGrass.res")
	if err != nil {
		return nil, fmt.Errorf("resources: read item/DynGrass.res: %w", err)
	}
	return ParseGrassDefs(b)
}

// ParseGrassDefs decodes a DynGrass.res bank. Each payload is "VERSION 1.0",
// "Code : <texture>", model lines "path : n : n : n : n" and END.
func ParseGrassDefs(b []byte) ([]GrassDef, error) {
	c, err := res.Parse(b, res.RES38)
	if err != nil {
		return nil, fmt.Errorf("resources: parse DynGrass.res: %w", err)
	}
	var out []GrassDef
	for _, e := range c.Entries {
		pl, err := c.Payload(e)
		if err != nil {
			return nil, err
		}
		def := GrassDef{Code: e.Name}
		for _, ln := range text.SplitLines(text.DecodeWin1252(pl)) {
			ln = strings.TrimSpace(ln)
			fields := strings.Split(ln, ":")
			for i := range fields {
				fields[i] = strings.TrimSpace(fields[i])
			}
			switch {
			case len(fields) == 2 && strings.EqualFold(fields[0], "Code"):
				def.Code = fields[1]
			case len(fields) == 5:
				m := GrassModel{Path: fields[0]}
				m.Count, _ = strconv.Atoi(fields[1])
				m.Percent, _ = strconv.Atoi(fields[2])
				m.A, _ = strconv.Atoi(fields[3])
				m.B, _ = strconv.Atoi(fields[4])
				def.Models = append(def.Models, m)
			}
		}
		out = append(out, def)
	}
	return out, nil
}
