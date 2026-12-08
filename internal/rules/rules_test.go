package rules

import "testing"

func TestParityDefaults(t *testing.T) {
	r := Parity()
	if !r.IsParity() {
		t.Fatalf("Parity().IsParity() = false, want true")
	}
	if r.FixOriginalQuirks || r.SmoothLightStages || r.SmoothRender || r.ShadowMaps || r.WidescreenUI || r.FreeResolution {
		t.Fatalf("Parity() has non-zero rule: %+v", r)
	}

	r.SmoothRender = true
	if r.IsParity() {
		t.Fatalf("IsParity() = true with SmoothRender enabled")
	}
}
