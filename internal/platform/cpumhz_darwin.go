package platform

import (
	"encoding/binary"
	"syscall"
)

// sysctlCPUHz reads hw.cpufrequency (Hz, 64-bit). Intel Macs report it;
// Apple Silicon has no such node (ENOENT) and gets 0.
func sysctlCPUHz() uint64 {
	s, err := syscall.Sysctl("hw.cpufrequency")
	if err != nil || s == "" {
		return 0
	}
	// syscall.Sysctl drops one trailing NUL byte: pad back to 8 bytes.
	var b [8]byte
	copy(b[:], s)
	return binary.LittleEndian.Uint64(b[:])
}
