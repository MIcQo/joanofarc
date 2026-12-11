package engine

import (
	"bytes"
	"context"
	"reflect"
	"testing"
	"time"

	"joanofarc/internal/platform"
)

func TestEngineFrameOrderAndModes(t *testing.T) {
	win := platform.NewHeadlessWindow(platform.DefaultWindowConfig())
	var logBuf bytes.Buffer

	eng, err := New(Options{
		Config:       DefaultConfig(),
		Window:       win,
		Logger:       NewLogger(&logBuf, "debug"),
		SimSeed:      123,
		CosmeticSeed: 456,
		InitialMode:  ModeMovies,
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}

	var order []string
	eng.Modes.Register(ModeMainMenu, ModeFuncs{
		OnEnter: func(_ Mode) { order = append(order, "enter_menu") },
		OnRender: func(w platform.Window) {
			order = append(order, "render")
			w.Clear(0, 0, 0, 1)
		},
		OnUpdate: func(dtMS int64, _ platform.InputSnapshot) {
			order = append(order, "update")
			_ = eng.RNG.Sim.Range(100)
		},
	})

	// Frame 1: applies deferred ModeMovies -> its OnEnter requests ModeMainMenu.
	eng.StepFrame(TickPeriod)
	if eng.Modes.Current() != ModeMovies {
		t.Fatalf("after frame 1 mode = %v, want ModeMovies", eng.Modes.Current())
	}

	// Frame 2: applies deferred ModeMainMenu, then Render -> Poll -> Update -> Swap.
	win.CallLog = nil
	eng.StepFrame(TickPeriod)
	if eng.Modes.Current() != ModeMainMenu {
		t.Fatalf("after frame 2 mode = %v, want ModeMainMenu", eng.Modes.Current())
	}

	wantOrder := []string{"enter_menu", "render", "update"}
	if !reflect.DeepEqual(order, wantOrder) {
		t.Fatalf("mode callback order = %v, want %v", order, wantOrder)
	}
	wantWinOrder := []string{"clear", "poll", "swap"}
	if !reflect.DeepEqual(win.CallLog, wantWinOrder) {
		t.Fatalf("window call order = %v, want %v (Render -> Input -> Update -> Present)", win.CallLog, wantWinOrder)
	}

	// Frame 3: Escape key triggers clean QuitRequested.
	win.EnqueueInput(platform.InputSnapshot{
		KeysDown:    map[platform.Key]bool{platform.KeyEscape: true},
		KeysPressed: map[platform.Key]bool{platform.KeyEscape: true},
		Focused:     true,
	})
	eng.StepFrame(TickPeriod)
	if !eng.QuitRequested || !win.ShouldClose() {
		t.Fatalf("Escape did not request quit")
	}
}

func TestEngineRunHeadlessMaxTicks(t *testing.T) {
	win := platform.NewHeadlessWindow(platform.DefaultWindowConfig())
	var logBuf bytes.Buffer
	eng, err := New(Options{
		Config:       DefaultConfig(),
		Window:       win,
		Logger:       NewLogger(&logBuf, "info"),
		SimSeed:      1,
		CosmeticSeed: 2,
		FixedTick:    true,
	})
	if err != nil {
		t.Fatal(err)
	}
	eng.MaxTicks = 3

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := eng.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if eng.Clock.Tick != 3 {
		t.Fatalf("Clock.Tick = %d, want 3", eng.Clock.Tick)
	}
	if eng.Clock.RealTimeMS != 100 {
		// 33 + 33 + 34 = 100 ms exactly.
		t.Fatalf("Clock.RealTimeMS = %d, want 100", eng.Clock.RealTimeMS)
	}
}

func newTestEngine(t *testing.T, cfg Config) (*Engine, *platform.HeadlessWindow) {
	t.Helper()
	win := platform.NewHeadlessWindow(platform.DefaultWindowConfig())
	eng, err := New(Options{Config: cfg, Window: win, Logger: NewLogger(&bytes.Buffer{}, "info"), SimSeed: 1, CosmeticSeed: 2})
	if err != nil {
		t.Fatal(err)
	}
	return eng, win
}

func TestForceRenderOnceDoesNotBypassInactive(t *testing.T) {
	eng, _ := newTestEngine(t, DefaultConfig())
	eng.Active, eng.Suspended = false, true
	eng.ForceRenderOnce = true
	before := eng.RenderFrames
	eng.StepFrame(TickPeriod)
	if eng.RenderFrames != before {
		t.Fatal("ForceRenderOnce rendered while inactive/suspended")
	}
}

func TestActivateAppMirrorsSuspend(t *testing.T) {
	eng, _ := newTestEngine(t, DefaultConfig())
	var ev []string
	eng.OnDeactivate = func() { ev = append(ev, "off") }
	eng.OnActivate = func() { ev = append(ev, "on") }
	eng.ActivateApp(true)
	eng.ActivateApp(false)
	if eng.Active || !eng.Suspended {
		t.Fatalf("after deactivate Active=%v Suspended=%v", eng.Active, eng.Suspended)
	}
	eng.ActivateApp(true)
	if !eng.Active || eng.Suspended || !eng.ForceRenderOnce {
		t.Fatalf("after activate Active=%v Suspended=%v force=%v", eng.Active, eng.Suspended, eng.ForceRenderOnce)
	}
	if !reflect.DeepEqual(ev, []string{"off", "on"}) {
		t.Fatalf("hooks = %v", ev)
	}
}

func TestOriginalLoopOneUpdatePerFrameClampedDT(t *testing.T) {
	cfg := DefaultConfig()
	eng, win := newTestEngine(t, cfg)
	win.EnqueueInput(platform.InputSnapshot{Focused: true})
	var dts []int64
	eng.Modes.Register(ModeMainMenu, ModeFuncs{OnUpdate: func(dt int64, _ platform.InputSnapshot) { dts = append(dts, dt) }})
	eng.StepFrame(0) // applies movies
	eng.StepFrame(0) // applies menu
	eng.StepFrame(2 * time.Millisecond)
	eng.StepFrame(5 * time.Second)
	if n := len(dts); n < 2 || dts[n-2] != 2 || dts[n-1] != 1000 {
		t.Fatalf("update dts = %v, want trailing [2 1000] (one update per frame, dt clamped)", dts)
	}
}

func TestCloseRequestPausesAndConfirms(t *testing.T) {
	eng, win := newTestEngine(t, DefaultConfig())
	confirmed := false
	eng.OnCloseRequest = func() { confirmed = true }
	win.EnqueueInput(platform.InputSnapshot{Focused: true, CloseRequested: true})
	eng.StepFrame(TickPeriod)
	if !confirmed || !eng.CloseConfirm || eng.Paused() || eng.QuitRequested {
		t.Fatalf("confirmed=%v confirm=%v quit=%v", confirmed, eng.CloseConfirm, eng.QuitRequested)
	}
}

func TestLogicFramesCountOnlyWhenUpdateRuns(t *testing.T) {
	for _, orig := range []bool{true, false} {
		win := platform.NewHeadlessWindow(platform.DefaultWindowConfig())
		var logBuf bytes.Buffer
		eng, err := New(Options{Config: DefaultConfig(), Window: win, Logger: NewLogger(&logBuf, "debug"),
			SimSeed: 1, CosmeticSeed: 2, InitialMode: ModeMovies})
		if err != nil {
			t.Fatal(err)
		}
		eng.OriginalLoop = orig
		eng.StepFrame(TickPeriod)
		before := eng.LogicFrames
		win.SetFocused(false)
		eng.StepFrame(TickPeriod)
		if eng.LogicFrames != before {
			t.Fatalf("original=%v: LogicFrames %d -> %d while inactive", orig, before, eng.LogicFrames)
		}
		win.SetFocused(true)
		eng.StepFrame(TickPeriod)
		if eng.LogicFrames != before+1 {
			t.Fatalf("original=%v: LogicFrames %d, want %d", orig, eng.LogicFrames, before+1)
		}
	}
}
