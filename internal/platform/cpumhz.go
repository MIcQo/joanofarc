package platform

import (
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"joanofarc/internal/platform/cpuclock"
)

// CPUMHz returns the processor clock in whole MHz the way the original's
// CPU-usage object measures it at boot (0x45C040, object 0xA485A8): read the
// time-stamp counter, Sleep(100), read it again and scale by the
// performance-counter interval; 0x45A010 then takes ticks/second / 1000000
// (unsigned divide). The value is measured once per process.
//
// On amd64 the time-stamp counter is read directly. Other architectures have
// no user-readable cycle counter, so the operating system's reported clock is
// used (Linux cpufreq maximum, darwin hw.cpufrequency); where neither exists
// (Apple Silicon has no frequency sysctl) arm64 times a chain of dependent
// ADDs (cpuclock.ChainHz). An Apple Silicon core (3.2-4.5 GHz) then lands in the top
// CONFIG tier of 0x45A010 (mhz >= 2000; shadows 3 from mhz > 1500), as the
// fastest machines of the original's day did.
func CPUMHz() int {
	mhzOnce.Do(func() { mhzVal = measureCPUMHz() })
	return mhzVal
}

var (
	mhzOnce sync.Once
	mhzVal  int
)

func measureCPUMHz() int {
	if hz := tscHz(); hz > 0 {
		return int(hz / 1000000)
	}
	if mhz := osCPUMHz(); mhz > 0 {
		return mhz
	}
	if hz := sysctlCPUHz(); hz > 0 {
		return int(hz / 1000000)
	}
	return int(cpuclock.ChainHz() / 1000000)
}

// tscHz measures time-stamp counter ticks per second over a 100 ms sleep
// (0x45C040: rdtsc, QueryPerformanceCounter, Sleep(100), rdtsc,
// QueryPerformanceCounter). 0 when there is no counter.
func tscHz() uint64 {
	if !haveTSC {
		return 0
	}
	t0 := readTSC()
	s := time.Now()
	time.Sleep(100 * time.Millisecond)
	t1 := readTSC()
	ns := time.Since(s).Nanoseconds()
	if ns <= 0 || t1 <= t0 {
		return 0
	}
	return uint64(float64(t1-t0) * 1e9 / float64(ns))
}

// osCPUMHz reads the Linux cpufreq maximum (kHz); 0 elsewhere.
func osCPUMHz() int {
	b, err := os.ReadFile("/sys/devices/system/cpu/cpu0/cpufreq/cpuinfo_max_freq")
	if err != nil {
		return 0
	}
	khz, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || khz <= 0 {
		return 0
	}
	return khz / 1000
}
