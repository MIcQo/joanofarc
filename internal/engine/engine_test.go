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
