package engine

import (
	"fmt"
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/input"
	"joanofarc/internal/rendering"
	"joanofarc/internal/world"
)

func TestMissionDiplomacyUpdatesCombatAndTargeting(t *testing.T) {
	cb, attacker, defender := synthetic(t)
	ps := cb.ps
	ps.pv = &stagePreview{pose: rendering.Pose{PivotX: 65, PivotZ: 40, VDirDeg: 25, Distance: 160}}
	ps.mp.stage = &world.Stage{}
	ps.mp.actors = []*missionActor{attacker.act, defender.act}
	defenderUnit, _ := ps.mp.ents.Units.Get(int32(defender.rec))
	defenderUnit.NationID = defender.nation
	defenderUnit.SyncToRaw()

	host := &unitsHost{ents: ps.mp.ents}
	host.seedNations()
	source := fmt.Sprintf(`{
		init {
			FUNC("set_nation_friendship", "ENGLISH", "FRENCH", 95)
			WAIT { FUNC("pause_script", 60) }
			FUNC("set_relation_status", "ENGLISH", "FRENCH", 4)
			WAIT { FUNC("pause_script", 60) }
			FUNC("set_relation_status", "ENGLISH", "FRENCH", 0)
			WAIT { FUNC("pause_script", 60) }
			FUNC("set_unit_nation", %d, "FRENCH")
		}
	}`, attacker.rec)
	script, err := newMissionScript("truce.sce", func(string) ([]byte, error) { return []byte(source), nil },
		&world.World{}, host, 7, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	ps.mp.script = script
	attackerAI := &aiEnt{rec: attacker.rec, nation: attacker.nation, target: defender.rec}
	defenderAI := &aiEnt{rec: defender.rec, nation: defender.nation}
	rt := &aiRuntime{ps: ps, cb: cb, ents: map[int]*aiEnt{attacker.rec: attackerAI, defender.rec: defenderAI}}
	rts := input.NewRTS()
	rts.Selected[ps.recno] = true

	checkTargeting := func(hostile, controllable bool, wantTask int) {
		t.Helper()
		wantTarget := 0
		if hostile {
			wantTarget = defender.rec
		}
		for _, filter := range []string{ai.FilterEnemy, ai.FilterTarget} {
			if filter == ai.FilterEnemy {
				// The 'E' keep pre-pass does not re-check hostility (i44 Q2/Q5),
				// so the scan's hostility test is exercised from no target; the
				// search then writes its result to the target "T" reads.
				attackerAI.target = 0
			}
			if got := rt.Search(attacker.rec, filter, 100); got != wantTarget {
				t.Errorf("AI filter %s: got %d, want %d", filter, got, wantTarget)
			}
		}
		units, _ := ps.screenPick(&input.Frame{})
		for _, unit := range units {
			if int(unit.Recno) == attacker.rec {
				order, ok := rts.Order(input.Pick{Unit: &unit}, false)
				if !ok || order.Task != wantTask || unit.Friendly != controllable {
					t.Errorf("RTS unit %+v got order %+v, want task %d and controllable=%v", unit, order, wantTask, controllable)
				}
				return
			}
		}
		t.Fatal("RTS target missing from projected units")
	}
	advance := func() {
		t.Helper()
		if err := script.tick(100); err != nil {
			t.Fatal(err)
		}
	}
	tryHits := func() {
		attacker.sw = &swing{action: 0x1C, hit: swingHS(0, 100), dmg: 2}
		attacker.action = 0x1C
		cb.tick(33)
		cb.arrowHit(&shot{shooter: attacker.rec}, defender)
	}

	checkTargeting(true, false, input.TaskRTSAttackUnit) // Friendship leaves hostility in place.
	advance()
	checkTargeting(false, false, input.TaskRTSMoveTo)
	tryHits()
	if cb.Hits != 0 || cb.ArrowHits != 0 {
		t.Fatalf("truce allowed damage: %d melee hits and %d arrow hits", cb.Hits, cb.ArrowHits)
	}

	advance()
	checkTargeting(true, false, input.TaskRTSAttackUnit)
	tryHits()
	if cb.Hits != 1 || cb.ArrowHits != 1 {
		t.Fatalf("hostilities did not resume: %d melee hits and %d arrow hits", cb.Hits, cb.ArrowHits)
	}

	defender.hp, defender.action = 50, 0
	advance()
	checkTargeting(false, true, input.TaskRTSMoveTo)
	tryHits()
	if cb.Hits != 1 || cb.ArrowHits != 1 {
		t.Fatalf("same-nation damage: %d melee hits and %d arrow hits", cb.Hits, cb.ArrowHits)
	}
}
