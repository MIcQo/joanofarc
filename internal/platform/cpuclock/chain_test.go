package cpuclock

import (
	"runtime"
	"testing"
)

// On arm64 the ADD chain gives a plausible core clock; elsewhere 0.
func TestChainHz(t *testing.T) {
	hz := ChainHz()
	if runtime.GOARCH != "arm64" {
		if hz != 0 {
			t.Fatalf("ChainHz %d off arm64", hz)
		}
		return
	}
	if hz < 500e6 || hz > 7e9 {
		t.Fatalf("ChainHz %d Hz", hz)
	}
}
