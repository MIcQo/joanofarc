package platform

import (
	"context"
	"errors"
	"testing"
)

func TestPlayPCMPreflight(t *testing.T) {
	ctx := context.Background()
	if err := PlayPCM(ctx, nil, 1, 8000); err != nil {
		t.Fatalf("empty clip: %v", err)
	}
	if err := PlayPCM(ctx, []int16{0}, 2, 8000); err == nil {
		t.Fatal("accepted an incomplete stereo frame")
	}
	if err := PlayPCM(ctx, []int16{0}, 1, 0); err == nil {
		t.Fatal("accepted a zero sample rate")
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if err := PlayPCM(ctx, []int16{0}, 1, 8000); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled playback returned %v", err)
	}
}

func TestFramebufferCursor(t *testing.T) {
	x, y := framebufferCursor(32.5, 48, 640, 480, 1280, 720)
	if x != 65 || y != 72 {
		t.Fatalf("framebuffer cursor = (%g,%g), want (65,72)", x, y)
	}
	x, y = framebufferCursor(32.5, 48, 640, 480, 0, 0)
	if x != 32.5 || y != 48 {
		t.Fatalf("minimized cursor = (%g,%g), want (32.5,48)", x, y)
	}
}

func TestHeadlessWindow(t *testing.T) {
	cfg := DefaultWindowConfig()
	if cfg.Width != 1024 || cfg.Height != 768 || cfg.Title != DefaultWindowTitle {
		t.Fatalf("unexpected DefaultWindowConfig: %+v", cfg)
	}

	w := NewHeadlessWindow(cfg)
	if gw, gh := w.FramebufferSize(); gw != 1024 || gh != 768 {
		t.Fatalf("FramebufferSize = (%d,%d), want (1024,768)", gw, gh)
	}
	if !w.Focused() {
		t.Fatalf("expected HeadlessWindow to start focused")
	}

	w.EnqueueInput(InputSnapshot{
		KeysDown:    map[Key]bool{KeyEscape: true},
		KeysPressed: map[Key]bool{KeyEscape: true},
		Focused:     true,
	})
	snap := w.PollEvents()
	if !snap.IsKeyDown(KeyEscape) || !snap.IsKeyPressed(KeyEscape) {
		t.Fatalf("expected Escape pressed in snapshot: %+v", snap)
	}

	w.Clear(0.1, 0.2, 0.3, 1.0)
	w.SwapBuffers()
	if w.ClearCalls != 1 || w.SwapCalls != 1 || w.PollCalls != 1 {
		t.Fatalf("unexpected call counts: poll=%d clear=%d swap=%d", w.PollCalls, w.ClearCalls, w.SwapCalls)
	}

	dev := w.RenderDevice()
	if dev == nil {
		t.Fatalf("HeadlessWindow.RenderDevice() returned nil")
	}
	prog, err := dev.CreateProgram("vert", "frag")
	if err != nil || prog == 0 {
		t.Fatalf("CreateProgram failed: id=%d err=%v", prog, err)
	}
	mesh := dev.CreateMesh(make([]byte, 32), VertexLayout{Stride: 32}, []uint32{0, 1, 2}, false)
	dev.UseProgram(prog)
	dev.DrawMesh(mesh)
	if w.NullDevice().DrawCalls != 1 {
		t.Fatalf("DrawCalls = %d, want 1", w.NullDevice().DrawCalls)
	}
	px := dev.ReadPixelsRGBA(0, 0, 4, 2)
	if len(px) != 4*2*4 {
		t.Fatalf("ReadPixelsRGBA len = %d, want 32", len(px))
	}

	w.Close()
	if !w.Closed() || !w.ShouldClose() {
		t.Fatalf("expected Closed() and ShouldClose() after Close()")
	}
}

// MouseClicked: a down edge against the caller's previous state, or the
// MousePressed latch of a tap released before the poll; a held button is
// not a new click.
func TestMouseClicked(t *testing.T) {
	down := map[MouseButton]bool{MouseLeft: true}
	latch := map[MouseButton]bool{MouseLeft: true}
	cases := []struct {
		name    string
		in      InputSnapshot
		wasDown bool
		want    bool
	}{
		{"edge", InputSnapshot{MouseDown: down}, false, true},
		{"held", InputSnapshot{MouseDown: down}, true, false},
		{"tap", InputSnapshot{MousePressed: latch}, false, true},
		{"re-press while held", InputSnapshot{MouseDown: down, MousePressed: latch}, true, true},
		{"idle", InputSnapshot{}, false, false},
		{"release", InputSnapshot{}, true, false},
	}
	for _, c := range cases {
		if got := c.in.MouseClicked(MouseLeft, c.wasDown); got != c.want {
			t.Errorf("%s: MouseClicked = %v, want %v", c.name, got, c.want)
		}
	}
	if (InputSnapshot{MousePressed: latch}).MouseClicked(MouseRight, false) {
		t.Error("the left latch must not click the right button")
	}
}
