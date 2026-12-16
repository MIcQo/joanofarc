package ui

import (
	"os"
	"testing"

	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

func TestPolemanHUDResources(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("requires game data")
	}
	fs, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	atlas, err := resources.LoadInterfacSet(fs)
	if err != nil {
		t.Fatal(err)
	}
	units, err := resources.LoadUnits(fs)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]string{"ENGLISH_POLEMAN": {"EPOLE", "ENGP"}, "MERCENARY_POLEMAN": {"MPOLE", "MPOLE"}, "MERCENARY_POLEMAN_CAPTAIN": {"MPOLECAP", "MPOLECAP"}}
	for _, u := range units.Units {
		pair, ok := want[u.Code]
		if !ok {
			continue
		}
		delete(want, u.Code)
		for i, s := range []string{PortraitFor(u.Code, nil), TargetIcon(u.Code)} {
			table := []string{"MESSAGE", "TUI"}[i]
			if _, ok := atlas.Sprite(table, s); !ok || s != pair[i] {
				t.Errorf("%s %s got %q want %q", u.Code, table, s, pair[i])
			}
		}
	}
	if len(want) > 0 {
		t.Fatal(want)
	}
}
