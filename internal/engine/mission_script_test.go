package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/entities"
	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

func TestMissionScriptCompletesObjectiveAfterReplacingActor(t *testing.T) {
	const src = `{
		INT scout INT courier INT replacement INT objective
		init {
			scout = FUNC("add_unit", "SCOUT", "FRENCH")
			FUNC("set_unit_pos", scout, 110, 211, 0)
			courier = FUNC("add_unit", "COURIER", "FRENCH")
			FUNC("set_unit_pos", courier, 120, 221, 0)
			objective = FUNC("add_end_condition")
			WAIT { FUNC("pause_script", 60) }
			FUNC("del_unit", courier)
			replacement = FUNC("add_unit", "GUIDE", "FRENCH")
			FUNC("set_unit_pos", replacement, 132, 243, 0)
			if (FUNC("search_unit_by_code", "GUIDE") == replacement) {
				FUNC("set_end_condition_finish", objective, "WIN")
			}
		}
	}`
	st := &world.Stage{
		Origin: [2]float32{100, 200}, Size: [2]float32{80, 80},
		Units:  []resources.UnitPlacement{{UnitFile: "SCOUT", X: 5, Y: 5}},
		Places: []resources.PlaceDef{{Name: "Rendezvous", X: 42, Y: 53, Width: 12, Length: 13}},
	}
	catalogue := &resources.UnitCatalogue{Units: []resources.UnitDef{
		{Code: "SCOUT", Raw: map[string]string{"hp": "120"}},
		{Code: "COURIER", Raw: map[string]string{"hp": "90"}},
		{Code: "GUIDE", Raw: map[string]string{"hp": "150"}},
	}}
	host := &unitsHost{ents: entities.NewWorldEntities(), utypes: entities.BuildUnitTypeTable(catalogue, nil)}
	paused := false
	m, err := newMissionScript("rendezvous.sce", func(string) ([]byte, error) { return []byte(src), nil },
		&world.World{Stages: []*world.Stage{st}}, host, 7, nil, func() bool { return paused })
	if err != nil {
		t.Fatal(err)
	}
	hero, err := m.selectHero("SCOUT")
	if err != nil {
		t.Fatal(err)
	}
	if hero.X != 110 || hero.Y != 211 || m.playHero != 1 || m.ents.Units.LiveCount() != 2 || m.ents.Places.LiveCount() != 1 {
		t.Fatalf("hero slot = %d, pos = %.0f,%.0f, units = %d, places = %d",
			m.playHero, hero.X, hero.Y, m.ents.Units.LiveCount(), m.ents.Places.LiveCount())
	}
	old := &missionActor{recno: 2, pos: [3]float32{20, 21, 0}}
	mp := &missionPreview{stage: st, ents: m.ents, actors: []*missionActor{old}}
	mp.newActor = func(recno int32, code string) *missionActor {
		u, _ := m.ents.Units.Get(recno)
		x, y := st.ToLocal(u.X, u.Y)
		return &missionActor{recno: recno, unit: resources.UnitDef{Code: code}, pos: [3]float32{x, y, u.Z}}
	}
	ps := &playSession{mp: mp, recno: m.playHero, rts: input.NewRTS()}
	ps.rts.Selected[2] = true
	ps.cb = &combatSim{order: []int{1, 2}, units: map[int]*cunit{2: {rec: 2, act: old}}}
	ps.cb.addUnit = func(recno int, a *missionActor, _ resources.UnitDef, _ bool, _ int16) {
		ps.cb.units[recno] = &cunit{rec: recno, act: a}
		ps.cb.order = append(ps.cb.order, recno)
	}
	clear(m.changes)

	paused = true
	if err := m.tick(500); err != nil {
		t.Fatal(err)
	}
	if m.Clock() != 0 || m.driver.VM.Ticks != 1 {
		t.Fatalf("paused at clock %d on tick %d", m.Clock(), m.driver.VM.Ticks)
	}
	paused = false
	for tick := uint64(0); tick < 10 && m.State().EndCond[0].Finish == 0; tick++ {
		if err := ps.runMissionScript(m, int(TickDeltaMS(tick))); err != nil {
			t.Fatal(err)
		}
	}
	if objective := m.State().EndCond[0]; m.State().EndCount != 1 || objective.Finish != 1 || objective.Enabled == 0 {
		t.Fatalf("objective did not reach WIN within ten ticks: %+v", objective)
	}
	a := mp.actorByRecno(2)
	if a == nil || a == old || a.unit.Code != "GUIDE" || a.pos != [3]float32{32, 43, 0} {
		t.Fatalf("slot 2 did not publish its new actor: %+v", a)
	}
	if ps.cb.get(2).act != a || ps.rts.Selected[2] || m.ents.Units.LiveCount() != 2 {
		t.Fatal("slot 2 retained state from the deleted actor")
	}
}

func TestPlayAuthoredMissionScriptHeadless(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	const scriptName = "rendezvous.sce"
	dir := t.TempDir()
	src := `{
		INT scout INT objective INT lineId
		init {
			scout = FUNC("add_unit", "JOAN_OF_ARC", "FRENCH")
			objective = FUNC("add_end_condition")
			FUNC("set_cut_scene_flag", 1) // the voice starts at the first draw, bars fully on (0x63B5E0)
			lineId = DIALOG("add_dialog", scout, "Follow the path.")
			DIALOG("set_dialog_voice", lineId, "guide.wav")
			WAIT { FUNC("pause_script", 60) }
			FUNC("set_end_condition_finish", objective, "WIN")
		}
	}`
	if err := os.WriteFile(filepath.Join(dir, scriptName), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "guide.wav"), dialogWAV(), 0o600); err != nil {
		t.Fatal(err)
	}
	eng, err := Boot(BootOptions{
		DataDir: root, Override: dir, ConfigPath: filepath.Join(dir, "joa.toml"),
		Headless: true, Mission: 1, Play: true, MissionScript: scriptName,
		Pose: "8200,4950,0,0,25,0,500", NoAI: true,
		FixedTick: true, Time: NewSyntheticTime(), MaxTicks: 60, SimSeed: 1, CosmeticSeed: 2, // 2 s: the bars ramp in first
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	if eng.preview.voice != nil {
		t.Fatal("headless preview initialized native audio")
	}
	dev := eng.Window.(*platform.HeadlessWindow).NullDevice()
	initialTextures := len(dev.Textures)
	fake := platform.NewFakeDevice()
	rt := newAudioRuntime(platform.NewMixer(fake, true), voiceTable{}, nil, nil, nil, rng.New(1), eng.Logger)
	eng.preview.voice = newDialogVoice(rt, eng.FS.ReadFile, eng.Logger)
	if err := eng.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if eng.preview.caption == nil || len(dev.Textures) != initialTextures+1 {
		t.Fatalf("expected one cached caption texture, got %d new textures", len(dev.Textures)-initialTextures)
	}
	ps := eng.preview.play
	m := ps.mp.script
	if len(m.State().Dialogs) == 0 {
		t.Fatal("authored dialog missing")
	}
	m.State().Dialogs = nil // the script closes it (del_dialog / a new dialog)
	eng.Modes.Handler().Render(eng.Window)
	if len(dev.Textures) != initialTextures {
		t.Fatal("caption texture retained after the dialogue closed")
	}
	starts := fake.StartsOf(0)
	if len(starts) != 1 || len(fake.Clips) != 1 || len(fake.Clips[0].Samples) != 1 || fake.Clips[0].Samples[0] != 0x1234 {
		t.Fatalf("mission dialog did not play its authored clip: starts=%v clips=%v", starts, fake.Clips)
	}
	if ps.recno != 1 || m.ents.Units.LiveCount() != 1 || len(ps.mp.actors) != 0 {
		t.Fatalf("hero slot = %d, units = %d, extra actors = %d", ps.recno, m.ents.Units.LiveCount(), len(ps.mp.actors))
	}
	if objective := m.State().EndCond[0]; objective.Finish != 1 {
		t.Fatalf("headless play objective did not reach WIN: %+v", objective)
	}
}
