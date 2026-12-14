package engine

import (
	"testing"
	"time"

	"joanofarc/internal/platform"
	"joanofarc/internal/ui"
)

// The in-mission options share the engine's one option-widget state (the
// original builds the menu once, 0x73BA80 from 0x46F3A0), so a reopening
// keeps the slider hold timers and the remap category.
func TestOptionsShareWidgets(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	h := eng.preview.hud
	for i := 0; i < 2; i++ {
		pressKey(eng, win, platform.KeyF9)
		frames(eng, win, 2, 33*time.Millisecond)
		if h.pages.Current != ui.PageOptions {
			t.Fatal("F9 must open the options")
		}
		if h.sc.opt.Widgets != &eng.fe.optWidgets {
			t.Fatalf("opening %d: the options model has its own widget state", i)
		}
		pressKey(eng, win, platform.KeyEscape)
		frames(eng, win, 2, 33*time.Millisecond)
		if h.pages.Current != ui.PageNone {
			t.Fatalf("opening %d: Esc must close the options, page %v", i, h.pages.Current)
		}
	}
}
