package ai

import "testing"

// g5-combat-ai.md section B: type 1 (0x531F90) engages on 0,1,2,8,9,18...
// and no-ops 3,4; type 2 (0x5322C0) engages on 0,3,4 and no-ops 9.
func TestType12RecruitHelpScout(t *testing.T) {
	cases := []struct {
		ai, task int
		engage   bool
	}{
		{AIHumanLightInfantry, TaskRecruitTroop, false}, {AIHumanLightInfantry, TaskHelpTroop, false},
		{AIHumanLightInfantry, TaskScout, true}, {AIHumanLightInfantry, TaskSpecial, true},
		{AIHumanLightGeneral, TaskRecruitTroop, true}, {AIHumanLightGeneral, TaskHelpTroop, true},
		{AIHumanLightGeneral, TaskSpecial, true}, {AIHumanLightGeneral, TaskScout, false},
	}
	for _, c := range cases {
		w := newFake()
		u := w.add(1, &fu{class: 1, task: c.task, rawTask: c.task})
		w.search["E|*"] = 7
		if Dispatch(w, c.ai, 1) != 1 {
			t.Errorf("ai %d task %d must return 1", c.ai, c.task)
		}
		if got := u.mode == ModeAttack; got != c.engage {
			t.Errorf("ai %d task %d: engaged=%v want %v", c.ai, c.task, got, c.engage)
		}
	}
}
