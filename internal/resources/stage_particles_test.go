package resources

import (
	"os"
	"testing"

	"joanofarc/internal/resources/vfs"
)

// TestLoadStageLightGroups: S1L1 carries RANDOM_ATTENUATION lights in group
// 18 (ATT1 0.002, ModifyRange 0.2, ModifyRate 0.024), so that group is mode
// 1 with min/max = ATT1 -/+ 20 %.
func TestLoadStageLightGroups(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Skip(err)
	}
	gs := LoadStageLightGroups(fsys, "map/scenario1/S1L1")
	if len(gs) == 0 {
		t.Fatal("no light groups")
	}
	var g *StageLightGroup
	for i := range gs {
		if gs[i].ID == 18 {
			g = &gs[i]
		}
	}
	if g == nil || g.Mode != 1 || g.Lights < 2 {
		t.Fatalf("group 18: %+v", g)
	}
	if d := g.Min - 0.0016; d < -1e-7 || d > 1e-7 {
		t.Fatalf("min %v", g.Min)
	}
	if d := g.Max - 0.0024; d < -1e-7 || d > 1e-7 {
		t.Fatalf("max %v", g.Max)
	}
	if g.Speed != 0.024 {
		t.Fatalf("speed %v", g.Speed)
	}
}
