package engine

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"joanofarc/internal/format/replay"
	"joanofarc/internal/platform"
)

func TestReplayInputRoundTrip(t *testing.T) {
	s := press(platform.KeyA, true)
	s.MousePressed = map[platform.MouseButton]bool{platform.MouseLeft: true}
	s.MouseX, s.ScrollY = 12, -1
	s.Pad = platform.PadState{Present: true, X: 0.5, Hat: 9000, Buttons: []bool{false, true}}
	got := decodeInput(encodeInput(s))
	if !got.KeysDown[platform.KeyA] || !got.KeysDown[platform.KeyLeftShift] || !got.KeysPressed[platform.KeyA] ||
		!got.MousePressed[platform.MouseLeft] || got.MouseX != 12 || got.ScrollY != -1 || got.Pad.Hat != 9000 || !got.Pad.Buttons[1] || !got.Focused {
		t.Fatalf("round trip %+v", got)
	}
}

// Record a headless Mission 1 run, then replay it in a fresh engine: the
// final state hash must match the recording's (needs the game data).
func TestReplayRecordAndRun(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	dir := t.TempDir()
	rp := filepath.Join(dir, "m1.jrp")
	opts := BootOptions{ConfigPath: filepath.Join(dir, "joa.toml"), DataDir: root, Headless: true, Width: 640, Height: 480,
		Mission: 1, Play: true, Scheme: "K", NoAI: true, SimSeed: 7, CosmeticSeed: 7, ReplayRecord: rp}
	e, err := Boot(opts)
	if err != nil {
		t.Fatal(err)
	}
	hw := e.Window.(*platform.HeadlessWindow)
	for i := 0; i < 90; i++ {
		in := keys(platform.KeyUp)
		if i%30 == 0 {
			in.KeysPressed[platform.KeyUp] = true
		}
		hw.EnqueueInput(in)
		if e.OriginalLoop {
			e.pumpEvents()
		}
		e.StepFrame(time.Duration(2+i%3) * time.Millisecond)
	}
	want := e.Checkpoint(90, true)
	e.Close()

	f, err := ReadReplayFile(rp)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Frames) != 90 || f.Header.SimSeed != 7 || !f.Header.Boot.Play || f.Header.Version != replay.Version {
		t.Fatalf("header %+v, %d frames", f.Header, len(f.Frames))
	}
	ro, err := BootOptionsFromReplay(f.Header)
	if err != nil {
		t.Fatal(err)
	}
	ro.ConfigPath, ro.DataDir = filepath.Join(dir, "run.toml"), root
	r, err := Boot(ro)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if d := ReplayFingerprintDiff(f, r); len(d) != 0 {
		t.Fatalf("fingerprint %v", d)
	}
	cps, err := RunReplay(r, f, 30, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(cps) != 3 || cps[2].Tick != 90 {
		t.Fatalf("checkpoints %d", len(cps))
	}
	if d := replay.Bisect([]replay.Checkpoint{want}, cps[2:]); d != nil {
		t.Fatalf("replay diverges: fields %v", d.Fields)
	}
}
