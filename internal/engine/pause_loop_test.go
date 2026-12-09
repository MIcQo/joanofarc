package engine

import (
	"context"
	"testing"
	"time"

	"joanofarc/internal/platform"
)

func TestSetPausedFreezesGameClockOnly(t *testing.T) {
	eng := syntheticEngine(t, false, nil)
	eng.StepFrame(0)
	eng.StepFrame(0)
	eng.StepFrame(10 * time.Millisecond)
	g, r := eng.Clock.GameTimeMS, eng.Clock.RealTimeMS
	eng.SetSpeed(2)
	eng.SetPaused(true)
	if !eng.Paused() {
		t.Fatal("not paused")
	}
	eng.StepFrame(10 * time.Millisecond)
	if eng.Clock.GameTimeMS != g || eng.Clock.RealTimeMS != r+10 {
		t.Fatalf("game %d (want %d) real %d (want %d)", eng.Clock.GameTimeMS, g, eng.Clock.RealTimeMS, r+10)
	}
	if eng.Frame.RealDTMS != 10 || eng.Frame.ScaledDTMS != 0 {
		t.Fatalf("frame %+v", eng.Frame)
	}
	eng.SetPaused(false)
	if eng.Paused() || eng.Clock.TimeScale != 2 {
		t.Fatalf("restore speed: %v", eng.Clock.TimeScale)
	}
	eng.StepFrame(10 * time.Millisecond)
	if eng.Frame.ScaledDTMS != 20 {
		t.Fatalf("scaled = %d", eng.Frame.ScaledDTMS)
	}
}

func TestCloseRequestDoesNotFreezeClock(t *testing.T) {
	eng, win := newTestEngine(t, DefaultConfig())
	eng.OnCloseRequest = func() {}
	eng.StepFrame(0)
	win.EnqueueInput(platform.InputSnapshot{Focused: true, CloseRequested: true})
	g := eng.Clock.GameTimeMS
	eng.StepFrame(10 * time.Millisecond)
	if eng.Paused() || eng.Clock.GameTimeMS != g+10 {
		t.Fatalf("close request froze the clock: game=%d", eng.Clock.GameTimeMS)
	}
}

type frameRec struct {
	ModeFuncs
	got *[]FrameInfo
}

func (f frameRec) UpdateFrame(fi FrameInfo, _ platform.InputSnapshot) { *f.got = append(*f.got, fi) }

func TestFrameUpdaterGetsBothDTs(t *testing.T) {
	eng := syntheticEngine(t, false, NewSyntheticTime())
	eng.MaxTicks = 20
	var got []FrameInfo
	eng.Modes.Register(ModeMainMenu, frameRec{got: &got})
	if err := eng.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 || got[0].RealDTMS != 2 || got[0].ScaledDTMS != 2 || got[0].GameTimeMS != got[0].RealTimeMS {
		t.Fatalf("frames %+v", got)
	}
}

// Run drains window events before the frame (poll first, then clear/swap).
func TestRunPumpsEventsBeforeFrame(t *testing.T) {
	eng := syntheticEngine(t, false, NewSyntheticTime())
	win := eng.Window.(*platform.HeadlessWindow)
	eng.MaxTicks = 4
	win.CallLog = nil
	if err := eng.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(win.CallLog) == 0 || win.CallLog[0] != "poll" {
		t.Fatalf("call log %v", win.CallLog)
	}
	for i, c := range win.CallLog {
		if c == "poll" && i+1 < len(win.CallLog) && win.CallLog[i+1] == "poll" {
			t.Fatalf("double poll: %v", win.CallLog)
		}
	}
}

// Wait is the remainder of 2 ms: a frame costing 5 ms is not followed by a sleep.
func TestLimiterWaitsRemainderOnly(t *testing.T) {
	ts := &spyTime{SyntheticTime: NewSyntheticTime()}
	eng := syntheticEngine(t, false, ts)
	eng.MaxTicks = 3
	eng.Modes.Register(ModeMainMenu, ModeFuncs{OnUpdate: func(int64, platform.InputSnapshot) { ts.T = ts.T.Add(5 * time.Millisecond) }})
	if err := eng.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, d := range ts.sleeps {
		if d != 2*time.Millisecond && d != 0 {
			t.Fatalf("sleeps %v", ts.sleeps)
		}
	}
}

type spyTime struct {
	*SyntheticTime
	sleeps []time.Duration
}

func (s *spyTime) Sleep(d time.Duration) { s.sleeps = append(s.sleeps, d); s.SyntheticTime.Sleep(d) }

func TestWallClockSeedsAbsolute(t *testing.T) {
	eng := syntheticEngine(t, false, nil)
	eng.MaxTicks = 3
	if err := eng.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if eng.Clock.RealTimeMS < 1000 || eng.Clock.GameTimeMS < 1000 {
		t.Fatalf("clocks not seeded absolutely: %d/%d", eng.Clock.RealTimeMS, eng.Clock.GameTimeMS)
	}
}
