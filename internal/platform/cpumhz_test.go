package platform

import (
	"runtime"
	"testing"
)

// CPUMHz is measured once and never negative.
func TestCPUMHzStable(t *testing.T) {
	a := CPUMHz()
	if a < 0 || CPUMHz() != a {
		t.Fatalf("CPUMHz %d then %d", a, CPUMHz())
	}
}

// Apple Silicon has neither a TSC nor a frequency sysctl: the ADD chain
// gives a non-zero clock in the top CONFIG tier of 0x45A010 (>= 2000 MHz).
func TestCPUMHzAppleSilicon(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("darwin/arm64 only")
	}
	if sysctlCPUHz() != 0 {
		t.Skip("this host reports hw.cpufrequency")
	}
	if mhz := CPUMHz(); mhz < 2000 || mhz > 7000 {
		t.Fatalf("CPUMHz %d", mhz)
	}
}
