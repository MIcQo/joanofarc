package script

import "testing"

// With a dialog UI (DialogClickMode) a line never ends on its own: the wait
// completes on the click that comes after the line is done (0x63C1C0 sets
// manager+1, 0x63D7B0 needs it and +0x334). A click on a line still being
// revealed only reveals it.
func TestDialogWaitsForClick(t *testing.T) {
	src := `{
		INT after
		FUNC("set_cut_scene_flag", 1)
		WAIT { DIALOG("add_dialog", 5, "[0001N]Hello there") }
		WAIT { DIALOG("add_dialog", 5, "[0002N]Second line") }
		after = 1
		FUNC("set_cut_scene_flag", 0)
	}`
	h := &fakeHost{}
	w := h.World()
	w.DialogClickMode = true
	vm := New(parse(t, src, nil), Config{Host: h})
	step := func(ms int64) {
		h.Now += ms
		vm.Tick()
		if vm.Err != nil {
			t.Fatal(vm.Err)
		}
	}
	step(0)
	step(600000) // ten minutes: the old per-character timer is long gone
	if len(w.Dialogs) != 1 || w.Dialogs[0].ID != 1 {
		t.Fatalf("first line must still be up: %+v", w.Dialogs)
	}
	// Click while the text is still being revealed: reveal only.
	if !w.ClickDialog() || !w.Dialogs[0].Done {
		t.Fatal("first click reveals the line")
	}
	step(34)
	if w.Dialogs[0].ID != 1 {
		t.Fatal("a revealing click must not advance")
	}
	// Second click advances to the next line.
	if w.ClickDialog() {
		t.Fatal("a done line takes the click as advance")
	}
	step(34)
	if len(w.Dialogs) != 1 || w.Dialogs[0].ID != 2 {
		t.Fatalf("the click must move to the second line: %+v", w.Dialogs)
	}
	// The advance flag of the old line does not carry over.
	w.FinishDialog(0)
	step(34)
	if v, _ := vm.Var("after"); v.I != 0 || w.Dialogs[0].ID != 2 {
		t.Fatal("the second line also waits for its own click")
	}
	w.ClickDialog()
	step(34)
	if v, _ := vm.Var("after"); v.I != 1 {
		t.Fatal("click on the done second line ends the dialogue")
	}
}

// The transition into and out of a dialogue: set_cut_scene_flag(1) ramps the
// letterbox bars in at 128 alpha/s (0x6CAB90 rate 128.0) and the dialog shows
// only once they are full (gate state 2, alpha 255); set_cut_scene_flag(0)
// ramps them out at the same rate before the cut scene ends. The ramp is the
// same for 2 ms and 33 ms resolve steps.
func TestDialogTransitionBars(t *testing.T) {
	for _, frame := range []int64{2, 33} {
		src := `{
			FUNC("set_cut_scene_flag", 1)
			WAIT { DIALOG("add_dialog", 5, "Hello") }
			FUNC("set_cut_scene_flag", 0)
		}`
		h := &fakeHost{}
		w := h.World()
		w.DialogClickMode = true
		vm := New(parse(t, src, nil), Config{Host: h})
		vm.Tick()
		gateAt := int64(-1)
		for h.Now < 3000 {
			h.Now += frame
			w.resolve(h.Now)
			vm.Tick()
			if gateAt < 0 && w.Cut.Letterbox().DialogGate() {
				gateAt = h.Now
			}
		}
		// 255 / 128 per second = 1992.2 ms.
		if gateAt < 1992 || gateAt > 1992+frame {
			t.Fatalf("frame %d: bars full at %d ms", frame, gateAt)
		}
		w.FinishDialog(0)
		w.ClickDialog()
		start := h.Now
		vm.Tick()
		if w.Cut.State != 4 {
			t.Fatalf("frame %d: the end ramp must start after the click, state %d", frame, w.Cut.State)
		}
		for w.Cut.Busy && h.Now-start < 5000 {
			h.Now += frame
			w.resolve(h.Now)
		}
		if d := h.Now - start; w.Cut.Busy || d < 1992 || d > 1992+frame {
			t.Fatalf("frame %d: bars gone after %d ms (busy %v)", frame, d, w.Cut.Busy)
		}
	}
}
