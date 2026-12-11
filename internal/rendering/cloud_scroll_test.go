package rendering

import (
	"math"
	"testing"
)

// i39 2.5: cloud layers scroll by the texteff.res V shifts -0.018 and
// -0.012 per second; U does not move.
func TestCloudScrollTexteffShifts(t *testing.T) {
	v := AdvanceCloudScroll([2]float32{}, 10)
	want := [2]float64{1 - 0.18, 1 - 0.12}
	for i := range v {
		if math.Abs(float64(v[i])-want[i]) > 1e-5 {
			t.Fatalf("layer %d V after 10 s = %v, want %v", i+1, v[i], want[i])
		}
	}
}

// Frame-length independence: 2 ms and 33 ms steps over the same span agree.
func TestCloudScrollFrameLengthIndependent(t *testing.T) {
	run := func(dt float32, n int) [2]float32 {
		var v [2]float32
		for i := 0; i < n; i++ {
			v = AdvanceCloudScroll(v, dt)
		}
		return v
	}
	a := run(0.002, 33000) // 66 s
	b := run(0.033, 2000)  // 66 s
	for i := range a {
		d := math.Abs(float64(a[i] - b[i]))
		if d > 0.5 {
			d = 1 - d // wrap distance
		}
		if d > 1e-3 {
			t.Fatalf("layer %d: 2ms %v vs 33ms %v", i+1, a[i], b[i])
		}
		if a[i] < 0 || a[i] >= 1 {
			t.Fatalf("layer %d offset %v not wrapped", i+1, a[i])
		}
	}
}
