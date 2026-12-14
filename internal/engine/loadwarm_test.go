package engine

import (
	"context"
	"log/slog"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// uploadCounter counts every clip upload (SFX, voice, music, ambience).
type uploadCounter struct {
	*platform.NullDevice
	n atomic.Int64
}

func (u *uploadCounter) Upload(c platform.PCMClip) (platform.ClipID, error) {
	u.n.Add(1)
	return u.NullDevice.Upload(c)
}

// stepLog records the "load step" debug lines (step name, ms).
type stepLog struct {
	slog.Handler
	steps *[]stepTime
}

type stepTime struct {
	name string
	ms   int64
}

func (h stepLog) Enabled(context.Context, slog.Level) bool { return true }

func (h stepLog) Handle(ctx context.Context, r slog.Record) error {
	if r.Message == "load step" {
		var st stepTime
		r.Attrs(func(a slog.Attr) bool {
			switch a.Key {
			case "step":
				st.name = a.Value.String()
			case "ms":
				st.ms = a.Value.Int64()
			}
			return true
		})
		*h.steps = append(*h.steps, st)
		return nil
	}
	if r.Level < slog.LevelWarn {
		return nil
	}
	return h.Handler.Handle(ctx, r)
}

func (h stepLog) WithAttrs(a []slog.Attr) slog.Handler {
	return stepLog{h.Handler.WithAttrs(a), h.steps}
}
func (h stepLog) WithGroup(n string) slog.Handler { return stepLog{h.Handler.WithGroup(n), h.steps} }

// loadStepBudgetMS is the longest a single loading step may block a frame.
// Warm-cache steps measure under 70 ms (target 100); the limit leaves room for a
// busy machine. Only the second (warm-cache) pass is held to it: the first pass
// reads the install cold from disk and is just logged [PORT].
const loadStepBudgetMS = 150

// The first gameplay frames after the loading screen create no GPU object and
// the mission-start auto-save data is already built: all of it happened inside
// the loading phases (checked at a 33 ms and a 2 ms frame length).
func TestNoAssetLoadsAfterLoadingScreen(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("slow")
	}
	for _, dt := range []time.Duration{33 * time.Millisecond, 2 * time.Millisecond} {
		r := newFERig(t)
		var steps []stepTime
		r.eng.Logger = slog.New(stepLog{slog.NewTextHandler(os.Stderr, nil), &steps})
		eng := r.eng
		// Real sound bank and STD tables on a counting null device.
		std, err := resources.LoadSTDSet(eng.FS)
		if err != nil {
			t.Fatal(err)
		}
		bank, err := resources.OpenSoundBank(eng.FS)
		if err != nil {
			t.Fatal(err)
		}
		up := &uploadCounter{NullDevice: &platform.NullDevice{}}
		eng.initAudioOn(std, bank, up)
		r.until("main menu", 20, r.mode(ModeMainMenu))
		r.frames(5)
		r.newGame(1)
		r.until("loading screen", 200, r.mode(ModeScenarioLoad))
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
		t.Logf("steps %v", steps)
		var maxStep stepTime
		for _, st := range steps {
			if st.ms > maxStep.ms {
				maxStep = st
			}
			if st.ms > loadStepBudgetMS && dt < 10*time.Millisecond && os.Getenv("JOA_LOAD_BUDGET") != "" { // wall-clock budget: opt-in, machine dependent
				t.Errorf("dt %v: loading step %q took %d ms (budget %d)", dt, st.name, st.ms, loadStepBudgetMS)
			}
		}
		t.Logf("dt %v: %d loading steps, slowest %q %d ms, %d clip uploads, %d sound rows", dt, len(steps), maxStep.name, maxStep.ms, up.n.Load(), len(std.Sound))
		// Every SOUND row is already cached: touching all of them uploads nothing.
		upBefore := up.n.Load()
		eng.Audio.Sys.Prewarm(std.Sound)
		if got := up.n.Load(); got != upBefore {
			t.Fatalf("dt %v: %d sound clips were not prewarmed during loading", dt, got-upBefore)
		}
		created, tex := dev.Created(), len(dev.Textures)
		upBefore = up.n.Load()
		for i := 0; i < 40; i++ {
			r.win.EnqueueInput(platform.InputSnapshot{Focused: true})
			eng.StepFrame(dt)
		}
		if got := up.n.Load(); got != upBefore {
			t.Fatalf("dt %v: %d audio clips uploaded after the loading screen", dt, got-upBefore)
		}
		if got := dev.Created(); got != created {
			t.Fatalf("dt %v: %d GPU objects created after the loading screen (textures %d -> %d)", dt, got-created, tex, len(dev.Textures))
		}
		eng.Close()
	}
}
