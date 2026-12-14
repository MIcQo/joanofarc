package cpuclock

import "time"

// addChain runs n x 64 dependent ADDs and returns their sum (chain_arm64.s).
func addChain(n uint64) uint64

// addChainLen is the number of ADDs per addChain iteration.
const addChainLen = 64

// ChainHz measures the core clock on arm64, which has no user-readable cycle
// counter: a chain of dependent integer ADDs retires one per cycle (one-cycle
// ADD latency on Apple and Cortex cores), so ADDs per second are cycles per
// second. The best of five 20 ms runs is kept, so a run on an efficiency core
// or an interrupted one does not set the value.
func ChainHz() uint64 {
	const runs, span = 5, 20 * time.Millisecond
	n := uint64(1 << 16)
	var best uint64
	for i := 0; i < runs; i++ {
		s := time.Now()
		sum := addChain(n)
		d := time.Since(s)
		if sum != n*addChainLen || d <= 0 {
			return 0
		}
		if hz := uint64(float64(sum) * 1e9 / float64(d.Nanoseconds())); hz > best {
			best = hz
		}
		if d < span { // grow the run towards the span
			n = n * uint64(span) / uint64(max(d, time.Microsecond))
		}
	}
	return best
}
