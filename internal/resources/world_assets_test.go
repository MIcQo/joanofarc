package resources

import (
	"os"
	"testing"

	"joanofarc/internal/resources/vfs"
)

func TestParseWorldUnitsPlacesTerritories(t *testing.T) {
	w, err := ParseWorld([]byte("CreateGrid\n{\n\tX:8;\n\tY:16;\n}\nCreateNode\n{\n\tscene_name:;\n\tNodeName:S3L1_2;\n\tNodeFile:S3L1_2.stg;\n\tPath:Terrain\\;\n\tX:220.0000;\n\tY:660.0000;\n\tZ:0.0;\n\tHD:0.0;\n\tWIDTH:440;\n\tLENGTH:440;\n\tHEIGHT:1;\n}\nCreateLight\n{\n\tX:1;\n}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if w.GridX != 8 || w.GridY != 16 || len(w.Nodes) != 1 || w.OtherKinds["CreateLight"] != 1 {
		t.Fatalf("world = %+v", w)
	}
	if o := w.Nodes[0].Origin(); o != [2]float32{0, 14080} {
		t.Fatalf("origin = %v, want (0, 14080)", o)
	}

	units, err := ParseUnitPlacements([]byte("CreateUnit\n{\n\tscene_name:scene_sector_133;\n\tUnitName:Unit 75;\n\tUnitFile:english_archer;\n\tX:8286.000000;\n\tY:4769.5;\n\tZ:1092.078369;\n\tHD:70.000000;\n\tKingdom:English;\n\tGroup:36;\n\tTreasureLevel:-1;\n\tUnitLevel:3;\n}\n"))
	if err != nil || len(units) != 1 {
		t.Fatalf("units = %v, %v", units, err)
	}
	u := units[0]
	if u.UnitFile != "english_archer" || u.Y != 4769.5 || u.Z != float32(1092.078369) || u.HD != 70 || u.Group != 36 || u.TreasureLevel != -1 || u.UnitLevel != 3 {
		t.Fatalf("unit = %+v", u)
	}

	places, err := ParsePlaces([]byte("CreatePlace\n{\nMODEL_NAME:UNKNOWN;\nPLACE_NAME:Camp 1 Place;\nX:11998.81;\nY:13652.75;\nZ:-100.00;\nWIDTH:2381;\nENTRANCE_END;\nPARKING_X:12664;\nPARKING_Y:13415;\nPARKING_Z:78;\nPARKING_DIR:0;\nPARKING_END;\nKINGDOM:english;\n}\n"))
	if err != nil || len(places) != 1 || !places[0].HasParking || places[0].Parking[1] != 13415 || places[0].Width != 2381 || places[0].Kingdom != "english" {
		t.Fatalf("places = %+v, %v", places, err)
	}

	ters, err := ParseTerritories([]byte("CreateTerritory\n{\n\tTerritoryName:A;\n\tCenterX:1;\n\tCenterY:2;\n\tKingdom:French;\n\tTerritoryAreaCount:2;\n\tTerritoryAreaType:circle;\n\tTerritroyAreaX:12000;\n\tTerritroyAreaY:14000;\n\tTerritroyAreaRadius:1000;\n\tTerritoryAreaType:rectangle;\n\tTerritroyAreaX1:2000;\n\tTerritroyAreaY1:0;\n\tTerritroyAreaX2:14384;\n\tTerritroyAreaY2:1500;\n\tDisableBeingAttacked:1;\n}\n"))
	if err != nil || len(ters) != 1 {
		t.Fatalf("territories = %v, %v", ters, err)
	}
	tr := ters[0]
	if len(tr.Areas) != 2 || tr.Areas[0].Radius != 1000 || tr.Areas[0].Center != [2]float32{12000, 14000} ||
		len(tr.Areas[1].Points) != 2 || tr.Areas[1].Points[1] != [2]float32{14384, 1500} || tr.Flags["DisableBeingAttacked"] != "1" {
		t.Fatalf("territory = %+v", tr)
	}
	if MapPath(`scenario3\S3L1w`, ".wor") != "map/scenario3/S3L1w.wor" {
		t.Fatal(MapPath(`scenario3\S3L1w`, ".wor"))
	}
}

// TestShippedWorlds loads every campaign step's world, its node stages'
// placements and territories (T1).
func TestShippedWorlds(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	totalUnits, totalPlaces, totalTer := 0, 0, 0
	seen := map[string]bool{}
	for n := 1; n <= 8; n++ {
		step, err := LoadScenarioStep(fsys, ScenarioStepPath(n))
		if err != nil {
			t.Fatalf("step %d: %v", n, err)
		}
		if seen[step.WorldFileName] {
			continue // scenario_05 and scenario_06 share the scenario5 world
		}
		seen[step.WorldFileName] = true
		w, err := LoadWorld(fsys, step.WorldFileName)
		if err != nil {
			t.Fatalf("step %d: %v", n, err)
		}
		if len(w.Nodes) == 0 {
			t.Fatalf("step %d: world %s has no nodes", n, step.WorldFileName)
		}
		dir := MapPath(step.WorldFileName, "")
		dir = dir[len("map/"):]
		dir = dir[:len(dir)-len(lastPathElem(dir))-1]
		for _, node := range w.Nodes {
			o := node.Origin()
			if o[0] < 0 || o[1] < 0 || int(o[0])%int(GridCellSize) != 0 || int(o[1])%int(GridCellSize) != 0 {
				t.Errorf("%s: origin %v not on the cell grid", node.Name, o)
			}
			units, err := LoadUnitPlacements(fsys, dir, node.Name)
			if err != nil {
				t.Fatalf("%s: %v", node.Name, err)
			}
			places, err := LoadPlaces(fsys, dir, node.Name)
			if err != nil {
				t.Fatalf("%s: %v", node.Name, err)
			}
			if !fsys.Exists("map/" + dir + "/" + node.Name + ".pfd") {
				t.Errorf("%s: no .pfd", node.Name)
			}
			totalUnits += len(units)
			totalPlaces += len(places)
		}
		ters, err := LoadTerritories(fsys, step.WorldFileName)
		if err != nil {
			t.Fatal(err)
		}
		totalTer += len(ters)
	}
	t.Logf("%d worlds: %d unit placements, %d places+facilities, %d territories", len(seen), totalUnits, totalPlaces, totalTer)
	if totalPlaces != 1520 {
		t.Errorf("places = %d, want 1520 (610 CreatePlace + 910 CreateFacility)", totalPlaces)
	}
	if totalUnits != 6113 {
		t.Errorf("unit placements = %d, want 6113 (all CreateUnit blocks in map/*/*.uni)", totalUnits)
	}

	ps, err := LoadParticleSystems(fsys)
	if err != nil || len(ps) != 266 {
		t.Errorf("particle systems = %d, %v (want 266)", len(ps), err)
	}
	grass, err := LoadGrassDefs(fsys)
	if err != nil || len(grass) == 0 {
		t.Fatalf("grass defs = %v, %v", grass, err)
	}
	models := 0
	for _, g := range grass {
		models += len(g.Models)
	}
	t.Logf("DynGrass.res: %d texture entries, %d model lines", len(grass), models)
}

func lastPathElem(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			return p[i+1:]
		}
	}
	return p
}

// 0x55A090: every PARKING_X/Y/Z/DIR group up to PARKING_END is a slot, in
// file order; trigger tokens of unit.res OR into the +0x11C mask (0x525080).
func TestParsePlaceParkingsAndTriggerMask(t *testing.T) {
	places, err := ParsePlaces([]byte("CreatePlace\n{\nPLACE_NAME:P;\nENTRANCE_END;\nPARKING_X:10;\nPARKING_Y:20;\nPARKING_Z:3;\nPARKING_DIR:90;\nPARKING_X:30;\nPARKING_Y:40;\nPARKING_Z:5;\nPARKING_DIR:180;\nPARKING_END;\nKINGDOM:english;\n}\n"))
	if err != nil || len(places) != 1 {
		t.Fatal(places, err)
	}
	pk := places[0].Parkings
	if len(pk) != 2 || pk[0] != (PlaceParking{Pos: [3]float32{10, 20, 3}, Dir: 90}) || pk[1] != (PlaceParking{Pos: [3]float32{30, 40, 5}, Dir: 180}) {
		t.Fatalf("parkings %+v", pk)
	}
	if m := ParseTriggerMask("TRIGGER_INTERACT TRIGGER_ATTACK trigger_stone_attack TRIGGER_END TRIGGER_THROW"); m != 0x241 {
		t.Fatalf("mask %#x", m)
	}
	if ParseTriggerMask("TRIGGER_END") != 0 || ParseTriggerMask("TRIGGER_ATTACKX") != 0 {
		t.Fatal("unknown / end tokens")
	}
}
