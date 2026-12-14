package platform

import "testing"

// CPUMHz is measured once and never negative.
func TestCPUMHzStable(t *testing.T) {
	a := CPUMHz()
	if a < 0 || CPUMHz() != a {
		t.Fatalf("CPUMHz %d then %d", a, CPUMHz())
	}
}
