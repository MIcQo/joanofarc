package rendering

import (
	"math"
	"strings"
	"testing"
)

// PointAttenuation is the reference D3D fixed-function point-light
// attenuation of the D3DLIGHT8 that 0x5C5C30 fills; the fragment shader
// evaluates the same expression on the GPU.
func PointAttenuation(att [3]float32, rng, d float32) float32 {
	if d > rng {
		return 0
	}
	return 1 / (att[0] + att[1]*d + att[2]*d*d)
}

// D3D fixed-function point attenuation (0x5C5C30 D3DLIGHT8 fill): 1/(a0 +
// a1*d + a2*d^2) inside Range, 0 beyond it.
func TestPointAttenuationD3D(t *testing.T) {
	att := [3]float32{1, 0.5, 0.25}
	for _, c := range []struct{ d, want float32 }{
		{0, 1},
		{2, 1.0 / 3},
		{10, 1.0 / 31},
		{10.5, 0},
	} {
		if got := PointAttenuation(att, 10, c.d); math.Abs(float64(got-c.want)) > 1e-6 {
			t.Errorf("d=%v: got %v want %v", c.d, got, c.want)
		}
	}
	// The shipped .BM point lights: ATT 1,0,0 and Radius 2000.
	if got := PointAttenuation([3]float32{1, 0, 0}, 2000, 1999); got != 1 {
		t.Errorf("BM point light inside range: %v", got)
	}
	if got := PointAttenuation([3]float32{1, 0, 0}, 2000, 2001); got != 0 {
		t.Errorf("BM point light beyond range: %v", got)
	}
}

func TestBMPointLight(t *testing.T) {
	pl := BMPointLight([3]float32{100, 100, 50}, 255, 0, 255, 1, [3]float32{1, 0, 0}, 2000)
	if pl.Color != [3]float32{1, 0, 1} || pl.Range != 2000 || pl.Att != [3]float32{1, 0, 0} || pl.Position != [3]float32{100, 100, 50} {
		t.Fatalf("BMPointLight = %+v", pl)
	}
}

func TestShaderUsesD3DPointAttenuation(t *testing.T) {
	_, got := genStandardShaders(ShaderKey{})
	if !strings.Contains(got, "1.0 / dot(uPointAtt[i], vec3(1.0, dist, dist * dist))") || !strings.Contains(got, "dist > uPointRange[i]") {
		t.Fatal("standard fragment shader lacks the D3D point attenuation")
	}
}
