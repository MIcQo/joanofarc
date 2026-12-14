//go:build !arm64

package cpuclock

// ChainHz is the arm64 ADD-chain clock; other architectures have none (amd64
// reads the time-stamp counter instead).
func ChainHz() uint64 { return 0 }
