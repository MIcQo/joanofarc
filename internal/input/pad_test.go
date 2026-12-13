package input

import "testing"

var (
	axX = PadAxis{0, 1000}
	axY = PadAxis{0, 1000}
)

func TestStickAngle(t *testing.T) {
	cases := []struct {
		x, y int
		want float32
	}{
		{500, 500, -1}, {500, 100, 90}, {500, 900, 270}, {900, 500, 0}, {100, 500, 180},
		{900, 100, 45}, {100, 900, 225},
	}
	for _, c := range cases {
		got := StickAngle(c.x, c.y, axX, axY)
		if d := got - c.want; d > 0.01 || d < -0.01 {
			t.Errorf("angle(%d,%d) = %v, want %v", c.x, c.y, got, c.want)
		}
	}
}

func TestStickClass(t *testing.T) {
	// range 1000: m = |d|*16/1000.
	for _, c := range []struct{ d, want int }{{0, 0}, {124, 0}, {125, 1}, {187, 1}, {188, 2}, {312, 2}, {313, 3}, {500, 3}} {
		if got := StickClass(500+c.d, 500, axX, axY); got != c.want {
			t.Errorf("class(d=%d) = %d (m=%d), want %d", c.d, got, c.d*16/1000, c.want)
		}
	}
	// Either axis counts.
	if StickClass(500, 500+500, axX, axY) != 3 {
		t.Error("y axis")
	}
}

func TestDigitalAxisDeadzone(t *testing.T) {
	a := PadAxis{-127, 127}
	// c = 0; lo = -127*13/100 = -16; hi = 127*13/100 = 16.
	for raw, want := range map[int]int{-17: -1, -16: 0, 0: 0, 16: 0, 17: 1} {
		if got := DigitalAxis(raw, a); got != want {
			t.Errorf("raw %d = %d want %d", raw, got, want)
		}
	}
}

func TestFlickCodeWindows(t *testing.T) {
	cases := []struct {
		a    float32
		c    int
		btn  bool
		want int
	}{
		{90, 3, false, FlickFwd}, {85, 3, false, FlickFwd}, {95.1, 3, false, FlickNone}, {90, 2, false, FlickNone},
		{270, 3, true, FlickBack}, {270, 3, false, FlickNone},
		{180, 3, true, FlickLeft}, {175, 3, true, FlickLeft}, {185, 3, true, FlickLeft},
		{0, 3, true, FlickRight}, {5, 3, true, FlickRight}, {355, 3, true, FlickRight}, {350, 3, true, FlickNone},
	}
	for _, c := range cases {
		if got := FlickCode(c.a, c.c, c.btn); got != c.want {
			t.Errorf("FlickCode(%v,%d,%v) = %d want %d", c.a, c.c, c.btn, got, c.want)
		}
	}
}

func TestFlickDoubleTap(t *testing.T) {
	var d FlickDetector
	if c, dbl := d.Update(0, 90, 3, false); c != FlickFwd || dbl {
		t.Fatal("first tap")
	}
	if _, dbl := d.Update(16, 90, 3, false); dbl {
		t.Fatal("held flick is not a second tap")
	}
	d.Update(50, 90, 0, false) // returned to centre
	if c, dbl := d.Update(200, 90, 3, false); c != FlickFwd || !dbl {
		t.Fatal("second tap within 300 ms")
	}
	// Too slow.
	d = FlickDetector{}
	d.Update(0, 90, 3, false)
	d.Update(50, 90, 0, false)
	if _, dbl := d.Update(400, 90, 3, false); dbl {
		t.Fatal("expired")
	}
	// Different direction does not combine.
	d = FlickDetector{}
	d.Update(0, 90, 3, false)
	d.Update(50, 90, 0, false)
	if _, dbl := d.Update(100, 270, 3, true); dbl {
		t.Fatal("different code")
	}
	// No return to centre in between: no double.
	d = FlickDetector{}
	d.Update(0, 90, 3, false)
	d.Update(100, 270, 3, true)
	if _, dbl := d.Update(150, 90, 3, false); dbl {
		t.Fatal("must return to class < 2 first")
	}
}
