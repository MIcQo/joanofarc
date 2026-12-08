// Command game is the Wars & Warriors: Joan of Arc reimplementation executable.
// At milestone M1 it boots configuration, VFS/devflags, the fixed 30 Hz engine
// core, and a blank OpenGL 3.3 core window (press Escape or close to exit).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"joanofarc/internal/engine"
)

func main() {
	var (
		dataDir    = flag.String("data", "", "path to the read-only Joan of Arc install directory (overrides JOA_DATA_DIR)")
		configPath = flag.String("config", "", "path to joa.toml configuration file")
		override   = flag.String("override", "", "optional override overlay directory")
		mediaCache = flag.String("media-cache", "", "optional ADR-002 media cache directory")
		width      = flag.Int("width", 0, "window width in pixels (default 1024)")
		height     = flag.Int("height", 0, "window height in pixels (default 768)")
		fullscreen = flag.Bool("fullscreen", false, "start in fullscreen mode")
		noVSync    = flag.Bool("no-vsync", false, "disable vertical sync")
		logLevel   = flag.String("log-level", "", "log level: debug, info, warn, error")
		headless   = flag.Bool("headless", false, "run without opening a GUI window (smoke test mode)")
		maxTicks   = flag.Uint64("ticks", 0, "stop automatically after N simulation ticks (0 = unlimited)")
	)
	flag.Parse()

	opts := engine.BootOptions{
		ConfigPath: *configPath,
		DataDir:    *dataDir,
		Override:   *override,
		MediaCache: *mediaCache,
		Width:      *width,
		Height:     *height,
		LogLevel:   *logLevel,
		Headless:   *headless,
		MaxTicks:   *maxTicks,
	}

	// Only override config booleans when explicitly supplied on the command line.
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "fullscreen":
			v := *fullscreen
			opts.Fullscreen = &v
		case "no-vsync":
			v := !*noVSync
			opts.VSync = &v
		}
	})

	eng, err := engine.Boot(opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "joa: %v\n", err)
		os.Exit(1)
	}
	defer eng.Window.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := eng.Run(ctx); err != nil && err != context.Canceled {
		fmt.Fprintf(os.Stderr, "joa: runtime error: %v\n", err)
		os.Exit(1)
	}
}
