package engine

import (
	"fmt"
	"io"
	"os"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/rules"
)

// BootOptions configures high-level engine startup from CLI flags or tests.
type BootOptions struct {
	ConfigPath string // explicit path to joa.toml; empty uses user config dir
	DataDir    string // overrides JOA_DATA_DIR and config paths.data_dir
	Override   string // optional override overlay directory
	MediaCache string // optional ADR-002 media cache directory

	Width      int
	Height     int
	Fullscreen *bool
	VSync      *bool
	LogLevel   string

	// SkipMovies leaves mode 14 at once (-skip-movies; tests set it).
	SkipMovies bool
	// OpenMovieAudio overrides the movie audio device (tests); headless boots
	// default to a silent device.
	OpenMovieAudio func() (platform.Device, error)

	Headless bool   // use platform.HeadlessWindow instead of GLFW/OpenGL
	MaxTicks uint64 // stop after N frames/ticks (0 = run until closed)
	// FixedTick selects the deterministic fixed 30 Hz step (-fixed-tick 30)
	// instead of the original variable-timestep loop.
	FixedTick bool
	// Time injects the loop's clock (nil = wall clock); a *SyntheticTime
	// runs the original loop deterministically without real waiting.
	Time   TimeSource
	LogOut io.Writer

	// SimSeed/CosmeticSeed fix the RNG streams (0 for both = wall clock seed, as the original).
	SimSeed      uint32
	CosmeticSeed uint32

	// M2 static stage preview & one-shot frame capture options.
	Stage       string
	Pose        string
	LightStage  string
	CaptureOut  string
	Minute      float32
	WaterLevel  int
	WaterEMBM   bool
	ShadowLevel int

	// M5 actor preview inside -stage: a unit.res character at the camera
	// pivot playing Action, a comma-separated chain of "MOVEMENT[/COMBO]" or
	// "POSITION/MOVEMENT/COMBO" items (default STAND/IDLE).
	Actor        string
	ActorModel   string  // optional .AM1 override (e.g. a ModelName level)
	Action       string  // e.g. "ATTACK/A,ATTACK/AA,ATTACK/AAA"
	AnimMs       int     // advance the animation by this many ms before the first frame / capture
	ActorHeading float32 // actor heading in degrees (0 = +X)

	// M7 mission preview: populate campaign step Mission (1–8) from its
	// .uni files and draw the units of the rendered stage (-stage picks the
	// world node; default the first). WalkTo "x,y" (stage-local) sends the
	// -actor along a path-found route.
	Mission int
	WalkTo  string

	// M3 / VS1: Play drives the -actor with the player's controls (needs
	// -mission); Scheme overrides the configured control scheme (K, J, FPS);
	// Track plays a .cm camera track of the stage first.
	Play bool
	// MissionScript is a VFS path to a script that supplies the play population.
	MissionScript string
	// NoMissionScript keeps -play on the map-object population even when the
	// mission has a script (by default the script runs: .uni pass + init{}).
	NoMissionScript bool
	// HUD draws the original in-mission HUD (M11) over -play.
	HUD bool
	// NoAI disables the native unit AI in -play (default: on).
	NoAI bool
	// AITrace is the file the -ai-trace diagnostic writes (empty = off).
	AITrace string
	Scheme  string
	Track   string

	// Rules, when set, replaces the configured rule set (replay runs boot with
	// the recorded rules).
	Rules *rules.Rules
	// ReplayRecord writes a golden replay of the run to this file (replay.go).
	ReplayRecord string
	// AudioTrace writes the audio event timeline to this file (-audio-trace).
	AudioTrace string
}

// openVFS is vfs.New in production; tests override it to reuse the read-only
// JOA_DATA_DIR index across boots.
var openVFS = vfs.New

// Boot loads configuration, resolves optional VFS/overlays, opens the platform
// window (or HeadlessWindow), and returns a ready-to-run Engine.
//
// In M1, a missing DataDir is allowed so cmd/game can boot to a blank window
// even without a local install; when DataDir is configured, required core files
// are checked and logged clearly (doc 07 §10).
func Boot(opts BootOptions) (*Engine, error) {
	if opts.MissionScript != "" && (!opts.Play || opts.Mission <= 0) {
		return nil, fmt.Errorf("engine: -mission-script needs -mission and -play")
	}
	userDirs, err := vfs.DefaultUserDirs()
	if err != nil {
		return nil, fmt.Errorf("engine: resolve user directories: %w", err)
	}

	cfgPath := opts.ConfigPath
	if cfgPath == "" {
		cfgPath = DefaultConfigPath(userDirs.ConfigDir)
	}
	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		return nil, err
	}

	// Precedence: CLI flags > JOA_DATA_DIR env > joa.toml > defaults.
	if envData := os.Getenv("JOA_DATA_DIR"); envData != "" && cfg.DataDir == "" {
		cfg.DataDir = envData
	}
	if opts.DataDir != "" {
		cfg.DataDir = opts.DataDir
	}
	if opts.Override != "" {
		cfg.OverrideDir = opts.Override
	}
	if opts.MediaCache != "" {
		cfg.MediaCacheDir = opts.MediaCache
	} else if cfg.MediaCacheDir == "" {
		cfg.MediaCacheDir = userDirs.MediaCacheDir
	}
	if cfg.SaveDir == "" {
		cfg.SaveDir = userDirs.SaveDir
	}
	if opts.Width > 0 {
		cfg.Window.Width = opts.Width
	}
	if opts.Height > 0 {
		cfg.Window.Height = opts.Height
	}
	if opts.Fullscreen != nil {
		cfg.Window.Fullscreen = *opts.Fullscreen
	}
	if opts.VSync != nil {
		cfg.Window.VSync = *opts.VSync
	}
	if opts.LogLevel != "" {
		cfg.LogLevel = opts.LogLevel
	}

	if opts.Rules != nil {
		cfg.Rules = *opts.Rules
	}
	logger := NewLogger(opts.LogOut, cfg.LogLevel)

	var fsys *vfs.FS
	if cfg.DataDir != "" {
		fsys, err = openVFS(vfs.Options{
			InstallDir:    cfg.DataDir,
			OverrideDir:   cfg.OverrideDir,
			MediaCacheDir: cfg.MediaCacheDir,
		})
		if err != nil {
			return nil, fmt.Errorf("engine: open data dir %q: %w", cfg.DataDir, err)
		}
		logger.Info("mounted game data VFS", "root", fsys.Root(), "files", len(fsys.Files()))
		if _, err := os.Stat(cfg.MediaCacheDir); err != nil {
			logger.Info("ADR-002 media cache not found; run joa-import to enable music and movies", "media_cache", cfg.MediaCacheDir)
		}
	} else {
		logger.Warn("no game data directory configured (-data or JOA_DATA_DIR); booting blank M1 window")
	}

	if opts.CaptureOut != "" {
		cfg.Window.Hidden = true
	}

	var win platform.Window
	if opts.Headless {
		win = platform.NewHeadlessWindow(cfg.Window)
	} else {
		win, err = platform.NewWindow(cfg.Window)
		if err != nil {
			return nil, err
		}
	}

	if opts.SkipMovies {
		cfg.SkipMovies = true
	}
	movieAudio := opts.OpenMovieAudio
	if movieAudio == nil && opts.Headless {
		movieAudio = func() (platform.Device, error) { return &platform.NullDevice{}, nil }
	}
	eng, err := New(Options{
		Config:         cfg,
		OpenMovieAudio: movieAudio,
		FS:             fsys,
		Window:         win,
		Logger:         logger,

		SimSeed:      opts.SimSeed,
		CosmeticSeed: opts.CosmeticSeed,
		FixedTick:    opts.FixedTick,
		Time:         opts.Time,
	})
	if err != nil {
		win.Close()
		return nil, err
	}
	eng.MaxTicks = opts.MaxTicks
	eng.aiTracePath = opts.AITrace
	eng.audioTracePath = opts.AudioTrace
	if opts.ReplayRecord != "" {
		if err := eng.startReplayRecord(opts.ReplayRecord, opts); err != nil {
			eng.Close()
			return nil, fmt.Errorf("engine: replay record: %w", err)
		}
	}
	eng.fe.setBase(opts) // missions started from the menu inherit these options
	eng.fe.cur = opts.Mission
	eng.applyMipFilter() // CONFIG +0x96, before any stage texture (render_config.go)

	if opts.Stage != "" || opts.Mission > 0 {
		if err := eng.attachStagePreview(opts); err != nil {
			eng.Close()
			return nil, err
		}
	}
	return eng, nil
}
