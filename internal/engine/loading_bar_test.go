package engine

import (
	"testing"
	"time"

	"joanofarc/internal/platform"
	"joanofarc/internal/ui"
)

// loadingBarFull is the bg width at 100 % (ftol(100/100*200+4)).
const loadingBarFull = 204

// loadingBarWidth is the drawn SL_COM bg width of the loading screen's draw
// list (an uncropped sprite is the full bar), -1 when the bar is not drawn.
func loadingBarWidth(dl *ui.DrawList) int {
	for _, c := range dl.Cmds {
		if c.Kind == ui.CmdSprite && c.Table == "SL_COM" && c.Sprite == "bg" {
			if c.CropW == 0 {
				return loadingBarFull
			}
			return c.CropW
		}
	}
	return -1
}

// The loading bar fills once: from the frame it appears (phase 4 fade-in) to
// the mission start, the drawn width never shrinks and it does not start
// full. Before the fix phase 4 drew the bg uncropped (full) and phase 5 reset
// it to 4 px. Checked at 33 ms and 2 ms frames.
func TestLoadingBarNeverResets(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("slow")
	}
	for _, dt := range []time.Duration{33 * time.Millisecond, 2 * time.Millisecond} {
		r := newFERig(t)
		eng := r.eng
		r.until("main menu", 20, r.mode(ModeMainMenu))
		r.frames(5)
		r.newGame(1)
		r.until("loading screen", 200, r.mode(ModeScenarioLoad))
		var widths []int
		for i := 0; i < 50000 && eng.Modes.Current() != ModeMission; i++ {
			r.win.EnqueueInput(platform.InputSnapshot{Focused: true})
			eng.StepFrame(dt)
			lm := eng.fe.loading.m
			if eng.Modes.Current() != ModeScenarioLoad || lm == nil {
				continue
			}
			if w := loadingBarWidth(ui.BuildLoading(eng.fe.cv.ui(), ui.Default, lm)); w >= 0 {
				widths = append(widths, w)
			}
		}
		if eng.Modes.Current() != ModeMission {
			t.Fatalf("dt %v: mission did not start", dt)
		}
		if len(widths) == 0 {
			t.Fatalf("dt %v: the bar was never drawn", dt)
		}
		if widths[0] >= loadingBarFull {
			t.Fatalf("dt %v: the bar starts full (%d px)", dt, widths[0])
		}
		for i := 1; i < len(widths); i++ {
			if widths[i] < widths[i-1] {
				t.Fatalf("dt %v: frame %d: the bar shrinks %d -> %d px", dt, i, widths[i-1], widths[i])
			}
		}
		if last := widths[len(widths)-1]; last != loadingBarFull {
			t.Fatalf("dt %v: the bar ends at %d px", dt, last)
		}
	}
}
