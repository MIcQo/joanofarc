package engine

import (
	"log/slog"
	"os"
	"testing"
	"time"

	"joanofarc/internal/platform"
)

// The first gameplay frames after the loading screen create no GPU object and
// the mission-start auto-save data is already built: all of it happened inside
// the loading phases (checked at a 33 ms and a 2 ms frame length).
func TestNoAssetLoadsAfterLoadingScreen(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	for _, dt := range []time.Duration{33 * time.Millisecond, 2 * time.Millisecond} {
		r := newFERig(t)
		r.eng.Logger = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
		eng := r.eng
		r.until("main menu", 20, r.mode(ModeMainMenu))
		r.frames(5)
		r.newGame(1)
		r.until("loading screen", 40, r.mode(ModeScenarioLoad))
		dev := r.win.NullDevice()
		var progress []int
		for i := 0; i < 20000 && eng.Modes.Current() != ModeMission; i++ {
			r.win.EnqueueInput(platform.InputSnapshot{Focused: true})
			eng.StepFrame(dt)
			if lm := eng.fe.loading.m; lm != nil && eng.Modes.Current() == ModeScenarioLoad {
				if n := len(progress); n == 0 || progress[n-1] != lm.Progress {
					progress = append(progress, lm.Progress)
				}
			}
		}
		if eng.Modes.Current() != ModeMission {
			t.Fatal("mission did not start")
		}
		if len(progress) < 4 {
			t.Fatalf("progress bar jumped %v: the work is not spread over the phases", progress)
		}
		if s := eng.preview.hud.save; s == nil || s.fresh == nil {
			t.Fatal("auto-save tables not built during loading")
		}
		created, tex := dev.Created(), len(dev.Textures)
		for i := 0; i < 40; i++ {
			r.win.EnqueueInput(platform.InputSnapshot{Focused: true})
			eng.StepFrame(dt)
		}
		if got := dev.Created(); got != created {
			t.Fatalf("dt %v: %d GPU objects created after the loading screen (textures %d -> %d)", dt, got-created, tex, len(dev.Textures))
		}
		eng.Close()
	}
}
