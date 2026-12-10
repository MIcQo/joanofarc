package script

import "testing"

// i9 Q6: the wipe texture is 512 wide, so the closing wipe sweeps 1024 -> -512
// in (512+1024)*dt/1500 steps, about 1.5 s, and the overlay reports the sweep.
func TestWipeTexture512(t *testing.T) {
	h := &fakeHost{}
	w := h.World()
	w.startCut(h.Now, false, true)
	if w.Cut.TexW != WipeTexW || WipeTexW != 512 || w.Cut.WipeOffset != WipeWidth {
		t.Fatalf("start: texW %d offset %d", w.Cut.TexW, w.Cut.WipeOffset)
	}
	o := w.Cut.Overlay()
	if !o.Visible || !o.Sweep || o.Offset != 1024 || o.TexW != 512 {
		t.Fatalf("overlay at start: %+v", o)
	}
	var covered int64
	for i := 0; i < 400 && w.Cut.State == 6; i++ {
		h.Now += 33
		w.resolve(h.Now)
		covered = h.Now
	}
	if w.Cut.State != 7 || w.Cut.WipeOffset > -512 {
		t.Fatalf("not covered: state %d offset %d", w.Cut.State, w.Cut.WipeOffset)
	}
	if covered < 1500 || covered > 1600 { // 1536 * dt / 1500 -> ~1.5 s
		t.Fatalf("closing wipe took %d ms", covered)
	}
	if o := w.Cut.Overlay(); !o.Visible || o.Sweep || o.Alpha != 1 {
		t.Fatalf("state 7 is a plain black quad: %+v", o)
	}
}

// The camera track length comes from cutscene.cm (WorldState.CutMoveMs);
// without it the shipped 5200 ms is used.
func TestCutMoveFromTrack(t *testing.T) {
	for _, c := range []struct {
		cfg  int
		want int64
	}{{0, 5200}, {1234, 1234}} {
		h := &fakeHost{}
		w := h.World()
		w.CutMoveMs = c.cfg
		w.startCut(h.Now, true, false)
		if w.Cut.State != 1 || w.Cut.Until != c.want {
			t.Fatalf("cfg %d: state %d until %d, want %d", c.cfg, w.Cut.State, w.Cut.Until, c.want)
		}
		if w.CutStateAt(c.want-1) != 1 || w.CutStateAt(c.want+34) != 2 {
			t.Fatalf("cfg %d: track did not settle at %d", c.cfg, c.want)
		}
	}
}

// With a UI attached (ManualModal) the brief/buy/letter wait for the player, but
// the dialog reveal stays deterministic (25 ms per character = 40 chars/s).
func TestManualModalOnly(t *testing.T) {
	w := NewWorldState()
	w.ManualModal = true
	w.Brief = Modal{Open: true, Since: 0}
	if !w.BriefOpen(600000) {
		t.Fatal("a manual modal must not time out")
	}
	w.CloseBrief()
	if w.BriefOpen(600001) {
		t.Fatal("closed")
	}
	if DialogMsPerChar != 25 {
		t.Fatalf("DialogMsPerChar = %d", DialogMsPerChar)
	}
	d := Dialog{Text: "abcd", Start: 0}
	if w.dialogFinished(&d, 99) || !w.dialogFinished(&d, 100) {
		t.Fatal("4 chars finish at 100 ms")
	}
}

// i10 Q6: the letterbox alpha ramps at 128/s while the cut scene is on, the
// dialog gate opens only at state 2 with alpha 255, and state 4 shrinks the bars.
func TestLetterboxRampAndGate(t *testing.T) {
	h := &fakeHost{}
	w := h.World()
	w.startCut(h.Now, false, false)
	if lb := w.Cut.Letterbox(); !lb.Active || lb.State != 2 || lb.DialogGate() {
		t.Fatalf("at start %+v", lb)
	}
	h.Now += 1000
	w.resolve(h.Now)
	if a := w.Cut.Alpha; a < 127 || a > 129 {
		t.Fatalf("alpha after 1 s = %v, want ~128", a)
	}
	h.Now += 1100
	w.resolve(h.Now)
	if lb := w.Cut.Letterbox(); lb.Alpha != 255 || !lb.DialogGate() || lb.Opaque {
		t.Fatalf("after 2.1 s %+v", lb)
	}
	w.endCut(h.Now, false)
	if lb := w.Cut.Letterbox(); lb.State != 4 || lb.DialogGate() || !lb.Active {
		t.Fatalf("state 4 %+v", lb)
	}
	h.Now += 500
	w.resolve(h.Now)
	if a := w.Cut.Alpha; a < 185 || a > 195 {
		t.Fatalf("fading alpha %v", a)
	}
}

// i10 Q6: the flip flag is 0 at the closing wipe, toggles each time state 7
// expires, and is 1 when end_cut starts the opening wipe.
func TestWipeFlipToggle(t *testing.T) {
	h := &fakeHost{}
	w := h.World()
	w.startCut(h.Now, false, true)
	if w.Cut.Flip {
		t.Fatal("flip 0 at wipe start")
	}
	var o BlackOverlay
	for i := 0; i < 400 && w.Cut.State != 8; i++ {
		h.Now += 33
		w.resolve(h.Now)
	}
	o = w.Cut.Overlay()
	if w.Cut.State != 8 || !o.Flip || o.State != 8 {
		t.Fatalf("after the black hold: state %d overlay %+v", w.Cut.State, o)
	}
	if lb := w.Cut.Letterbox(); !lb.Opaque || lb.Alpha != 255 {
		t.Fatalf("state 8 bars %+v", lb)
	}
	h2 := &fakeHost{}
	w2 := h2.World()
	w2.startCut(h2.Now, false, false)
	w2.endCut(h2.Now, true)
	if !w2.Cut.Flip || w2.Cut.State != 8 {
		t.Fatalf("end_cut wipe: flip %v state %d", w2.Cut.Flip, w2.Cut.State)
	}
}
