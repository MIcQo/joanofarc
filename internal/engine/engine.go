// Package engine implements the runtime core: the original's variable-timestep
// ~500 fps loop (default) or an opt-in deterministic fixed 30 Hz loop with
// catch-up capping and 33/33/34 integer-ms clocks, deferred game-mode FSM,
// dual RNG streams, *.SYS devflags, TOML configuration, and structured slog logging
// (docs/07-go-architecture.md §4, docs/subsystems/S01-engine-foundation.md).
package engine

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"time"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/entities"
	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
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
	// FixedTick selects the deterministic fixed 30 Hz step instead of the
	// original variable-timestep loop (also selectable via Config.FixedTick).
	FixedTick bool
	// Time is the loop's time source; nil uses the wall clock. Pass a
	// *SyntheticTime for fast, deterministic headless runs.
	Time TimeSource
	// SkipMovies makes mode 14 leave at once (also Config.SkipMovies); tests
	// set it. Without game data (FS == nil) movies are always skipped.
	SkipMovies bool
	// OpenMovieAudio opens the audio device for movie sound when no audio
	// runtime exists; nil opens OpenAL (platform.OpenOpenALDevice).
	OpenMovieAudio func() (platform.Device, error)
}

// Engine owns the main loop, timing, mode FSM, RNG streams, and runtime flags.
type Engine struct {
	// aiTracePath is the -ai-trace output file (ai_trace.go); empty = off.
	aiTracePath string
	Config      Config
	Rules       rules.Rules
	DevFlags    DevFlags
	FS          *vfs.FS
	Window      platform.Window
	Logger      *slog.Logger

	// Audio is the M10 sound runtime; nil is silent (headless, no device).
	Audio *AudioRuntime

	// SkipMovies / OpenMovieAudio: see Options.
	SkipMovies     bool
	OpenMovieAudio func() (platform.Device, error)

	Clock *Clock
	// weapons caches the uploaded item models of the current stage.
	weapons *weaponCache
	Modes   *ModeFSM
	RNG     *rng.Streams
	// FrameSeq counts input polls; per-tick handlers use it to consume one
	// frame's input once although catch-up ticks share the snapshot.
	FrameSeq uint64

	// Runtime gating flags mirroring sys+0x0C (active, written only by
	// WM_ACTIVATEAPP), sys+0x0D (suspend, exact mirror: Suspended == !Active),
	// sys+0x10 (quit) and sys+0x11 (force render) [C g2 Q1.9].
	Active    bool
	Suspended bool
	// ForceRenderOnce mirrors sys+0x11 (set on WM_PAINT/activate). It does NOT
	// bypass the inactive/suspended gate: it is consumed only inside the render
	// branch, and is otherwise a no-op because the frame-due test is always
	// true [C 0x499960].
	ForceRenderOnce bool
	QuitRequested   bool
	// CloseConfirm mirrors sys+0x151, set by WM_CLOSE (0x4D7EF0): the close
	// button raises a quit-confirm state instead of destroying the window [C].
	// It gates per-frame world/UI blocks only and does NOT stop the clocks
	// (i5 Q5/D4); pausing is SetPaused (game-clock speed 0).
	CloseConfirm bool
	// OnCloseRequest, if set, handles a window close request after
	// CloseConfirm is raised (the front end then runs the quit to Windows
	// fade from its per-frame gate, 0x4E5FC0; there is no confirm popup). If
	// nil the engine quits immediately.
	OnCloseRequest func()
	// OnDeactivate / OnActivate run on WM_ACTIVATEAPP transitions (0x603EB0:
	// mute music+sfx, pause voices, unacquire input; 0x603F20: restore
	// volumes from config, reacquire input, device Reset if needed).
	OnDeactivate func()
	OnActivate   func()

	// OriginalLoop selects the original's loop (the default): always the 500
	// fps limiter (sys+0x18 == 1 [C 0x603726]), a pure variable-timestep loop
	// with one input/render/update/present pass per iteration, no frame skip
	// and no catch-up. When false the deterministic fixed 30 Hz + catch-up
	// step is used (Options.FixedTick, -fixed-tick 30).
	OriginalLoop bool

	// Time is the time source Run reads and sleeps on (wall clock by default).
	Time TimeSource

	// Frame counters mirroring sys+0x22 (logic) and sys+0x26 (render).
	LogicFrames  uint64
	RenderFrames uint64

	// MaxTicks optionally stops Run after executing this many simulation ticks
	// (useful for deterministic headless smoke tests; 0 = unlimited).
	MaxTicks uint64

	// Frame is the context of the update in progress (or the last one): real
	// and scaled dt plus both clocks (DAT_A500B6 / A500BE / A500B6-clock /
	// A500BA, i5 Q7). Handlers that need more than Update's real dt read it
	// (they hold the Engine) or implement FrameUpdater.
	Frame FrameInfo

	// UIOwnsEscape is set while the in-mission UI is attached: Esc then opens
	// the ingame menu (pause) instead of quitting; the window close request
	// still quits.
	UIOwnsEscape bool

	ClearColor [4]float32
	preview    *stagePreview
	fe         *frontEnd // main menu, loading screen, credits, mission flow

	levels       *entities.LevelTable // STD.SET LEVEL, loaded once (LevelTable)
	levelsLoaded bool

	savedSpeed float32 // speed restored by SetPaused(false) (DAT_A500D0)
	// heldSpeed is DAT_00A500D0 (sys+0x48) as section 2 stores it: __ftol of
	// the speed in force when a pause began (1 before any pause).
	heldSpeed    int16
	pendingInput *platform.InputSnapshot

	// seedSim / seedCos are the seeds the RNG streams started from (the
	// replay header records them).
	seedSim, seedCos uint32
	// rec records a golden replay (replay.go); nil when off.
	rec *replayRecorder
	// audioTrace is the -audio-trace timeline writer (nil when off).
	audioTracePath string
	audioTrace     *platform.AudioTracer
	audioTraceFile *os.File
	// dev is the developer console unlock, prompt and debug overlay state
	// (dev_console.go, debug_overlay.go).
	dev devState
}

// FrameInfo is the per-iteration frame context [C 0x499960 / i5 Q7].
type FrameInfo struct {
	RealDTMS     int64 // sys+0x2E, clamped to [0,1000]
	ScaledDTMS   int64 // sys+0x36 = int(dt * speed)
	RealTimeMS   int64 // sys+0x2A real clock
	GameTimeMS   int64 // sys+0x32 game clock (frozen at speed 0)
	SpeedFactorK float64
}

// FrameUpdater is an optional extension of ModeHandler: if the active handler
// implements it, the original loop calls UpdateFrame instead of Update.
type FrameUpdater interface {
	UpdateFrame(f FrameInfo, input platform.InputSnapshot)
}

// SetSpeed sets the game-clock speed sys.float[+0x44] (original: 0, 1 or 2).
func (e *Engine) SetSpeed(f float32) {
	if f < 0 {
		f = 0
	}
	if f != 0 {
		e.savedSpeed = f
	} else if e.Clock.TimeScale != 0 {
		// A pause opening from a running game: DAT_00A500D0 =
		// __ftol(sys+0x44) before 0x42F930(0.0) [C g8 Q4.8, i38 2.6].
		e.heldSpeed = int16(e.Clock.TimeScale)
	}
	e.Clock.TimeScale = f
}

// SetPaused mirrors the original's pause = SetSpeed(0.0) (0x42F930): the game
// clock freezes while the real clock keeps running; per-frame UI keeps being
// updated and handlers should skip their world update (check Paused). Unpausing
// restores the speed in force before the pause (1.0 if none).
func (e *Engine) SetPaused(p bool) {
	if p {
		e.SetSpeed(0)
		return
	}
	if e.Clock.TimeScale == 0 {
		s := e.savedSpeed
		if s == 0 {
			s = 1
		}
		e.SetSpeed(s)
	}
}

// Paused reports whether the game clock speed is 0 (sys+0x44 == 0).
func (e *Engine) Paused() bool { return e.Clock.TimeScale == 0 }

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
		Config:       opts.Config,
		Rules:        opts.Config.Rules,
		DevFlags:     devFlags,
		FS:           opts.FS,
		Window:       opts.Window,
		Logger:       SubsystemLogger(logger, "engine"),
		Clock:        NewClock(),
		Modes:        NewModeFSM(),
		RNG:          rng.NewStreams(simSeed, cosSeed),
		Active:       opts.Window.Focused(),
		Suspended:    !opts.Window.Focused(),
		OriginalLoop: !opts.FixedTick && !opts.Config.FixedTick,
		Time:         opts.Time,
		ClearColor:   [4]float32{0.05, 0.06, 0.09, 1.0},
		savedSpeed:   1,
		heldSpeed:    1,
		seedSim:      simSeed,
		seedCos:      cosSeed,

		SkipMovies:     opts.SkipMovies || opts.Config.SkipMovies,
		OpenMovieAudio: opts.OpenMovieAudio,
	}

	// 0x4CF0F0 refuses every 2-D sound while the game mode is 12 (loading).
	e.Modes.OnSwitch = func(_, next Mode) { e.syncAudioLoading(next) }

	// Mode 14 (logo and intro movies, ADR-002) and the mode 1 hop to mode 3.
	e.registerMovieModes()
	// Modes 3 (main menu), 12 (loading), 13 (next-mission hop) and 15 (credits).
	e.registerFrontEnd()

	e.Modes.Request(initMode)
	return e, nil
}

// Close releases renderer resources (if any) and closes the platform window.
func (e *Engine) Close() {
	if e == nil {
		return
	}
	if e.preview != nil && e.preview.play != nil && e.preview.play.ai != nil {
		e.preview.play.ai.tr.Close()
	}
	e.closePreview()
	e.fe.close()
	if err := e.rec.close(); err != nil {
		e.Logger.Warn("replay record", "err", err)
	}
	e.rec = nil
	e.closeAudioTrace()
	if e.Audio != nil {
		e.Audio.Close()
		e.Audio = nil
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
//  2. Render (iff active and not suspended; ForceRenderOnce never bypasses)
//  3. Poll input devices
//  4. OriginalLoop: one update with dt (clamped to 1000 ms) per frame;
//     otherwise fixed 30 Hz catch-up simulation ticks (0..MaxCatchUpTicks)
//  5. Present (SwapBuffers, only if this frame rendered)
func (e *Engine) StepFrame(dt time.Duration) {
	if e.rec != nil {
		defer e.rec.recordFrame(dt)
	}
	e.dev.loopFrame(dt) // debug overlay frame rate / frame time (0x58AB10, 0x45E7F0)
	if e.Modes.ApplyPending() {
		e.Logger.Debug("mode switched", "from", e.Modes.Previous().String(), "to", e.Modes.Current().String())
	}

	rendered := false
	if e.Active && !e.Suspended {
		e.ForceRenderOnce = false
		if h := e.Modes.Handler(); h != nil {
			h.Render(e.Window)
		} else {
			e.Window.Clear(e.ClearColor[0], e.ClearColor[1], e.ClearColor[2], e.ClearColor[3])
		}
		e.RenderFrames++
		rendered = true
	}

	var input platform.InputSnapshot
	if e.pendingInput != nil {
		// Events were already drained at the top of the loop (pumpEvents).
		input = *e.pendingInput
		e.pendingInput = nil
	} else {
		input = e.Window.PollEvents()
		e.handleEvents(&input)
	}

	if e.Active && !e.Suspended {
		if ih, ok := e.Modes.Handler().(InputHandler); ok {
			ih.Input(input)
		}
	}

	if e.OriginalLoop {
		// 0x499960: dt clamped to 1000 ms is added to the clocks even while
		// inactive; update runs once per iteration iff active and not suspended.
		dtMS := e.Clock.AdvanceFrame(dt.Milliseconds())
		e.Frame = FrameInfo{RealDTMS: dtMS, ScaledDTMS: e.Clock.ScaledDeltaMS,
			RealTimeMS: e.Clock.RealTimeMS, GameTimeMS: e.Clock.GameTimeMS, SpeedFactorK: SpeedFactor(dtMS)}
		if e.Active && !e.Suspended {
			if h := e.Modes.Handler(); h != nil {
				if fu, ok := h.(FrameUpdater); ok {
					fu.UpdateFrame(e.Frame, input)
				} else {
					h.Update(dtMS, input)
				}
			}
			e.LogicFrames++ // ++sys+0x22 only when the update ran (0x499960)
		}
		if e.MaxTicks > 0 && e.Clock.Tick >= e.MaxTicks {
			e.QuitRequested = true
			if rendered {
				e.devShot() // JOA_SHOT: the last presented frame, any mode
			}
		}
		if rendered {
			e.Window.SwapBuffers()
		}
		return
	}

	ticks := e.Clock.Accumulate(dt)
	for i := 0; i < ticks; i++ {
		dtMS := e.Clock.StepTick()
		if e.Active && !e.Suspended {
			if h := e.Modes.Handler(); h != nil {
				h.Update(dtMS, input)
			}
			e.LogicFrames++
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

// handleEvents applies a polled snapshot: activation (WM_ACTIVATEAPP), close
// request (WM_CLOSE, which raises the quit confirm and does not stop the
// clocks) and quit.
func (e *Engine) handleEvents(input *platform.InputSnapshot) {
	if e.rec != nil {
		e.rec.raw = *input // the replay keeps the snapshot as polled
	}
	e.FrameSeq++
	e.ActivateApp(input.Focused)
	if input.CloseRequested && e.OnCloseRequest != nil {
		e.CloseConfirm = true
		e.OnCloseRequest()
		input.CloseRequested = false
		e.Window.SetShouldClose(false) // WM_CLOSE does not destroy the window
	}
	if input.CloseRequested || e.Window.ShouldClose() || (input.IsKeyPressed(platform.KeyEscape) && !e.UIOwnsEscape) {
		e.QuitRequested = true
		e.Window.SetShouldClose(true)
	}
}

// pumpEvents drains window events before the frame's dt sample, like the
// original's PeekMessage loop that runs ahead of every frame [C 0x499960];
// StepFrame then consumes the snapshot instead of polling again.
func (e *Engine) pumpEvents() {
	input := e.Window.PollEvents()
	e.handleEvents(&input)
	e.pendingInput = &input
}

// ActivateApp mirrors WM_ACTIVATEAPP (0x5A1E20): +0x0C = active, +0x0D =
// !active (0x5A1D80 / 0x5A1DB0). Transitions fire OnDeactivate / OnActivate;
// activation also sets the force-render flag (+0x11). No-op if unchanged.
func (e *Engine) ActivateApp(active bool) {
	if active == e.Active {
		e.Suspended = !active
		return
	}
	e.Active = active
	e.Suspended = !active
	if active {
		e.ForceRenderOnce = true
		if e.OnActivate != nil {
			e.OnActivate()
		}
	} else if e.OnDeactivate != nil {
		e.OnDeactivate()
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

	ts := e.Time
	if ts == nil {
		ts = wallTime{}
	}
	_, synthetic := ts.(*SyntheticTime)
	start := ts.Now()
	last := start

	// Original clocks start at the ABSOLUTE timeGetTime() (sys+0x2A = sys+0x32
	// = now, never 0; i5 D1). A real time source seeds them with its wall
	// clock as a 32-bit ms value; SyntheticTime starts at the Unix epoch, so
	// its absolute value is 0 and clocks stay zero-based and reproducible.
	// monoMS is that absolute value advanced by monotonic elapsed time.
	baseMS := int64(uint32(start.UnixMilli()))
	monoMS := func(t time.Time) int64 { return baseMS + t.Sub(start).Milliseconds() }
	prevMS := baseMS
	var pace framePacer
	var stats paceStats
	paceLog := os.Getenv("JOA_PACE_LOG") != "" // raw vs fed frame time at exit
	if e.OriginalLoop {
		if e.Clock.Tick == 0 {
			e.Clock.Seed(baseMS)
		}
		// The limiter's first wait runs before frame 1 (0x58AA90 with the
		// constructor stamp), so frame 1's dt is about 2 ms, not 0. Skipped
		// on SyntheticTime to keep its golden clock values (dt 0 first frame).
		if !synthetic {
			ts.Sleep(OriginalFramePeriodMS * time.Millisecond)
		}
	}
	for !e.QuitRequested && !e.Window.ShouldClose() {
		select {
		case <-ctx.Done():
			e.QuitRequested = true
			return ctx.Err()
		default:
		}

		if e.OriginalLoop {
			e.pumpEvents()
		}

		now := ts.Now()
		var dt time.Duration
		var nowMS int64
		if e.OriginalLoop {
			// The original's clock is integer milliseconds: dt is the
			// difference of two whole-ms readings, so no time is lost to
			// truncation [C 0x499960].
			nowMS = monoMS(now)
			dt = time.Duration(nowMS-prevMS) * time.Millisecond
			prevMS = nowMS
			if !synthetic && e.Config.Window.VSync {
				// Even out the swap jitter of a synchronised swap
				// (loop_pace.go); unsynchronised, dt stays raw as in the
				// original.
				raw := dt.Milliseconds()
				dt = time.Duration(pace.next(raw)) * time.Millisecond
				if paceLog {
					stats.add(raw, dt.Milliseconds())
				}
			}
		} else {
			dt = now.Sub(last)
		}
		last = now

		e.StepFrame(dt)

		// Yield briefly on headless or non-vsync runs to avoid busy-spinning
		// at 100% CPU when dt is tiny.
		if e.OriginalLoop {
			// 500 fps limiter: wait = max(0, 2 ms - (now - frame stamp))
			// [C 0x58AA90]; a frame longer than 2 ms does not wait.
			if w := OriginalFramePeriodMS - (monoMS(ts.Now()) - nowMS); w > 0 {
				ts.Sleep(time.Duration(w) * time.Millisecond)
			}
		} else if synthetic {
			ts.Sleep(TickPeriod)
		} else if !e.Config.Window.VSync || e.Window.GLVersion() == "headless" {
			ts.Sleep(time.Millisecond)
		}
	}

	if paceLog {
		rm, rsd, fm, fsd := stats.spread()
		e.Logger.Info("frame pacing", "frames", stats.n, "stalls", stats.hitches, "raw_mean_ms", rm, "raw_sd_ms", rsd, "fed_mean_ms", fm, "fed_sd_ms", fsd)
	}
	e.Logger.Info("engine stopped",
		"ticks", e.Clock.Tick,
		"logic_frames", e.LogicFrames,
		"render_frames", e.RenderFrames,
		"real_time_ms", e.Clock.RealTimeMS,
	)
	if e.preview != nil && e.preview.mission != nil && e.preview.mission.script != nil {
		return e.preview.mission.script.failure
	}
	return nil
}

// RenderDT is the frame time in seconds handed to the renderer's animated
// effects (cloud scroll etc.): the last frame's dt in the original loop, one
// 30 Hz tick in the fixed mode.
func (e *Engine) RenderDT() float32 {
	if e.OriginalLoop {
		return float32(e.Clock.LastDeltaMS) / 1000
	}
	return 1.0 / TickHz
}

// LevelTable returns the STD.SET LEVEL table (nil when the data cannot be
// read); it is decoded once per engine.
func (e *Engine) LevelTable() *entities.LevelTable {
	if !e.levelsLoaded && e.FS != nil {
		e.levelsLoaded = true
		if std, err := resources.LoadSTDSet(e.FS); err == nil {
			e.levels = entities.NewLevelTable(std.Level)
		}
	}
	return e.levels
}

// devShot (JOA_SHOT=out.png) writes the window framebuffer of the frame
// about to be presented, so a -ticks run captures any mode (front end,
// loading, mission with its HUD). Developer hook only.
func (e *Engine) devShot() {
	out := os.Getenv("JOA_SHOT")
	if out == "" || e.Window == nil || e.Window.RenderDevice() == nil {
		return
	}
	w, h := e.Window.FramebufferSize()
	dev := e.Window.RenderDevice()
	dev.BindFramebuffer(0)
	if err := rendering.WriteCaptureFile(out, w, h, dev.ReadPixelsRGBA(0, 0, w, h)); err != nil {
		e.Logger.Warn("JOA_SHOT", "err", err)
	}
}
