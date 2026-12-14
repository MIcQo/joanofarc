package rendering

import (
	"math"
	"testing"

	"joanofarc/internal/resources"
)

// cloudFX are the shipped cloud_layer_1 / cloud_layer_2 stages (i39 2.5).
func cloudFX() *resources.TexEffects {
	layer := func(v float32) resources.TexEffectMaterial {
		return resources.TexEffectMaterial{MaterialID: 1, Layers: []resources.TexEffectLayer{
			{VShiftPerSecond: v, InitialUScale: 1, InitialVScale: 1, UWrap: 1, VWrap: 1},
		}}
	}
	return &resources.TexEffects{List: []resources.TexEffect{
		{ID: 1, Model: "other"},
		{ID: 2, Model: "CLOUD_LAYER_1", Materials: []resources.TexEffectMaterial{layer(-0.018)}},
		{ID: 3, Model: "cloud_layer_2", Materials: []resources.TexEffectMaterial{layer(-0.012)}},
	}}
}

// i39 2.5: cloud layers scroll by their texteff.res V shifts (-0.018 and
// -0.012 per second); U does not move.
func TestCloudScrollTexteffShifts(t *testing.T) {
	fx := cloudEffects(cloudFX())
	if fx[0] == nil || fx[1] == nil {
		t.Fatal("cloud effect records not found")
	}
	v := CloudScroll(fx, 10000)
	want := [2]float64{1 - 0.18, 1 - 0.12}
	for i := range v {
		if v[i][0] != 0 || math.Abs(float64(v[i][1])-want[i]) > 1e-5 {
			t.Fatalf("layer %d offset after 10 s = %v, want V %v", i+1, v[i], want[i])
		}
	}
	if none := CloudScroll(cloudEffects(nil), 10000); none != [2][2]float32{} {
		t.Fatalf("no texteff: %v", none)
	}
}

// Frame-length independence: a clock advanced in 2 ms and in 33 ms steps over
// the same span gives the same offsets.
func TestCloudScrollFrameLengthIndependent(t *testing.T) {
	fx := cloudEffects(cloudFX())
	run := func(dt uint32, n int) [2][2]float32 {
		var clock uint32
		for i := 0; i < n; i++ {
			clock += dt
		}
		return CloudScroll(fx, clock)
	}
	a := run(2, 33000) // 66 s
	b := run(33, 2000) // 66 s
	if a != b {
		t.Fatalf("2ms %v vs 33ms %v", a, b)
	}
	for i := range a {
		if a[i][1] < 0 || a[i][1] >= 1 {
			t.Fatalf("layer %d offset %v not wrapped", i+1, a[i])
		}
	}
}
