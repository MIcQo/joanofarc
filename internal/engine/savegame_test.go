package engine

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/world"
)

func saveTestFS(t *testing.T) (*vfs.FS, string) {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	return fsys, root
}

// bringUp starts campaign mission n headless: units, script, first tick.
func bringUp(t *testing.T, fsys *vfs.FS, n int) *saveSession {
	t.Helper()
	w, err := world.LoadMission(fsys, n)
	if err != nil {
		t.Fatal(err)
	}
	host, err := newUnitsHost(fsys, entities.NewWorldEntities())
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	m, err := newMissionScript(gscript.ScenarioPath(w.Step.ScriptFileName), fsys.ReadFile, w, host, 1, log, nil)
	if err != nil {
		t.Fatal(err)
	}
	for tick := uint64(0); tick < 5; tick++ { // the first driver tick sets stage 1
		if err := m.tick(int(TickDeltaMS(tick))); err != nil {
			t.Fatal(err)
		}
	}
	s, err := newSaveSession(m, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func retailSave(t *testing.T, root, name string) *savecompat.SAVFile {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, "SAVE", name))
	if err != nil {
		t.Skip(err)
	}
	sf, err := savecompat.ParseSAV(b, savecompat.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return sf
}

// TestStageNamesMatchRetail: the stage record strings the engine writes come
// from the scenario step and equal the ones in the retail saves.
func TestStageNamesMatchRetail(t *testing.T) {
	fsys, root := saveTestFS(t)
	for n, file := range map[int]string{1: "Mission1-AutoSave.SAV", 2: "Mission2-AutoSave.SAV"} {
		s := bringUp(t, fsys, n)
		ret := savecompat.ViewFromBattle(retailSave(t, root, file).Sections[3].Battle)
		got := s.battleView()
		if got.Mission != ret.Mission {
			t.Errorf("mission %d vs retail %d", got.Mission, ret.Mission)
		}
		g, r := got.Stages[0], ret.Stages[0]
		g.Bits, r.Bits, g.Value, r.Value, g.Title, r.Title, g.Subtitle, r.Subtitle = [4]uint32{}, [4]uint32{}, 0, 0, "", "", "", ""
		if g != r {
			t.Errorf("mission %d stage record\n got %+v\nwant %+v", n, g, r)
		}
		// Objectives defined by the _des script: strings, types, rewards.
		if len(got.EndConds) != len(ret.EndConds) {
			t.Fatalf("mission %d: %d end conditions, retail %d", n, len(got.EndConds), len(ret.EndConds))
		}
		for i := range got.EndConds {
			g, r := got.EndConds[i], ret.EndConds[i]
			// Enabled/Finish are runtime state (scripts toggle them); the rest is the _des definition.
			if g.Type != r.Type || g.Desc != r.Desc || g.Link != r.Link || g.LinkSet != r.LinkSet || g.Gold != r.Gold || g.Exp != r.Exp {
				t.Errorf("mission %d objective %d\n got %+v\nwant %+v", n, i+1, g, r)
			}
		}
	}
}

// TestTerritoriesMatchRetail: the .ter mapping reproduces the retail records
// (owners excluded when the script sets them).
func TestTerritoriesMatchRetail(t *testing.T) {
	fsys, root := saveTestFS(t)
	for n, file := range map[int]string{1: "Mission1-AutoSave.SAV", 2: "Mission2-AutoSave.SAV"} {
		s := bringUp(t, fsys, n)
		ret := retailSave(t, root, file).Sections[17].Territory
		got := savecompat.TerritoryFromView(s.territories())
		if len(got.Recs) != len(ret.Recs) {
			t.Fatalf("mission %d: %d territories, retail %d", n, len(got.Recs), len(ret.Recs))
		}
		for i := range ret.Recs {
			r := ret.Recs[i]
			r.ZeroResidue()
			g := got.Recs[i]
			if g.Owner != r.Owner {
				t.Logf("mission %d territory %d (%s): owner %d, retail %d (runtime ownership is not modelled)", n, i+1, g.ScrName[:4], g.Owner, r.Owner)
				g.Owner = r.Owner
			}
			if gb, rb := encodeTerritory(g), encodeTerritory(r); !bytes.Equal(gb, rb) {
				t.Errorf("mission %d territory %d (%s): bytes differ", n, i+1, g.ScrName[:4])
			}
		}
	}
}

func encodeTerritory(t savecompat.Territory) []byte {
	b, _ := savecompat.MarshalTerritorySection(&savecompat.TerritorySnapshot{Recs: []savecompat.Territory{t}})
	return b
}

// TestFreshSaveS1L1: a save of a fresh S1L1 start fails with the section 3
// error until a recipe exists; with the retail template injected it validates
// and carries the live state.
func TestFreshSaveS1L1(t *testing.T) {
	fsys, root := saveTestFS(t)
	s := bringUp(t, fsys, 1)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if _, err := s.SaveBytes(now, "Mission 1 Auto Save", true); !errors.Is(err, savecompat.ErrWorldSynthUnavailable) ||
		!strings.Contains(err.Error(), "section 3 synthesis not available") {
		t.Fatalf("without a recipe: %v", err)
	}
	// Test-only: the retail template of the same world.
	s.shadow.World = retailSave(t, root, "Mission1-AutoSave.SAV").Sections[2].World
	out, err := s.SaveBytes(now, "Mission 1 Auto Save", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := savecompat.ValidateSAV(out, savecompat.ParseOptions{}); err != nil {
		t.Fatal(err)
	}
	sf, err := savecompat.ParseSAV(out, savecompat.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	bv := savecompat.ViewFromBattle(sf.Sections[3].Battle)
	if bv.Mission != 1 || bv.Stage != 1 || bv.HeroesAvailable || bv.Stages[0].Value < 1 || bv.Stages[0].Script != "S1L1" {
		t.Errorf("battle view %+v", bv)
	}
	if got := sf.Sections[12].Units.Slots; len(got) != s.m.ents.Units.Slots() {
		t.Errorf("%d unit slots saved, %d live", len(got), s.m.ents.Units.Slots())
	}
	if sf.Header.MissionNumber != 1 || sf.Header.AutoSaveFlag != 1 || sf.Header.SaveName() != "Mission 1 Auto Save" {
		t.Errorf("header %+v", sf.Header)
	}
	if name := savecompat.AutoSaveFileName("", int(bv.Mission)); name != "Mission1-AutoSave.SAV" {
		t.Error(name)
	}
	// Section 11 is the index over the live items, with the slots patched into section 10.
	m := sf.Sections[10].Modify
	for slot, ms := range m.Slots {
		if got := int(sf.Sections[9].Items.Slots[ms.ID-1].Item.Raw[2]); got != slot+1 {
			t.Fatalf("item %d slot %d, indexed at %d", ms.ID, got, slot+1)
		}
	}
	// The saved profile of a new game: gold 100, no command points (the live
	// ones are in section 15), nobody in the roster.
	if pv, _ := savecompat.ViewFromProfile(sf.Sections[13].Profiles); pv.Gold != 100 || pv.CommandPoints != 0 || len(pv.Characters) != 0 {
		t.Errorf("profile %+v", pv)
	}
}

// TestRetailLoadThenResave loads each retail save into a headless mission,
// checks the load rules (init does not duplicate, _des does not duplicate
// objectives) and re-saves: every non-world section is equal to the retail
// bytes or differs only in the listed fields.
func TestRetailLoadThenResave(t *testing.T) {
	fsys, root := saveTestFS(t)
	for _, c := range []struct {
		file string
		step int
	}{{"Mission1-AutoSave.SAV", 1}, {"Mission2-AutoSave.SAV", 2}, {"joan0000.SAV", 2}} {
		t.Run(c.file, func(t *testing.T) {
			sf := retailSave(t, root, c.file)
			s := bringUp(t, fsys, c.step)
			rep, err := s.Load(sf)
			if err != nil {
				t.Fatal(err)
			}
			retUnits := sf.Sections[12].Units
			live := 0
			for _, sl := range retUnits.Slots {
				if sl.Live {
					live++
				}
			}
			if rep.Units != live {
				t.Fatalf("%d units after load, save has %d", rep.Units, live)
			}
			if rep.EndCountBefore != rep.EndCountAfter || rep.EndCountAfter != len(sf.Sections[3].Battle.Objs) {
				t.Errorf("end conditions %d -> %d, save has %d: _des must not add records after a load", rep.EndCountBefore, rep.EndCountAfter, len(sf.Sections[3].Battle.Objs))
			}
			// Re-save right after the load, before any tick changes the state.
			out, err := s.SaveBytes(time.Unix(1_700_000_000, 0), sf.Header.SaveName(), sf.Header.AutoSaveFlag != 0)
			if err != nil {
				t.Fatal(err)
			}
			// init{} re-runs on the next tick and must not recreate anything.
			unitsBefore, itemsBefore := s.m.ents.Units.LiveCount(), s.m.ents.Items.LiveCount()
			stageBefore := s.m.driver.VM.State().Stage
			for tick := uint64(0); tick < 3; tick++ {
				if err := s.m.tick(int(TickDeltaMS(tick))); err != nil {
					t.Fatal(err)
				}
			}
			if u := s.m.ents.Units.LiveCount(); u != unitsBefore {
				t.Errorf("init after load changed the unit count %d -> %d", unitsBefore, u)
			}
			if it := s.m.ents.Items.LiveCount(); it != itemsBefore {
				t.Errorf("init after load changed the item count %d -> %d", itemsBefore, it)
			}
			if got := s.m.driver.VM.State().Stage; got != stageBefore || got < 1 {
				t.Errorf("stage value %d -> %d", stageBefore, got)
			}
			back, err := savecompat.ParseSAV(out, savecompat.ParseOptions{})
			if err != nil {
				t.Fatal(err)
			}
			var exact, differing []int
			for i := range back.Sections {
				if bytes.Equal(back.Sections[i].Raw, sf.Sections[i].Raw) {
					exact = append(exact, i+1)
				} else {
					differing = append(differing, i+1)
				}
			}
			t.Logf("byte-exact sections %v; differing %v", exact, differing)
			// Always exact after a load: world (template), nations, places,
			// facilities, units, news. Items/modify/throws exact unless the
			// retail file carries history holes.
			must := []int{3, 6, 7, 9, 13} // 8 is compared below with the stale pointers masked
			if len(sf.Sections[11].Throws.Slots) == 0 {
				must = append(must, 12)
			}
			if len(sf.Sections[10].Modify.FreeList) == 0 {
				must = append(must, 10, 11)
			}
			for _, n := range must {
				if !bytes.Equal(back.Sections[n-1].Raw, sf.Sections[n-1].Raw) {
					t.Errorf("section %d is not byte-exact after load+save", n)
				}
			}
			// Places: the loader zeroes the stale pointers, so retail compares after ZeroStale.
			pa, pb := sf.Sections[7].Places, back.Sections[7].Places
			for i := range pa.Slots {
				if pa.Slots[i].Live {
					pa.Slots[i].Place.ZeroStale()
				}
			}
			if x, y := ok2(savecompat.MarshalPlaceSection(pa)), ok2(savecompat.MarshalPlaceSection(pb)); !bytes.Equal(x, y) {
				t.Error("section 8 differs after load+save beyond the stale pointers")
			}
			// Profile: view equal (the heap pointers inside P are not state).
			va, _ := savecompat.ViewFromProfile(sf.Sections[13].Profiles)
			vb, _ := savecompat.ViewFromProfile(back.Sections[13].Profiles)
			if !reflect.DeepEqual(va, vb) {
				t.Errorf("profile differs: %+v vs %+v", va.Name, vb.Name)
			}
			// Territories: equal after the residue is zeroed on the retail side.
			for i := range sf.Sections[17].Territory.Recs {
				r := sf.Sections[17].Territory.Recs[i]
				r.ZeroResidue()
				if !bytes.Equal(encodeTerritory(r), encodeTerritory(back.Sections[17].Territory.Recs[i])) {
					t.Errorf("territory %d differs after load+save", i+1)
				}
			}
			// Section 4: state fully modelled by the live objects is equal in
			// the view; only the load/clock dependent fields may differ.
			a, b := savecompat.ViewFromBattle(sf.Sections[3].Battle), savecompat.ViewFromBattle(back.Sections[3].Battle)
			a.StartClock, b.StartClock, a.PlayMs, b.PlayMs, a.TotalPlayMs, b.TotalPlayMs = 0, 0, 0, 0, 0, 0
			a.AutoSavePending, b.AutoSavePending = false, false
			for i := range a.Stages {
				a.Stages[i].Subtitle, b.Stages[i].Subtitle = "", "" // retail text is lost by the writer bug
			}
			if !reflect.DeepEqual(a, b) {
				va, vb := reflect.ValueOf(a), reflect.ValueOf(b)
				for i := 0; i < va.NumField(); i++ {
					if !reflect.DeepEqual(va.Field(i).Interface(), vb.Field(i).Interface()) {
						t.Errorf("section 4 field %s differs after load+save: %v -> %v", va.Type().Field(i).Name, va.Field(i).Interface(), vb.Field(i).Interface())
					}
				}
			}
			// Message log: same entries, same current mission.
			if !reflect.DeepEqual(savecompat.ViewFromMessageLog(sf.Sections[19].Messages), savecompat.ViewFromMessageLog(back.Sections[19].Messages)) {
				t.Error("message log differs after load+save")
			}
			// Territories: owners come from the save through the side state.
			ra, rb := sf.Sections[17].Territory, back.Sections[17].Territory
			for i := range ra.Recs {
				if ra.Recs[i].Owner != rb.Recs[i].Owner {
					t.Errorf("territory %d owner %d -> %d", i+1, ra.Recs[i].Owner, rb.Recs[i].Owner)
				}
			}
		})
	}
}

func TestLoadRefusesOtherMission(t *testing.T) {
	fsys, root := saveTestFS(t)
	s := bringUp(t, fsys, 1)
	if _, err := s.Load(retailSave(t, root, "Mission2-AutoSave.SAV")); !errors.Is(err, ErrSaveMission) {
		t.Fatalf("err = %v", err)
	}
}

func ok2(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}

// TestSaveBackendEndToEnd drives the save menu's backend over a headless
// mission: manual and auto naming, the auto slot protection, the section 3
// error without a file, and a load that restores the saved world.
func TestSaveBackendEndToEnd(t *testing.T) {
	fsys, root := saveTestFS(t)
	s := bringUp(t, fsys, 1)
	dir := t.TempDir()
	b := newSaveDirBackend(dir)
	b.host = s
	loaded := 0
	b.OnLoaded = func() { loaded++ }

	if err := b.Save(-1, "no recipe"); !errors.Is(err, savecompat.ErrWorldSynthUnavailable) {
		t.Fatalf("Save without section 3: %v", err)
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 0 {
		t.Fatalf("a failed save left files: %v", ents)
	}
	s.shadow.World = retailSave(t, root, "Mission1-AutoSave.SAV").Sections[2].World

	if err := b.Save(-1, "first"); err != nil {
		t.Fatal(err)
	}
	if err := b.Save(-1, "second"); err != nil {
		t.Fatal(err)
	}
	if err := b.AutoSave(1); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"joan0000.SAV", "joan0001.SAV", "Mission1-AutoSave.SAV"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	slots := b.Slots()
	if len(slots) != 3 {
		t.Fatalf("%d slots", len(slots))
	}
	for i, sl := range slots {
		if sl.Auto {
			if sl.Name != "Mission 1 Auto Save" || sl.Mission != 1 {
				t.Errorf("auto slot %+v", sl)
			}
			if err := b.Save(i, "overwrite"); err == nil {
				t.Error("an auto-save slot must not be overwritten")
			}
		}
	}
	// Change the world, load the manual save back.
	unitsAtSave := s.m.ents.Units.LiveCount()
	s.m.ents.Units.Delete(int32(s.m.ents.Units.Slots()))
	for i, sl := range b.Slots() {
		if sl.Name == "first" {
			if err := b.Load(i); err != nil {
				t.Fatal(err)
			}
		}
	}
	if loaded != 1 || s.m.ents.Units.LiveCount() != unitsAtSave {
		t.Errorf("load restored %d units, saved %d (OnLoaded %d)", s.m.ents.Units.LiveCount(), unitsAtSave, loaded)
	}
	if err := (&saveDirBackend{}).Load(0); err == nil {
		t.Error("no host: load must fail")
	}
}

// TestLoadClearsTransientState: a cut-scene or modal open before the load must
// not survive it (0x41EA60 resets the controller and cut-scene object).
func TestLoadClearsTransientState(t *testing.T) {
	fsys, root := saveTestFS(t)
	s := bringUp(t, fsys, 1)
	ws := s.m.State()
	ws.Cut.Active, ws.Cut.Busy, ws.Brief.Open, ws.Buy.Open = true, true, true, true
	ws.Dialogs = append(ws.Dialogs, gscript.Dialog{ID: 99, Text: "stale"})
	if _, err := s.Load(retailSave(t, root, "Mission1-AutoSave.SAV")); err != nil {
		t.Fatal(err)
	}
	if ws.Cut.Active || ws.Cut.Busy || ws.Brief.Open || ws.Buy.Open || len(ws.Dialogs) != 0 {
		t.Errorf("transient state survived the load: %+v %+v", ws.Cut, ws.Brief)
	}
}

// TestPlacesMatchRetailLayout compares the places the port seeds for S1L1 with
// section 8 of the retail autosave (recno, name, owner, box). Differences are
// reported, not asserted: the builtins read the port's layout (seedPlaces).
func TestPlacesMatchRetailLayout(t *testing.T) {
	fsys, root := saveTestFS(t)
	s := bringUp(t, fsys, 1)
	got := exportPlaces(s.m.ents.Places, s.m.ents.Units)
	ret := retailSave(t, root, "Mission1-AutoSave.SAV").Sections[7].Places
	live := 0
	for _, sl := range ret.Slots {
		if sl.Live {
			live++
		}
	}
	t.Logf("places: port %d slots, retail %d slots (%d live)", len(got.Slots), len(ret.Slots), live)
	diffs := 0
	for i := 0; i < len(got.Slots) && i < len(ret.Slots); i++ {
		g, r := got.Slots[i], ret.Slots[i]
		if g.Live != r.Live {
			diffs++
			continue
		}
		if !g.Live {
			continue
		}
		if name := string(bytes.TrimRight(g.Place.Raw[5:0x25], "\x00")); name != string(bytes.TrimRight(r.Place.Raw[5:0x25], "\x00")) {
			diffs++
			if diffs <= 3 {
				t.Logf("place %d: port name %q, retail %q (name is at +5; retail byte +4 = %d, the port leaves it 0)", i+1, bytes.TrimRight(g.Place.Raw[5:0x25], "\x00"), bytes.TrimRight(r.Place.Raw[5:0x25], "\x00"), r.Place.Raw[4])
			}
		}
	}
	t.Logf("%d places differ from retail by name/liveness (port layout, not changed here)", diffs)
}
