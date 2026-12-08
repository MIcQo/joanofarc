// Package rng implements the bit-exact Borland-style linear congruential
// generator and dual stream layout documented in S01 §3 and doc 07 §4.
package rng

const (
	// Multiplier is the 32-bit LCG multiplier (22,695,477; S01 §3).
	Multiplier uint32 = 0x15A4E35
	// Increment is the additive constant (1; S01 §3).
	Increment uint32 = 1

	rawMask  uint32  = 0x7FFF
	rawScale float32 = 1.0 / 32768.0
)

// LCG reproduces the original 32-bit linear congruential generator bit-exactly.
type LCG struct {
	seed uint32
}

// New creates an LCG initialised with seed.
func New(seed uint32) *LCG {
	return &LCG{seed: seed}
}

// Seed returns the current internal 32-bit state.
func (g *LCG) Seed() uint32 {
	return g.seed
}

// SetSeed overwrites the internal 32-bit state.
func (g *LCG) SetSeed(seed uint32) {
	g.seed = seed
}

// Step advances the generator by one step:
//
//	seed = uint32(seed * 0x15A4E35) + 1
//
// and returns the new 32-bit state.
func (g *LCG) Step() uint32 {
	g.seed = g.seed*Multiplier + Increment
	return g.seed
}

// Next15 steps the generator and returns the raw 15-bit value in [0, 32767]:
//
//	(seed >> 16) & 0x7FFF
//
// Because the high bit is masked off, arithmetic and logical right shifts
// produce identical bits (S01 §3).
func (g *LCG) Next15() uint32 {
	s := g.Step()
	return (s >> 16) & rawMask
}

// Range reproduces original random(n) bit-exactly (S01 §3):
//
//	r = Next15()
//	result = uint32(n * r) >> 15
//
// For n >= 65536, the product intentionally wraps modulo 2^32 before the
// logical right shift by 15 bits (matching IMUL32 + SHR 15).
func (g *LCG) Range(n uint32) uint32 {
	r := g.Next15()
	return (n * r) >> 15
}

// Intn is the signed-argument companion to Range, preserving exact 32-bit
// two's-complement multiplication truncation followed by logical SHR 15.
func (g *LCG) Intn(n int32) uint32 {
	r := g.Next15()
	return uint32(int32(n)*int32(r)) >> 15
}

// Float32 steps the generator and returns a uniform float32 in [0, 1),
// equivalent to Next15() / 32768.0 (S01 §3).
func (g *LCG) Float32() float32 {
	return float32(g.Next15()) * rawScale
}

// Streams separates deterministic simulation rolls from render-rate or
// settings-dependent rolls so frame rate, audio flags, or graphics options
// never perturb gameplay determinism (doc 07 §4, S01 §3).
type Streams struct {
	// Sim is used exclusively inside fixed 30 Hz simulation ticks
	// (combat, AI, weather, drops, tick-triggered music selection).
	Sim *LCG
	// Cosmetic is used for particles, grass, render-side effects, and
	// render-rate audio variant selection.
	Cosmetic *LCG
}

// NewStreams constructs an independent pair of Sim and Cosmetic streams.
func NewStreams(simSeed, cosmeticSeed uint32) *Streams {
	return &Streams{
		Sim:      New(simSeed),
		Cosmetic: New(cosmeticSeed),
	}
}
