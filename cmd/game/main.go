// Command game is the Wars & Warriors: Joan of Arc reimplementation executable.
// At milestone M2 it boots configuration, VFS/devflags, the engine core (original variable-timestep loop by default, -fixed-tick 30 for the fixed step), and either the OpenGL 3.3 window or an interactive/captured static
// stage preview (-stage S1L1 [-pose ...] [-capture out.png]).
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"joanofarc/internal/engine"
)

func main() {
	// Cocoa requires GLFW window creation and event processing on the process's
	// main OS thread. Lock before doing startup work so the goroutine cannot
	// migrate before platform.NewWindow's own thread lock takes effect.
	runtime.LockOSThread()

	var (
		dataDir     = flag.String("data", "", "path to the read-only Joan of Arc install directory (overrides JOA_DATA_DIR)")
		configPath  = flag.String("config", "", "path to joa.toml configuration file")
		override    = flag.String("override", "", "optional override overlay directory")
		mediaCache  = flag.String("media-cache", "", "optional ADR-002 media cache directory")
		width       = flag.Int("width", 0, "window width in pixels (default 1024)")
		height      = flag.Int("height", 0, "window height in pixels (default 768)")
		fullscreen  = flag.Bool("fullscreen", false, "start in fullscreen mode")
		noVSync     = flag.Bool("no-vsync", false, "disable vertical sync")
		logLevel    = flag.String("log-level", "", "log level: debug, info, warn, error")
		headless    = flag.Bool("headless", false, "run without opening a GUI window (smoke test mode)")
		maxTicks    = flag.Uint64("ticks", 0, "stop automatically after N frames (original loop) or ticks (-fixed-tick) (0 = unlimited)")
		fixedTick   = flag.Int("fixed-tick", 0, "0 = original variable-timestep ~500 fps loop (default); 30 = deterministic fixed 30 Hz step (tests, capture)")
		synthClock  = flag.Bool("synthetic-clock", false, "drive the loop with a virtual clock (2 ms per frame, no real waiting); for deterministic headless runs with -ticks")
		skipMovies  = flag.Bool("skip-movies", false, "skip the ENLIGHT / TREVOR / INTRO logo movies at start (mode 14); for tests and scripted runs")
		stage       = flag.String("stage", "", "load static M2 stage preview (e.g. S1L1 or map/scenario1/S1L1)")
		pose        = flag.String("pose", "", "initial camera pose x,y,z,hdir,vdir[,roll],dist for -stage")
		lightStage  = flag.String("light-stage", "", "named light stage override for -stage (e.g. Normal_12)")
		captureOut  = flag.String("capture", "", "render one frame of -stage to PNG/BMP and exit")
		minute      = flag.Float64("minute", 720, "in-game time of day in minutes (0..1440) for -stage")
		waterLevel  = flag.Int("water", 0, "water reflection level (0|1|2) for -stage")
		waterEMBM   = flag.Bool("embm", false, "enable EMBM bump-mapped water for -stage")
		shadowLevel = flag.Int("shadows", 2, "shadow level (0..3) for -stage")
		actor       = flag.String("actor", "", "unit.res code of a character to animate at the -stage camera pivot (e.g. JOAN_OF_ARC)")
		actorModel  = flag.String("actor-model", "", "optional .AM1 override for -actor (e.g. Joan_of_Arc.am1)")
		action      = flag.String("action", "IDLE", "action chain for -actor: MOVEMENT[/COMBO] items, comma-separated (e.g. ATTACK/A,ATTACK/AA)")
		animMs      = flag.Int("anim-ms", 0, "advance the -actor animation by N ms before the first frame or -capture")
		heading     = flag.Float64("actor-heading", 0, "heading of -actor in degrees (0 = +X)")
		mission     = flag.Int("mission", 0, "campaign step 1-8: populate its units from the .uni files and draw them on -stage (default: the first world node)")
		walkTo      = flag.String("walk-to", "", "stage-local x,y: path-find and run the -actor there (needs -mission)")
		play        = flag.Bool("play", false, "VS1: control the -actor (default JOAN_OF_ARC) on the -mission stage: arrows/WASD, F2 RTS mode")
		scriptPath  = flag.String("mission-script", "", "VFS path to a script that creates the play population (needs -mission and -play)")
		noScript    = flag.Bool("no-mission-script", false, "with -play: do not run the mission's own script; populate from the .uni map objects only")
		scheme      = flag.String("scheme", "", "control scheme for -play: K (keyboard), J (joypad) or FPS (keyboard+mouse); default from joa.toml")
		hud         = flag.Bool("hud", false, "draw the original in-mission UI (HUD, F1 card, message log, dialog box, wipe) over -play; default on for a windowed -play, off with -headless or -capture")
		aiTrace     = flag.String("ai-trace", "", "dev: write a per-think/per-order AI trace (one line per event) to this file")
		noAI        = flag.Bool("no-ai", false, "disable the native unit AI in -play")
		playthrough = flag.Bool("script-playthrough", false, "run every shipped scenario script on a synthetic clock and write the coverage report (needs -data or JOA_DATA_DIR), then exit")
		ptMinutes   = flag.Int("playthrough-minutes", 10, "simulated minutes per script for -script-playthrough")
		ptOut       = flag.String("playthrough-out", "", "report file for -script-playthrough (default stdout)")
		track       = flag.String("track", "", "play a .cm camera track of the stage first (e.g. joan_cut_scene_1 on S2L1; needs -play)")
		simSeed     = flag.Uint("sim-seed", 0, "seed of the simulation RNG stream (0 with -cosmetic-seed 0 = wall clock, as the original)")
		cosSeed     = flag.Uint("cosmetic-seed", 0, "seed of the cosmetic RNG stream")
		recordPath  = flag.String("replay-record", "", "record a golden replay (header + per-frame input) to this file")
		runPath     = flag.String("replay-run", "", "run a recorded replay headless and write its state hashes, then exit")
		runEvery    = flag.Int("replay-every", 30, "with -replay-run: a state hash every N frames")
		runFields   = flag.Bool("replay-fields", false, "with -replay-run: add one hash per state component (unit, item, rng, ...)")
		runOut      = flag.String("replay-out", "", "with -replay-run: hash log file (default stdout)")
		runForce    = flag.Bool("replay-force", false, "with -replay-run: run even when the install fingerprint differs")
		audioTrace  = flag.String("audio-trace", "", "write the audio event timeline (JSON lines) to this file")
	)
	flag.Parse()

	if *fixedTick != 0 && *fixedTick != engine.TickHz {
		fmt.Fprintf(os.Stderr, "joa: -fixed-tick must be 0 (original loop) or %d\n", engine.TickHz)
		os.Exit(2)
	}
	if *runPath != "" {
		if err := runReplay(*runPath, *dataDir, *configPath, *runEvery, *runFields, *runForce, *runOut); err != nil {
			fmt.Fprintf(os.Stderr, "joa: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if *playthrough {
		root := *dataDir
		if root == "" {
			root = os.Getenv("JOA_DATA_DIR")
		}
		if root == "" {
			fmt.Fprintln(os.Stderr, "joa: -script-playthrough needs -data or JOA_DATA_DIR")
			os.Exit(2)
		}
		out := os.Stdout
		if *ptOut != "" {
			f, err := os.Create(*ptOut)
			if err != nil {
				fmt.Fprintf(os.Stderr, "joa: %v\n", err)
				os.Exit(1)
			}
			defer f.Close()
			out = f
		}
		if err := engine.WriteScriptPlaythroughReport(root, *ptMinutes, 1, out); err != nil {
			fmt.Fprintf(os.Stderr, "joa: %v\n", err)
			os.Exit(1)
		}
		return
	}
	opts := engine.BootOptions{
		FixedTick:   *fixedTick == engine.TickHz,
		ConfigPath:  *configPath,
		DataDir:     *dataDir,
		Override:    *override,
		MediaCache:  *mediaCache,
		Width:       *width,
		Height:      *height,
		LogLevel:    *logLevel,
		Headless:    *headless,
		MaxTicks:    *maxTicks,
		SkipMovies:  *skipMovies,
		Stage:       *stage,
		Pose:        *pose,
		LightStage:  *lightStage,
		CaptureOut:  *captureOut,
		Minute:      float32(*minute),
		WaterLevel:  *waterLevel,
		WaterEMBM:   *waterEMBM,
		ShadowLevel: *shadowLevel,

		Actor:        *actor,
		ActorModel:   *actorModel,
		Action:       *action,
		AnimMs:       *animMs,
		ActorHeading: float32(*heading),

		Mission:         *mission,
		WalkTo:          *walkTo,
		Play:            *play,
		HUD:             *hud,
		MissionScript:   *scriptPath,
		NoMissionScript: *noScript,
		Scheme:          *scheme,
		Track:           *track,
		NoAI:            *noAI,
		AITrace:         *aiTrace,
		AudioTrace:      *audioTrace,
		ReplayRecord:    *recordPath,
		SimSeed:         uint32(*simSeed),
		CosmeticSeed:    uint32(*cosSeed),
	}

	// Only override config booleans when explicitly supplied on the command line.
	hudSet := false
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "hud":
			hudSet = true
		case "fullscreen":
			v := *fullscreen
			opts.Fullscreen = &v
		case "no-vsync":
			v := !*noVSync
			opts.VSync = &v
		}
	})

	if !hudSet {
		opts.HUD = !*headless && *captureOut == "" // windowed play shows the UI by default
	}
	if *synthClock {
		opts.Time = engine.NewSyntheticTime()
	}
	eng, err := engine.Boot(opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "joa: %v\n", err)
		os.Exit(1)
	}
	defer eng.Close()

	if eng.QuitRequested {
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := eng.Run(ctx); err != nil && err != context.Canceled {
		fmt.Fprintf(os.Stderr, "joa: runtime error: %v\n", err)
		os.Exit(1)
	}
}

// runReplay is -replay-run: boot headless from the replay header, check the
// install fingerprint, feed the frames and write the hash log.
func runReplay(path, dataDir, configPath string, every int, fields, force bool, outPath string) error {
	f, err := engine.ReadReplayFile(path)
	if err != nil {
		return err
	}
	opts, err := engine.BootOptionsFromReplay(f.Header)
	if err != nil {
		return err
	}
	opts.DataDir, opts.ConfigPath = dataDir, configPath
	if opts.ConfigPath == "" {
		dir, err := os.MkdirTemp("", "joa-replay")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		opts.ConfigPath = filepath.Join(dir, "joa.toml") // defaults, not the user's joa.toml
	}
	eng, err := engine.Boot(opts)
	if err != nil {
		return err
	}
	defer eng.Close()
	if d := engine.ReplayFingerprintDiff(f, eng); len(d) > 0 {
		for _, l := range d {
			fmt.Fprintf(os.Stderr, "joa: fingerprint: %s\n", l)
		}
		if !force {
			return fmt.Errorf("install fingerprint differs from the replay's (-replay-force runs anyway)")
		}
	}
	if !f.Header.Boot.Headless {
		fmt.Fprintln(os.Stderr, "joa: the replay was recorded with a window; the run is headless")
	}
	cps, err := engine.RunReplay(eng, f, every, fields)
	if err != nil {
		return err
	}
	out := io.Writer(os.Stdout)
	if outPath != "" {
		w, err := os.Create(outPath)
		if err != nil {
			return err
		}
		defer w.Close()
		out = w
	}
	return engine.WriteCheckpoints(out, cps)
}
