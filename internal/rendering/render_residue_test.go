package rendering

import (
	"strings"
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

func plAt(x float32) PointLight { return PointLight{Position: [3]float32{x, 0, 0}, Range: 1} }

// Slot order of 0x5F8030 / 0x61AE30: globals first, then the drawn
// sector's lights, up to MaxPointLights; a skinned mesh (0x61C390) keeps the
// single light nearest the given point, the first one on a tie.
func TestSelectPointLights(t *testing.T) {
	globals := []PointLight{plAt(1), plAt(2)}
	var sector []SectorLight
	for i := 0; i < 9; i++ {
		sector = append(sector, SectorLight{PointLight: plAt(float32(10 + i))})
	}
	got := SelectPointLights(nil, globals, sector, nil)
	if len(got) != MaxPointLights || got[0].Position[0] != 1 || got[1].Position[0] != 2 || got[2].Position[0] != 10 || got[7].Position[0] != 15 {
		t.Fatalf("slot order %+v", got)
	}
	at := [3]float32{14.4, 0, 0}
	got = SelectPointLights(nil, globals, sector, &at)
	if len(got) != 1 || got[0].Position[0] != 14 {
		t.Fatalf("nearest %+v", got)
	}
	// Tie: strict less keeps the first enabled slot.
	at = [3]float32{1.5, 0, 0}
	if got = SelectPointLights(nil, globals, nil, &at); len(got) != 1 || got[0].Position[0] != 1 {
		t.Fatalf("tie %+v", got)
	}
	// A light past the eighth slot is never a candidate.
	at = [3]float32{18, 0, 0}
	if got = SelectPointLights(nil, globals, sector, &at); got[0].Position[0] != 15 {
		t.Fatalf("beyond slots %+v", got)
	}
	if got = SelectPointLights(nil, nil, nil, &at); len(got) != 0 {
		t.Fatalf("empty %+v", got)
	}
}

// The upload path: a skinned plane gets one point light (the one nearest
// the world origin, which is -WorldOrigin in the scene), a rigid plane all.
func TestUploadPointLightsSkinned(t *testing.T) {
	dev := platform.NewNullRenderDevice()
	scene := NewScene(dev)
	defer scene.Close()
	scene.WorldOrigin = [2]float32{-100, 0}
	scene.PointLights = []PointLight{plAt(0), plAt(90)}
	scene.litSkinned = true
	scene.uploadPointLights(0, nil)
	if len(scene.pointScratch) != 1 || scene.pointScratch[0].Position[0] != 90 {
		t.Fatalf("skinned pick %+v", scene.pointScratch)
	}
	scene.litSkinned = false
	scene.uploadPointLights(0, nil)
	if len(scene.pointScratch) != 2 {
		t.Fatalf("rigid set %+v", scene.pointScratch)
	}
}

// 0x5F1CC0 extrusion term: AM1 header sphere z + radius / 2 (0x5DC420
// halves the radius, 0x5C53B0 copies it to the model object).
func TestShadowSphereExtra(t *testing.T) {
	if got := ShadowSphereExtra([4]float32{1, 2, 40, 100}); got != 90 {
		t.Fatalf("extra %v", got)
	}
	pos, tris := cube()
	var v ShadowVolume
	dir := mgl32.Vec3{0, 0, -1}
	BuildShadowVolume(pos, tris, dir, ShadowExtrude+ShadowSphereExtra([4]float32{0, 0, 10, 20}), &v)
	n := len(pos)
	if d := v.Positions[n].Sub(pos[0]); d != dir.Mul(320) {
		t.Fatalf("extruded by %v", d)
	}
}

// The texteff stage ops reach the fragment shader: the river blocks
// (alpha BLENDFACTORALPHA(TFACTOR, TFACTOR), colour MODULATE(TEXTURE,
// DIFFUSE)) take the TEXTUREFACTOR alpha, the alpha test reads the stage
// output, and a plane without a layer keeps the simple combine.
func TestTexEffectStageOps(t *testing.T) {
	river := &resources.TexEffectLayer{ColorOp: 4, ColorArg1: 2, ColorArg2: 0, AlphaOp: 14, AlphaArg1: 3, AlphaArg2: 3}
	k := texEffOps(river)
	if k != [6]uint8{4, 2, 0, 14, 3, 3} {
		t.Fatalf("key %v", k)
	}
	rgb, alpha, ok := glslTexEffStage(k)
	if !ok || rgb != "(tex * diff4).rgb" || alpha != "mix(uTFactor, uTFactor, uTFactor.a).a" {
		t.Fatalf("stage %q %q %v", rgb, alpha, ok)
	}
	_, frag := genStandardShaders(ShaderKey{TexOps: k, AlphaTest: true})
	if !strings.Contains(frag, "float alpha = mix(uTFactor, uTFactor, uTFactor.a).a;") ||
		!strings.Contains(frag, "if (alpha < uAlphaRef) discard;") || strings.Contains(frag, "if (tex.a < uAlphaRef)") {
		t.Fatal("texteff fragment lacks the stage ops / output alpha test")
	}
	// Cloud layer: colour SELECTARG1(TEXTURE), alpha MODULATE.
	rgb, alpha, _ = glslTexEffStage(texEffOps(&resources.TexEffectLayer{ColorOp: 2, ColorArg1: 2, AlphaOp: 4, AlphaArg1: 2}))
	if rgb != "tex.rgb" || alpha != "(tex * diff4).a" {
		t.Fatalf("cloud %q %q", rgb, alpha)
	}
	// Modifiers: complement and alpha replicate.
	if a := glslTexArg(0x33); a != "(vec4(1.0) - vec4(uTFactor.a))" {
		t.Fatalf("arg %q", a)
	}
	if texEffOps(nil) != ([6]uint8{}) {
		t.Fatal("nil layer has ops")
	}
	_, frag = genStandardShaders(ShaderKey{AlphaTest: true})
	if !strings.Contains(frag, "if (tex.a < uAlphaRef) discard;") {
		t.Fatal("plain plane lost its alpha test")
	}
	// applyTexEffect hands the block's AlphaValue byte to the plane.
	obj := resources.SMOObject{Vertices: make([]resources.SMOVertex, 3), Triangles: []uint16{0, 1, 2}}
	planes := make([]RenderPlane, 1)
	te := &resources.TexEffects{List: []resources.TexEffect{{ID: 1, Model: "s_straight", Materials: []resources.TexEffectMaterial{
		{MaterialID: 1, AlphaValue: 100, Layers: []resources.TexEffectLayer{*river}}}}}}
	applyTexEffect(planes, &resources.SMO{Objects: []resources.SMOObject{obj}}, te, "s_straight.SMO", nil)
	if planes[0].TexFactor != 100.0/255 || texEffOps(planes[0].TexLayer) != k {
		t.Fatalf("plane %+v", planes[0])
	}
}

// The water program runs the texteff stage-0 ops too: a water plane with a
// texture-effect layer takes the stage colour and alpha (TEXTUREFACTOR
// declared), a plain water plane keeps its diffuse alpha clamp.
func TestWaterTexEffectStageOps(t *testing.T) {
	k := texEffOps(&resources.TexEffectLayer{ColorOp: 4, ColorArg1: 2, ColorArg2: 0, AlphaOp: 14, AlphaArg1: 3, AlphaArg2: 3})
	_, frag := genWaterShaders(ShaderKey{Kind: ShaderWater, TexOps: k, WaterLevel: 2})
	if !strings.Contains(frag, "uniform vec4 uTFactor;") || !strings.Contains(frag, "vec3 rgb = (tex * diff4).rgb;") ||
		!strings.Contains(frag, "float alpha = mix(uTFactor, uTFactor, uTFactor.a).a;") || !strings.Contains(frag, "FragColor = vec4(rgb, alpha);") {
		t.Fatalf("texteff water fragment:\n%s", frag)
	}
	_, frag = genWaterShaders(ShaderKey{Kind: ShaderWater, WaterLevel: 1})
	if !strings.Contains(frag, "float alpha = clamp(uMatDiffuse.a, 0.55, 0.92);") || strings.Contains(frag, "diff4") {
		t.Fatalf("plain water fragment:\n%s", frag)
	}
}
