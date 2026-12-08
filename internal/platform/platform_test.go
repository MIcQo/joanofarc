package platform

import "testing"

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

	w.Close()
	if !w.Closed() || !w.ShouldClose() {
		t.Fatalf("expected Closed() and ShouldClose() after Close()")
	}
}
