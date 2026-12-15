package engine

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/ui"
)

// TestMission1RTSDragReleaseClearsSelectionRect reproduces the Mission 1 RTS
// drag-select bug where releasing the left mouse button (which deletes the key
// from InputSnapshot.MouseDown in glfw_cgo.go) left ps.mouseDown stuck true,
// keeping the selection rectangle stuck on screen, re-running box selection on
// every mouse move, wiping the selection, and blocking move/attack cursors and
// orders (verified against 0x440B30 and 0x42F700).
func TestMission1RTSDragReleaseClearsSelectionRect(t *testing.T) {
	t.Parallel()
	r := newFERig(t)
	eng := r.eng
	eng.fe.loadMission, eng.fe.loadKind = 1, ui.LoadKindNew
	eng.Modes.Request(ModeScenarioLoad)
	r.until("mission", 800, r.mode(ModeMission))
	r.frames(3)

	ps := eng.preview.play
	hud := eng.preview.hud
	if ps == nil || hud == nil {
		t.Fatal("missing play session or HUD")
	}
	// Enable RTS mode (Mission 1 allows RTS when rtsAllow is set or F2 is tested).
	ps.rtsAllow = true
	ps.rts.Toggle()
	ps.cam.SetMode(input.CameraRTS)
	r.frames(2)

	if len(ps.rtsUnits) == 0 {
		t.Fatal("expected projected RTS units in Mission 1")
	}
	var hero, hostile *input.ScreenUnit
	for i := range ps.rtsUnits {
		u := &ps.rtsUnits[i]
		if u.Recno == ps.recno {
			hero = u
		} else if !u.Friendly && !u.Neutral && hostile == nil {
			hostile = u
		}
	}
	if hero == nil {
		t.Fatal("hero not projected in rtsUnits")
	}

	// 1. Press left mouse button over a corner around the hero and drag to box-select.
	x0, y0 := float64(hero.X-60), float64(hero.Y-60)
	x1, y1 := float64(hero.X+60), float64(hero.Y+60)
	r.frame(platform.InputSnapshot{
		MouseX:       x0,
		MouseY:       y0,
		MouseDown:    map[platform.MouseButton]bool{platform.MouseLeft: true},
		MousePressed: map[platform.MouseButton]bool{platform.MouseLeft: true},
	})
	r.frame(platform.InputSnapshot{
		MouseX:    x1,
		MouseY:    y1,
		MouseDown: map[platform.MouseButton]bool{platform.MouseLeft: true},
	})
	if _, _, dragging := ps.rts.Drag(); !dragging {
		t.Fatal("expected active drag while left mouse button is held")
	}
	if hud.rtsModel(ps).Drag == nil {
		t.Fatal("expected visible drag rectangle while dragging")
	}
	if len(ps.rts.Selection()) == 0 {
		t.Fatal("expected hero selected inside drag box")
	}

	// 2. Release left mouse button: glfw_cgo.go deletes MouseLeft from MouseDown.
	r.frame(platform.InputSnapshot{
		MouseX:    x1,
		MouseY:    y1,
		MouseDown: map[platform.MouseButton]bool{}, // released: key absent
	})
	if _, _, dragging := ps.rts.Drag(); dragging {
		t.Fatal("drag rectangle stuck active after mouse button release")
	}
	if hud.rtsModel(ps).Drag != nil {
		t.Fatal("RTS overlay still drawing drag rectangle after release")
	}

	// 3. Move cursor away from hero (e.g. onto empty ground or an enemy):
	// selection must NOT be wiped and move/attack cursor + orders must work.
	targetX, targetY := x1+120, y1+80
	if hostile != nil {
		targetX, targetY = float64(hostile.X), float64(hostile.Y)
	}
	r.frame(platform.InputSnapshot{
		MouseX:    targetX,
		MouseY:    targetY,
		MouseDown: map[platform.MouseButton]bool{},
	})
	if _, _, dragging := ps.rts.Drag(); dragging {
		t.Fatal("drag resumed without mouse press")
	}
	if len(ps.rts.Selection()) == 0 {
		t.Fatal("moving mouse after release wiped RTS selection")
	}
	m := hud.rtsModel(ps)
	if m.Drag != nil {
		t.Fatal("drag rectangle reappeared after moving cursor")
	}
	if hostile != nil {
		if m.Order != ui.OrderAttack {
			t.Fatalf("cursor order over hostile = %v, want OrderAttack", m.Order)
		}
	} else if ps.rtsPick.OnMap && m.Order != ui.OrderMove {
		t.Fatalf("cursor order over ground = %v, want OrderMove", m.Order)
	}

	// 4. Right-click issues an order (not blocked by a stuck drag).
	r.frame(platform.InputSnapshot{
		MouseX:       targetX,
		MouseY:       targetY,
		MouseDown:    map[platform.MouseButton]bool{platform.MouseRight: true},
		MousePressed: map[platform.MouseButton]bool{platform.MouseRight: true},
	})
	totalOrders := 0
	for _, n := range ps.Orders {
		totalOrders += n
	}
	if totalOrders == 0 {
		t.Fatal("right-click order was blocked after drag release")
	}

	// 5. Starting a drag and pausing/exiting RTS clears the drag (0x42F700).
	r.frame(platform.InputSnapshot{
		MouseX:       x0,
		MouseY:       y0,
		MouseDown:    map[platform.MouseButton]bool{platform.MouseLeft: true},
		MousePressed: map[platform.MouseButton]bool{platform.MouseLeft: true},
	})
	if _, _, dragging := ps.rts.Drag(); !dragging {
		t.Fatal("expected drag to start")
	}
	ps.rts.Toggle()
	if _, _, dragging := ps.rts.Drag(); dragging {
		t.Fatal("toggling RTS off must clear active drag")
	}
}

// TestMission1GameOverUnlocksCursorForRetryQuit reproduces the Mission 1 Game
// Over bug where FPS mouse capture remained locked/hidden when Game Over
// triggered, preventing the player from seeing the cursor or clicking
// Retry / Quit (verified against 0x6B8AF0 and 0x6B7160 -> 0x592C30).
func TestMission1GameOverUnlocksCursorForRetryQuit(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	bootFPS := func(t *testing.T) *feRig {
		t.Helper()
		eng, err := Boot(BootOptions{
			ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
			DataDir:    root, Headless: true, Width: 1024, Height: 768,
			SkipMovies: true, HUD: true, NoAI: true, Scheme: "fps",
			SimSeed: 1, CosmeticSeed: 2,
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(eng.Close)
		eng.Config.SaveDir = t.TempDir()
		r := &feRig{t: t, eng: eng, win: eng.Window.(*platform.HeadlessWindow)}
		eng.fe.loadMission, eng.fe.loadKind = 1, ui.LoadKindNew
		eng.Modes.Request(ModeScenarioLoad)
		r.until("mission", 800, r.mode(ModeMission))
		r.frames(5)
		return r
	}

	t.Run("Retry", func(t *testing.T) {
		r := bootFPS(t)
		eng := r.eng
		if !r.win.CursorCaptured() {
			t.Fatal("expected FPS mode to capture cursor during active play")
		}
		eng.preview.mission.script.State().GameOverMsg = "Joan has fallen."
		r.frames(2)
		if eng.preview.flow.over == nil || !eng.Paused() {
			t.Fatal("expected game over screen active and world paused")
		}
		if r.win.CursorCaptured() {
			t.Fatal("cursor remained captured/hidden on Game Over screen")
		}
		r.frames(40) // advance Game Over intro animation to stage 4 (buttons ready)
		if !eng.preview.flow.over.Ready() {
			t.Fatal("Game Over buttons not ready")
		}
		if r.win.CursorCaptured() {
			t.Fatal("cursor must stay unlocked/visible while Game Over buttons are shown")
		}
		r.click(512, 576) // Restart Mission
		r.until("loading", 5, r.mode(ModeScenarioLoad))
		r.until("restarted mission", 800, r.mode(ModeMission))
		if eng.preview.flow.over != nil || eng.fe.cur != 1 {
			t.Fatal("expected Mission 1 restarted cleanly")
		}
	})

	t.Run("Quit", func(t *testing.T) {
		r := bootFPS(t)
		eng := r.eng
		if !r.win.CursorCaptured() {
			t.Fatal("expected FPS mode to capture cursor during active play")
		}
		eng.preview.mission.script.State().GameOverMsg = "Joan has fallen."
		r.frames(42)
		if eng.preview.flow.over == nil || !eng.preview.flow.over.Ready() {
			t.Fatal("Game Over screen not ready")
		}
		if r.win.CursorCaptured() {
			t.Fatal("cursor remained captured/hidden on Game Over screen")
		}
		r.click(512, 656) // Quit to Main Menu
		if eng.fe.quit == nil || eng.preview.flow.over != nil {
			t.Fatalf("expected quit fade started and panel hidden: quit=%v over=%v", eng.fe.quit != nil, eng.preview.flow.over != nil)
		}
	})
}

// TestMission1LoadingToDialoguePreservesFullscreenViewport drives the full
// Mission 1 ModeScenarioLoad -> warmGPU (512x256 save preview) -> LoadFade ->
// LoadHold -> ModeMission transition on a HiDPI 2048x1536 framebuffer and
// verifies that every rendered loading frame preserves the full-screen
// viewport (never collapsing to the 512x256 bottom-left save-preview quad).
func TestMission1LoadingToDialoguePreservesFullscreenViewport(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	const fbW, fbH = 2048, 1536
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root, Headless: true, Width: fbW, Height: fbH,
		SkipMovies: true, HUD: true, NoAI: true, SimSeed: 1, CosmeticSeed: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	eng.Config.SaveDir = t.TempDir()
	win := eng.Window.(*platform.HeadlessWindow)
	dev := win.NullDevice()

	eng.fe.loadMission, eng.fe.loadKind = 1, ui.LoadKindNew
	eng.Modes.Request(ModeScenarioLoad)

	wantFullVP := [4]int{0, 0, fbW, fbH}
	sawFadeFrames := 0
	for i := 0; i < 1200 && eng.Modes.Current() != ModeMission; i++ {
		win.EnqueueInput(platform.InputSnapshot{Focused: true})
		eng.StepFrame(33 * time.Millisecond)
		if eng.Modes.Current() == ModeScenarioLoad && eng.fe.loading.m != nil {
			phase := eng.fe.loading.m.Phase
			if phase == ui.LoadFade || phase == ui.LoadHold {
				sawFadeFrames++
				if dev.LastViewport != wantFullVP {
					t.Fatalf("loading phase %d frame %d viewport = %v, want %v (collapsed to bottom-left quad)",
						phase, i, dev.LastViewport, wantFullVP)
				}
				if dev.ActiveFBO != 0 {
					t.Fatalf("loading phase %d frame %d ActiveFBO = %d, want 0", phase, i, dev.ActiveFBO)
				}
			}
		}
	}
	if eng.Modes.Current() != ModeMission {
		t.Fatalf("did not reach ModeMission (mode=%v)", eng.Modes.Current())
	}
	if sawFadeFrames == 0 {
		t.Fatal("expected to observe LoadFade/LoadHold frames after warmGPU")
	}
	// Step into opening Mission 1 frames and confirm full-screen viewport holds.
	for i := 0; i < 5; i++ {
		win.EnqueueInput(platform.InputSnapshot{Focused: true})
		eng.StepFrame(33 * time.Millisecond)
		if dev.LastViewport != wantFullVP {
			t.Fatalf("opening mission frame %d viewport = %v, want %v", i, dev.LastViewport, wantFullVP)
		}
	}
}
