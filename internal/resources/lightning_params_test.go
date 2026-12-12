package resources

import (
	"os"
	"testing"

	"joanofarc/internal/resources/vfs"
)

// TestLightningParamsFromInstall: the nine {WEFFECTS} LG_* keys of the
// shipped GAMEPLAY.RES (i40 5.3).
func TestLightningParamsFromInstall(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	g, err := LoadGameplay(fsys, false)
	if err != nil {
		t.Fatal(err)
	}
	want := LightningParams{MinDist: 1500, Range: 800, MinH: 200, MaxH: 250, Life: 300, Flash: 150, Interval: 100, Var: 0.6, Gamma: 2.0}
	if g.Lightning != want {
		t.Fatalf("lightning = %+v, want %+v", g.Lightning, want)
	}
}
