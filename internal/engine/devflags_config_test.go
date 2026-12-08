package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"joanofarc/internal/resources/vfs"
)

func TestDetectDevFlagsCaseInsensitive(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"mixedvp.sys", "SUPER_CHEAT_MODE.SYS", "No_Save_Preview_Pict.sys"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	fsys, err := vfs.OpenDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	flags := DetectDevFlags(fsys)
	if !flags.MixedVP || !flags.SuperCheatMode || !flags.NoSavePreviewPict {
		t.Fatalf("unexpected flags: %+v", flags)
	}
	if flags.SoftVP || flags.SoftBone || flags.FreeWorldVideoMemory || flags.OutputBMP || flags.FastFlip {
		t.Fatalf("unexpected extra flags set: %+v", flags)
	}

	wantNames := []string{"MIXEDVP.SYS", "no_save_preview_pict.sys", "super_cheat_mode.sys"}
	if got := flags.ActiveNames(); !reflect.DeepEqual(got, wantNames) {
		t.Fatalf("ActiveNames() = %v, want %v", got, wantNames)
	}
}

func TestConfigTOMLRoundTrip(t *testing.T) {
	cfg := DefaultConfig()
	if !cfg.Rules.IsParity() {
		t.Fatalf("DefaultConfig must default to parity rules")
	}

	cfg.DataDir = `/games/Joan of Arc`
	cfg.Window.Width = 1920
	cfg.Window.Height = 1080
	cfg.Window.Fullscreen = true
	cfg.Window.VSync = false
	cfg.LogLevel = "debug"
	cfg.DevFlags.SuperCheatMode = true
	cfg.Rules.SmoothRender = true

	p := filepath.Join(t.TempDir(), "sub", "joa.toml")
	if err := SaveConfig(p, cfg); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	got, err := LoadConfig(p)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if !reflect.DeepEqual(got, cfg) {
		t.Fatalf("round-trip mismatch:\n got: %+v\nwant: %+v", got, cfg)
	}

	// Missing config file returns DefaultConfig cleanly.
	def, err := LoadConfig(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatalf("LoadConfig(missing): %v", err)
	}
	if !reflect.DeepEqual(def, DefaultConfig()) {
		t.Fatalf("LoadConfig(missing) = %+v, want DefaultConfig()", def)
	}
}
