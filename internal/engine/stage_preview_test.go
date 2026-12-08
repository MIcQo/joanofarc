package engine

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"joanofarc/internal/format/level"
)

func TestBootStagePreviewAndCapture(t *testing.T) {
	root := t.TempDir()
	stageDir := filepath.Join(root, "map", "scenario1")
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, int32(2))
	_ = binary.Write(&buf, binary.LittleEndian, int32(2))
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))
	for p := 0; p < 16; p++ {
		plane := make([]byte, 9)
		if p == 0 {
			plane[0], plane[1], plane[3], plane[4] = 1, 1, 1, 1
		}
		buf.Write(level.EncodeRLE(plane))
	}
	if err := os.WriteFile(filepath.Join(stageDir, "S1L1.gri"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. One-shot capture mode via engine.Boot.
	capPath := filepath.Join(t.TempDir(), "cap.png")
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root,
		Stage:      "S1L1",
		Pose:       "64,64,0,45,30,300",
		CaptureOut: capPath,
		Width:      64,
		Height:     48,
		Headless:   true,
	})
	if err != nil {
		t.Fatalf("Boot(-capture): %v", err)
	}
	eng.Close()
	if st, err := os.Stat(capPath); err != nil || st.Size() == 0 {
		t.Fatalf("expected non-empty capture PNG at %s: err=%v", capPath, err)
	}

	// 2. Interactive headless run for 3 ticks.
	eng2, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa2.toml"),
		DataDir:    root,
		Stage:      "S1L1",
		Width:      64,
		Height:     48,
		Headless:   true,
		MaxTicks:   3,
	})
	if err != nil {
		t.Fatalf("Boot(interactive): %v", err)
	}
	defer eng2.Close()

	if err := eng2.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if eng2.Clock.Tick < 3 || eng2.RenderFrames == 0 {
		t.Fatalf("expected >=3 ticks and >=1 render frame, got ticks=%d render=%d", eng2.Clock.Tick, eng2.RenderFrames)
	}
}
