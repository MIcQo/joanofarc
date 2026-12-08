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
