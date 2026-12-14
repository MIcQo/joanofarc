//go:build !darwin

package platform

// sysctlCPUHz is darwin only.
func sysctlCPUHz() uint64 { return 0 }
