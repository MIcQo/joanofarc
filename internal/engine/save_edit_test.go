package engine

import (
	"testing"
	"time"

	"joanofarc/internal/platform"
	"joanofarc/internal/ui"
)

// The save page feeds the description box: typed keys, Home, Delete and
// Shift+End go through 0x62DD10's handling (saveEditInput).
func TestSaveEditKeysLive(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	h := eng.preview.hud
	pressKey(eng, win, platform.KeyF7)
	frames(eng, win, 2, 33*time.Millisecond)
	sl := h.sc.sl
	if h.pages.Current != ui.PageSave || sl == nil || sl.Font == nil {
		t.Fatalf("save page %v model %v", h.pages.Current, sl)
	}
	ui.SaveClick(sl, ui.SaveNew)
	for _, k := range []platform.Key{platform.KeyA, platform.KeyB, platform.KeyC, platform.KeyHome, platform.KeyDelete} {
		pressKey(eng, win, k)
	}
	if sl.Desc != "bc" || sl.Caret != 0 {
		t.Fatalf("desc %q caret %d", sl.Desc, sl.Caret)
	}
	win.EnqueueInput(platform.InputSnapshot{Focused: true,
		KeysDown:    map[platform.Key]bool{platform.KeyEnd: true, platform.KeyLeftShift: true},
		KeysPressed: map[platform.Key]bool{platform.KeyEnd: true}})
	eng.StepFrame(33 * time.Millisecond)
	if sl.Caret != 2 || sl.Anchor != 0 {
		t.Fatalf("shift+end: caret %d anchor %d", sl.Caret, sl.Anchor)
	}
	pressKey(eng, win, platform.KeyBackspace)
	if sl.Desc != "" {
		t.Fatalf("backspace over the selection: %q", sl.Desc)
	}
}

// A held key repeats like 0x595FB0 / 0x62DD10: once at the press, again
// after 500 ms and then every 100 ms (ctor 0x5922D0), at most one repeat per
// frame; any key-up ends it. The count over a hold does not depend on the
// frame length.
func TestSaveEditKeyRepeat(t *testing.T) {
	if editHeldCount(false, 9999) != 0 || editHeldCount(true, 499) != 1 || editHeldCount(true, 500) != 2 ||
		editHeldCount(true, 599) != 2 || editHeldCount(true, 600) != 3 {
		t.Fatal("0x595FB0 counts")
	}
	hold := func(stepMs, totalMs int64) (n int) {
		var e editRepeat
		down := map[platform.Key]bool{platform.KeyA: true}
		for now := int64(0); now <= totalMs; now += stepMs {
			in := platform.InputSnapshot{KeysDown: down}
			if now == 0 {
				in.KeysPressed = map[platform.Key]bool{platform.KeyA: true}
			}
			if k, r, ok := e.step(in, 1000+now); ok {
				if k != platform.KeyA || r != 'a' {
					t.Fatalf("key %v rune %q", k, r)
				}
				n++
			}
		}
		// releasing the key ends the repeat
		e.step(platform.InputSnapshot{KeysDown: map[platform.Key]bool{}}, 1000+totalMs+1)
		if _, _, ok := e.step(platform.InputSnapshot{KeysDown: map[platform.Key]bool{}}, 1000+totalMs+5000); ok {
			t.Fatal("repeat after key-up")
		}
		return n
	}
	if a, b := hold(2, 1056), hold(33, 1056); a != 7 || b != 7 {
		t.Fatalf("2 ms frames %d events, 33 ms frames %d, want 7", a, b)
	}
	if n := hold(33, 400); n != 1 {
		t.Fatalf("no repeat before 500 ms: %d", n)
	}
	// Pressing another key (Shift) while A is held takes the held slot: A
	// stops repeating.
	var e editRepeat
	e.step(platform.InputSnapshot{KeysDown: map[platform.Key]bool{platform.KeyA: true}, KeysPressed: map[platform.Key]bool{platform.KeyA: true}}, 0)
	e.step(platform.InputSnapshot{KeysDown: map[platform.Key]bool{platform.KeyA: true, platform.KeyLeftShift: true},
		KeysPressed: map[platform.Key]bool{platform.KeyLeftShift: true}}, 100)
	if _, _, ok := e.step(platform.InputSnapshot{KeysDown: map[platform.Key]bool{platform.KeyA: true, platform.KeyLeftShift: true}}, 2000); ok {
		t.Fatal("A repeats after Shift was pressed")
	}
}
