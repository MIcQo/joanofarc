package engine

import (
	"os"
	"path/filepath"
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/world"
)

// TestPopulationMatchesAutosave is the M7 stage-population acceptance check
// (doc 08): populating campaign step 2 (SCENARIO_03, stages S3L1_1 + S3L1_2)
// must give the units of the retail Mission2 autosave, which was written at
// mission start: same slot numbers, positions, headings and nations. The
// autosave's one extra unit (slot 135) is Joan, spawned by the mission script.
func TestPopulationMatchesAutosave(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	raw, err := os.ReadFile(filepath.Join(root, "SAVE", "Mission2-AutoSave.SAV"))
	if err != nil {
		t.Skip("Mission2-AutoSave.SAV not present")
	}
	sf, err := savecompat.ParseSAV(raw, savecompat.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	saved := ImportEntitySnapshots(EntitySnapshots{
		Units: sf.Sections[12].Units, Nations: sf.Sections[6].Nations,
		Facilities: sf.Sections[8].Facilities, Items: sf.Sections[9].Items,
	})

	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	w, err := world.LoadMission(fsys, 2)
	if err != nil {
		t.Fatal(err)
	}
	ents := entities.NewWorldEntities()
	spawns := w.Populate(ents, nil)
	if len(spawns) != 134 || saved.Units.LiveCount() != 135 {
		t.Fatalf("%d spawned, %d live in the save", len(spawns), saved.Units.LiveCount())
	}
	for _, sp := range spawns {
		got, _ := ents.Units.Get(sp.Recno)
		want, ok := saved.Units.Get(sp.Recno)
		if !ok {
			t.Fatalf("slot %d not live in the save", sp.Recno)
		}
		if got.X != want.X || got.Y != want.Y || got.Z != want.Z || got.Heading != want.Heading || got.NationID != want.NationID {
			t.Errorf("slot %d (%s on %s): got (%v, %v, %v) h%v n%d, save (%v, %v, %v) h%v n%d",
				sp.Recno, sp.Placement.UnitFile, sp.Stage.Node.Name,
				got.X, got.Y, got.Z, got.Heading, got.NationID,
				want.X, want.Y, want.Z, want.Heading, want.NationID)
		}
	}
	joan, ok := saved.Units.Get(135)
	if !ok {
		t.Fatal("slot 135 missing")
	}
	t.Logf("134 placements equal autosave slots 1–134; slot 135 (script-spawned) at (%.0f, %.0f, %.0f)", joan.X, joan.Y, joan.Z)
}
