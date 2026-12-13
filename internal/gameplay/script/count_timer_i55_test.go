package script

import "testing"

// 0x4CD5D0 [i55 Q6]: the count timers skip cut scenes and the ended mission;
// the time limit runs in cut scenes; the same game time gives the same count
// at 2 ms and 33 ms updates.
func TestCountTimerGatesI55(t *testing.T) {
	w := NewWorldState()
	w.Cut.Active = true
	w.GameTimeLimit = [2]int{1000, 1000}
	w.AdvanceTimers(100)
	if w.CountTime[0] != 0 || w.GameTimeLimit[1] != 900 {
		t.Fatalf("cut scene: count %v limit %v", w.CountTime, w.GameTimeLimit)
	}
	w.Cut.Active = false
	w.AdvanceTimers(100)
	if w.CountTime != [3]int{100, 100, 100} {
		t.Fatalf("count %v", w.CountTime)
	}
	w.Result = ResultWon
	w.AdvanceTimers(100)
	if w.CountTime[0] != 100 || w.GameTimeLimit[1] != 800 {
		t.Fatalf("ended mission: count %v limit %v", w.CountTime, w.GameTimeLimit)
	}
	run := func(dt int) [3]int {
		w := NewWorldState()
		for ms := 0; ms < 990; ms += dt {
			w.Cut.Active = ms >= 330 && ms < 660
			w.AdvanceTimers(dt)
		}
		return w.CountTime
	}
	if a, b := run(2), run(33); a != b || a[0] != 660 {
		t.Fatalf("2 ms %v vs 33 ms %v", a, b)
	}
}
