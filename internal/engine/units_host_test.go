package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"testing"

	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/world"
)

// runS1L1Units runs the S1L1 init script for 300 ticks against the engine
// unit host (seeded from the mission population) and digests the trace and
// every live unit record.
func runS1L1Units(t *testing.T, root string) (string, int) {
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	w, err := world.LoadMission(fsys, 1)
	if err != nil {
		t.Fatal(err)
	}
	ents := entities.NewWorldEntities()
	h, err := newUnitsHost(fsys, ents)
	if err != nil {
		t.Fatal(err)
	}
	h.SeedMission(w)
	sc, err := gscript.Load(gscript.ScenarioPath("S1L1"), openCI(root))
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.New()
	vm := gscript.New(sc, gscript.Config{Host: h, Seed: 1, Trace: func(n string, a []gscript.Value) {
		fmt.Fprintln(hash, n, a)
	}})
	for i := 0; i < 300; i++ {
		h.Advance(33)
		vm.Tick()
		if vm.Err != nil {
			t.Fatalf("tick %d: %v", i, vm.Err)
		}
	}
	live := 0
	for n := 1; n <= ents.Units.Slots(); n++ {
		if u, ok := ents.Units.Get(int32(n)); ok {
			u.SyncToRaw()
			hash.Write(u.Raw[:])
			live++
		}
	}
	return hex.EncodeToString(hash.Sum(nil)[:8]), live
}

func TestS1L1InitWithUnitsHost(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	d1, n := runS1L1Units(t, root)
	d2, _ := runS1L1Units(t, root)
	if d1 != d2 {
		t.Errorf("digest differs: %s vs %s", d1, d2)
	}
	if n == 0 {
		t.Error("no units populated")
	}
	t.Logf("%d live units, digest %s", n, d1)
}
