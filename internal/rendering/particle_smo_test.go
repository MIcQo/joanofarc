package rendering

import (
	"math"
	"strings"
	"testing"

	"joanofarc/internal/resources"
)

// TestSmoOffsetYaw: 0x662F60 attached branch turns the offset of a model
// particle by RotZ(actor yaw) and keeps the stored offset; free and quad
// particles are not turned.
func TestSmoOffsetYaw(t *testing.T) {
	at := [3]float32{100, 200, 5}
	p := Particle{Life: 10, Off: [3]float32{10, 0, 3}}
	updateParticle(&p, 0, at, [3]float32{}, 3, true, math.Pi/2)
	if math.Abs(float64(p.Pos[0]-100)) > 1e-4 || math.Abs(float64(p.Pos[1]-210)) > 1e-4 || p.Pos[2] != 8 {
		t.Fatalf("turned pos %v", p.Pos)
	}
	if p.Off != [3]float32{10, 0, 3} {
		t.Fatalf("stored offset changed %v", p.Off)
	}
	q := Particle{Life: 10, Off: [3]float32{10, 0, 3}}
	updateParticle(&q, 0, at, [3]float32{}, 3, false, math.Pi/2)
	if q.Pos != [3]float32{110, 200, 8} {
		t.Fatalf("quad particle turned: %v", q.Pos)
	}
	if y, _, _ := SmoAngles([3]float32{0, 1, 0}, 0); y != float32(math.Pi/2) {
		t.Fatalf("yaw %v", y)
	}
	src := &resources.ParticleSystem{Sequences: []resources.PEventSequence{{IsSmo: 1, Orientation: resources.PVec3{{}, {Min: -1, Max: -1}, {}}}, {IsSmo: 0, Orientation: resources.PVec3{{}, {Min: 1, Max: 1}, {}}}}}
	d := CompileParticleSystem(src)
	if d.Seqs[0].SmoYaw != -float32(math.Pi/2) || d.Seqs[1].SmoYaw != 0 {
		t.Fatalf("compiled yaw %v %v", d.Seqs[0].SmoYaw, d.Seqs[1].SmoYaw)
	}
}

// TestApplyParticleModel: 0x681070 RS 0x10000 | src | dst << 4 (no light, no
// alpha test), combine 0x20000, pass 2, actor colour = particle RGBA.
func TestApplyParticleModel(t *testing.T) {
	m := ParticleModelMaterial(5, 2)
	if m.RS != 0x10025 || m.Combine != 0x20000 || m.Layer != PassTransparent {
		t.Fatalf("material %+v", m)
	}
	pl := []RenderPlane{{AlphaTest: true}, {}}
	ApplyParticleModel(pl, 5, 6, [4]uint8{255, 0, 51, 102})
	for _, p := range pl {
		if !p.Transparent || !p.Unlit || p.AlphaTest || p.Blend != [2]uint8{5, 6} {
			t.Fatalf("plane %+v", p)
		}
		if p.Diffuse != [4]float32{1, 0, 0.2, 0.4} {
			t.Fatalf("diffuse %v", p.Diffuse)
		}
		// The combine word reaches the plane (a default plane has none).
		if p.Combine != 0x20000 || p.Combine == (RenderPlane{}).Combine {
			t.Fatalf("combine %#x", p.Combine)
		}
	}
}

// TestPlaneCombineShader: a plane's simple combine word picks the stage-0
// colour / alpha operations of the standard shader (SimpleCombineCodes).
func TestPlaneCombineShader(t *testing.T) {
	if c, a := combineKey(0x20000); c != 0 || a != 0 {
		t.Fatalf("0x20000 -> %d %d", c, a)
	}
	if c, a := combineKey(0x20010); c != 0 || a != 1 { // fade: alpha = DIFF
		t.Fatalf("0x20010 -> %d %d", c, a)
	}
	if c, a := combineKey(0x10042); c != 2 || a != 4 {
		t.Fatalf("0x10042 -> %d %d", c, a)
	}
	if c, a := combineKey(CombineSingle); c != 0 || a != 0 {
		t.Fatalf("stage-table mode -> %d %d", c, a)
	}
	_, mod := genStandardShaders(ShaderKey{Kind: ShaderStandard})
	if !strings.Contains(mod, "vec3 rgb = tex.rgb * diffRGB;") || !strings.Contains(mod, "float alpha = tex.a * matCol.a;") {
		t.Fatalf("MOD/MOD shader:\n%s", mod)
	}
	_, fade := genStandardShaders(ShaderKey{Kind: ShaderStandard, ColorOp: 0, AlphaOp: 1})
	if !strings.Contains(fade, "float alpha = matCol.a;") {
		t.Fatalf("alpha DIFF shader:\n%s", fade)
	}
	_, x2 := genStandardShaders(ShaderKey{Kind: ShaderStandard, ColorOp: 3, AlphaOp: 2})
	if !strings.Contains(x2, "clamp(2.0 * tex.rgb * diffRGB, 0.0, 1.0)") || !strings.Contains(x2, "float alpha = tex.a;") {
		t.Fatalf("MOD2X / TEX shader:\n%s", x2)
	}
}
