package rendering

import "testing"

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
