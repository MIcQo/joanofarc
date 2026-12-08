package rng

import (
	"math"
	"testing"
)

func TestLCGReferenceSequence(t *testing.T) {
	// Verified independently from the Borland LCG recurrence (S01 §3):
	//   seed_{k+1} = uint32(seed_k * 0x15A4E35 + 1)
	//   raw_{k+1}  = (seed_{k+1} >> 16) & 0x7FFF
	// Starting from seed = 0:
	//   step 1: 0x00000001 -> raw = 0x0000 (0)
	//   step 2: 0x015A4E36 -> raw = 0x015A (346)
	//   step 3: 0x8082A52F -> raw = 0x0082 (130; bit 31 masked out)
	//   step 4: 0xAAE684BC -> raw = 0x2AE6 (10982; bit 31 masked out)
	//   step 5: 0x0442C2ED -> raw = 0x0442 (1090)
	//   step 6: 0xAD889112 -> raw = 0x2D88 (11656)
	//   step 7: 0x9BCD84BB -> raw = 0x1BCD (7117)
	wantSeeds := []uint32{
		0x00000001,
		0x015A4E36,
		0x8082A52F,
		0xAAE684BC,
		0x0442C2ED,
		0xAD889112,
		0x9BCD84BB,
	}
	wantRaw := []uint32{
		0x0000,
		0x015A,
		0x0082,
		0x2AE6,
		0x0442,
		0x2D88,
		0x1BCD,
	}

	g := New(0)
	for i := range wantSeeds {
		gotSeed := g.Step()
		if gotSeed != wantSeeds[i] {
			t.Fatalf("step %d: seed = 0x%08X, want 0x%08X", i+1, gotSeed, wantSeeds[i])
		}
		if gotRaw := (gotSeed >> 16) & 0x7FFF; gotRaw != wantRaw[i] {
			t.Fatalf("step %d: raw = %d, want %d", i+1, gotRaw, wantRaw[i])
		}
	}

	// Verify Next15 produces the same sequence.
	g2 := New(0)
	for i, want := range wantRaw {
		if got := g2.Next15(); got != want {
			t.Fatalf("Next15 step %d = %d, want %d", i+1, got, want)
		}
	}
}

func TestLCGNonZeroSeedSequence(t *testing.T) {
	// Starting from seed = 0x12345678, check 100 steps against manual uint32 math.
	const initSeed uint32 = 0x12345678
	g := New(initSeed)
	s := initSeed
	for i := 0; i < 100; i++ {
		s = s*0x15A4E35 + 1
		wantR := (s >> 16) & 0x7FFF
		gotR := g.Next15()
		if gotR != wantR {
			t.Fatalf("step %d: Next15() = %d, want %d", i+1, gotR, wantR)
		}
		if g.Seed() != s {
			t.Fatalf("step %d: Seed() = 0x%08X, want 0x%08X", i+1, g.Seed(), s)
		}
	}
}

// TestRangeWrapProperty verifies S01 §3 and doc 08 M1 acceptance:
// for n >= 65536, n*r must wrap modulo 2^32 before >> 15 (never 64-bit).
func TestRangeWrapProperty(t *testing.T) {
	// From seed=0, step 4 gives r = 0x2AE6 = 10982.
	// With n = 400000 (>= 65536):
	//   64-bit product: 400000 * 10982 = 4,392,800,000 = 0x1_05D4_CD00 -> >> 15 = 134,057
	//   32-bit wrapped: 0x05D4_CD00 = 97,832,192 -> >> 15 = 2,985
	g := New(0)
	g.Step()
	g.Step()
	g.Step()
	got := g.Range(400000)
	const want32 uint32 = uint32((uint64(400000)*uint64(0x2AE6))&0xFFFFFFFF) >> 15
	const wrong64 uint32 = uint32((uint64(400000) * uint64(0x2AE6)) >> 15)
	if want32 == wrong64 {
		t.Fatal("test setup bug: 32-bit and 64-bit results must differ")
	}
	if got != want32 {
		t.Fatalf("Range(400000) = %d, want 32-bit wrapped %d (64-bit would be %d)", got, want32, wrong64)
	}

	// Property test across many seeds and large n >= 65536.
	largeNs := []uint32{65536, 100000, 131072, 200000, 1_000_000, 0x10000000, 0x7FFFFFFF, 0xFFFFFFFF}
	sawWrapDifference := 0
	for _, seed := range []uint32{0, 1, 42, 0xDEADBEEF, 0xFFFFFFFF} {
		for _, n := range largeNs {
			g1 := New(seed)
			g2 := New(seed)
			for i := 0; i < 64; i++ {
				r := g1.Next15()
				want := uint32(n*r) >> 15
				got := g2.Range(n)
				if got != want {
					t.Fatalf("seed=0x%X n=%d step=%d: Range=%d want=%d", seed, n, i, got, want)
				}
				if got != uint32((uint64(n)*uint64(r))>>15) {
					sawWrapDifference++
				}
			}
		}
	}
	if sawWrapDifference == 0 {
		t.Fatal("property test never exercised a 32-bit product wrap")
	}
}

func TestRangeSmallAndZero(t *testing.T) {
	g := New(12345)
	if got := g.Range(0); got != 0 {
		t.Fatalf("Range(0) = %d, want 0", got)
	}
	for _, n := range []uint32{1, 2, 10, 100, 32768, 65535} {
		for i := 0; i < 200; i++ {
			v := g.Range(n)
			if v >= n {
				t.Fatalf("Range(%d) = %d, out of [0, %d)", n, v, n)
			}
		}
	}
}

func TestIntnMatchesRange(t *testing.T) {
	for _, n := range []int32{0, 1, 100, 65536, 200000, math.MaxInt32} {
		g1 := New(999)
		g2 := New(999)
		for i := 0; i < 50; i++ {
			if a, b := g1.Intn(n), g2.Range(uint32(n)); a != b {
				t.Fatalf("n=%d step=%d: Intn=%d != Range=%d", n, i, a, b)
			}
		}
	}
}

func TestFloat32(t *testing.T) {
	g1 := New(77)
	g2 := New(77)
	for i := 0; i < 500; i++ {
		raw := g1.Next15()
		f := g2.Float32()
		want := float32(raw) / 32768.0
		if f != want {
			t.Fatalf("step %d: Float32() = %g, want %g", i, f, want)
		}
		if f < 0 || f >= 1 {
			t.Fatalf("step %d: Float32() = %g out of [0, 1)", i, f)
		}
	}
}

func TestStreamsIndependence(t *testing.T) {
	s1 := NewStreams(100, 200)
	s2 := NewStreams(100, 999999)

	// Advance Cosmetic heavily on s2; Sim must stay bit-identical to s1.
	for i := 0; i < 1000; i++ {
		s2.Cosmetic.Range(100)
	}
	for i := 0; i < 50; i++ {
		if a, b := s1.Sim.Range(1000), s2.Sim.Range(1000); a != b {
			t.Fatalf("step %d: Sim diverged (%d vs %d) after Cosmetic rolls", i, a, b)
		}
	}
}
