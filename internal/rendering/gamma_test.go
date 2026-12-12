package rendering

import (
	"testing"

	"joanofarc/internal/platform"
)

// TestGammaRampTable checks the 0x602CD0 table: the device defaults lift
// every channel by its offset, gamma 2 is a square root, and a zero-offset
// unit ramp is the identity.
func TestGammaRampTable(t *testing.T) {
	r := DefaultGammaRamp()
	if got := r.Entry(0, 0); got != 5140 { // 65535 * 20 / 255
		t.Fatalf("R[0] = %d, want 5140", got)
	}
	if got := r.Entry(2, 248); got != 65535 { // (248 + 7) / 255 = 1
		t.Fatalf("B[248] = %d, want 65535", got)
	}
	if r.Identity() {
		t.Fatal("default offsets reported as identity")
	}
	r.Gamma = 2
	if got := r.Entry(1, 49); got < 32830 || got > 32832 { // sqrt((49 + 15) / 255) * 65535
		t.Fatalf("G[49] at gamma 2 = %d, want about 32831", got)
	}
	if !(GammaRamp{Contrast: 1, Gamma: 1}).Identity() {
		t.Fatal("unit ramp not identity")
	}
	if ClampGamma(-1) != 0.5 || ClampGamma(9) != 6 || ClampGamma(2) != 2 {
		t.Fatal("0x602B50 clamp")
	}
}

// TestFlushUIThroughRamp: a non-identity ramp sends the 2-D batch into the
// ramp target and maps it into the window framebuffer (the front end gets
// the device ramp too); without a ramp the batch goes straight to it.
func TestFlushUIThroughRamp(t *testing.T) {
	dev := platform.NewNullRenderDevice()
	s := NewScene(dev)
	defer s.Close()
	s.UI2D.DrawRect(0, 0, 10, 10, [4]float32{1, 1, 1, 1})
	if _, err := s.FlushUI(640, 480, false); err != nil {
		t.Fatal(err)
	}
	if s.rampRT.FBO != 0 || dev.ActiveFBO != 0 {
		t.Fatal("no ramp: no offscreen target")
	}
	r := ConfigGammaRamp(0, 1.44, 0.85)
	s.Ramp = &r
	s.UI2D.DrawRect(0, 0, 10, 10, [4]float32{1, 1, 1, 1})
	draws := dev.DrawCalls
	if _, err := s.FlushUI(640, 480, false); err != nil {
		t.Fatal(err)
	}
	if s.rampRT.FBO == 0 || dev.ActiveFBO != 0 || dev.DrawCalls <= draws {
		t.Fatalf("ramp pass: target %d, bound %d, draws %d -> %d", s.rampRT.FBO, dev.ActiveFBO, draws, dev.DrawCalls)
	}
}
