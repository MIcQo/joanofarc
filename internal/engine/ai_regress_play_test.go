package engine

import (
	"math"
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/platform"
)

// Live-path AI regression tests on mission 1 (playtest P1): the real play loop
// (script, AI, combat, movers) is stepped after the intro cut scene.

func heroDist(ps *playSession, a *missionActor) float64 {
	return math.Hypot(float64(a.pos[0]-ps.pos[0]), float64(a.pos[1]-ps.pos[1]))
}

// stepPlay runs n play ticks; walk holds the forward key.
func stepPlay(ps *playSession, n int, walk bool) {
	for i := 0; i < n; i++ {
		if walk {
			ps.feed(keys(platform.KeyUp))
		} else {
			ps.feed(keys())
		}
		dt := int(TickDeltaMS(uint64(ps.Ticks)))
		ps.mp.advanceUnits(dt)
		ps.tick(dt)
	}
}

// actorByType returns the first drawn actor of the unit type.
func actorByType(ps *playSession, typ string) *missionActor {
	for _, a := range ps.mp.actors {
		if en := ps.ai.ents[int(a.recno)]; en != nil && en.typeName == typ {
			return a
		}
	}
	return nil
}

// nearestTeam returns the hostile team leader nearest to the hero and its
// living members (leader included).
func nearestTeam(ps *playSession) []*missionActor {
	var lead *missionActor
	for _, a := range ps.mp.actors {
		if a.nation == 1 && ps.ai.Leader(int(a.recno)) == int(a.recno) && (lead == nil || heroDist(ps, a) < heroDist(ps, lead)) {
			lead = a
		}
	}
	if lead == nil {
		return nil
	}
	var g []*missionActor
	for _, a := range ps.mp.actors {
		if ps.ai.ents[int(a.recno)] != nil && ps.ai.Leader(int(a.recno)) == int(lead.recno) {
			g = append(g, a)
		}
	}
	return g
}

// teamAheadOfHero boots mission 1, plays the intro, moves Jean de Metz out of
// the way and shifts the nearest hostile team (formation kept) to dist units
// ahead of the hero along her facing. The units keep the tasks the S1L1
// scripts gave them (IDLE for the camp troops). It returns the team and its
// leader.
func teamAheadOfHero(t *testing.T, dist float32) (*playSession, []*missionActor, *missionActor) {
	t.Helper()
	_, ps := bootPlay(t, 1, false)
	stepPlay(ps, 400, false) // the intro cut scene locks the controls
	if jean := actorByType(ps, "JEAN_DE_METZ"); jean != nil {
		jean.pos[0] += 4000
		jean.mover = nil
		jean.place()
	}
	g := nearestTeam(ps)
	if len(g) < 2 {
		t.Skip("no hostile team")
	}
	var lead *missionActor
	for _, a := range g {
		if ps.ai.Leader(int(a.recno)) == int(a.recno) {
			lead = a
		}
	}
	rad := float64(ps.heading) * math.Pi / 180
	off := [2]float32{ps.pos[0] + dist*float32(math.Cos(rad)) - lead.pos[0], ps.pos[1] + dist*float32(math.Sin(rad)) - lead.pos[1]}
	for _, a := range g {
		a.pos[0] += off[0]
		a.pos[1] += off[1]
		if nav := ps.mp.stage.Nav; nav != nil {
			a.pos[2] = nav.GroundHeight(a.pos[0], a.pos[1], ps.pos[2])
		}
		a.mover = nil
		a.place()
	}
	ps.ai.syncRecords()
	ps.ai.updateFormation(int(lead.recno), true)
	return ps, g, lead
}

// TestPlayTacticFollowClosesOnHero (symptom 1): the S1L1 tactic events wake a
// camp captain with give_task(captain, "FOLLOW_UNIT", 2, enemy, 0, 0, 0) when
// the hero enters its zone; the captain must close on the hero, not follow
// whatever unit the priority argument names.
func TestPlayTacticFollowClosesOnHero(t *testing.T) {
	t.Parallel()
	ps, _, lead := teamAheadOfHero(t, 900)
	if ps.mp.script == nil {
		t.Skip("no mission script")
	}
	ps.mp.script.unitsHost.GiveTask(int(lead.recno), 10, [5]int{2, ps.ai.hero, 0, 0, 0}, false)
	if got := ps.ai.TaskPara(int(lead.recno), 1); got != ps.ai.hero {
		t.Fatalf("FOLLOW_UNIT p1 = %d, want the hero %d", got, ps.ai.hero)
	}
	d0 := heroDist(ps, lead)
	stepPlay(ps, 300, false)
	if d := heroDist(ps, lead); d > 450 || d > d0-300 {
		t.Errorf("captain did not close on the hero: %.0f -> %.0f", d0, d)
	}
}

// TestPlayStruckIdleUnitWakes (symptom 2): camp troops hold IDLE tasks given
// as give_task(u, "IDLE", 1, 0, 0, 0, 0); a struck unit's IDLE (p1 0) ends at
// its next think during the hit (0x531F90 preamble) and so does its leader's,
// so the team fights instead of standing still.
func TestPlayStruckIdleUnitWakes(t *testing.T) {
	t.Parallel()
	ps, g, lead := teamAheadOfHero(t, 500)
	for _, a := range g {
		if task, p1 := ps.ai.RawTask(int(a.recno)), ps.ai.TaskPara(int(a.recno), 1); task == 7 && p1 != 0 {
			t.Fatalf("rec %d IDLE p1 = %d, want 0 (the 1 is the task priority)", a.recno, p1)
		}
	}
	start := lead.pos
	maxMoved := 0.0 // the leader thinks while an order runs (i60), so it may be back near its start at the end
	attacked := false
	for i := 0; i < 400; i++ {
		in := keys()
		if i < 40 {
			in = keys(platform.KeyUp)
		} else if i%12 == 0 && i < 200 {
			in.KeysPressed[platform.KeyQ] = true // light attacks into the team
		}
		ps.feed(in)
		dt := int(TickDeltaMS(uint64(ps.Ticks)))
		ps.mp.advanceUnits(dt)
		ps.tick(dt)
		maxMoved = math.Max(maxMoved, math.Hypot(float64(lead.pos[0]-start[0]), float64(lead.pos[1]-start[1])))
		if en := ps.ai.ents[int(lead.recno)]; en != nil && en.cur != nil && en.cur.ID == ai.OrderComboAttack {
			attacked = true
		}
	}
	woke := 0
	for _, a := range g {
		if ps.ai.RawTask(int(a.recno)) != 7 {
			woke++
		}
	}
	if woke == 0 {
		t.Fatal("no struck unit left its IDLE task")
	}
	if ps.ai.RawTask(int(lead.recno)) == 7 {
		t.Error("the leader kept its IDLE task after its team was struck")
	}
	// The woken leader fights: it walks toward the struck team or runs a
	// combo attack. Which of the two the AI stream picks first depends on
	// every other unit's draws in the run (the 0x505DD0 / FOLLOW_UNIT rules
	// of i72 7a-7d shift them), so either counts.
	if maxMoved < 100 && !attacked {
		t.Errorf("woken leader moved only %.0f and never attacked", maxMoved)
	}
}

// TestPlayCompanionFollowsHero (symptom 3): Jean de Metz, given FOLLOW_UNIT
// Joan by the S1L1 init script, keeps up with the walking hero.
func TestPlayCompanionFollowsHero(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	stepPlay(ps, 400, false)
	jean := actorByType(ps, "JEAN_DE_METZ")
	if jean == nil {
		t.Skip("no Jean de Metz")
	}
	worst := 0.0
	for i := 0; i < 300; i++ {
		stepPlay(ps, 1, true)
		if i >= 90 {
			worst = math.Max(worst, heroDist(ps, jean))
		}
	}
	stepPlay(ps, 150, false)
	// [H] 500 (was 450): set_unit_ranking(jean, "GENERAL") now gives Jean a
	// team object (0x5089E0, i58 Q8), and a leader's FOLLOW_UNIT runs the
	// engage template 0x534090 instead of 0x5377B0 (FACTS 296), which keeps
	// him a little farther after the stop (460 measured).
	if d := heroDist(ps, jean); worst > 700 || d > 500 {
		t.Errorf("Jean de Metz fell behind: max %.0f while walking, %.0f after the stop", worst, d)
	}
}
