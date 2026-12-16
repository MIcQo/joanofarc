package engine

import (
	"strings"
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/ui"
)

// TestMission1TerritoryLiberationClearsAlarm reproduces the Mission 1 failure
// mode where liberating "de la belle ombre" (S1L1_tactic.sce:522
// set_territory_nation("de la belle ombre", "French")) left the territory's
// intrusion flag (+0x46) stuck on true because territory_ping.go,
// minimap_play.go and audio_play.go never synced the terr:<recno>:flag46 = 0
// reset written by set_territory_nation (0x65F850).
func TestMission1TerritoryLiberationClearsAlarm(t *testing.T) {
	_, ps := bootPlay(t, 1, false)
	stepPlay(ps, 400, false) // clear intro cutscene so S1L1_tactic main loop runs
	sc := ps.scriptHost()
	if sc == nil {
		t.Fatal("missing mission script")
	}

	// Move Joan inside "de la belle ombre" (circle (12000, 14000), r=1000).
	ps.pos = [3]float32{12000, 14000, ps.mp.stage.Nav.GroundHeight(12000, 14000, 100)}
	ps.syncPose()

	// Step enough ticks for round-robin 0x4E4BB0 to visit territory 1 ("de la belle ombre").
	for i := 0; i < 4 && (len(ps.mm.pings.st) == 0 || !ps.mm.pings.st[0].Intruded); i++ {
		ps.tick(33)
	}
	if len(ps.mm.pings.st) == 0 || !ps.mm.pings.st[0].Intruded {
		t.Fatalf("precondition: expected de la belle ombre to be intruded while English-owned; st=%+v", ps.mm.pings.st)
	}
	if got := ps.mm.pings.active(ps.mm.clock); len(got) == 0 {
		t.Fatal("precondition: expected active minimap ping while English territory is intruded")
	}
	if _, _, war := ps.heroPlace(); !war {
		t.Fatal("precondition: expected heroPlace war=true while in English territory")
	}

	// Kill all English units inside Camp 1 Place (x: 10808..13189, y: 12238..15068)
	// so S1L1_tactic.sce fires set_territory_nation("de la belle ombre", "French").
	hero := ps.heroCU()
	for _, rec := range ps.cb.order {
		cu := ps.cb.units[rec]
		if cu == nil || !ps.cb.alive(cu) || !ps.cb.hostile(hero, cu) {
			continue
		}
		p := ps.cb.pos(cu)
		if p[0] >= 10800 && p[0] <= 13200 && p[1] >= 12200 && p[1] <= 15100 {
			cu.hp, cu.flag = 0, 0
			ps.cb.syncRecord(cu)
			ps.cb.onDeath(cu, hero)
		}
	}

	// Advance until the script captures Camp 1 Place and transfers "de la belle ombre" to French (2).
	captured := false
	for i := 0; i < 10; i++ {
		ps.tick(33)
		if sc.Side().N[territoryKey(1)] == 2 {
			captured = true
			break
		}
	}
	if !captured {
		t.Fatalf("precondition: S1L1_tactic did not capture de la belle ombre (terr:1:nation=%d)", sc.Side().N[territoryKey(1)])
	}

	// Immediately after set_territory_nation (0x65F850 clears +0x46 = 0):
	// both heroPlace() and minimap fill must see Intruded == false and 0 pings,
	// even before the round-robin cursor visits territory 1 again.
	if _, _, war := ps.heroPlace(); war {
		t.Fatal("heroPlace war stayed true after liberating de la belle ombre")
	}
	var mm ui.MinimapModel
	ps.mm.fill(ps, &mm, nil) // nil assets returns early; sync via active check below
	ps.mm.pings.syncFlag46(sc.Side())
	if ps.mm.pings.st[0].Intruded {
		t.Fatal("territory 1 Intruded flag stayed true after set_territory_nation")
	}
	if pings := ps.mm.pings.active(ps.mm.clock); len(pings) != 0 {
		t.Fatalf("expected 0 minimap pings immediately after liberation, got %+v", pings)
	}

	// Even on the very next tick (when round-robin visits territory 2, Orleans),
	// territory 1 must not re-raise a ping.
	ps.mm.pings.cursor = 2
	ps.tick(33)
	if ps.mm.pings.st[0].Intruded {
		t.Fatal("territory 1 Intruded flag became true again while no enemy is inside")
	}
	if pings := ps.mm.pings.active(ps.mm.clock); len(pings) != 0 {
		t.Fatalf("expected 0 minimap pings on tick after liberation, got %+v", pings)
	}

	// Re-intrusion: if a live hostile English unit enters liberated de la belle ombre,
	// 0x4E4BB0 must detect it and raise a fresh ping.
	for _, rec := range ps.cb.order {
		cu := ps.cb.units[rec]
		if cu == nil || cu.act == nil || !ps.cb.alive(cu) || !ps.cb.hostile(hero, cu) {
			continue
		}
		cu.act.pos[0], cu.act.pos[1] = 12000, 14000
		cu.act.mover = nil
		cu.act.place()
		if ur, ok := sc.ents.Units.Get(int32(rec)); ok {
			ur.X, ur.Y = 12000, 14000
			ur.SyncToRaw()
		}
		break
	}
	ps.mm.pings.cursor = 1
	ps.tick(33)
	if !ps.mm.pings.st[0].Intruded {
		t.Fatal("expected real enemy re-intrusion into liberated de la belle ombre to set Intruded")
	}
	if pings := ps.mm.pings.active(ps.mm.clock); len(pings) != 1 || pings[0].Owner != 2 {
		t.Fatalf("expected 1 French-owned ping on re-intrusion, got %+v", pings)
	}
}

// TestMission1KillXPValues reproduces the Mission 1 failure mode where
// unit.res Level (+0x199) was never copied to unit +0x124 in initUnit
// (0x4F8550 l.244-250), leaving add_unit heroes and UnitLevel:1 .UNI enemies
// at level 0 so killXP (0x7C6E39: exp * vLevel) evaluated to 0 and clamped to
// minKillXP = 10 instead of 40/50/100/200 XP.
func TestMission1KillXPValues(t *testing.T) {
	_, ps := bootPlay(t, 1, false)
	sc := ps.scriptHost()
	if sc == nil {
		t.Fatal("missing mission script")
	}

	// 1. Heroes spawned via add_unit (Joan, Jean) must have Level == 1 (from unit.res).
	heroRec, ok := sc.ents.Units.Get(ps.recno)
	if !ok {
		t.Fatal("missing hero unit record")
	}
	if got := entities.UnitLevel(heroRec); got != 1 {
		t.Fatalf("Joan initial level = %d, want 1 (0x4F8550 copies type +0x199)", got)
	}

	// 2. Every live unit in S1L1 must have Level >= 1.
	for rec := int32(1); int(rec) <= sc.ents.Units.Slots(); rec++ {
		u, ok := sc.ents.Units.Get(rec)
		if !ok {
			continue
		}
		if lvl := entities.UnitLevel(u); lvl < 1 {
			t.Fatalf("unit recno=%d has level %d, want >= 1", rec, lvl)
		}
	}

	// 3. Check actual kill XP awarded by combatSim.onDeath for S1L1 enemy types/levels:
	//    - english_light_infantry (exp=50) lvl 1 -> 50 XP, lvl 2 -> 100 XP
	//    - english_light_infantry_captain (exp=100) lvl 1 -> 100 XP, lvl 2 -> 200 XP
	//    - english_archer (exp=40) lvl 1 -> 40 XP, lvl 2 -> 80 XP
	type wantCase struct {
		code  string
		level int
		xp    int
		seen  bool
	}
	cases := []*wantCase{
		{code: "ENGLISH_LIGHT_INFANTRY", level: 1, xp: 50},
		{code: "ENGLISH_LIGHT_INFANTRY", level: 2, xp: 100},
		{code: "ENGLISH_LIGHT_INFANTRY_CAPTAIN", level: 1, xp: 100},
		{code: "ENGLISH_LIGHT_INFANTRY_CAPTAIN", level: 2, xp: 200},
		{code: "ENGLISH_ARCHER", level: 1, xp: 40},
		{code: "ENGLISH_ARCHER", level: 2, xp: 80},
	}

	hero := ps.heroCU()
	var lastXP int
	ps.cb.grantXP = func(rec, xp int) {
		if rec == hero.rec {
			lastXP = xp
		}
	}
	ps.cb.hitCombo = 0
	heroRec.Raw[entities.UnitOffCritFlag] = 0

	for _, rec := range ps.cb.order {
		cu := ps.cb.units[rec]
		if cu == nil || cu.rec == hero.rec {
			continue
		}
		ur, ok := sc.ents.Units.Get(int32(rec))
		if !ok {
			continue
		}
		lvl := entities.UnitLevel(ur)
		code := strings.ToUpper(cu.code)
		for _, tc := range cases {
			if tc.seen || code != tc.code || lvl != tc.level {
				continue
			}
			lastXP = 0
			cu.hp, cu.flag = 0, 0
			ps.cb.onDeath(cu, hero)
			if lastXP != tc.xp {
				t.Errorf("%s lvl %d (exp=%d): kill XP = %d, want %d", tc.code, tc.level, cu.exp, lastXP, tc.xp)
			}
			tc.seen = true
		}
	}
	for _, tc := range cases {
		if !tc.seen {
			t.Errorf("did not find %s lvl %d in S1L1", tc.code, tc.level)
		}
	}

	// 4. Verify unit.res Level >= 2 (ALENCON_2 has Level: 3) initializes both +0x124 = 3
	//    and +0x126 = levelTable.Rec(2).Experience (0x4F8550 l.244-250).
	alRec := sc.AddUnit("ALENCON_2", "FRENCH")
	if alRec == 0 {
		t.Fatal("AddUnit(ALENCON_2) returned 0")
	}
	al, ok := sc.ents.Units.Get(int32(alRec))
	if !ok {
		t.Fatal("missing ALENCON_2 record")
	}
	if got := entities.UnitLevel(al); got != 3 {
		t.Fatalf("ALENCON_2 level = %d, want 3", got)
	}
	r2, ok := sc.levelTable().Rec(2)
	if !ok {
		t.Fatal("missing level 2 row in STD.SET")
	}
	if int(al.XP) != r2.Experience {
		t.Fatalf("ALENCON_2 XP = %d, want rec(2).Experience = %d", al.XP, r2.Experience)
	}
}
