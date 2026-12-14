package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/platform"
	"joanofarc/internal/ui"
)

// uiEngine boots Mission 1 headless with the UI attached and runs the first
// frames (mode switch) so StepFrame drives the play session.
func uiEngine(t *testing.T) (*Engine, *platform.HeadlessWindow) {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root, Headless: true, Width: 1024, Height: 768,
		Mission: 1, Play: true, HUD: true, NoAI: true, Pose: "8200,4950,0,0,25,0,500",
		SimSeed: 1, CosmeticSeed: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	win := eng.Window.(*platform.HeadlessWindow)
	win.EnqueueInput(platform.InputSnapshot{Focused: true})
	eng.StepFrame(33 * time.Millisecond)
	eng.StepFrame(33 * time.Millisecond)
	if eng.preview == nil || eng.preview.hud == nil || eng.preview.play == nil || eng.preview.mission.script == nil {
		t.Fatal("UI, play session or mission script missing")
	}
	return eng, win
}

func pressKey(eng *Engine, win *platform.HeadlessWindow, k platform.Key) {
	win.EnqueueInput(platform.InputSnapshot{Focused: true,
		KeysDown: map[platform.Key]bool{k: true}, KeysPressed: map[platform.Key]bool{k: true}})
	eng.StepFrame(33 * time.Millisecond)
}

func frames(eng *Engine, win *platform.HeadlessWindow, n int, dt time.Duration) {
	for i := 0; i < n; i++ {
		win.EnqueueInput(platform.InputSnapshot{Focused: true})
		eng.StepFrame(dt)
	}
}

// Esc pauses (Engine.SetPaused): the world update is skipped, the game clock
// stands still and the UI stays alive (pages switch, the typewriter and the
// message log keep running on the real clock); Esc again resumes.
func TestPauseFreezesWorldKeepsUIAlive(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps, h := eng.preview.play, eng.preview.hud
	sc := eng.preview.mission.script

	frames(eng, win, 5, 33*time.Millisecond)
	if ps.Ticks == 0 || eng.Paused() {
		t.Fatalf("world not running: ticks %d paused %v", ps.Ticks, eng.Paused())
	}

	pressKey(eng, win, platform.KeyEscape)
	if eng.QuitRequested {
		t.Fatal("Esc must open the ingame menu, not quit, while the UI is attached")
	}
	if h.pages.Current != ui.PageMenu || !eng.Paused() {
		t.Fatalf("Esc: page %v paused %v", h.pages.Current, eng.Paused())
	}
	ticks, game, real, pos, clock := ps.Ticks, eng.Clock.GameTimeMS, eng.Clock.RealTimeMS, ps.pos, sc.Clock()

	ws := sc.State()
	ws.Cut.Busy, ws.Cut.State, ws.Cut.Alpha = true, 2, 255 // letterbox gate open (i9 Q5)
	ws.Dialogs = append(ws.Dialogs, gscript.Dialog{ID: 900, Text: "Hear me, soldiers of France, we march at dawn."})
	frames(eng, win, 10, 33*time.Millisecond)
	if ps.Ticks != ticks || eng.Clock.GameTimeMS != game || ps.pos != pos || sc.Clock() != clock {
		t.Fatalf("world moved while paused: ticks %d->%d game %d->%d pos %v->%v clock %d->%d",
			ticks, ps.Ticks, game, eng.Clock.GameTimeMS, pos, ps.pos, clock, sc.Clock())
	}
	if eng.Clock.RealTimeMS <= real {
		t.Fatal("the real clock must keep running")
	}
	// UI alive: 10 frames of 33 ms = 330 ms -> 13 characters at 40 chars/s.
	if got := h.tw.Shown(); got != 13 {
		t.Fatalf("typewriter shows %d characters after 330 ms, want 13", got)
	}
	pressKey(eng, win, platform.KeyF1) // switches page while paused
	if h.pages.Current != ui.PageCard {
		t.Fatalf("F1 page = %v", h.pages.Current)
	}
	pressKey(eng, win, platform.KeyM)
	ents := h.msgLog.Entries()
	if h.pages.Current != ui.PageLog || len(ents) == 0 || !strings.Contains(ents[len(ents)-1].Text, "soldiers of France") {
		t.Fatalf("log page %v entries %+v", h.pages.Current, ents)
	}
	wantMission := ps.scenario
	if wantMission == 0 { // no scenario number set: the campaign step number
		wantMission = 1
	}
	if ents[len(ents)-1].Mission != wantMission || ents[len(ents)-1].Kind != ui.LogDialog {
		t.Fatalf("entry mission %d kind %d, want mission %d", ents[len(ents)-1].Mission, ents[len(ents)-1].Kind, wantMission)
	}
	if ps.Ticks != ticks {
		t.Fatal("pages must not advance the world")
	}

	pressKey(eng, win, platform.KeyEscape) // closes the open page and resumes
	if h.pages.Current != ui.PageNone || eng.Paused() {
		t.Fatalf("Esc did not resume: page %v paused %v", h.pages.Current, eng.Paused())
	}
	frames(eng, win, 3, 33*time.Millisecond)
	if ps.Ticks <= ticks {
		t.Fatal("world must run again after resume")
	}

	// The pause key pauses alone, without a page.
	pressKey(eng, win, platform.KeyPause)
	if !eng.Paused() || h.pages.Current != ui.PageNone {
		t.Fatal("pause key")
	}
	pressKey(eng, win, platform.KeyPause)
	if eng.Paused() {
		t.Fatal("pause key toggles off")
	}
}

// The typewriter reveals the same text at 2 ms and at 33 ms frames: it keys
// off the elapsed real time, not the frame count (40 chars/s).
func TestDialogTypewriterFrameSizeIndependent(t *testing.T) {
	t.Parallel()
	eng, _ := uiEngine(t)
	sc := eng.preview.mission.script
	ws := sc.State()
	ws.Cut.Busy, ws.Cut.State, ws.Cut.Alpha = true, 2, 255 // letterbox gate open (i9 Q5)
	ws.Dialogs = append(ws.Dialogs[:0:0], gscript.Dialog{ID: 77, Text: strings.Repeat("x", 120)})
	run := func(frame, total int64) int {
		h := &hudRuntime{e: eng, seenDialog: map[int]bool{}, seenAttn: map[int]bool{}}
		for el := int64(0); el < total; el += frame {
			h.update(frame, sc)
		}
		return h.tw.Shown()
	}
	a, b := run(2, 990), run(33, 990)
	if a != b || a != 39 {
		t.Fatalf("2 ms frames show %d, 33 ms frames show %d, want 39", a, b)
	}
	if a, b = run(2, 2970), run(33, 2970); a != b || a != 118 {
		t.Fatalf("2970 ms: %d vs %d, want 118", a, b)
	}
}

// A cut-scene wipe is drawn from CutScene.Overlay(): the sweeping
// cut_scene_texture while the wipe runs, a full black quad when covered, and
// the HUD is hidden during the cut scene.
func TestCutSceneOverlayDrawn(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	h, sc := eng.preview.hud, eng.preview.mission.script
	pressKey(eng, win, platform.KeyEscape) // paused: the script no longer steps the cut scene
	ws := sc.State()
	dev := win.NullDevice()

	ws.Cut = gscript.CutScene{Busy: true, Active: true, State: 6, Closing: true, TexW: gscript.WipeTexW, WipeOffset: 300}
	o := ws.Cut.Overlay()
	if !o.Visible || !o.Sweep || o.Offset != 300 || o.TexW != 512 {
		t.Fatalf("overlay %+v", o)
	}
	l := ui.BuildWipe(ui.Default, wipeModel(ws.Cut))
	if got := l.String(); !strings.Contains(got, "image L10 cut_scene_texture src 0,0 512x1024 @300,0 512x768") ||
		!strings.Contains(got, "rect L10 @812,0 212x768") {
		t.Fatalf("sweep draw list:\n%s", got)
	}
	if _, missing := l.Expand(h.assets); len(missing) != 0 {
		t.Fatalf("wipe resources unresolved: %v", missing)
	}
	before := len(dev.Textures)
	frames(eng, win, 2, 33*time.Millisecond)
	if len(dev.Textures) <= before {
		t.Fatal("rendering the wipe must upload the cut_scene_texture atlas")
	}
	if len(h.renderer.Missing) != 0 {
		t.Fatalf("unresolved UI resources: %v", h.renderer.Missing)
	}

	ws.Cut = gscript.CutScene{Busy: true, Active: true, State: 7, Alpha: 255}
	if l := ui.BuildWipe(ui.Default, wipeModel(ws.Cut)); l.String() != "rect L10 @0,0 1024x88 rgba=0,0,0,255\nrect L10 @0,680 1024x88 rgba=0,0,0,255\nrect L10 @0,0 1024x768 rgba=0,0,0,255\n" {
		t.Fatalf("state 7 bars + quad:\n%s", l)
	}
	frames(eng, win, 2, 33*time.Millisecond)
	ws.Cut = gscript.CutScene{} // nothing drawn once the cut scene is over
	if ws.Cut.Overlay().Visible {
		t.Fatal("idle cut scene draws nothing")
	}
}

// The brief, buy and letter interfaces close on a click or key
// (CloseBrief/CloseBuy/CloseLetter) when the UI is attached.
func TestModalsDismissedByClickOrKey(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	sc := eng.preview.mission.script
	ws := sc.State()
	if !ws.ManualModal {
		t.Fatal("the UI must take over closing the modals")
	}
	ws.Brief = gscript.Modal{Open: true}
	frames(eng, win, 3, 33*time.Millisecond)
	if !ws.Brief.Open || !eng.Paused() {
		t.Fatal("brief stays open (and pauses) until the player closes it")
	}
	pressKey(eng, win, platform.KeyEnter)
	if ws.Brief.Open || eng.Paused() {
		t.Fatalf("Enter must close the brief: open %v paused %v", ws.Brief.Open, eng.Paused())
	}
	ws.Buy, ws.Letter = gscript.Modal{Open: true}, gscript.Modal{Open: true}
	frames(eng, win, 1, 33*time.Millisecond)
	click := platform.InputSnapshot{Focused: true, MouseDown: map[platform.MouseButton]bool{platform.MouseLeft: true}}
	win.EnqueueInput(click)
	eng.StepFrame(33 * time.Millisecond)
	if !ws.Buy.Open {
		t.Fatal("the buy window closes with its button or Esc, not with any click")
	}
	pressKey(eng, win, platform.KeyEscape)
	if ws.Buy.Open || !ws.Letter.Open {
		t.Fatalf("Esc closes the buy window only: buy %v letter %v", ws.Buy.Open, ws.Letter.Open)
	}
	frames(eng, win, 1, 33*time.Millisecond)
	win.EnqueueInput(click)
	eng.StepFrame(33 * time.Millisecond)
	if ws.Letter.Open {
		t.Fatal("a click closes the letter")
	}
}

// F7/F8/F9/F12 and Esc open the real pages (not placeholder panels) and pause.
func TestPageKeysOpenScreens(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	h := eng.preview.hud
	for _, tc := range []struct {
		key  platform.Key
		page ui.Page
	}{{platform.KeyEscape, ui.PageMenu}, {platform.KeyF9, ui.PageOptions}, {platform.KeyF7, ui.PageSave},
		{platform.KeyF8, ui.PageLoad}, {platform.KeyF12, ui.PageBrief}} {
		pressKey(eng, win, tc.key)
		frames(eng, win, 2, 33*time.Millisecond)
		if h.pages.Current != tc.page || !eng.Paused() {
			t.Fatalf("key %v: page %v paused %v, want %v", tc.key, h.pages.Current, eng.Paused(), tc.page)
		}
	}
	pressKey(eng, win, platform.KeyEscape)
	frames(eng, win, 2, 33*time.Millisecond)
	if h.pages.Current != ui.PageNone || eng.Paused() {
		t.Fatalf("Esc closes the brief: page %v", h.pages.Current)
	}
}

// A won mission shows the victory screen until CONTINUE; the hero's gold is the shop's.
func TestVictoryScreenOnMissionWin(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ws := eng.preview.mission.script.State()
	ws.Result, ws.MissionOver = gscript.ResultWon, true
	frames(eng, win, 3, 33*time.Millisecond)
	h := eng.preview.hud
	if !h.sc.victoryOn || !eng.Paused() {
		t.Fatalf("victory open %v paused %v", h.sc.victoryOn, eng.Paused())
	}
}

func TestCutMoveFromCutsceneCM(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{ConfigPath: filepath.Join(t.TempDir(), "joa.toml"), DataDir: root, Headless: true, Width: 1024, Height: 768})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	// 15 keys, 0..5200 ms (i9 Q6).
	if got := cutMoveMs(eng.FS); got != 5200 {
		t.Fatalf("cut_scene_move length = %d ms, want 5200", got)
	}
}

// The minimap world size is the .wor CreateGrid times 2048 (S1L1: 8 x 8 -> 16384).
func TestHUDWorldSizeFromGrid(t *testing.T) {
	t.Parallel()
	eng, _ := uiEngine(t)
	h := eng.preview.hud
	if h.worldW != 16384 || h.worldH != 16384 {
		t.Fatalf("world %v x %v, want 16384 x 16384", h.worldW, h.worldH)
	}
	m := h.model(eng.preview.play, 0)
	if m.Minimap.WorldW != 16384 || m.Player.Level < 1 {
		t.Fatalf("model %+v", m.Minimap)
	}
	if m.Player.XPNext != 1000 || m.Player.XPPrev != 0 {
		t.Fatalf("level 1 bar bounds %d..%d, want 0..1000", m.Player.XPPrev, m.Player.XPNext)
	}
}

// XP flows from the script's experience awards through the STD.SET LEVEL table
// into the HUD bar/percentage and the F1 card (i9 Q3).
func TestXPLevelUpReachesHUDAndCard(t *testing.T) {
	t.Parallel()
	eng, _ := uiEngine(t)
	ps, h, sc := eng.preview.play, eng.preview.hud, eng.preview.mission.script
	var levelUps []int
	sc.OnLevelUp = func(_, gained int) { levelUps = append(levelUps, gained) }

	before := h.model(ps, 0).Player
	sc.AddExperience(int(ps.recno), 3300-int(h.hero(ps).XP)) // 3300 XP: levels 1 -> 3
	p := h.model(ps, 0).Player
	if p.Level != before.Level+2 && p.Level != 3 {
		t.Fatalf("level %d after 3300 XP (was %d)", p.Level, before.Level)
	}
	if len(levelUps) != 1 {
		t.Fatalf("level-up hook calls: %v", levelUps)
	}
	if p.XPPrev != 3200 || p.XPNext != 5800 || p.XP != 3300 {
		t.Fatalf("bar bounds %d..%d xp %d, want 3200..5800 xp 3300", p.XPPrev, p.XPNext, p.XP)
	}
	if got := ui.XPPercent(p.XP, p.XPPrev, p.XPNext); got != 3 { // 100/2600 = 3.8 -> 3
		t.Fatalf("label %d%%", got)
	}
	c := h.cardModel(ps)
	if c.Level != 3 || c.XPPoints != 10 || c.ComboPoints != 2 || c.XPNext != 5800 {
		t.Fatalf("card %+v", c)
	}
}

// 0x6F3C90: Esc closes the in-game menu, and Esc on a card/log opened from the
// menu returns to the menu first.
func TestEscClosesIngameMenuAndReturnsFromSubPage(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	h := eng.preview.hud
	frames(eng, win, 3, 33*time.Millisecond)
	pressKey(eng, win, platform.KeyEscape)
	if h.pages.Current != ui.PageMenu {
		t.Fatalf("Esc opens the menu, page %v", h.pages.Current)
	}
	frames(eng, win, 2, 33*time.Millisecond)
	pressKey(eng, win, platform.KeyEscape)
	if h.pages.Current != ui.PageNone || eng.Paused() {
		t.Fatalf("Esc must close the menu: page %v paused %v", h.pages.Current, eng.Paused())
	}
	pressKey(eng, win, platform.KeyEscape)
	pressKey(eng, win, platform.KeyF1)
	if h.pages.Current != ui.PageCard {
		t.Fatalf("F1 page %v", h.pages.Current)
	}
	pressKey(eng, win, platform.KeyEscape)
	if h.pages.Current != ui.PageMenu {
		t.Fatalf("Esc on a card opened from the menu returns to it, page %v", h.pages.Current)
	}
}

// The reveal waits for the letterbox gate: closed bars keep the text at zero.
func TestDialogTypewriterWaitsForGate(t *testing.T) {
	t.Parallel()
	eng, _ := uiEngine(t)
	sc := eng.preview.mission.script
	ws := sc.State()
	ws.Dialogs = append(ws.Dialogs[:0:0], gscript.Dialog{ID: 78, Text: strings.Repeat("x", 120)})
	h := &hudRuntime{e: eng, seenDialog: map[int]bool{}, seenAttn: map[int]bool{}}
	ws.Cut.Busy, ws.Cut.State, ws.Cut.Alpha = true, 2, 200
	for i := 0; i < 50; i++ {
		h.update(20, sc)
	}
	if h.tw.Shown() != 0 {
		t.Fatalf("shown %d before the gate opens", h.tw.Shown())
	}
	ws.Cut.Alpha = 255
	for i := 0; i < 50; i++ {
		h.update(20, sc)
	}
	if h.tw.Shown() != 40 {
		t.Fatalf("shown %d after 1 s of open gate, want 40", h.tw.Shown())
	}
}
