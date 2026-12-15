package rendering

import (
	"testing"

	"joanofarc/internal/platform"
	"joanofarc/internal/rules"
)

// TestFlushUIResetsViewportAfterSavePreview reproduces the loading-screen
// shrinking bug: during mode 12 (loading), the mission's Scene runs
// RenderSavePreviewBMP (512x256) on the shared GL context. Before the fix,
// the loading screen's Scene.FlushUI did not reset its StateCache, so its
// cached viewport matched the requested full-screen viewport and skipped
// gl.Viewport — leaving the loading screen rendered inside a 512x256
// bottom-left rectangle on a black screen for the fade before Mission 1 dialogue.
func TestFlushUIResetsViewportAfterSavePreview(t *testing.T) {
	dev := platform.NewNullRenderDevice()
	loadingScene := NewScene(dev)
	defer loadingScene.Close()
	missionScene := NewScene(dev)
	defer missionScene.Close()

	const winW, winH = 2048, 1536 // HiDPI 4:3 framebuffer
	wantVP := [4]int{0, 0, winW, winH}

	// Frame 1: loading screen draws full-screen, populating loadingScene.State.
	loadingScene.UI2D.DrawRect(0, 0, VirtualWidth, VirtualHeight, [4]float32{1, 1, 1, 1})
	if _, err := loadingScene.FlushUI(winW, winH, false); err != nil {
		t.Fatal(err)
	}
	if dev.LastViewport != wantVP {
		t.Fatalf("initial loading viewport = %v, want %v", dev.LastViewport, wantVP)
	}

	// warmGPU: missionScene renders the 512x256 save preview on the same device.
	cam := NewCamera(Pose{Distance: 500}, winW, winH)
	if _, err := missionScene.RenderSavePreviewBMP(cam, 720, WeatherNone, rules.Parity()); err != nil {
		t.Fatal(err)
	}
	wantPreviewVP := [4]int{0, 0, SavePreviewWidth, SavePreviewHeight}
	if dev.LastViewport != wantPreviewVP {
		t.Fatalf("save preview viewport = %v, want %v", dev.LastViewport, wantPreviewVP)
	}

	// Frame 2 (LoadFade / LoadHold before dialogue): loadingScene draws again.
	// FlushUI must reset its StateCache and restore the full-screen viewport.
	loadingScene.UI2D.DrawRect(0, 0, VirtualWidth, VirtualHeight, [4]float32{1, 1, 1, 1})
	if _, err := loadingScene.FlushUI(winW, winH, false); err != nil {
		t.Fatal(err)
	}
	if dev.LastViewport != wantVP {
		t.Fatalf("post-prewarm loading viewport = %v, want %v (shrank to bottom-left quad)", dev.LastViewport, wantVP)
	}
	if dev.ActiveFBO != 0 {
		t.Fatalf("post-prewarm ActiveFBO = %d, want 0", dev.ActiveFBO)
	}
}
