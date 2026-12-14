package rendering

import (
	"os"
	"path/filepath"
	"testing"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources/vfs"
)

// Stage point lights join the sector they name (i70 Q3); "Main scene"
// lights are deleted by the parser; the group flicker writes ATT1.
func TestStageSectorLights(t *testing.T) {
	root := t.TempDir()
	stageDir := filepath.Join(root, "map", "scenario1")
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stageDir, "S1L1.gri"), buildMinimalGRIBytes(2, 2), 0o644); err != nil {
		t.Fatal(err)
	}
	stg := `
CreateSceneSector
{
	scene_id:scene_sector_1;
	X1:0;
	X2:256;
	Y1:0;
	Y2:256;
}
CreateLight
{
	scene_name:scene_sector_1;
	light_name:Light 1 (Point Light);
	light_type:3;
	Red:250;
	Green:150;
	Blue:0;
	Alpha:0;
	HD:0.000000;
	V:0.000000;
	X:100.5;
	Y:20;
	Z:30;
	ATT0:1.000000;
	ATT1:0.002000;
	ATT2:0.000000;
	Radius:350;
	ModifyEffect:RANDOM_ATTENUATION;
	ModifyRate:0.015000;
	ModifyRange:0.100000;
	Group:4;
}
CreateLight
{
	scene_name:Main scene;
	light_type:3;
	Red:1;
	Radius:10;
}
`
	if err := os.WriteFile(filepath.Join(stageDir, "S1L1.stg"), []byte(stg), 0o644); err != nil {
		t.Fatal(err)
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	ss, err := LoadStaticStage(platform.NewNullRenderDevice(), fsys, StaticStageOptions{Stage: "S1L1"})
	if err != nil {
		t.Fatal(err)
	}
	sec := ss.Scene.SectorByName("SCENE_SECTOR_1")
	if sec == nil || len(sec.Lights) != 1 {
		t.Fatalf("sector %+v", sec)
	}
	l := sec.Lights[0]
	if l.Group != 4 || l.Position != [3]float32{100.5, 20, 30} || l.Range != 350 || l.Att != [3]float32{1, 0.002, 0} {
		t.Fatalf("light %+v", l)
	}
	if d := l.Color[0] - 250.0/255; d > 1e-6 || d < -1e-6 || l.Color[2] != 0 {
		t.Fatalf("colour %v", l.Color)
	}
	ss.Scene.SetLightGroupAtt1(4, 0.0025)
	ss.Scene.SetLightGroupAtt1(5, 9)
	if sec.Lights[0].Att[1] != 0.0025 {
		t.Fatalf("ATT1 %v", sec.Lights[0].Att)
	}
	// The terrain batches carry the sector name their lights come from.
	for _, b := range ss.Scene.Terrain.Batches {
		if b.SectorName != "" && ss.Scene.SectorByName(b.SectorName) == nil {
			t.Fatalf("terrain sector %q unknown", b.SectorName)
		}
	}
}
