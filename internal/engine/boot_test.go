package engine

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBootHeadlessWithDataDirAndConfig(t *testing.T) {
	t.Parallel()
	dataDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dataDir, "SOFTBONE.SYS"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	cfgPath := filepath.Join(t.TempDir(), "joa.toml")
	cfg := DefaultConfig()
	cfg.DataDir = dataDir
	cfg.Window.Width = 1280
	cfg.Window.Height = 720
	if err := SaveConfig(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}

	var logBuf bytes.Buffer
	eng, err := Boot(BootOptions{
		ConfigPath: cfgPath,
		Headless:   true,
		FixedTick:  true,
		MaxTicks:   6,
		LogOut:     &logBuf,
	})
	if err != nil {
		t.Fatalf("Boot: %v", err)
	}
	defer eng.Window.Close()

	if !eng.DevFlags.SoftBone {
		t.Fatalf("expected SOFTBONE.SYS devflag detected during Boot")
	}
	if w, h := eng.Window.FramebufferSize(); w != 1280 || h != 720 {
		t.Fatalf("window size = (%d,%d), want (1280,720)", w, h)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := eng.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if eng.Clock.Tick != 6 || eng.Clock.RealTimeMS != 200 {
		t.Fatalf("after 6 ticks: Tick=%d RealTimeMS=%d, want (6, 200)", eng.Clock.Tick, eng.Clock.RealTimeMS)
	}
}
