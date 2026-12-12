package rendering

import "math"

// Rand15 is the step of the original 32-bit LCG (0x5905A0): it advances the
// state and returns (seed >> 16) & 0x7FFF. *rng.LCG satisfies it; the
// rendering package takes the interface so it does not import the engine.
// Every caller in this package passes the gameplay generator (the original
// object 0xA45FA8, Go rng.Streams.Sim).
type Rand15 interface {
	Next15() uint32
}

// rand01 is 0x590660: r * f32(0x38000100) (about r / 32767, so 1.0 is reachable).
func rand01(g Rand15) float64 {
	return float64(g.Next15()) * float64(math.Float32frombits(0x38000100))
}

// randInt is 0x590690(a, b): a + trunc(r / 32767.0 * (b - a)). b itself only
// comes out for r = 32767, so randInt(2, 5) is in practice 2..4.
func randInt(g Rand15, a, b int32) int32 {
	r := float64(g.Next15())
	return a + int32(r/32767.0*float64(b-a))
}

// randF is 0x5906F0(a, b): (b - a) * (r / 32767.0) + a.
func randF(g Rand15, a, b float32) float64 {
	r := float64(g.Next15())
	return (float64(b)-float64(a))*(r/32767.0) + float64(a)
}

// randRange is 0x590540(n): (n * r) >> 15 on 32 bits.
func randRange(g Rand15, n uint32) uint32 {
	return (n * g.Next15()) >> 15
}
