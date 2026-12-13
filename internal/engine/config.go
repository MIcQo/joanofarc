package engine

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"joanofarc/internal/platform"
	"joanofarc/internal/rules"
)

// Config holds Go-side engine configuration stored as joa.toml in the user
// config directory (doc 07 §4). Original CONFIG.DAT (2,821 bytes) import and
// export are handled separately by savecompat in M12.
type Config struct {
	DataDir         string
	OverrideDir     string
	MediaCacheDir   string
	SaveDir         string
	UseInstallSaves bool

	Window platform.WindowConfig

	LogLevel string
	// FixedTick selects the deterministic fixed 30 Hz step (with catch-up)
	// instead of the original's loop (variable timestep, 2 ms limiter period,
	// sys+0x18 always 1 [C g2 Q1.6]). Off by default: the original loop is
	// the default; the fixed step is for tests, capture and headless runs.
	FixedTick bool
	// SkipMovies skips the mode 14 logo and intro movies ([engine]
	// skip_movies, -skip-movies); off by default, set by tests.
	SkipMovies bool

	// Video holds the Go-side video switches.
	Video VideoConfig

	DevFlags DevFlags
	Rules    rules.Rules

	Controls ControlsConfig
}

// VideoConfig is the [video] section.
type VideoConfig struct {
	// LightningFlashGamma swaps the screen gamma ramp to LG_G (2.0) during a
	// lightning flash, as the original's SetGammaRamp does in exclusive full
	// screen (0x68C440). Off by default [PORT]: a full-frame gamma swap is a
	// harsh flash on a windowed desktop; the CONFIG brightness / contrast /
	// gamma ramp is applied either way. The flash still marks the bolt as
	// flashing (the thunder timing and the Lightning light stage need it).
	LightningFlashGamma bool
}

// ControlsConfig selects the DEFAULTK control scheme and stores remapped
// bindings as input.Bindings override lines ("K.LIGHT_ATTACK=key:2C"). The
// original keeps its bindings in CONFIG.DAT, whose field map is open (S12 §4).
type ControlsConfig struct {
	Scheme   string // K, J or FPS
	Bindings []string
}

// DefaultConfig returns a strict-parity Config with sensible window and
// logging defaults.
func DefaultConfig() Config {
	return Config{
		Window:   platform.DefaultWindowConfig(),
		LogLevel: "info",
		Rules:    rules.Parity(),
	}
}

// DefaultConfigPath returns <userConfigDir>/joa.toml.
func DefaultConfigPath(configDir string) string {
	return filepath.Join(configDir, "joa.toml")
}

// LoadConfig reads a TOML config file from path on top of DefaultConfig.
// If the file does not exist, DefaultConfig is returned with a nil error.
func LoadConfig(path string) (Config, error) {
	cfg := DefaultConfig()
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("engine: read config %q: %w", path, err)
	}
	if err := ParseTOML(b, &cfg); err != nil {
		return cfg, fmt.Errorf("engine: parse config %q: %w", path, err)
	}
	return cfg, nil
}

// SaveConfig writes cfg as TOML to path, creating parent directories if needed.
func SaveConfig(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("engine: mkdir config dir: %w", err)
	}
	data := MarshalTOML(cfg)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("engine: write config %q: %w", path, err)
	}
	return nil
}

// MarshalTOML formats cfg as a deterministic TOML document.
func MarshalTOML(cfg Config) []byte {
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "# Wars & Warriors: Joan of Arc (Go reimplementation) configuration\n\n")
	fmt.Fprintf(&buf, "[paths]\n")
	fmt.Fprintf(&buf, "data_dir = %s\n", strconv.Quote(cfg.DataDir))
	fmt.Fprintf(&buf, "override_dir = %s\n", strconv.Quote(cfg.OverrideDir))
	fmt.Fprintf(&buf, "media_cache_dir = %s\n", strconv.Quote(cfg.MediaCacheDir))
	fmt.Fprintf(&buf, "save_dir = %s\n", strconv.Quote(cfg.SaveDir))
	fmt.Fprintf(&buf, "use_install_saves = %t\n\n", cfg.UseInstallSaves)

	fmt.Fprintf(&buf, "[window]\n")
	fmt.Fprintf(&buf, "width = %d\n", cfg.Window.Width)
	fmt.Fprintf(&buf, "height = %d\n", cfg.Window.Height)
	fmt.Fprintf(&buf, "fullscreen = %t\n", cfg.Window.Fullscreen)
	fmt.Fprintf(&buf, "vsync = %t\n", cfg.Window.VSync)
	fmt.Fprintf(&buf, "resizable = %t\n\n", cfg.Window.Resizable)

	fmt.Fprintf(&buf, "[engine]\n")
	fmt.Fprintf(&buf, "log_level = %s\n", strconv.Quote(cfg.LogLevel))
	fmt.Fprintf(&buf, "fixed_tick = %t\n", cfg.FixedTick)
	fmt.Fprintf(&buf, "skip_movies = %t\n\n", cfg.SkipMovies)

	fmt.Fprintf(&buf, "[video]\n")
	fmt.Fprintf(&buf, "lightning_flash_gamma = %t\n\n", cfg.Video.LightningFlashGamma)

	fmt.Fprintf(&buf, "[devflags]\n")
	fmt.Fprintf(&buf, "mixed_vp = %t\n", cfg.DevFlags.MixedVP)
	fmt.Fprintf(&buf, "soft_vp = %t\n", cfg.DevFlags.SoftVP)
	fmt.Fprintf(&buf, "soft_bone = %t\n", cfg.DevFlags.SoftBone)
	fmt.Fprintf(&buf, "no_save_preview_pict = %t\n", cfg.DevFlags.NoSavePreviewPict)
	fmt.Fprintf(&buf, "free_world_video_memory = %t\n", cfg.DevFlags.FreeWorldVideoMemory)
	fmt.Fprintf(&buf, "super_cheat_mode = %t\n", cfg.DevFlags.SuperCheatMode)
	fmt.Fprintf(&buf, "output_bmp = %t\n", cfg.DevFlags.OutputBMP)
	fmt.Fprintf(&buf, "fast_flip = %t\n\n", cfg.DevFlags.FastFlip)

	fmt.Fprintf(&buf, "[rules]\n")
	fmt.Fprintf(&buf, "fix_original_quirks = %t\n", cfg.Rules.FixOriginalQuirks)
	fmt.Fprintf(&buf, "smooth_light_stages = %t\n", cfg.Rules.SmoothLightStages)
	fmt.Fprintf(&buf, "smooth_render = %t\n", cfg.Rules.SmoothRender)
	fmt.Fprintf(&buf, "shadow_maps = %t\n", cfg.Rules.ShadowMaps)
	fmt.Fprintf(&buf, "widescreen_ui = %t\n", cfg.Rules.WidescreenUI)
	fmt.Fprintf(&buf, "free_resolution = %t\n\n", cfg.Rules.FreeResolution)

	fmt.Fprintf(&buf, "[controls]\n")
	fmt.Fprintf(&buf, "scheme = %s\n", strconv.Quote(cfg.Controls.Scheme))
	for _, b := range cfg.Controls.Bindings {
		fmt.Fprintf(&buf, "bind = %s\n", strconv.Quote(b))
	}
	return buf.Bytes()
}

// ParseTOML parses the subset of TOML emitted by MarshalTOML into cfg.
func ParseTOML(b []byte, cfg *Config) error {
	sc := bufio.NewScanner(bytes.NewReader(b))
	section := ""
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(stripTOMLComment(sc.Text()))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return fmt.Errorf("line %d: expected key = value, got %q", lineNo, line)
		}
		key := strings.ToLower(strings.TrimSpace(k))
		val := strings.TrimSpace(v)
		if err := applyTOMLField(cfg, section, key, val); err != nil {
			return fmt.Errorf("line %d (%s.%s): %w", lineNo, section, key, err)
		}
	}
	return sc.Err()
}

func stripTOMLComment(s string) string {
	inQuotes := false
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' && inQuotes {
			escaped = true
			continue
		}
		if c == '"' {
			inQuotes = !inQuotes
			continue
		}
		if c == '#' && !inQuotes {
			return s[:i]
		}
	}
	return s
}

func parseTOMLString(val string) (string, error) {
	if strings.HasPrefix(val, "\"") {
		return strconv.Unquote(val)
	}
	if strings.HasPrefix(val, "'") && strings.HasSuffix(val, "'") && len(val) >= 2 {
		return val[1 : len(val)-1], nil
	}
	return "", fmt.Errorf("expected quoted string, got %q", val)
}

func applyTOMLField(cfg *Config, section, key, val string) error {
	parseBool := func() (bool, error) { return strconv.ParseBool(val) }
	parseInt := func() (int, error) { return strconv.Atoi(val) }

	switch section + "." + key {
	case "controls.scheme":
		s, err := parseTOMLString(val)
		if err == nil {
			cfg.Controls.Scheme = s
		}
		return err
	case "controls.bind":
		s, err := parseTOMLString(val)
		if err == nil {
			cfg.Controls.Bindings = append(cfg.Controls.Bindings, s)
		}
		return err
	case "paths.data_dir":
		s, err := parseTOMLString(val)
		if err == nil {
			cfg.DataDir = s
		}
		return err
	case "paths.override_dir":
		s, err := parseTOMLString(val)
		if err == nil {
			cfg.OverrideDir = s
		}
		return err
	case "paths.media_cache_dir":
		s, err := parseTOMLString(val)
		if err == nil {
			cfg.MediaCacheDir = s
		}
		return err
	case "paths.save_dir":
		s, err := parseTOMLString(val)
		if err == nil {
			cfg.SaveDir = s
		}
		return err
	case "paths.use_install_saves":
		v, err := parseBool()
		if err == nil {
			cfg.UseInstallSaves = v
		}
		return err
	case "window.width":
		v, err := parseInt()
		if err == nil {
			cfg.Window.Width = v
		}
		return err
	case "window.height":
		v, err := parseInt()
		if err == nil {
			cfg.Window.Height = v
		}
		return err
	case "window.fullscreen":
		v, err := parseBool()
		if err == nil {
			cfg.Window.Fullscreen = v
		}
		return err
	case "window.vsync":
		v, err := parseBool()
		if err == nil {
			cfg.Window.VSync = v
		}
		return err
	case "window.resizable":
		v, err := parseBool()
		if err == nil {
			cfg.Window.Resizable = v
		}
		return err
	case "engine.log_level":
		s, err := parseTOMLString(val)
		if err == nil {
			cfg.LogLevel = s
		}
		return err
	case "engine.fixed_tick":
		v, err := parseBool()
		if err == nil {
			cfg.FixedTick = v
		}
		return err
	case "video.lightning_flash_gamma":
		v, err := parseBool()
		if err == nil {
			cfg.Video.LightningFlashGamma = v
		}
		return err
	case "engine.skip_movies":
		v, err := parseBool()
		if err == nil {
			cfg.SkipMovies = v
		}
		return err
	case "engine.high_fps_limit":
		// Superseded by fixed_tick (the original loop is now the default);
		// accepted and ignored so old config files still load.
		_, err := parseBool()
		return err
	case "devflags.mixed_vp":
		v, err := parseBool()
		if err == nil {
			cfg.DevFlags.MixedVP = v
		}
		return err
	case "devflags.soft_vp":
		v, err := parseBool()
		if err == nil {
			cfg.DevFlags.SoftVP = v
		}
		return err
	case "devflags.soft_bone":
		v, err := parseBool()
		if err == nil {
			cfg.DevFlags.SoftBone = v
		}
		return err
	case "devflags.no_save_preview_pict":
		v, err := parseBool()
		if err == nil {
			cfg.DevFlags.NoSavePreviewPict = v
		}
		return err
	case "devflags.free_world_video_memory":
		v, err := parseBool()
		if err == nil {
			cfg.DevFlags.FreeWorldVideoMemory = v
		}
		return err
	case "devflags.super_cheat_mode":
		v, err := parseBool()
		if err == nil {
			cfg.DevFlags.SuperCheatMode = v
		}
		return err
	case "devflags.output_bmp":
		v, err := parseBool()
		if err == nil {
			cfg.DevFlags.OutputBMP = v
		}
		return err
	case "devflags.fast_flip":
		v, err := parseBool()
		if err == nil {
			cfg.DevFlags.FastFlip = v
		}
		return err
	case "rules.fix_original_quirks":
		v, err := parseBool()
		if err == nil {
			cfg.Rules.FixOriginalQuirks = v
		}
		return err
	case "rules.smooth_light_stages":
		v, err := parseBool()
		if err == nil {
			cfg.Rules.SmoothLightStages = v
		}
		return err
	case "rules.smooth_render":
		v, err := parseBool()
		if err == nil {
			cfg.Rules.SmoothRender = v
		}
		return err
	case "rules.shadow_maps":
		v, err := parseBool()
		if err == nil {
			cfg.Rules.ShadowMaps = v
		}
		return err
	case "rules.widescreen_ui":
		v, err := parseBool()
		if err == nil {
			cfg.Rules.WidescreenUI = v
		}
		return err
	case "rules.free_resolution":
		v, err := parseBool()
		if err == nil {
			cfg.Rules.FreeResolution = v
		}
		return err
	default:
		// Ignore unknown keys so forward-compatible config files still load.
		return nil
	}
}

// NewLogger creates a structured log/slog logger writing to w at the requested
// level ("debug", "info", "warn", "error"; defaults to info).
func NewLogger(w io.Writer, level string) *slog.Logger {
	if w == nil {
		w = os.Stderr
	}
	var lvl slog.Level
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn", "warning":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: lvl}))
}

// SubsystemLogger returns a child logger tagged with the subsystem name
// (doc 07 §10).
func SubsystemLogger(base *slog.Logger, subsystem string) *slog.Logger {
	if base == nil {
		base = NewLogger(os.Stderr, "info")
	}
	return base.With("subsystem", subsystem)
}
