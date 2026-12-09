package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"testing"

	"joanofarc/internal/entities"
	fscript "joanofarc/internal/format/script"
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

// TestEngineSiegeCrewAttach drives the attach built-ins against the engine
// host with the real TREBUCHET type (three F slots in unit.res): a fresh
// engine is crewless, crew moved onto its slots makes is_all_attached 1.
func TestEngineSiegeCrewAttach(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	ents := entities.NewWorldEntities()
	h, err := newUnitsHost(fsys, ents)
	if err != nil {
		t.Fatal(err)
	}
	tid := h.UnitTypeID("TREBUCHET")
	ti := h.UnitTypeInfo(tid)
	if len(ti.Attach) != 3 || ti.Attach[0].Mask != 2 || ti.Kind != 10 {
		t.Fatalf("trebuchet type info %+v", ti)
	}
	eng := h.AddUnit("TREBUCHET", "ENGLISH")
	var crew [3]int
	for i := range crew {
		crew[i] = h.AddUnit("ENGLISH_ARCHER", "ENGLISH")
		if r := h.Rec(gscript.TabUnit, crew[i]); r != nil {
			putU16(r, 0x215, 1) // an action the crew may leave (0x508AB0)
			h.Touch(gscript.TabUnit, crew[i])
		}
	}
	src := fmt.Sprintf(`{ INT before INT a INT b INT c INT all INT male
		before = FUNC("is_all_attached", %[1]d, "F")
		a = FUNC("move_and_attach_unit", %[2]d, %[1]d, "F")
		b = FUNC("move_and_attach_unit", %[3]d, %[1]d, "F")
		c = FUNC("move_and_attach_unit", %[4]d, %[1]d, "F")
		all = FUNC("is_all_attached", %[1]d, "F")
		male = FUNC("is_all_attached", %[1]d, "M") }`, eng, crew[0], crew[1], crew[2])
	sc, err := fscript.Parse([]byte(src), "crew", func(string) ([]byte, error) { return nil, os.ErrNotExist })
	if err != nil {
		t.Fatal(err)
	}
	vm := gscript.New(sc, gscript.Config{Host: h, Seed: 1, Unimpl: func(id int, name string) { t.Errorf("unimplemented %s", name) }})
	vm.Tick()
	if vm.Err != nil {
		t.Fatal(vm.Err)
	}
	for k, want := range map[string]int{"before": 0, "a": 1, "b": 1, "c": 1, "all": 1, "male": 1} {
		if v, _ := vm.Var(k); v.I != want {
			t.Errorf("%s = %d, want %d", k, v.I, want)
		}
	}
}
