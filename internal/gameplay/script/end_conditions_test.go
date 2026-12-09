package script

import "testing"

func goal(w *WorldState, typ int, finish int) *EndCondition {
	w.EndCond[w.EndCount] = EndCondition{Type: typ, Finish: finish, Enabled: 1, DescSet: true}
	w.EndCount++
	return &w.EndCond[w.EndCount-1]
}

// 0x471620: rewards once on WIN, the win holds for DelayBeforeWin, then the
// result becomes 1, type-3 goals turn WIN and unmet bonus goals turn LOSE.
func TestEndConditionsWin(t *testing.T) {
	w := NewWorldState()
	w.DelayBeforeWin = 1000
	main := goal(w, EndPrimary, 0)
	main.GoldAward, main.ExpAward = 500, 40
	bonus := goal(w, EndBonus, 0)
	forced := goal(w, EndForced, 0)
	var xp []int
	award := func(n int) { xp = append(xp, n) }

	w.UpdateEndConditions(100, award)
	if w.WinSince != 0 || w.Result != 0 {
		t.Fatal("won with an open primary goal")
	}
	main.Finish = 1
	w.UpdateEndConditions(200, award)
	w.UpdateEndConditions(300, award)
	if w.Gold != 500 || len(xp) != 1 || xp[0] != 40 || w.WinSince != 200 {
		t.Fatalf("gold %d xp %v since %d", w.Gold, xp, w.WinSince)
	}
	w.UpdateEndConditions(1199, award)
	if w.Result != 0 {
		t.Fatal("won before the delay")
	}
	w.Cut.Active = true
	w.UpdateEndConditions(1300, award)
	if w.Result != 0 {
		t.Fatal("won during a cut scene")
	}
	w.Cut = CutScene{}
	w.UpdateEndConditions(1400, award)
	if w.Result != ResultWon || !w.MissionOver || forced.Finish != 1 || bonus.Finish != 2 {
		t.Fatalf("result %d over %v forced %d bonus %d", w.Result, w.MissionOver, forced.Finish, bonus.Finish)
	}
	if len(w.Events) == 0 || w.Events[len(w.Events)-1].Kind != "MISSION_WIN" {
		t.Fatalf("events %+v", w.Events)
	}
}

func TestEndConditionsLoseAndLimit(t *testing.T) {
	w := NewWorldState()
	goal(w, EndPrimary, 1)
	goal(w, EndFail, 2)
	w.UpdateEndConditions(10, nil)
	if w.Result != ResultLost || w.WinSince != 0 {
		t.Fatalf("result %d since %d", w.Result, w.WinSince)
	}
	// Finished records are inert once the result is set.
	w.UpdateEndConditions(5000, nil)
	if w.Result != ResultLost || w.MissionOver {
		t.Fatal("lost mission changed")
	}

	w = NewWorldState()
	w.GameTimeLimit = [2]int{100, 100}
	w.AdvanceTimers(60)
	if w.Result != 0 {
		t.Fatal("limit expired early")
	}
	w.AdvanceTimers(60)
	if w.Result != ResultLost {
		t.Fatal("time limit did not lose the mission")
	}
}
