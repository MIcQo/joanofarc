package engine

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/world"
)

// scriptedMission starts the script-driven population (SeedMission, then the
// script's first pass) of the campaign step whose script is base.
func scriptedMission(t *testing.T, base string) (*world.World, *missionScript) {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var w *world.World
	for n := 1; n <= 8 && w == nil; n++ {
		mw, err := world.LoadMission(fsys, n)
		if err == nil && mw.Step != nil && strings.EqualFold(resources.ScriptBaseName(mw.Step.ScriptFileName), base) {
			w = mw
		}
	}
	if w == nil {
		t.Fatalf("no campaign step runs %s", base)
	}
	host, err := newUnitsHost(fsys, entities.NewWorldEntities())
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	m, err := newMissionScript("script/scenario/"+base+".sce", fsys.ReadFile, w, host, 1, log, nil)
	if err != nil {
		t.Fatal(err)
	}
	return w, m
}

func mapUnitCount(w *world.World) int {
	n := 0
	for _, st := range w.Stages {
		n += len(st.Units)
	}
	return n
}

// i8 Q1: S1L1.uni has 71 CreateUnit blocks (recnos 1..71 in file order), the
// init block's add_unit then yields Joan 72 and Jean 73, set_main_character
// makes 72 the hero.
func TestScriptPopulationS1L1(t *testing.T) {
	w, m := scriptedMission(t, "S1L1")
	if n := mapUnitCount(w); n != 71 {
		t.Fatalf("S1L1 map units = %d, want 71", n)
	}
	if live := m.ents.Units.LiveCount(); live != 73 {
		t.Fatalf("live units = %d, want 73", live)
	}
	if m.State().Main[1] != 72 || m.MainUnit() != 72 {
		t.Fatalf("hero recno = %d / %d, want 72", m.State().Main[1], m.MainUnit())
	}
	if got := m.SearchUnitByCode("JOAN_OF_ARC"); got != 72 {
		t.Fatalf("JOAN_OF_ARC = %d, want 72", got)
	}
	if got := m.SearchUnitByCode("JEAN_DE_METZ"); got != 73 {
		t.Fatalf("JEAN_DE_METZ = %d, want 73", got)
	}
	hero, err := m.selectHero("JOAN_OF_ARC")
	if err != nil || hero.Recno != 72 {
		t.Fatalf("selectHero = %v, %v", hero, err)
	}
	u1, _ := m.ents.Units.Get(1)
	if u1.Raw[0x102] != 1 {
		t.Fatalf("map unit +0x102 = %d, want 1", u1.Raw[0x102])
	}
	jean, _ := m.ents.Units.Get(73)
	if jean.Raw[0x102] != 1 || hero.Raw[0x102] != 0 {
		t.Fatalf("+0x102: jean %d hero %d, want 1 and 0 (set_main_character clears it)", jean.Raw[0x102], hero.Raw[0x102])
	}
	if m.State().PlayerNation != int(hero.NationID) || hero.NationID == 0 {
		t.Fatalf("player nation %d, hero nation %d", m.State().PlayerNation, hero.NationID)
	}
	// The map units keep the file order of the .uni: the first stage's first
	// placement is recno 1.
	first := w.Stages[0].Units[0]
	if got := unitCode(m, u1); !strings.EqualFold(got, first.UnitFile) {
		t.Fatalf("recno 1 = %s, want %s", got, first.UnitFile)
	}
}

// The script-driven population is the map-object population plus whatever the
// script creates: no map unit is lost and the numbering is unchanged. This is
// why a mission with a script runs script-driven by default.
func TestScriptPopulationKeepsMapUnits(t *testing.T) {
	t.Parallel()
	for _, base := range []string{"S1L1", "S3L1"} {
		w, m := scriptedMission(t, base)
		maps := mapUnitCount(w)
		live := m.ents.Units.LiveCount()
		if live < maps {
			t.Errorf("%s: script-driven population has %d units, the map-object path %d", base, live, maps)
		}
		pop := entities.NewWorldEntities()
		w.Populate(pop, nil)
		for rec := int32(1); rec <= int32(pop.Units.Slots()); rec++ {
			a, _ := pop.Units.Get(rec)
			b, ok := m.ents.Units.Get(rec)
			if !ok || a.NationID != b.NationID {
				t.Errorf("%s: recno %d differs between the paths (script: live=%v)", base, rec, ok)
				break
			}
		}
		t.Logf("%s: map-object path %d units, script-driven %d (hero %d)", base, maps, live, m.State().Main[1])
	}
}

func TestParkUnitFeedsIsUnitParked(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	h, err := newUnitsHost(fsys, entities.NewWorldEntities())
	if err != nil {
		t.Fatal(err)
	}
	u := h.AddUnit("JOAN_OF_ARC", "english")
	pl := h.ents.Places.Add(entities.Place{})
	p, _ := h.ents.Places.Get(pl)
	putU32(p.Raw[:], 0xC2, 2)
	putU32(p.Raw[:], 0xC6, f32bits(50))
	putU32(p.Raw[:], 0xC6+4, f32bits(60))
	putU32(p.Raw[:], 0x15E+4, f32bits(0))
	h.SetUnitPos(u, 50, 60, 0)
	h.SetUnitDir(u, 0)
	if !h.ParkUnit(int(pl), 1, u) {
		t.Fatal("ParkUnit refused")
	}
	up, _ := h.ents.Units.Get(int32(u))
	up.SyncToRaw()
	if getU16(up.Raw[:], 4) != uint16(pl) || getU16(up.Raw[:], 6) != 1 {
		t.Fatalf("unit +4/+6 = %d/%d", getU16(up.Raw[:], 4), getU16(up.Raw[:], 6))
	}
}

func getU16(b []byte, o int) uint16 { return uint16(b[o]) | uint16(b[o+1])<<8 }

// A mission with a script plays script-driven by default; NoMissionScript
// (-no-mission-script) is the map-object fallback.
func TestPlayDefaultsToMissionScript(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	for _, c := range []struct {
		noScript bool
		scripted bool
		units    int
	}{{false, true, 73}, {true, false, 71}} {
		eng, err := Boot(BootOptions{
			ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
			DataDir:    root, Headless: true, Width: 640, Height: 480,
			Mission: 1, Play: true, Scheme: "K", NoAI: true, SimSeed: 7, CosmeticSeed: 7,
			NoMissionScript: c.noScript,
		})
		if err != nil {
			t.Fatal(err)
		}
		ps := eng.preview.play
		if (ps.mp.script != nil) != c.scripted {
			t.Errorf("noScript=%v: script-driven = %v, want %v", c.noScript, ps.mp.script != nil, c.scripted)
		}
		if live := ps.mp.ents.Units.LiveCount(); live < c.units {
			t.Errorf("noScript=%v: %d live units, want at least %d", c.noScript, live, c.units)
		}
		if c.scripted && ps.recno != 72 {
			t.Errorf("hero recno %d, want 72", ps.recno)
		}
		eng.Close()
	}
}
