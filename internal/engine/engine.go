// Package engine implements the runtime core: fixed 30 Hz loop with catch-up
// capping, 33/33/34 integer-ms clocks, deferred game-mode FSM, dual RNG streams,
// *.SYS devflags, TOML configuration, and structured slog logging
// (docs/07-go-architecture.md §4, docs/subsystems/S01-engine-foundation.md).
package engine

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/rules"
)

// Options configures a new Engine instance.
type Options struct {
	Config       Config
	FS           *vfs.FS
	Window       platform.Window
	Logger       *slog.Logger
	SimSeed      uint32
	CosmeticSeed uint32
	InitialMode  Mode
}

// Engine owns the main loop, timing, mode FSM, RNG streams, and runtime flags.
type Engine struct {
	Config   Config
	Rules    rules.Rules
	DevFlags DevFlags
	FS       *vfs.FS
	Window   platform.Window
	Logger   *slog.Logger

	Clock *Clock
	Modes *ModeFSM
	RNG   *rng.Streams
	// FrameSeq counts input polls; per-tick handlers use it to consume one
	// frame's input once although catch-up ticks share the snapshot.
	FrameSeq uint64

	// Runtime gating flags mirroring sys+0x0C, sys+0x0D, sys+0x10, sys+0x11
	// (doc 01 §8.1; exact alt-tab/minimize semantics tracked in Q1.9).
	Active          bool
	Suspended       bool
	ForceRenderOnce bool
	QuitRequested   bool

	// Frame counters mirroring sys+0x22 (logic) and sys+0x26 (render).
	LogicFrames  uint64
	RenderFrames uint64

	// MaxTicks optionally stops Run after executing this many simulation ticks
	// (useful for deterministic headless smoke tests; 0 = unlimited).
	MaxTicks uint64

	ClearColor [4]float32
	preview    *stagePreview
}

// New constructs an Engine from opts. If SimSeed/CosmeticSeed are both 0,
// current Unix time is used just as the original seeds both LCGs with time(0)
// at startup (S01 §3).
func New(opts Options) (*Engine, error) {
	if opts.Window == nil {
		return nil, errors.New("engine: Window is required")
	}
	logger := opts.Logger
	if logger == nil {
		logger = NewLogger(nil, opts.Config.LogLevel)
	}
	simSeed := opts.SimSeed
	cosSeed := opts.CosmeticSeed
	if simSeed == 0 && cosSeed == 0 {
		now := uint32(time.Now().Unix())
		simSeed = now
		cosSeed = now
	}

	devFlags := opts.Config.DevFlags.Merge(DetectDevFlags(opts.FS))
	initMode := opts.InitialMode
	if initMode == ModeNone {
		// Original boot requests Mode 14 (logo movies, doc 01 §5, §8.1).
		initMode = ModeMovies
	}

	e := &Engine{
		Config:     opts.Config,
		Rules:      opts.Config.Rules,
		DevFlags:   devFlags,
		FS:         opts.FS,
		Window:     opts.Window,
		Logger:     SubsystemLogger(logger, "engine"),
		Clock:      NewClock(),
		Modes:      NewModeFSM(),
		RNG:        rng.NewStreams(simSeed, cosSeed),
		Active:     opts.Window.Focused(),
		ClearColor: [4]float32{0.05, 0.06, 0.09, 1.0},
	}

	// Default ModeMovies stub per ADR-002: without converted movies, Mode 14
	// transitions immediately to ModeMainMenu.
	e.Modes.Register(ModeMovies, ModeFuncs{
		OnEnter: func(_ Mode) {
			e.Logger.Info("mode 14 (movies): no converted media player in M1; skipping to main menu")
			e.Modes.Request(ModeMainMenu)
		},
	})
	e.Modes.Register(ModeMainMenu, ModeFuncs{
		OnEnter: func(_ Mode) {
			if e.FS != nil && e.preview == nil {
				e.Logger.Info("mode 1 (main menu): UI lands in M9; pass -stage S1L1 to preview Mission 1 in the M2 3D renderer")
			}
		},
		OnRender: func(w platform.Window) {
			w.Clear(e.ClearColor[0], e.ClearColor[1], e.ClearColor[2], e.ClearColor[3])
		},
	})

	e.Modes.Request(initMode)
	return e, nil
}

// Close releases renderer resources (if any) and closes the platform window.
func (e *Engine) Close() {
	if e == nil {
		return
	}
	if e.preview != nil && e.preview.stage != nil {
		e.preview.stage.Close()
		e.preview = nil
	}
	if e.Window != nil {
		e.Window.Close()
	}
}

// StepFrame executes a single engine frame using elapsed wall duration dt.
//
// Execution order follows docs/01-executable-overview.md §6 and
// docs/02-architecture.md §3.3:
//  1. Apply pending deferred mode switch
//  2. Render (when active and not suspended, or ForceRenderOnce)
//  3. Poll input devices
//  4. Fixed 30 Hz catch-up simulation ticks (0..MaxCatchUpTicks)
//  5. Present (SwapBuffers, only if this frame rendered)
func (e *Engine) StepFrame(dt time.Duration) {
	if e.Modes.ApplyPending() {
		e.Logger.Debug("mode switched", "from", e.Modes.Previous().String(), "to", e.Modes.Current().String())
	}

	rendered := false
	if (e.Active && !e.Suspended) || e.ForceRenderOnce {
		e.ForceRenderOnce = false
		if h := e.Modes.Handler(); h != nil {
			h.Render(e.Window)
		} else {
			e.Window.Clear(e.ClearColor[0], e.ClearColor[1], e.ClearColor[2], e.ClearColor[3])
		}
		e.RenderFrames++
		rendered = true
	}

	input := e.Window.PollEvents()
	e.FrameSeq++
	e.Active = input.Focused
	if input.CloseRequested || e.Window.ShouldClose() || input.IsKeyPressed(platform.KeyEscape) {
		e.QuitRequested = true
		e.Window.SetShouldClose(true)
	}

	if e.Active && !e.Suspended {
		if ih, ok := e.Modes.Handler().(InputHandler); ok {
			ih.Input(input)
		}
	}

	ticks := e.Clock.Accumulate(dt)
	for i := 0; i < ticks; i++ {
		dtMS := e.Clock.StepTick()
		e.LogicFrames++
		if e.Active && !e.Suspended {
			if h := e.Modes.Handler(); h != nil {
				h.Update(dtMS, input)
			}
		}
		if e.MaxTicks > 0 && e.Clock.Tick >= e.MaxTicks {
			e.QuitRequested = true
			break
		}
	}

	if rendered {
		e.Window.SwapBuffers()
	}
}

// Run drives the main loop until QuitRequested, Window.ShouldClose(), or ctx
// cancellation.
func (e *Engine) Run(ctx context.Context) error {
	e.Logger.Info("engine starting",
		"gl", e.Window.GLVersion(),
		"parity", e.Rules.IsParity(),
		"devflags", e.DevFlags.ActiveNames(),
	)

	last := time.Now()
	for !e.QuitRequested && !e.Window.ShouldClose() {
		select {
		case <-ctx.Done():
			e.QuitRequested = true
			return ctx.Err()
		default:
		}

		now := time.Now()
		dt := now.Sub(last)
		last = now

		e.StepFrame(dt)

		// Yield briefly on headless or non-vsync runs to avoid busy-spinning
		// at 100% CPU when dt is tiny.
		if !e.Config.Window.VSync || e.Window.GLVersion() == "headless" {
			time.Sleep(time.Millisecond)
		}
	}

	e.Logger.Info("engine stopped",
		"ticks", e.Clock.Tick,
		"logic_frames", e.LogicFrames,
		"render_frames", e.RenderFrames,
		"real_time_ms", e.Clock.RealTimeMS,
	)
	return nil
}
