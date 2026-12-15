package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/platform"
	"joanofarc/internal/ui"
)

// TestQuickSaveLoadKeys drives F5 and F6 through the HUD input of a headless
// mission: F5 writes SAVE\Mission-QuickSave.SAV and opens the save strip, F6
// asks with the QSAVE|1 popup and pauses, Cancel resumes, OK loads after the
// strip's wait; neither key works with a page open.
func TestQuickSaveLoadKeys(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root, Headless: true, Width: 1024, Height: 768,
		Mission: 1, Play: true, HUD: true, NoAI: true,
		FixedTick: true, Time: NewSyntheticTime(), MaxTicks: 3, SimSeed: 1, CosmeticSeed: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	if err := eng.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	eng.Config.SaveDir = dir
	h, pv := eng.preview.hud, eng.preview
	sc := pv.mission.script
	key := func(k platform.Key) platform.InputSnapshot {
		return platform.InputSnapshot{KeysPressed: map[platform.Key]bool{k: true}, KeysDown: map[platform.Key]bool{k: true}}
	}
	file := filepath.Join(dir, quickSaveFile)

	// F6 with no quick save: nothing opens.
	h.input(key(platform.KeyF6), sc, pv.play)
	if h.qs.Open {
		t.Fatal("quick load opened without a quick save")
	}
	// A page blocks both keys.
	h.pages.Press(ui.PageLog)
	h.input(key(platform.KeyF5), sc, pv.play)
	if _, err := os.Stat(file); err == nil || h.qs.Open {
		t.Fatal("quick save ran with a page open")
	}
	h.closePage()
	h.input(platform.InputSnapshot{}, sc, pv.play)

	// The gate of 0x42E1A0: the cut-scene lock (ctl+0x744, the mission's
	// opening cut scene is still running here) and the
	// set_stop_unit_process_flag byte (DAT_00A596AB) block the key.
	if !pv.play.cutActive() {
		t.Fatal("the opening cut scene is not running")
	}
	h.playerCuts = true // as with a real window: the cut-scene part of the gate is on
	h.input(key(platform.KeyF5), sc, pv.play)
	h.input(platform.InputSnapshot{}, sc, pv.play)
	h.input(key(platform.KeyF1), sc, pv.play)
	if _, err := os.Stat(file); err == nil || h.qs.Open || h.pages.Current != ui.PageNone {
		t.Fatal("a quick save or a page key passed the gate during a cut scene")
	}
	sc.State().Cut = gscript.CutScene{}
	h.playerCuts = false
	h.input(platform.InputSnapshot{}, sc, pv.play)
	sc.Side().Set("stop_unit_process", 1)
	h.input(key(platform.KeyF5), sc, pv.play)
	sc.Side().Set("stop_unit_process", 0)
	if _, err := os.Stat(file); err == nil || h.qs.Open {
		t.Fatal("a quick save passed the stop flag")
	}
	h.input(platform.InputSnapshot{}, sc, pv.play)

	if h.input(key(platform.KeyF5), sc, pv.play) {
		t.Fatal("quick save paused the world")
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("quick save file: %v", err)
	}
	if !h.qs.Open || h.qs.Mode != ui.QuickModeSave {
		t.Fatalf("save strip not opened: %+v", h.qs)
	}
	b := newSaveDirBackend(dir, nil)
	i := b.quickSlot()
	if i < 0 || b.Slots()[i].Auto || b.Slots()[i].Name != h.assets.String("CHARMOVE", quickSaveDescRow) {
		t.Fatalf("quick slot %d: %+v", i, b.Slots())
	}
	for n := 0; h.qs.Open; n++ {
		h.update(20, sc)
		if n > 1000 {
			t.Fatal("save strip never closed")
		}
	}

	// F6: popup and pause; Esc cancels and resumes.
	if !h.input(key(platform.KeyF6), sc, pv.play) || h.qs.Popup == nil {
		t.Fatalf("quick load did not ask and pause: %+v", h.qs)
	}
	if h.input(key(platform.KeyEscape), sc, pv.play) || h.qs.Open || h.pages.Current != ui.PageNone {
		t.Fatal("Esc on the popup must only close it and resume")
	}
	// F6, Enter: paused until the load, then the strip finishes unpaused.
	h.input(platform.InputSnapshot{}, sc, pv.play)
	h.input(key(platform.KeyF6), sc, pv.play)
	if !h.input(key(platform.KeyEnter), sc, pv.play) || h.qs.Popup != nil || !h.qs.Open {
		t.Fatal("Enter must keep the pause and start the strip")
	}
	h.autoSaveDone = false
	for n := 0; h.qs.Pausing(); n++ {
		h.update(20, sc)
		if n > 1000 {
			t.Fatal("quick load never loaded")
		}
	}
	if !h.autoSaveDone {
		t.Fatal("the load did not run (OnLoaded not called)")
	}
	if h.input(platform.InputSnapshot{}, sc, pv.play) {
		t.Fatal("world still paused after the quick load")
	}
	// The pause is not in the gate list: F5 saves while the game is paused.
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	h.userPause = true
	h.input(key(platform.KeyF5), sc, pv.play)
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("quick save while paused: %v", err)
	}
}
