package input

import (
	"testing"

	"joanofarc/internal/platform"
)

func padSnap(x, y float32, hat int, buttons ...int) platform.InputSnapshot {
	b := make([]bool, 12)
	for _, i := range buttons {
		b[i-1] = true // JOYPADn
	}
	return platform.InputSnapshot{Pad: platform.PadState{Present: true, X: x, Y: y, Hat: hat, Buttons: b}}
}

func TestPadButtonsDriveJBindings(t *testing.T) {
	b, _ := FromDefaultK(sampleDefaultK)
	sp := NewSampler(b, SchemeJ)
	sp.Feed(padSnap(0, 0, -1, 4)) // JOYPAD4 = light attack
	f := sp.Tick()
	if !f.IsPressed(ActLightAttack) || !f.IsDown(ActLightAttack) {
		t.Fatalf("JOYPAD4 press: pressed %v down %v", f.IsPressed(ActLightAttack), f.IsDown(ActLightAttack))
	}
	sp.Feed(padSnap(0, 0, -1, 4)) // still held: no new edge
	f = sp.Tick()
	if f.IsPressed(ActLightAttack) || !f.IsDown(ActLightAttack) {
		t.Fatalf("held JOYPAD4: pressed %v down %v", f.IsPressed(ActLightAttack), f.IsDown(ActLightAttack))
	}
	sp.Feed(padSnap(0, 0, -1, 10)) // JOYPAD10 = centre camera
	if f = sp.Tick(); !f.IsDown(ActCenterCamera) || f.IsDown(ActLightAttack) {
		t.Fatal("JOYPAD10 must hold centre camera only")
	}

	// Other schemes never read the pad.
	k := NewSampler(b, SchemeK)
	k.Feed(padSnap(0, -1, -1, 4))
	if f := k.Tick(); f.PadOn || f.IsPressed(ActLightAttack) || MoveIntent(&f, SchemeK).Forward != 0 {
		t.Fatal("scheme K read the pad")
	}
}

func TestPadStickMoveIntent(t *testing.T) {
	b, _ := FromDefaultK(sampleDefaultK)
	sp := NewSampler(b, SchemeJ)
	tick := func(s platform.InputSnapshot) Intent {
		sp.Feed(s)
		f := sp.Tick()
		return MoveIntent(&f, SchemeJ)
	}
	// Full tilt up: run along the camera (angle 90), with drift.
	if in := tick(padSnap(0, -1, -1)); in.MoveAngle != 90 || in.Forward != 1 || in.Walk || !in.FaceCamera || !in.Drift {
		t.Fatalf("full up: %+v", in)
	}
	// Half tilt right (|d| = 0.25 of the full range: class 2): walk at angle 0.
	if in := tick(padSnap(0.5, 0, -1)); in.MoveAngle != 0 || in.Forward != 1 || !in.Walk {
		t.Fatalf("half right: %+v", in)
	}
	// Inside the dead zone: no movement.
	if in := tick(padSnap(0.1, 0.1, -1)); in.Forward != 0 || in.Strafe != 0 || in.MoveAngle != -1 {
		t.Fatalf("dead zone: %+v", in)
	}
	// Centre button held: the strafe table on the digital direction.
	if in := tick(padSnap(-1, 0, -1, 10)); in.Strafe != -1 || in.Forward != 0 || in.MoveAngle != -1 {
		t.Fatalf("centre+left: %+v", in)
	}
	// Absent pad: J falls back to its key column (nothing held here).
	sp.Feed(platform.InputSnapshot{})
	if f := sp.Tick(); f.PadOn || MoveIntent(&f, SchemeJ).Forward != 0 {
		t.Fatal("absent pad moved")
	}
}

func TestPadDigitalHatFallback(t *testing.T) {
	f := Frame{PadOn: true, PadX: PadRaw(0), PadY: PadRaw(0), PadHat: 22500}
	if dx, dy := f.PadDigital(); dx != -1 || dy != 1 {
		t.Fatalf("hat 225 deg = (%d,%d), want (-1,1)", dx, dy)
	}
	f.PadX = PadRaw(1)
	if dx, dy := f.PadDigital(); dx != 1 || dy != 0 {
		t.Fatalf("stick right wins over the hat: (%d,%d)", dx, dy)
	}
}

// The double flick is clocked in ms, so a 2 ms and a 33 ms tick see the same
// flicks for the same stick timeline.
func TestPadFlickFrameLengthIndependent(t *testing.T) {
	stick := func(ms int) float32 { // up at full tilt, back to centre, up again
		switch {
		case ms < 66:
			return -1
		case ms < 165:
			return 0
		case ms < 264:
			return -1
		}
		return 0
	}
	run := func(step int) (doubles, at int) {
		var d FlickDetector
		at = -1
		for ms := 0; ms <= 400; ms += step {
			f := Frame{PadOn: true, PadX: PadRaw(0), PadY: PadRaw(stick(ms))}
			if code, dbl := d.Update(ms, f.PadAngle(), f.PadClass(), false); dbl && code == FlickFwd {
				doubles++
				if at < 0 {
					at = ms
				}
			}
		}
		return doubles, at
	}
	d2, at2 := run(2)
	d33, at33 := run(33)
	if d2 != 1 || d33 != 1 {
		t.Fatalf("doubles 2 ms %d, 33 ms %d, want 1 each", d2, d33)
	}
	if at2 != 166 || at33 != 165 {
		t.Fatalf("second flick at %d / %d ms", at2, at33)
	}
}
