package engine

import (
	"reflect"
	"testing"
)

func TestModeFSMDeferredTransitions(t *testing.T) {
	fsm := NewModeFSM()
	var events []string

	fsm.Register(ModeMovies, ModeFuncs{
		OnEnter: func(prev Mode) { events = append(events, "enter:14<-"+prev.String()) },
		OnExit:  func(next Mode) { events = append(events, "exit:14->"+next.String()) },
	})
	fsm.Register(ModeMainMenu, ModeFuncs{
		OnEnter: func(prev Mode) { events = append(events, "enter:3<-"+prev.String()) },
		OnExit:  func(next Mode) { events = append(events, "exit:3->"+next.String()) },
	})
	fsm.Register(ModeMission, ModeFuncs{
		OnEnter: func(prev Mode) { events = append(events, "enter:9<-"+prev.String()) },
	})

	// Request is deferred: Current must not change until ApplyPending.
	fsm.Request(ModeMovies)
	if fsm.Current() != ModeNone {
		t.Fatalf("Current() changed immediately to %v", fsm.Current())
	}
	if p, ok := fsm.Pending(); !ok || p != ModeMovies {
		t.Fatalf("Pending() = (%v, %v), want (ModeMovies, true)", p, ok)
	}

	if !fsm.ApplyPending() {
		t.Fatalf("ApplyPending() = false, want true")
	}
	if fsm.Current() != ModeMovies || fsm.Previous() != ModeNone {
		t.Fatalf("state = (cur=%v, prev=%v)", fsm.Current(), fsm.Previous())
	}

	// Multiple requests before frame boundary: last one wins.
	fsm.Request(ModeMainMenu)
	fsm.Request(ModeMission)
	if !fsm.ApplyPending() {
		t.Fatalf("second ApplyPending() = false, want true")
	}
	if fsm.Current() != ModeMission || fsm.Previous() != ModeMovies {
		t.Fatalf("state = (cur=%v, prev=%v), want (Mission, Movies)", fsm.Current(), fsm.Previous())
	}

	// Requesting the already-active mode is a no-op.
	fsm.Request(ModeMission)
	if fsm.ApplyPending() {
		t.Fatalf("self-transition unexpectedly applied")
	}

	want := []string{
		"enter:14<-None(0)",
		"exit:14->Mission(9)",
		"enter:9<-Movies(14)",
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
}

func TestModeNamesAndDeadModes(t *testing.T) {
	if ModeReturnToMenu != 1 || ModeSampleScene != 2 || ModeSkipToMission != 11 || ModeNextMissionHop != 13 {
		t.Fatal("mode IDs changed")
	}
	if ModeNextMissionHop.String() != "NextMissionHop(13)" || ModeReturnToMenu.String() != "ReturnToMenu(1)" {
		t.Fatalf("names: %v %v", ModeNextMissionHop, ModeReturnToMenu)
	}
	for _, m := range []Mode{2, 4, 5, 6, 7, 8, 10, 11} {
		if !m.IsDead() {
			t.Fatalf("mode %d should be dead", m)
		}
	}
	for _, m := range []Mode{1, 3, 9, 12, 13, 14, 15} {
		if m.IsDead() {
			t.Fatalf("mode %d should be live", m)
		}
	}
	// 13 is entered only via the immediate switch from the in-game menu.
	for m, outs := range modeEdges {
		for _, o := range outs {
			if o == ModeNextMissionHop {
				t.Fatalf("deferred edge %v -> 13 must not exist", m)
			}
		}
	}
	if got := ImmediateTransitions(ModeMission); len(got) != 1 || got[0] != ModeNextMissionHop {
		t.Fatalf("immediate edges from Mission = %v", got)
	}
}

func TestModeSwitchNowRerunsExitEnterWhenSame(t *testing.T) {
	fsm := NewModeFSM()
	var ev []string
	fsm.Register(ModeScenarioLoad, ModeFuncs{
		OnEnter: func(p Mode) { ev = append(ev, "enter<-"+p.String()) },
		OnExit:  func(n Mode) { ev = append(ev, "exit->"+n.String()) },
	})
	fsm.SwitchNow(ModeScenarioLoad)
	fsm.SwitchNow(ModeScenarioLoad) // immediate: re-runs exit and enter
	want := []string{"enter<-None(0)", "exit->ScenarioLoad(12)", "enter<-ScenarioLoad(12)"}
	if !reflect.DeepEqual(ev, want) {
		t.Fatalf("events = %v, want %v", ev, want)
	}
	if fsm.Previous() != ModeNone || fsm.Current() != ModeScenarioLoad {
		t.Fatalf("prev/cur = %v/%v", fsm.Previous(), fsm.Current())
	}
}
