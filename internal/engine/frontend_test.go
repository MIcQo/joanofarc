package engine

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"joanofarc/internal/platform"
	"joanofarc/internal/ui"
)

// feRig drives a headless engine through the front end on a synthetic frame
// clock (33 ms per frame, no real waiting).
type feRig struct {
	t   *testing.T
	eng *Engine
	win *platform.HeadlessWindow
}

func newFERig(t *testing.T) *feRig {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root, Headless: true, Width: 1024, Height: 768,
		SkipMovies: true, HUD: true, NoAI: true, SimSeed: 1, CosmeticSeed: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	eng.Config.SaveDir = t.TempDir() // never touch the real profile
	return &feRig{t: t, eng: eng, win: eng.Window.(*platform.HeadlessWindow)}
}

func (r *feRig) frame(in platform.InputSnapshot) {
	in.Focused = true
	r.win.EnqueueInput(in)
	r.eng.StepFrame(33 * time.Millisecond)
}

func (r *feRig) frames(n int) {
	for i := 0; i < n; i++ {
		r.frame(platform.InputSnapshot{})
	}
}

// until runs frames until cond holds or max frames pass.
func (r *feRig) until(what string, max int, cond func() bool) {
	r.t.Helper()
	for i := 0; i < max; i++ {
		if cond() {
			return
		}
		r.frame(platform.InputSnapshot{})
	}
	if !cond() {
		r.t.Fatalf("timeout waiting for %s (mode %v)", what, r.eng.Modes.Current())
	}
}

func (r *feRig) mode(m Mode) func() bool { return func() bool { return r.eng.Modes.Current() == m } }

// click presses and releases the left button at a canvas position.
func (r *feRig) click(x, y float32) {
	fw, fh := r.eng.Window.FramebufferSize()
	px, py := ui.Default.CanvasToWindow(x, y, fw, fh, r.eng.Rules.WidescreenUI)
	r.frame(platform.InputSnapshot{MouseX: float64(px), MouseY: float64(py)}) // hover
	r.frame(platform.InputSnapshot{MouseX: float64(px), MouseY: float64(py), MouseDown: map[platform.MouseButton]bool{platform.MouseLeft: true}})
	r.frame(platform.InputSnapshot{MouseX: float64(px), MouseY: float64(py)})
}

func (r *feRig) key(k platform.Key) {
	r.frame(platform.InputSnapshot{KeysDown: map[platform.Key]bool{k: true}, KeysPressed: map[platform.Key]bool{k: true}})
}

// newGame clicks New Campaign and the difficulty row (0..3) from the idle menu.
func (r *feRig) newGame(diff int) {
	r.t.Helper()
	m := r.eng.fe.menu
	r.until("menu rows", 300, func() bool { return m.m != nil && m.m.Active() })
	r.click(256, 260) // New Campaign
	r.until("difficulty rows", 60, func() bool { return m.m.Sub && m.m.Active() })
	r.click(256, float32(224+52*diff+24))
}

// The headless launch: movies skipped -> mode 1 -> mode 3 main menu -> New
// Campaign -> HARD -> loading screen (mode 12) -> mission 1 (mode 9) -> Quit to
// Main Menu (fade, teardown) -> mode 3 -> New Campaign again: the play path is
// re-entrant.
func TestFrontEndNewGameQuitToMenuAndAgain(t *testing.T) {
	t.Parallel()
	r := newFERig(t)
	eng := r.eng
	r.until("main menu", 20, r.mode(ModeMainMenu))
	if eng.preview != nil {
		t.Fatal("the default launch must not start a mission")
	}
	r.frames(5)
	r.newGame(2) // HARD
	r.until("loading screen", 200, r.mode(ModeScenarioLoad))
	if eng.fe.difficulty != 2 || !eng.fe.diffSet || eng.fe.loadMission != 1 || eng.fe.loadKind != ui.LoadKindNew {
		t.Fatalf("new game state: %+v", eng.fe)
	}
	if b, err := os.ReadFile(filepath.Join(eng.Config.SaveDir, "CONFIG.DAT")); err != nil || b[0x0A] != 2 {
		t.Fatalf("CONFIG +0x0A difficulty not stored: %v", err)
	}
	r.until("mission", 600, r.mode(ModeMission))
	if eng.preview == nil || eng.preview.play == nil || eng.preview.hud == nil || eng.fe.cur != 1 {
		t.Fatal("mission 1 did not start")
	}
	if eng.preview.play.cb.level != 2 {
		t.Fatalf("difficulty %d, want 2 (HARD)", eng.preview.play.cb.level)
	}
	if eng.Paused() || !eng.UIOwnsEscape {
		t.Fatal("mission starts running with Esc owned by the in-game menu")
	}
	r.frames(10)
	first := eng.preview

	// In-game menu: Quit to Main Menu fades out and returns to mode 3.
	if eng.preview.hud.sc.hooks.QuitMenu == nil || eng.preview.hud.sc.hooks.Restart == nil || eng.preview.hud.sc.hooks.Next == nil {
		t.Fatal("in-game menu hooks are not wired")
	}
	eng.preview.hud.sc.hooks.QuitMenu()
	r.until("main menu again", 200, r.mode(ModeMainMenu))
	if eng.preview != nil || eng.Paused() || eng.fe.quit != nil {
		t.Fatalf("teardown: preview %v paused %v quit %v", eng.preview != nil, eng.Paused(), eng.fe.quit != nil)
	}
	if !eng.UIOwnsEscape {
		t.Fatal("the menu owns Esc")
	}

	// Second round trip.
	r.newGame(0)
	r.until("mission again", 800, r.mode(ModeMission))
	if eng.preview == nil || eng.preview == first || eng.preview.play.cb.level != 0 {
		t.Fatal("the second mission is not a fresh one at EASY")
	}
	r.frames(10)

	// Restart -> mode 12 kind 0 -> a fresh mission 1.
	second := eng.preview
	eng.preview.hud.sc.hooks.Restart()
	r.until("loading (restart)", 5, r.mode(ModeScenarioLoad))
	if eng.fe.loadKind != ui.LoadKindNew || eng.fe.loadMission != 1 {
		t.Fatalf("restart request: %d/%d", eng.fe.loadMission, eng.fe.loadKind)
	}
	r.until("mission after restart", 800, r.mode(ModeMission))
	if eng.preview == second || eng.fe.cur != 1 {
		t.Fatal("restart did not rebuild the mission")
	}
	r.frames(5)

	// Next Mission -> 13 -> 12 (transition, >= 5 s) -> mission 2.
	eng.preview.hud.sc.hooks.Next()
	r.until("hop", 5, func() bool {
		return eng.Modes.Current() == ModeNextMissionHop || eng.Modes.Current() == ModeScenarioLoad
	})
	r.until("loading (next)", 5, r.mode(ModeScenarioLoad))
	if eng.fe.loadKind != ui.LoadKindNew || eng.fe.loadMission != 2 {
		t.Fatalf("next request: %d/%d", eng.fe.loadMission, eng.fe.loadKind)
	}
	start := eng.Clock.RealTimeMS
	r.until("mission 2", 800, r.mode(ModeMission))
	if eng.fe.cur != 2 || eng.Clock.RealTimeMS-start < 5000 {
		t.Fatalf("mission %d after %d ms (a transition waits 5000 ms)", eng.fe.cur, eng.Clock.RealTimeMS-start)
	}
}

func TestFrontEndQuitToWindowsFades(t *testing.T) {
	r := newFERig(t)
	r.until("main menu", 20, r.mode(ModeMainMenu))
	m := r.eng.fe.menu
	r.until("rows", 300, func() bool { return m.m.Active() })
	r.click(256, 528+36) // Quit: no confirm popup
	r.frames(3)
	if r.eng.QuitRequested {
		t.Fatal("quit exits only after the slide-out and the fade")
	}
	r.until("quit", 200, func() bool { return r.eng.QuitRequested })
	if r.eng.fe.menu.page != ui.PageNone {
		t.Fatal("no dialog")
	}
}

func TestFrontEndOptionsAndLoadPagesOpenAndClose(t *testing.T) {
	r := newFERig(t)
	r.until("main menu", 20, r.mode(ModeMainMenu))
	m := r.eng.fe.menu
	r.until("rows", 300, func() bool { return m.m.Active() })
	r.click(256, 376+36) // Options: the rows leave and Joan fades before the page opens
	r.until("options page", 200, func() bool { return m.page == ui.PageOptions })
	if m.page != ui.PageOptions || m.opt.Shift != 0 {
		t.Fatalf("options page: %v", m.page)
	}
	r.key(platform.KeyEscape)
	r.key(platform.KeyEscape)
	if m.page != ui.PageNone || r.eng.QuitRequested {
		t.Fatalf("Esc closes the options (page %v quit %v)", m.page, r.eng.QuitRequested)
	}
	r.until("rows back", 300, func() bool { return m.m.Active() })
	r.click(256, 300+36) // Load a Campaign
	r.until("load page", 200, func() bool { return m.page == ui.PageLoad })
	if m.page != ui.PageLoad || m.sl.Shift != 0 || m.sl.Save {
		t.Fatalf("load page: %v", m.page)
	}
	r.key(platform.KeyEscape)
	if m.page != ui.PageNone {
		t.Fatal("Esc closes the load page")
	}
}

func TestFrontEndCreditsEscReturnsToMenu(t *testing.T) {
	r := newFERig(t)
	r.until("main menu", 20, r.mode(ModeMainMenu))
	m := r.eng.fe.menu
	r.until("rows", 300, func() bool { return m.m.Active() })
	r.click(256, 452+36) // Credits
	r.until("credits", 200, r.mode(ModeCredits))
	r.frames(20)
	r.key(platform.KeyEscape)
	r.until("menu", 40, r.mode(ModeMainMenu))
	if r.eng.QuitRequested {
		t.Fatal("Esc must only skip the credits")
	}
}

func TestFrontEndGameOverRestart(t *testing.T) {
	t.Parallel()
	r := newFERig(t)
	eng := r.eng
	eng.fe.loadMission, eng.fe.loadKind = 1, ui.LoadKindNew
	eng.Modes.Request(ModeScenarioLoad)
	r.until("mission", 800, r.mode(ModeMission))
	r.frames(5)
	sc := eng.preview.mission.script
	if sc == nil {
		t.Fatal("no mission script")
	}
	sc.State().GameOverMsg = "Joan has fallen."
	r.frames(2)
	if eng.preview.flow.over == nil || !eng.Paused() {
		t.Fatal("call_gameover_msg shows the game over screen and pauses the world")
	}
	r.frames(40) // animation to stage 4 (about 2 s)
	if !eng.preview.flow.over.Ready() {
		t.Fatal("buttons not ready")
	}
	r.click(512, 576) // Restart Mission
	r.until("loading", 5, r.mode(ModeScenarioLoad))
	r.until("restarted mission", 800, r.mode(ModeMission))
	if eng.preview.flow.over != nil || eng.fe.cur != 1 {
		t.Fatal("fresh mission after the restart")
	}
}

// show_ending(1) runs the bad ending over the paused mission and ends in the
// credits; the world is released again.
func TestFrontEndBadEndingGoesToCredits(t *testing.T) {
	t.Parallel()
	r := newFERig(t)
	eng := r.eng
	eng.fe.loadMission, eng.fe.loadKind = 1, ui.LoadKindNew
	eng.Modes.Request(ModeScenarioLoad)
	r.until("mission", 800, r.mode(ModeMission))
	r.frames(5)
	eng.preview.mission.script.State().Ending = 1
	r.frames(3)
	if eng.fe.ending == nil || !eng.Paused() {
		t.Fatal("the ending pauses the world")
	}
	r.until("credits", 12000, r.mode(ModeCredits))
	if eng.fe.ending != nil || eng.Paused() {
		t.Fatal("the ending is torn down")
	}
}

// Game over "Quit to main menu" hides the panel at once (0x6B7D50) and the quit
// fade runs over the plain world.
func TestFrontEndGameOverQuitHidesPanel(t *testing.T) {
	t.Parallel()
	r := newFERig(t)
	eng := r.eng
	eng.fe.loadMission, eng.fe.loadKind = 1, ui.LoadKindNew
	eng.Modes.Request(ModeScenarioLoad)
	r.until("mission", 800, r.mode(ModeMission))
	r.frames(5)
	eng.preview.mission.script.State().GameOverMsg = "Joan has fallen."
	r.frames(42)
	if eng.preview.flow.over == nil || !eng.preview.flow.over.Ready() {
		t.Fatal("game over not ready")
	}
	r.click(512, 656) // Quit to main menu
	if eng.fe.quit == nil || eng.preview.flow.over != nil {
		t.Fatalf("quit %v, panel hidden %v", eng.fe.quit != nil, eng.preview.flow.over == nil)
	}
}
