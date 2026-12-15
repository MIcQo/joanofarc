package engine

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/rendering"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/world"
)

// TestLoadRestoresHeldSpeed: the section 2 reader 0x476990 reads the saved
// speed +0x48 back and 0x41EA60 ends with SetSpeed(1.0), so after a load the
// held speed is the saved one and the game resumes at 1.
func TestLoadRestoresHeldSpeed(t *testing.T) {
	fsys, _ := saveTestFS(t)
	s := bringUp(t, fsys, 1)
	dir := t.TempDir()
	b := newSaveDirBackend(dir, nil)
	b.host = s
	s.held = func() int16 { return 2 }
	if err := b.Save(-1, "held"); err != nil {
		t.Fatal(err)
	}
	e, _ := newTestEngine(t, DefaultConfig())
	e.SetSpeed(2)
	e.SetPaused(true) // the load page: held 2 from the running game
	e.heldSpeed = 0
	s.loadSys = e.loadSysSpeed
	if err := b.Load(0); err != nil {
		t.Fatal(err)
	}
	if e.heldSpeed != 2 {
		t.Fatalf("held speed after load %d, want the saved 2", e.heldSpeed)
	}
	e.SetPaused(false)
	if e.Clock.TimeScale != 1 {
		t.Fatalf("speed after the load page closes %v, want 1 (0x41EA60 SetSpeed(1.0))", e.Clock.TimeScale)
	}
	// A load into a running game sets the speed to 1 at once.
	e.SetSpeed(2)
	e.loadSysSpeed(savecompat.SysView{SavedSpeed: 0})
	if e.Clock.TimeScale != 1 || e.heldSpeed != 0 {
		t.Fatalf("running load: speed %v held %d", e.Clock.TimeScale, e.heldSpeed)
	}
}

// TestObjectiveTextSkipMission6: the enable insert 0x707400 leaves the new
// front entry's text length, kind and time alone when the campaign mission is
// 6 and the scenario stage value is 1 (dis 0x7074E4 / 0x707501).
func TestObjectiveTextSkipMission6(t *testing.T) {
	fsys, _ := saveTestFS(t)
	s := bringUp(t, fsys, 1)
	ws := s.m.State()
	ws.EndLog = []gscript.EndOp{
		{Add: true, Recno: 1},
		{Recno: 1, On: false, Clock: 10},
		{Recno: 1, On: true, Clock: 500, Stage: 1},
	}
	if len(ws.EndCond) == 0 {
		t.Skip("no end conditions")
	}
	ws.EndCond[0].Desc = "objective"
	s.shadow.HudSet = false
	got := s.objectives(600)
	s.mission = 6
	skip := s.objectives(600)
	if reflect.DeepEqual(got.Recs, skip.Recs) {
		t.Fatal("mission 6 / stage 1 wrote the same record as mission 1")
	}
	var o savecompat.ObjectiveList
	o.Add(1)
	o.SetEnabledText(1, false, 0, 10, true)
	o.SetEnabledText(1, true, 10, 500, false)
	if o.TextLen[0] != 0 || o.Time[0] != 0 || o.Recno[0] != 1 {
		t.Fatalf("skip wrote text %d time %d recno %d", o.TextLen[0], o.Time[0], o.Recno[0])
	}
	// Any other stage value writes them.
	ws.EndLog[2].Stage = 2
	if again := s.objectives(600); !reflect.DeepEqual(again.Recs, got.Recs) {
		t.Fatal("mission 6 / stage 2 differs from the written form")
	}
}

// TestSetTerritoryNationByName: set_territory_nation names the territory
// (0x65F850 -> 0x4E4B20 stricmp on the record name), so the owner lands on the
// sorted recno that section 18 writes.
func TestSetTerritoryNationByName(t *testing.T) {
	fsys, _ := saveTestFS(t)
	s := bringUp(t, fsys, 3)
	defs := s.territoryOrder()
	if len(defs) < 2 {
		t.Skip("mission without territories")
	}
	last := len(defs)
	name := defs[last-1].Name
	if got := s.m.TerritoryRecno(name); got != last {
		t.Fatalf("TerritoryRecno(%q) = %d, want %d", name, got, last)
	}
	runLiveScript(t, s.m, fmt.Sprintf(`{ FUNC("set_territory_nation", "%s", "Neutral") }`, name))
	terr := s.territories()
	if terr[last-1].Owner != -1 {
		t.Fatalf("owner of %q = %d, want -1 (Neutral)", name, terr[last-1].Owner)
	}
	if v, ok := s.m.Side().N[territoryKey(0)]; ok {
		t.Fatalf("a name wrote recno 0 (%d)", v)
	}
	runLiveScript(t, s.m, `{ FUNC("set_territory_nation", "no such place", "Neutral") }`)
	if _, ok := s.m.Side().N[territoryKey(0)]; ok {
		t.Fatal("an unknown name wrote a territory")
	}
}

// TestInteractFlagsInUnitRecord: set_can_interact_flag / set_interact_stage
// write the unit's +0x2E9 / +0x2E7, so section 13 carries them.
func TestInteractFlagsInUnitRecord(t *testing.T) {
	fsys, _ := saveTestFS(t)
	s := bringUp(t, fsys, 1)
	var u int32
	s.m.ents.Units.ForEachLive(func(r int32, _ *entities.Unit) {
		if u == 0 {
			u = r
		}
	})
	runLiveScript(t, s.m, fmt.Sprintf(`{ FUNC("set_can_interact_flag", %d, 1) FUNC("set_interact_stage", %d, 7) }`, u, u))
	rec, _ := s.m.ents.Units.Get(u)
	if rdI16(rec.Raw[:], 0x2E9) != 1 || rdI16(rec.Raw[:], 0x2E7) != 7 {
		t.Fatalf("+0x2E9 %d +0x2E7 %d", rdI16(rec.Raw[:], 0x2E9), rdI16(rec.Raw[:], 0x2E7))
	}
	raw, err := s.SaveBytes(time.Unix(1_700_000_000, 0), "flags", false)
	if err != nil {
		t.Fatal(err)
	}
	sf, err := savecompat.ParseSAV(raw, savecompat.ParseOptions{UnitKLookup: crewKLookup(s.m.utypes)})
	if err != nil {
		t.Fatal(err)
	}
	got := sf.Sections[12].Units.Slots[u-1].Unit.Raw
	if rdI16(got[:], 0x2E9) != 1 || rdI16(got[:], 0x2E7) != 7 {
		t.Fatal("section 13 lacks the interact flag / stage")
	}
}

// TestCrewArraysRoundTrip: a siege engine's +0x378 / +0x37C arrays are
// written as 2*K longs (0x47DBE0) and come back on a load (0x47DE30).
func TestCrewArraysRoundTrip(t *testing.T) {
	fsys, _ := saveTestFS(t)
	for n := 1; n <= 8; n++ {
		s := bringUp(t, fsys, n)
		var engine int32
		k := 0
		s.m.ents.Units.ForEachLive(func(r int32, u *entities.Unit) {
			if engine == 0 {
				if c := unitCrewCount(s.m.utypes, u.Raw[:]); c > 0 {
					engine, k = r, c
				}
			}
		})
		if engine == 0 {
			continue
		}
		a := &gscript.AttachSlots{Occ: make([]int, k), Res: make([]int, k)}
		a.Occ[0], a.Res[k-1] = 5, -1
		s.m.Side().Attach = map[int]*gscript.AttachSlots{int(engine): a}
		dir := t.TempDir()
		b := newSaveDirBackend(dir, crewKLookup(s.m.utypes))
		b.host = s
		if err := b.Save(-1, "crew"); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(filepath.Join(dir, "joan0000.SAV"))
		if err != nil {
			t.Fatal(err)
		}
		sf, err := parseLoadableSAV(raw, crewKLookup(s.m.utypes))
		if err != nil {
			t.Fatal(err)
		}
		longs := sf.Sections[12].Units.Slots[engine-1].Unit.KLongs
		if len(longs) != 2*k || longs[0] != 5 || int32(longs[2*k-1]) != -1 {
			t.Fatalf("mission %d unit %d: crew longs %v (K %d)", n, engine, longs, k)
		}
		s.m.Side().Attach = nil
		if err := b.Load(0); err != nil {
			t.Fatal(err)
		}
		got := s.m.Side().Attach[int(engine)]
		if got == nil || got.Occ[0] != 5 || got.Res[k-1] != -1 {
			t.Fatalf("crew after load %+v", got)
		}
		return
	}
	t.Skip("no mission starts with a siege engine")
}

// TestTriggersFollowStream: section 19 lists the start nodes' stage triggers,
// then in post order the script GATE posts and the nodes the stream loaded
// later (each load re-posts the node's .stg triggers).
func TestTriggersFollowStream(t *testing.T) {
	fsys, _ := saveTestFS(t)
	s := bringUp(t, fsys, 1)
	st := s.m.world.Stages[0]
	one := s.streamTriggers([]*world.Stage{st}, func(name string) int {
		return s.freshEntities().slotByName[strings.ToLower(name)]
	})
	if len(one) == 0 {
		t.Skip("stage without triggers")
	}
	ws := s.m.State()
	ws.Triggers = nil
	clock := s.m.Clock()
	s.m.noteStreamIn(st) // the start stream
	ws.Triggers = append(ws.Triggers, gscript.UIEvent{Kind: "GATE_TRIGGER", Clock: clock + 1000, Args: []int{3, 1000}})
	s.m.noteStreamIn(st) // walked away and back: posted again
	got := s.triggers()
	if len(got) != 2*len(one)+1 {
		t.Fatalf("%d triggers, want %d", len(got), 2*len(one)+1)
	}
	if got[len(one)].Type != savecompat.TriggerGate {
		t.Fatalf("record %d type %#x, want the gate post between the two node loads", len(one), got[len(one)].Type)
	}
	// A load clears the node log; later loads append to the saved list.
	if _, err := s.Load(retailSaveOrSkip(t, 1)); err != nil {
		t.Fatal(err)
	}
	base := len(s.triggers())
	s.m.noteStreamIn(st)
	if n := len(s.triggers()); n != base+len(one) {
		t.Fatalf("after load and a node load: %d, want %d", n, base+len(one))
	}
}

// retailSaveOrSkip reads the retail autosave of mission n.
func retailSaveOrSkip(t *testing.T, n int) *savecompat.SAVFile {
	t.Helper()
	_, root := saveTestFS(t)
	return retailSave(t, root, fmt.Sprintf("Mission%d-AutoSave.SAV", n))
}

// TestLoadClearsMinimapMarks: 0x41EA60 -> 0x70E1D0 clears the way point and
// vision-area flags of the minimap object.
func TestLoadClearsMinimapMarks(t *testing.T) {
	ws := &gscript.WorldState{WayPoints: map[int]gscript.WayPoint{1: {X: 1}}, Vision: map[int]gscript.VisionArea{2: {Kind: "rect"}}}
	resetTransient(ws)
	if len(ws.WayPoints) != 0 || len(ws.Vision) != 0 || ws.WayPoints == nil || ws.Vision == nil {
		t.Fatalf("way points %v vision %v", ws.WayPoints, ws.Vision)
	}
}

// TestSaveLogsSkippedRecords: the save writes its gap report (the stage
// records a fresh section 9 / 10 left out) to the mission log.
func TestSaveLogsSkippedRecords(t *testing.T) {
	fsys, _ := saveTestFS(t)
	s := bringUp(t, fsys, 1)
	var buf bytes.Buffer
	s.m.log = slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	f := s.freshEntities()
	f.Skipped = append(f.Skipped, "class TEST probe")
	if _, err := s.SaveBytes(time.Unix(1_700_000_000, 0), "gaps", false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "class TEST probe") {
		t.Fatalf("log %q", buf.String())
	}
}

// TestWeatherRecordSaveLoad: section 16 record 10 carries the live weather
// blend (deltas, remaining minutes, rate) and a load hands it back to the
// light controller (0x41EA60 copies it into light +0x32C).
func TestWeatherRecordSaveLoad(t *testing.T) {
	fsys, _ := saveTestFS(t)
	s := bringUp(t, fsys, 1)
	live := rendering.WeatherRecord{Delta: [8]float32{0.5, 0.25, 0.125, 1.0 / 6, 0.01, 0.02, 0.03, 0.04}, Left: 30, Rate: 0.7}
	s.lightRec = func() (rendering.WeatherRecord, bool) { return live, true }
	var got rendering.WeatherRecord
	s.setLightRec = func(r rendering.WeatherRecord) { got = r }
	s.m.State().Misc.RealStart = s.m.Clock() - 2*freshSaveMs // past the first-frame save
	raw, err := s.SaveBytes(time.Unix(1_700_000_000, 0), "rain", false)
	if err != nil {
		t.Fatal(err)
	}
	sf, err := savecompat.ParseSAV(raw, savecompat.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if w := savecompat.WeatherBlendOf(sf.Sections[15].FixedRecs[10]); rendering.WeatherRecord(w) != live {
		t.Fatalf("saved record %+v", w)
	}
	if _, err := s.Load(sf); err != nil {
		t.Fatal(err)
	}
	if got != live {
		t.Fatalf("restored %+v, want %+v", got, live)
	}
	// After the load the live blend replaces the loaded record on the next save.
	live.Left = 10
	raw, err = s.SaveBytes(time.Unix(1_700_000_100, 0), "rain2", false)
	if err != nil {
		t.Fatal(err)
	}
	sf, err = savecompat.ParseSAV(raw, savecompat.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if w := savecompat.WeatherBlendOf(sf.Sections[15].FixedRecs[10]); w.Left != 10 {
		t.Fatalf("after load the record is the loaded one: %+v", w)
	}
}

// TestLoadRestreamPostsOnce: a load re-streams the live nodes around the
// loaded hero (0x41EA60 -> 0x547630) and posts their .stg triggers once; the
// stream's next frames find those nodes loaded and post nothing more.
func TestLoadRestreamPostsOnce(t *testing.T) {
	for _, n := range []int{1, 2, 4} {
		t.Run(fmt.Sprint("mission", n), func(t *testing.T) { loadRestreamOnce(t, n) })
	}
}

func loadRestreamOnce(t *testing.T, mission int) {
	eng, ps, hud := bootHUD(t, mission)
	sc := ps.mp.script
	if ps.mp.stream == nil || len(ps.mp.stream.nodes) < 2 && mission != 1 {
		t.Skip("no multi-node live stream")
	}
	// Leave only the hero's node loaded, as after walking in from elsewhere:
	// the load must load the others in the box and post them once.
	for _, nd := range ps.mp.stream.nodes {
		if nd.stage != ps.mp.stage {
			ps.mp.stream.unload(nd)
		}
	}
	s := hud.saveSess(sc, ps)
	raw, err := s.SaveBytes(time.Unix(1_700_000_000, 0), "restream", false)
	if err != nil {
		t.Fatal(err)
	}
	sf, err := parseLoadableSAV(raw, crewKLookup(sc.utypes))
	if err != nil {
		t.Fatal(err)
	}
	saved := len(sf.Sections[18].Triggers.Recs)
	if _, err := s.Load(sf); err != nil {
		t.Fatal(err)
	}
	after := len(s.triggers())
	if after <= saved {
		t.Fatalf("load posted no re-stream triggers: %d -> %d", saved, after)
	}
	for i := 0; i < 5; i++ {
		eng.StepFrame(33 * time.Millisecond)
	}
	if len(sc.streamPosts) != 0 {
		t.Fatalf("the stream posted %d node loads again after the load", len(sc.streamPosts))
	}
	if n := len(s.triggers()); n != after {
		t.Fatalf("section 19 grew from %d to %d after the load", after, n)
	}
}
