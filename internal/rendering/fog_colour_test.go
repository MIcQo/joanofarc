package rendering

import (
	"testing"

	"joanofarc/internal/resources"
)

func fogBytes(c [3]float32) [3]int {
	return [3]int{int(c[0]*255 + 0.5), int(c[1]*255 + 0.5), int(c[2]*255 + 0.5)}
}

// 0x614760 reference values (i72 Q5): Day -> (34, 58, 63), Sunny01 ->
// (63, 169, 224) for the shipped sun direction (0, 0, -1) (c = 0).
func TestScatterFogColorReferences(t *testing.T) {
	dir := [3]float32{0, 0, -1}
	day := [scRawN]float32{0.336, 0.494, 0.49, 0.68, 0.292, 0.156, 0.32, 1.0}
	sunny := [scRawN]float32{0.25, 0.58, 0.76, 0.8, 0.47, 0.3, 0.0, 1.0}
	for _, c := range []struct {
		raw  [scRawN]float32
		want [3]int
	}{{day, [3]int{34, 58, 63}}, {sunny, [3]int{63, 169, 224}}} {
		got := fogBytes(scatterFogColor(c.raw, dir, [3]float32{0.3, 0.7, -0.6}))
		for i := range got {
			if d := got[i] - c.want[i]; d < -1 || d > 1 {
				t.Fatalf("fog %v, want %v (+-1)", got, c.want)
			}
		}
	}
	// Raining G = 1.0 is not clamped; zero betas give NaN -> byte 0.
	if got := scatterFogColor([scRawN]float32{1, 1, 1, 0, 0, 1, 1, 1}, dir, [3]float32{1, 0, 0}); got != [3]float32{} {
		t.Fatalf("zero extinction fog %v, want black", got)
	}
}

// The forward vector is flattened before the dot product with S+0x30, and
// the Lightning record replaces S while applied.
func TestViewFogColorUsesForwardAndLightning(t *testing.T) {
	raw := [scRawN]float32{0.336, 0.494, 0.49, 0.68, 0.292, 0.156, 0.32, 1.0}
	st := ActiveLightState{scHave: true, scRaw: raw, LightDir: [3]float32{0.6, 0, -0.8}}
	a := st.ViewFogColor([3]float32{1, 0, -5})
	if want := scatterFogColor(raw, st.LightDir, [3]float32{1, 0, 0}); a != want {
		t.Fatalf("pitch changed the fog colour: %v vs %v", a, want)
	}
	if b := st.ViewFogColor([3]float32{-1, 0, 0}); b == a {
		t.Fatal("fog colour ignores the camera heading")
	}
	st.fogAlt, st.fogRaw, st.fogDir = true, [scRawN]float32{0.25, 0.58, 0.76, 0.8, 0.47, 0.3, 0, 1}, [3]float32{0, 0, -1}
	if got := fogBytes(st.ViewFogColor([3]float32{1, 0, 0})); got[2] < 223 || got[2] > 225 {
		t.Fatalf("lightning record not used: %v", got)
	}
	none := ActiveLightState{FogColor: [3]float32{0.1, 0.2, 0.3}}
	if none.ViewFogColor([3]float32{1, 0, 0}) != none.FogColor {
		t.Fatal("state without a scatter stage changed its fog colour")
	}
}

// 0x61D240: c_sun_color is the stage RGB as read (no rescale or fallback),
// c_one_over_beta1_plus_beta2 is 1/(b1+b2) without DistanceModifier while
// c_beta1_plus_beta2 carries it.
func TestScatterUniformsRawSunAndOneOverBeta(t *testing.T) {
	st := resources.ScatterStage{Rayleigh: 0.68, Mie: 0.292, Inscattering: 0.156, DistanceModifier: 0.9,
		Red: 0, Green: 0, Blue: 0, Direction: [3]float32{0, 0, -1}}
	u := buildScatterUniforms(st, [3]float32{1, 0, 0})
	if u.SunColor != ([3]float32{}) {
		t.Fatalf("zero stage RGB became %v", u.SunColor)
	}
	for i := 0; i < 3; i++ {
		sum := u.Beta1PlusBeta2[i] / st.DistanceModifier // b1 + b2
		if d := u.OneOverBeta[i]*sum - 1; d > 1e-5 || d < -1e-5 {
			t.Fatalf("channel %d: 1/beta %v, b1+b2 %v", i, u.OneOverBeta[i], sum)
		}
	}
	st.Red, st.Green, st.Blue = 2, 0.5, 300
	if u := buildScatterUniforms(st, [3]float32{1, 0, 0}); u.SunColor != ([3]float32{2, 0.5, 300}) {
		t.Fatalf("sun colour %v, want raw", u.SunColor)
	}
}
