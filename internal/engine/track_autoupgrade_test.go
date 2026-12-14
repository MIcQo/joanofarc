package engine

import (
	"encoding/binary"
	"fmt"
	"reflect"
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// ---- 0x4A95A0 skill auto-upgrade ---------------------------------------------------

func upgradeHost(rows []resources.UpItemRow) *unitsHost {
	return &unitsHost{ents: entities.NewWorldEntities(), std: &resources.STDSet{UpItem: rows}, stdTry: true, strHP: 5, defHP: 4}
}

func upgradeUnit(h *unitsHost, entries []entities.SkillEntry, xp, combo int16, maxHP int32) *entities.Unit {
	rec := h.ents.Units.Add(entities.Unit{})
	u, _ := h.ents.Units.Get(rec)
	u.Recno = int16(rec)
	u.BaseMaxHP, u.HP, u.MaxHP = maxHP, maxHP, maxHP
	u.SyncToRaw()
	binary.LittleEndian.PutUint16(u.Raw[entities.UnitOffXPPoints:], uint16(xp))
	binary.LittleEndian.PutUint16(u.Raw[entities.UnitOffComboPoints:], uint16(combo))
	storeUnitSkills(u, &entities.SkillTable{Entries: entries})
	return u
}

// scriptedRand records every rand(n) argument and returns the scripted values
// (0 once they run out).
type scriptedRand struct {
	args []int
	out  []int
}

func (s *scriptedRand) rand(n int) int {
	s.args = append(s.args, n)
	if len(s.out) == 0 {
		return 0
	}
	v := s.out[0]
	s.out = s.out[1:]
	return v
}

// TestAutoUpgradeSpendsPoolsAndDraws: entries walk from the last; the combo
// kind with a met prerequisite pays +0x12A, the one without does not apply;
// HIT_POINT and STRENGTH pay +0x12C and raise max HP (v, v*STR_HP) and HP;
// NEW_COMBO with taken == slots joins the draw list and the left combo
// points are spent by rand(c) on it.
func TestAutoUpgradeSpendsPoolsAndDraws(t *testing.T) {
	h := upgradeHost([]resources.UpItemRow{
		{Type: "STRENGTH", Para1: "2", Cost: 1},
		{Type: "HIT_POINT", Para1: "10", Cost: 1},
		{Type: "DOWN_ATTACK", Para1: "DA", Cost: 1, Require: "XX"},
		{Type: "NEW_COMBO", Para1: "NC", Cost: 1},
		{Type: "RUSH_ATTACK", Para1: "RA", Cost: 1, Require: "nc"},
	})
	u := upgradeUnit(h, []entities.SkillEntry{
		{Item: 1, Slots: 2}, {Item: 2, Slots: 1}, {Item: 3, Slots: 1},
		{Item: 4, Slots: 1, Taken: 1, Learned: 3}, {Item: 5, Slots: 1},
	}, 3, 4, 100)
	rnd := &scriptedRand{}
	h.autoUpgrade(u, rnd.rand)
	st := unitSkills(u)
	want := []entities.SkillEntry{
		{Item: 1, Slots: 2, Taken: 2}, {Item: 2, Slots: 1, Taken: 1}, {Item: 3, Slots: 1},
		{Item: 4, Slots: 1, Taken: 1, Learned: 6}, {Item: 5, Slots: 1, Taken: 1},
	}
	if !reflect.DeepEqual(st.Entries, want) {
		t.Fatalf("entries %+v want %+v", st.Entries, want)
	}
	if got := []int{entities.UnitXPPoints(u), entities.UnitComboPoints(u)}; got[0] != 0 || got[1] != 0 {
		t.Fatalf("pools xp %d combo %d, want 0 0", got[0], got[1])
	}
	if !reflect.DeepEqual(rnd.args, []int{1, 1, 1}) {
		t.Fatalf("draws %v want [1 1 1]", rnd.args)
	}
	if rdI16(u.Raw[:], offStrength) != 4 {
		t.Fatalf("strength %d want 4", rdI16(u.Raw[:], offStrength))
	}
	// HIT_POINT: 100 -> 110, HP 110, mirror 110; STRENGTH twice: +10 each.
	if u.BaseMaxHP != 130 || u.HP != 130 || u.MaxHP != 110 {
		t.Fatalf("max %d hp %d mirror %d, want 130 130 110", u.BaseMaxHP, u.HP, u.MaxHP)
	}
}

// TestAutoUpgradeDrawScanBound: the draw list is not compacted and is
// scanned only up to the live count, so after the middle slot caps at 10 a
// draw that points past the bound spends nothing (dis 0x4A9841).
func TestAutoUpgradeDrawScanBound(t *testing.T) {
	h := upgradeHost([]resources.UpItemRow{{Type: "NEW_COMBO", Para1: "NC", Cost: 1}})
	u := upgradeUnit(h, []entities.SkillEntry{
		{Item: 1, Slots: 1, Taken: 1}, {Item: 1, Slots: 1, Taken: 1, Learned: 9}, {Item: 1, Slots: 1, Taken: 1},
	}, 0, 3, 50)
	// list = [3, 2, 1]; draw 1 picks slot 1 (entry 2 -> 10, removed);
	// draw 2 r = 1 finds nothing in the first two slots; draw 3 picks entry 3.
	rnd := &scriptedRand{out: []int{1, 1, 0}}
	h.autoUpgrade(u, rnd.rand)
	if !reflect.DeepEqual(rnd.args, []int{3, 2, 2}) {
		t.Fatalf("draws %v want [3 2 2]", rnd.args)
	}
	st := unitSkills(u)
	if l := []int{st.Entries[0].Learned, st.Entries[1].Learned, st.Entries[2].Learned}; !reflect.DeepEqual(l, []int{0, 10, 1}) {
		t.Fatalf("learned %v want [0 10 1]", l)
	}
	if entities.UnitComboPoints(u) != 1 {
		t.Fatalf("combo %d want 1", entities.UnitComboPoints(u))
	}
}

// TestAutoUpgradeDefenseAndStop: DEFENSE adds v to +0x159 and v*DEF_HP to max
// HP; once both pools are below 1 the walk stops, so an earlier NEW_COMBO
// never joins the list and nothing is drawn; ENERGY_POINT only pays.
func TestAutoUpgradeDefenseAndStop(t *testing.T) {
	h := upgradeHost([]resources.UpItemRow{
		{Type: "NEW_COMBO", Para1: "NC", Cost: 1},
		{Type: "DEFENSE", Para1: " 3", Cost: 2},
		{Type: "ENERGY_POINT", Para1: "5", Cost: 1},
	})
	u := upgradeUnit(h, []entities.SkillEntry{{Item: 1, Slots: 1, Taken: 1}, {Item: 2, Slots: 1}, {Item: 3, Slots: 1}}, 3, 0, 40)
	rnd := &scriptedRand{}
	h.autoUpgrade(u, rnd.rand)
	if u.Defense != 3 || u.BaseMaxHP != 52 || u.HP != 52 || u.MaxEnergy != 0 {
		t.Fatalf("defense %d max %d hp %d maxEP %d", u.Defense, u.BaseMaxHP, u.HP, u.MaxEnergy)
	}
	if entities.UnitXPPoints(u) != 0 || len(rnd.args) != 0 {
		t.Fatalf("xp %d draws %v", entities.UnitXPPoints(u), rnd.args)
	}
	if st := unitSkills(u); st.Entries[1].Taken != 1 || st.Entries[2].Taken != 1 {
		t.Fatalf("entries %+v", st.Entries)
	}
}

// TestGarrisonModeFlagsAndUpgradeLive: in SCENARIO_TRAINING_MODE (0x4CD510
// == 2) the garrison leader and member get dword +0x10C = 2; both leave the
// spawner with HP = 0x523320() and, ranking < 4, no affordable attribute
// upgrade left (0x4A95A0 ran).
func TestGarrisonModeFlagsAndUpgradeLive(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 2, true)
	sc := ps.mp.script
	f := garrisonFacility(t, ps)
	lt, ok := sc.utypes.ByCode("FRENCH_LIGHT_INFANTRY_CAPTAIN")
	mt, ok2 := sc.utypes.ByCode("FRENCH_LIGHT_INFANTRY")
	if !ok || !ok2 {
		t.Skip("unit types missing")
	}
	// The mission VM's set_scenario_mode value (runLiveScript has its own VM).
	sc.driver.VM.State().Mode = scenarioTrainingMode
	runLiveScript(t, sc, fmt.Sprintf(`{ INT f
		f = FUNC("search_facility_by_name", "%s")
		FUNC("facility_barrack_add_leader", f, %d, 78, 3, "Test Leader", "Leader")
		FUNC("facility_barrack_add_member", f, %d, 78, 4, 1) }`, f.Name, lt.ID, mt.ID))
	if sc.scenarioMode() != scenarioTrainingMode {
		t.Fatalf("mode %d", sc.scenarioMode())
	}
	runTicks(ps, 3)
	leader := f.g.LeaderRecno
	if leader == 0 {
		t.Fatal("leader not spawned")
	}
	ps.mp.actorByRecno(int32(leader)).pos[0] += 1000
	runTicks(ps, 2)
	n := 0
	for i := 1; i <= sc.ents.Units.Slots(); i++ {
		u, ok := sc.ents.Units.Get(int32(i))
		if !ok || rdI16(u.Raw[:], unitOffGroupID) != 78 {
			continue
		}
		n++
		if rdI32(u.Raw[:], unitOff10C) != 2 {
			t.Fatalf("unit %d +0x10C = %d, want 2", i, rdI32(u.Raw[:], unitOff10C))
		}
		if hp, m := rdI32(u.Raw[:], entities.UnitOffHP), sc.unitsHost.recMaxHP(u); int32(hp) != m {
			t.Fatalf("unit %d HP %d, max %d", i, hp, m)
		}
		if rdI32(u.Raw[:], entities.UnitOffTier) >= 4 {
			continue
		}
		xp := entities.UnitXPPoints(u)
		for _, e := range unitSkills(u).Entries {
			if e.Taken < e.Slots && e.Item >= 1 && e.Item <= len(sc.unitsHost.std.UpItem) {
				r := sc.unitsHost.std.UpItem[e.Item-1]
				if !upIsCombo(upKind(r.Type)) && r.Cost >= 1 && r.Cost <= xp {
					t.Fatalf("unit %d: affordable %s (cost %d, xp %d) left untaken", i, r.Type, r.Cost, xp)
				}
			}
		}
	}
	if n != 2 {
		t.Fatalf("group 78 units %d, want 2", n)
	}
}

// TestGarrisonSpawnUpgradeAndModeFlags runs garrisonSpawn on a synthetic
// mission: the spawned unit levels (0x523190, +3 combo points), then
// 0x4A95A0 spends them on its NEW_COMBO entry with three rand(1) draws on
// the gameplay generator, HP ends at 0x523320(), and in TRAINING mode the
// leader and the member get dword +0x10C = 2; in NORMAL mode it stays 0.
func TestGarrisonSpawnUpgradeAndModeFlags(t *testing.T) {
	for _, mode := range []int{0, scenarioTrainingMode} {
		catalogue := &resources.UnitCatalogue{Units: []resources.UnitDef{{Code: "SCOUT", Raw: map[string]string{"hp": "120"}}}}
		std := &resources.STDSet{
			UpItem:        []resources.UpItemRow{{Type: "NEW_COMBO", Code: "NC", Para1: "NC", Cost: 1}},
			UpgradeTables: map[string][]resources.UpgradeRow{"SCOUT": {{Level: 0, Code: "NC"}}},
		}
		lt := entities.NewLevelTable([]resources.LevelRow{{Level: 1, Experience: 10, SkiPoint: 3}, {Level: 2, Experience: 100}})
		rnd := &scriptedRand{}
		host := &unitsHost{ents: entities.NewWorldEntities(), utypes: entities.BuildUnitTypeTable(catalogue, nil),
			std: std, stdTry: true, Levels: func() *entities.LevelTable { return lt }, DropRand: rnd.rand}
		m, err := newMissionScript("g.sce", func(string) ([]byte, error) { return []byte(`{ init { } }`), nil },
			&world.World{Stages: []*world.Stage{{Size: [2]float32{1000, 1000}}}}, host, 7, nil, func() bool { return false })
		if err != nil {
			t.Fatal(err)
		}
		m.driver.VM.State().Mode = mode
		ps := &playSession{mp: &missionPreview{script: m, ents: m.ents}}
		ut, _ := m.utypes.ByCode("SCOUT")
		f := &liveFacility{Box: [6]float32{0, 0, 0, 100, 100, 0}}
		f.g.Group = 3
		lead := ps.garrisonSpawn(f, ut.ID, 2, -1)
		mem := ps.garrisonSpawn(f, ut.ID, 2, lead)
		if lead == 0 || mem == 0 {
			t.Fatal("spawn failed")
		}
		if !reflect.DeepEqual(rnd.args, []int{1, 1, 1, 1, 1, 1}) {
			t.Fatalf("mode %d: draws %v want six rand(1)", mode, rnd.args)
		}
		for _, rec := range []int{lead, mem} {
			u, _ := m.ents.Units.Get(int32(rec))
			st := unitSkills(u)
			if len(st.Entries) != 1 || st.Entries[0].Learned != 4 || entities.UnitComboPoints(u) != 0 {
				t.Fatalf("unit %d: skills %+v combo %d", rec, st.Entries, entities.UnitComboPoints(u))
			}
			if int32(rdI32(u.Raw[:], entities.UnitOffHP)) != host.recMaxHP(u) {
				t.Fatalf("unit %d: HP %d max %d", rec, rdI32(u.Raw[:], entities.UnitOffHP), host.recMaxHP(u))
			}
			want := 0
			if mode == scenarioTrainingMode {
				want = 2
			}
			if got := rdI32(u.Raw[:], unitOff10C); got != want {
				t.Fatalf("mode %d unit %d: +0x10C = %d want %d", mode, rec, got, want)
			}
		}
	}
}
