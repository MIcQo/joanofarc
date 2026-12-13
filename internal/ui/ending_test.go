package ui

import (
	"strings"
	"testing"
)

func advanceTo(e *EndingModel, ms, dt int64) {
	for t := int64(0); t < ms; t += dt {
		e.Advance(dt)
	}
}

// 0x61EA80: the scale factor is relative to the current size and truncates; the
// anchor keeps the chosen corner.
func TestTweenScaleAnchorsAndTruncates(t *testing.T) {
	w := Tween{X: 0, Y: 0, W: 1024, H: 744}
	w.Scale(endingZoom, 1, 0, true, 0)
	if w.W != 1821 || w.H != 1323 { // doc i22 says 1822 x 1323: a one pixel rounding difference [PORT]
		t.Fatalf("size %dx%d", w.W, w.H)
	}
	if w.X != 1024-1821 || w.Y != 744-1323 {
		t.Fatalf("bottom-right anchor kept: %d,%d", w.X, w.Y)
	}
	w.Scale(1, 10, 2, false, 0)
	if !w.Idle() {
		t.Fatal("factor 1 is a no-op")
	}
	c := Tween{X: 100, Y: 100, W: 200, H: 100}
	c.Scale(0.5, 1, 1, true, 0)
	if c.X != 150 || c.Y != 125 || c.W != 100 || c.H != 50 {
		t.Fatalf("centre anchor: %+v", c)
	}
	d := Tween{X: 100, Y: 100, W: 200, H: 100}
	d.Scale(0.5, 1, 7, true, 0)
	if d.W != 200 {
		t.Fatal("anchor 7 does nothing")
	}
}

// A timed move and zoom are closed forms of the elapsed time, so 2 ms and
// 33 ms frames agree at every multiple of 66 ms.
func TestTweenFrameLengthEquivalence(t *testing.T) {
	run := func(dt int64) []Tween {
		w := Tween{X: -745, Y: -53, W: 1821, H: 1323}
		w.Move(-45, -453, 33, -2, false, 100)
		w.Scale(0.63, 33, 3, false, 0)
		w.Fade(1, 0.2, false, 0)
		var out []Tween
		for ms := int64(dt); ms <= 4620; ms += dt {
			w.Advance(dt)
			if ms%66 == 0 {
				c := w
				c.mv, c.sc, c.alp = nil, nil, nil
				out = append(out, c)
			}
		}
		return out
	}
	a, b := run(2), run(33)
	if len(a) != len(b) || len(a) != 70 {
		t.Fatalf("samples %d %d", len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("t=%dms: %+v vs %+v", (i+1)*66, a[i], b[i])
		}
	}
	if a[69].W == 1821 {
		t.Fatal("the zoom never ran")
	}
}

func TestTweenMoveDelayAccelAndCancel(t *testing.T) {
	w := Tween{}
	w.Move(100, 0, 100, 0, false, 500)
	w.Advance(400)
	if w.X != 0 {
		t.Fatal("delay first")
	}
	w.Advance(200) // 100 ms of motion = 10 px
	if w.X != 10 {
		t.Fatalf("x %d", w.X)
	}
	w.Advance(60000)
	if w.X != 100 || !w.Idle() {
		t.Fatalf("arrival %d", w.X)
	}
	w.Move(500, 0, 0, 0, false, 0)
	if !w.Idle() {
		t.Fatal("speed 0 and accel <= 0 cancels")
	}
	w.Move(5, 0, 10, 0, true, 0)
	if w.X != 5 {
		t.Fatal("instant")
	}
}

// Good ending: black 3 s, then the pictures, the cue sounds and the Fin hold;
// the whole show is the same at 2 ms and 33 ms frames.
func TestEndingGoodFlow(t *testing.T) {
	trace := func(dt int64) (states []int, sounds []string, total int64) {
		e := NewEnding(EndingGood)
		last := -1
		for total < 300000 && !e.Done() {
			e.Advance(dt)
			total += dt
			sounds = append(sounds, e.DrainSounds()...)
			if e.State != last {
				last = e.State
				states = append(states, e.State)
			}
		}
		if !e.Done() {
			t.Fatal("never finished")
		}
		return
	}
	s2, snd2, t2 := trace(2)
	s33, snd33, t33 := trace(33)
	if len(s2) != len(s33) {
		t.Fatalf("states %v vs %v", s2, s33)
	}
	for i := range s2 {
		if s2[i] != s33[i] {
			t.Fatalf("states %v vs %v", s2, s33)
		}
	}
	if strings.Join(snd2, ",") != strings.Join(snd33, ",") {
		t.Fatalf("sounds %v vs %v", snd2, snd33)
	}
	want := []string{"END_GOOD_1", "END_GOOD_2", "END_GOOD_3", "END_GOOD_4", "END_GOOD_5", "END_GOOD_6", "END_GOOD_7"}
	if strings.Join(snd2, ",") != strings.Join(want, ",") {
		t.Fatalf("sounds %v", snd2)
	}
	// The state timer restarts at every swap, so a frame can be lost per
	// swap (17 swaps) at most: the original has the same property.
	if d := t2 - t33; d < -33*20 || d > 33*20 {
		t.Fatalf("durations %d vs %d", t2, t33)
	}
	if s2[len(s2)-1] != 16 || s2[0] != 0 {
		t.Fatalf("states %v", s2)
	}
}

// Bad ending (i41 2.2): Fin fades in on entering state 15, fades out from
// 4000 ms and the teardown follows when C is 0; same at 2 ms and 33 ms frames.
func TestEndingBadShowsFin(t *testing.T) {
	run := func(dt int64) (states []int, finPeak float32, tail int64) {
		e := NewEnding(EndingBad)
		last := -1
		for ms := int64(0); ms < 400000 && !e.Done(); ms += dt {
			if e.State == 15 {
				tail += dt
			}
			e.Advance(dt)
			finPeak = max(finPeak, e.C.Alpha)
			if e.State != last {
				last = e.State
				states = append(states, e.State)
			}
		}
		if !e.Done() {
			t.Fatal("never finished")
		}
		return
	}
	states, peak, tail := run(33)
	_, peak2, tail2 := run(2)
	if peak != 1 || peak2 != 1 {
		t.Fatalf("Fin peak %v %v", peak, peak2)
	}
	if tail < 8000 || tail > 10000 || tail2 < 8000 || tail2 > 10000 {
		t.Fatalf("Fin phase %d / %d ms", tail, tail2)
	}
	for _, s := range []int{1, 3, 5, 7, 9, 11, 13} {
		found := false
		for _, v := range states {
			found = found || v == s
		}
		if !found {
			t.Fatalf("missing bad state %d in %v", s, states)
		}
	}
}

// The picture is enlarged first and the pan runs inside the enlarged picture:
// it always covers the 1024 x 768 screen at the end of the motion.
func TestEndingSlidesCoverTheScreen(t *testing.T) {
	for _, kind := range []int{EndingGood, EndingBad} {
		e := NewEnding(kind)
		slides := goodSlides
		if kind == EndingBad {
			slides = badSlides
		}
		for _, s := range slides {
			if s.keepA {
				continue
			}
			e2 := NewEnding(kind)
			e2.setup(s.state)
			// The zoom of some slides is still running when the picture starts to
			// fade (good5 needs 22 s, fades at 14.7 s): the picture must cover the
			// picture window (y 128..640 between the masks) at that moment.
			at := max(s.aFade, s.bFade)
			e2.A.Advance(int64(at))
			if e2.A.X > 2 || e2.A.Y > 128+2 || e2.A.X+e2.A.W < 1024-2 || e2.A.Y+e2.A.H < 640-2 {
				t.Errorf("kind %d state %d ends at %+v (does not cover the window at the fade start)", kind, s.state, e2.A)
			}
		}
		_ = e
	}
}

func TestBuildEndingDrawsScaledPictureAndMasks(t *testing.T) {
	e := NewEnding(EndingGood)
	advanceTo(e, endingHeadMS+3000, 33)
	a := newFake().add("G_END1", "good1", 1024, 744, 0, 0).add("ENDING", "mask_t", 1024, 128, 0, 0).add("ENDING", "mask_b", 1024, 128, 0, 0)
	s := BuildEnding(a, Default, e).String()
	if !strings.Contains(s, "sprite L1 G_END1/good1") || !strings.Contains(s, " dst ") {
		t.Fatalf("picture:\n%s", s)
	}
	if !strings.Contains(s, "ENDING/mask_b @0,640") {
		t.Fatalf("masks missing:\n%s", s)
	}
	// Masks come before the text and Fin (0x6D0E54).
	e.B.Alpha = 1
	e.Texts = []int{1}
	s = BuildEnding(a, Default, e).String()
	if mi, ti := strings.Index(s, "mask_b"), strings.Index(s, "text L"); ti >= 0 && mi > ti {
		t.Fatalf("masks drawn after the text:\n%s", s)
	}
}

// i22 Appendix A: T4074a0 args are bottom-right coords, so every text slide wraps at 550 px.
func TestEndingTextWrapWidth(t *testing.T) {
	for _, kind := range []int{EndingGood, EndingBad} {
		e := NewEnding(kind)
		for i := 0; i < 400 && !e.Done(); i++ {
			e.Advance(500)
			if len(e.Texts) > 0 && e.B.W != 550 {
				t.Fatalf("kind %d state %d: wrap width %d, want 550", kind, e.State, e.B.W)
			}
		}
	}
	for _, tbl := range [][]endSlide{goodSlides, badSlides} {
		for _, s := range tbl {
			if len(s.text) > 0 && s.bw-s.bx != 550 {
				t.Fatalf("slide %s state %d: box %d wide, want 550", s.sprite, s.state, s.bw-s.bx)
			}
		}
	}
}

// 0x6CF8A0 tests only the widgets' alpha: B1's scroll (1068 px at 33 px/s) is still
// running when its text has faded, which must not stall the swap.
func TestEndingSwapIgnoresRunningScroll(t *testing.T) {
	e := NewEnding(EndingBad)
	advanceTo(e, 3000+31000, 33)
	if e.State < 3 {
		t.Fatalf("state %d at 34 s: swap stalled on the scroll", e.State)
	}
}

// i41 2.2 fade mapping: good3 never fades its text, good4 picture 8750 /
// text 6750, bad2 picture 18900 / text 23900, bad1 text rate 0.2, good7 sound
// on the first frame.
func TestEndingFadeMapping(t *testing.T) {
	find := func(tbl []endSlide, sprite string) endSlide {
		for _, s := range tbl {
			if s.sprite == sprite {
				return s
			}
		}
		t.Fatal(sprite)
		return endSlide{}
	}
	if s := find(goodSlides, "good3"); s.bFade != 0 || s.aFade != 8750 {
		t.Fatalf("good3 %+v", s)
	}
	if s := find(goodSlides, "good4"); s.aFade != 8750 || s.bFade != 6750 {
		t.Fatalf("good4 %+v", s)
	}
	if s := find(badSlides, "bad2"); s.aFade != 18900 || s.bFade != 23900 {
		t.Fatalf("bad2 %+v", s)
	}
	if s := find(badSlides, "bad1"); s.bFadeRate != 0.2 {
		t.Fatalf("bad1 %+v", s)
	}
	if s := find(goodSlides, "good7"); s.sndAt != 0 {
		t.Fatalf("good7 %+v", s)
	}
	if s := find(badSlides, "bad3"); !s.idleZoom {
		t.Fatal("bad3 idle zoom")
	}
}
