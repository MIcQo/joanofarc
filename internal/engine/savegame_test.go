package engine

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"log/slog"
	"math"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/resources"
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

// TestFreshSaveS1L1: a save of a fresh S1L1 start synthesizes section 3 from
// the .wor and .stg files, validates and carries the live state.
func TestFreshSaveS1L1(t *testing.T) {
	fsys, _ := saveTestFS(t)
	s := bringUp(t, fsys, 1)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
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
	t.Parallel()
	fsys, root := saveTestFS(t)
	for _, c := range []struct {
		file string
		step int
	}{{"Mission1-AutoSave.SAV", 1}, {"Mission2-AutoSave.SAV", 2}, {"joan0000.SAV", 2}} {
		t.Run(c.file, func(t *testing.T) {
			sf := retailSave(t, root, c.file)
			s := bringUp(t, fsys, c.step)
			var gotMinute float32 = -1
			s.setMinute = func(m float32) { gotMinute = m }
			rep, err := s.Load(sf)
			if err != nil {
				t.Fatal(err)
			}
			if want := savecompat.ViewFromCalendar(sf.Sections[0].FixedRecs[0]).Minutes; gotMinute != want {
				t.Errorf("section 1 minute %v after load, save has %v", gotMinute, want)
			}
			if want := savecompat.ViewFromBattle(sf.Sections[3].Battle).PlayMs; uint32(s.playMs(s.m.Clock())) != want {
				t.Errorf("mission play time %d after load, save has %d", s.playMs(s.m.Clock()), want)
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
			must := []int{6, 7, 9, 13} // 8 is compared below with the stale pointers masked
			if len(sf.Sections[11].Throws.Slots) == 0 {
				must = append(must, 12)
			}
			if len(sf.Sections[10].Modify.FreeList) == 0 {
				must = append(must, 10, 11)
			}
			for _, n := range must {
				want := sf.Sections[n-1].Raw
				if n == 10 {
					want = settledItemSection(t, sf.Sections[9].Items)
				}
				if !bytes.Equal(back.Sections[n-1].Raw, want) {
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
	fsys, _ := saveTestFS(t)
	s := bringUp(t, fsys, 1)
	dir := t.TempDir()
	b := newSaveDirBackend(dir, nil)
	b.host = s
	loaded := 0
	b.OnLoaded = func() { loaded++ }

	// Only a missing world file fails a save, and it leaves nothing behind.
	s.worldSrc = func(string) (*savecompat.WorldArraySnapshot, error) {
		return nil, savecompat.ErrWorldSynthUnavailable
	}
	if err := b.Save(-1, "no world"); !errors.Is(err, savecompat.ErrWorldSynthUnavailable) {
		t.Fatalf("Save without section 3: %v", err)
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 0 {
		t.Fatalf("a failed save left files: %v", ents)
	}
	s.worldSrc = nil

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

// maskWorld zeroes what the loader overwrites (docs/ghidra/i12-save-world.md §5).
func maskWorld(sl *savecompat.WorldSlot) {
	e := sl.Elem[:]
	e[1] = 0
	clear(e[0x61:0x72])
	clear(e[0x7A:])
	if sl.Sub != nil {
		clear(sl.Sub[0x18:])
	}
	for i := range sl.Items {
		n := sl.Items[i][:]
		clear(n[0:8])
		n[0x43] = 0
		clear(n[0x54:0x68])
		clear(n[0x6C:])
	}
}

// TestSynthWorldMatchesRetail: section 3 derived from the .wor and .stg files
// equals the retail world array of all three saves in every field the loader
// keeps, and has the retail length.
func TestSynthWorldMatchesRetail(t *testing.T) {
	t.Parallel()
	fsys, root := saveTestFS(t)
	for _, c := range []struct {
		file string
		step int
		size int
	}{{"Mission1-AutoSave.SAV", 1, 555}, {"Mission2-AutoSave.SAV", 2, 729}, {"joan0000.SAV", 2, 729}} {
		t.Run(c.file, func(t *testing.T) {
			ret := retailSave(t, root, c.file)
			s := bringUp(t, fsys, c.step)
			name := s.m.world.Step.WorldFileName
			got, err := s.synthWorld(name)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := savecompat.MarshalWorldSection(got)
			if err != nil {
				t.Fatal(err)
			}
			if len(raw) != c.size || len(ret.Sections[2].Raw) != c.size {
				t.Errorf("section 3 is %d bytes, retail %d, want %d", len(raw), len(ret.Sections[2].Raw), c.size)
			}
			want := ret.Sections[2].World
			if got.Hdr0 != want.Hdr0 || got.Hdr1 != want.Hdr1 || len(got.Slots) != len(want.Slots) {
				t.Fatalf("header %d/%d %d slots, retail %d/%d %d", got.Hdr0, got.Hdr1, len(got.Slots), want.Hdr0, want.Hdr1, len(want.Slots))
			}
			// +0x64 of the retail node is the live count of sector and water handles.
			dir := path.Dir(resources.MapPath(name, ""))
			for n, r := range want.Slots[0].Items {
				stg, err := resources.LoadSTG(fsys, path.Join(dir, cstrOf(r[0x20:0x41])))
				if err != nil {
					t.Fatal(err)
				}
				if c := len(stg.Sectors) + stg.Waters; int(binary.LittleEndian.Uint32(r[0x64:])) != c {
					t.Errorf("node %d: retail handles %d, stg sectors+waters %d", n, binary.LittleEndian.Uint32(r[0x64:]), c)
				}
			}
			for i := range want.Slots {
				g, w := got.Slots[i], want.Slots[i]
				maskWorld(&g)
				maskWorld(&w)
				if g.Elem != w.Elem {
					t.Errorf("element differs:\n got % x\nwant % x", g.Elem[:], w.Elem[:])
				}
				if g.Sub == nil || w.Sub == nil || *g.Sub != *w.Sub {
					t.Error("sub record differs")
				}
				if len(g.Items) != len(w.Items) {
					t.Fatalf("%d nodes, retail %d", len(g.Items), len(w.Items))
				}
				for n := range w.Items {
					if g.Items[n] != w.Items[n] {
						t.Errorf("node %d differs:\n got % x\nwant % x", n, g.Items[n][:], w.Items[n][:])
					}
				}
			}
		})
	}
}

// TestSynthWorldEveryMission: every campaign mission maps to a world that
// synthesizes, with the node counts predicted in i12 §5 (M6 shares M5's world).
func TestSynthWorldEveryMission(t *testing.T) {
	t.Parallel()
	fsys, _ := saveTestFS(t)
	nodes := map[int]int{1: 1, 2: 2, 3: 2, 4: 4, 5: 10, 6: 10, 7: 5, 8: 8}
	size := map[int]int{1: 555, 2: 729, 3: 729, 4: 1077, 5: 2121, 6: 2121, 7: 1251, 8: 1773}
	for n := 1; n <= 8; n++ {
		w, err := world.LoadMission(fsys, n)
		if err != nil {
			t.Fatal(err)
		}
		s := &saveSession{m: &missionScript{unitsHost: &unitsHost{fsys: fsys}}}
		got, err := s.synthWorld(w.Step.WorldFileName)
		if err != nil {
			t.Fatalf("mission %d: %v", n, err)
		}
		raw, err := savecompat.MarshalWorldSection(got)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Slots[0].Items) != nodes[n] || len(raw) != size[n] {
			t.Errorf("mission %d (%s): %d nodes, %d bytes; want %d, %d", n, w.Step.WorldFileName, len(got.Slots[0].Items), len(raw), nodes[n], size[n])
		}
	}
}

func cstrOf(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

// TestFreshSaveVsRetailM1 measures a fresh mission 1 save against the retail
// Mission1-AutoSave.SAV (log only: the retail file was taken some seconds in).
func TestFreshSaveVsRetailM1(t *testing.T) {
	fsys, root := saveTestFS(t)
	ret := retailSave(t, root, "Mission1-AutoSave.SAV")
	s := bringUp(t, fsys, 1)
	out, err := s.SaveBytes(time.Unix(1_700_000_000, 0), "Mission 1 Auto Save", true)
	if err != nil {
		t.Fatal(err)
	}
	back, err := savecompat.ParseSAV(out, savecompat.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var exact, differ []int
	for i := range back.Sections {
		if bytes.Equal(back.Sections[i].Raw, ret.Sections[i].Raw) {
			exact = append(exact, i+1)
		} else {
			differ = append(differ, i+1)
			a, b := back.Sections[i].Raw, ret.Sections[i].Raw
			n := 0
			for k := 0; k < len(a) && k < len(b); k++ {
				if a[k] != b[k] {
					n++
				}
			}
			t.Logf("section %d: %d vs %d bytes, %d differing bytes", i+1, len(a), len(b), n)
		}
	}
	t.Logf("exact %v differing %v", exact, differ)
	g, r := savecompat.ViewFromBattle(back.Sections[3].Battle), savecompat.ViewFromBattle(ret.Sections[3].Battle)
	t.Logf("gold %d vs retail %d", g.Gold, r.Gold)
	gv, _ := savecompat.ViewFromProfile(back.Sections[13].Profiles)
	rv, _ := savecompat.ViewFromProfile(ret.Sections[13].Profiles)
	t.Logf("profile gold %d vs %d", gv.Gold, rv.Gold)
}

func encodeTrigger(t savecompat.Trigger) []byte {
	b, _ := savecompat.MarshalTriggerSection(savecompat.TriggerFromView([]savecompat.Trigger{t}))
	return b
}

// TestStageSoundTriggersMatchRetail: the ambient-sound trigger records derived
// from the node .stg files are byte-identical to the retail ones (M1 WATER_F,
// M2 BLACKSMITH); the animation and script-posted ones are not modelled.
func TestStageSoundTriggersMatchRetail(t *testing.T) {
	fsys, root := saveTestFS(t)
	for n, file := range map[int]string{1: "Mission1-AutoSave.SAV", 2: "Mission2-AutoSave.SAV"} {
		ret := retailSave(t, root, file).Sections[18].Triggers.Recs
		got := bringUp(t, fsys, n).triggers()
		var want [][]byte
		for _, r := range ret {
			if r.Type == 0x1000 {
				want = append(want, encodeTrigger(r))
			}
		}
		var have [][]byte
		for _, g := range got {
			if g.Type == 0x1000 {
				have = append(have, encodeTrigger(g))
			}
		}
		if len(want) == 0 || len(have) != len(want) {
			t.Fatalf("mission %d: %d ambient triggers, retail %d", n, len(have), len(want))
		}
		for i := range want {
			if !bytes.Equal(have[i], want[i]) {
				t.Errorf("mission %d trigger %d:\n got % x\nwant % x", n, i, have[i], want[i])
			}
		}
	}
}

// TestLightStageMatchesRetail: the section 16 stage record built from the
// world .day, common.lgt and common.sca equals the retail record at the clock
// time of the saves (M1 14:11 -> Normal_12, M2 / joan0000 15:00 -> Normal_15).
func TestLightStageMatchesRetail(t *testing.T) {
	t.Parallel()
	fsys, root := saveTestFS(t)
	for _, c := range []struct {
		file string
		n    int
	}{{"Mission1-AutoSave.SAV", 1}, {"Mission2-AutoSave.SAV", 2}, {"joan0000.SAV", 2}} {
		sf := retailSave(t, root, c.file)
		cal := savecompat.ViewFromCalendar(sf.Sections[0].FixedRecs[0])
		s := bringUp(t, fsys, c.n)
		got := s.lightView(cal.Minutes, 0).Stage
		want := sf.Sections[15].FixedRecs[8]
		// The sun direction (+0x15C) is normalized by the original with a
		// reciprocal square root estimate (retail -0.99975586 for -1): equal
		// within 3e-4, every other byte exact.
		for o := 0x15C; o < 0x168; o += 4 {
			g, w := math.Float32frombits(binary.LittleEndian.Uint32(got[o:])), math.Float32frombits(binary.LittleEndian.Uint32(want[o:]))
			if math.Abs(float64(g-w)) > 3e-4 {
				t.Errorf("%s: sun direction %#x: got %v want %v", c.file, o, g, w)
			}
			copy(got[o:o+4], want[o:o+4])
		}
		if !bytes.Equal(got, want) {
			for i := range want {
				if got[i] != want[i] {
					t.Errorf("%s: stage record byte %#x: got %02x want %02x", c.file, i, got[i], want[i])
					break
				}
			}
		}
	}
}

// settledItemSection is the retail section 10 as the original re-saves it
// after a load: the gate fix-up 0x481540 has turned a closing gate (state 2)
// closed and an opening one (3) open [C i31 1.6]; every other byte is kept.
func settledItemSection(t *testing.T, items *savecompat.ItemArraySnapshot) []byte {
	t.Helper()
	cp := &savecompat.ItemArraySnapshot{Slots: make([]savecompat.ItemSlotSnapshot, len(items.Slots))}
	for i, sl := range items.Slots {
		sl.Item.Extra = append([]byte(nil), sl.Item.Extra...)
		if sl.Live && sl.Item.Class == savecompat.ItemClassGate && len(sl.Item.Extra) > gateTailState {
			switch sl.Item.Extra[gateTailState] {
			case 2:
				sl.Item.Extra[gateTailState] = 0
			case 3:
				sl.Item.Extra[gateTailState] = 1
			}
		}
		cp.Slots[i] = sl
	}
	raw, err := savecompat.MarshalItemSection(cp)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// TestSaveArmoryListAndHeldSpeed: list B (B+0x728, the armory registry
// 0x472A90 / 0x4729C0) and the held speed sys+0x48 (DAT_00A500D0) are
// written from live state and list B comes back on a load.
func TestSaveArmoryListAndHeldSpeed(t *testing.T) {
	fsys, _ := saveTestFS(t)
	s := bringUp(t, fsys, 1)
	dir := t.TempDir()
	b := newSaveDirBackend(dir, nil)
	b.host = s
	s.m.ArmoryGot = []uint16{12, 40}
	s.held = func() int16 { return 2 }
	if err := b.Save(-1, "armory"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "joan0000.SAV"))
	if err != nil {
		t.Fatal(err)
	}
	sf, err := savecompat.ParseSAV(raw, savecompat.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if v := savecompat.ViewFromSys(sf.Sections[1].FixedRecs); v.SavedSpeed != 2 {
		t.Fatalf("sys+0x48 = %d, want the held speed 2", v.SavedSpeed)
	}
	if bv := savecompat.ViewFromBattle(sf.Sections[3].Battle); !reflect.DeepEqual(bv.ListB, []uint16{12, 40}) {
		t.Fatalf("list B %v", bv.ListB)
	}
	s.m.ArmoryGot = nil
	if err := b.Load(0); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.m.ArmoryGot, []uint16{12, 40}) || !s.m.armorySeen(40) || s.m.armorySeen(41) {
		t.Fatalf("list B after load %v", s.m.ArmoryGot)
	}
}

// TestHeldSpeedFollowsPause: a pause from a running game stores __ftol of
// the speed in force (0x42F930 callers), a second pause keeps it.
func TestHeldSpeedFollowsPause(t *testing.T) {
	e, _ := newTestEngine(t, DefaultConfig())
	if e.heldSpeed != 1 {
		t.Fatalf("initial held speed %d", e.heldSpeed)
	}
	e.SetSpeed(2.7)
	e.SetPaused(true)
	e.SetSpeed(0)
	if e.heldSpeed != 2 {
		t.Fatalf("held speed %d, want ftol(2.7) = 2", e.heldSpeed)
	}
	e.SetPaused(false)
	if e.Clock.TimeScale != 2.7 {
		t.Fatalf("resume speed %v", e.Clock.TimeScale)
	}
}
