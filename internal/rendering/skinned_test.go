package rendering

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
)

func TestBuildSkinnedVerticesLayoutAndReduction(t *testing.T) {
	inf := func(bone int32, w float32, x float32) resources.AM1Influence {
		return resources.AM1Influence{Bone: bone, Weight: w, Position: [3]float32{x, 0, 0}, Normal: [3]float32{0, 0, 1}}
	}
	obj := &resources.AM1Object{
		Triangles: []uint16{0, 1, 0},
		Vertices: []resources.AM1Vertex{
			{UV: [2]float32{0.25, 0.75}, Influences: []resources.AM1Influence{inf(3, 0.6, 1), inf(7, 0.4, 2)}},
			// 6 influences: keep the 4 heaviest (0.3, 0.2, 0.2, 0.15), renormalise by 0.85.
			{Influences: []resources.AM1Influence{inf(0, 0.1, 1), inf(1, 0.3, 2), inf(2, 0.05, 3), inf(3, 0.2, 4), inf(4, 0.2, 5), inf(5, 0.15, 6)}},
		},
	}
	b := BuildSkinnedVertices(obj)
	if len(b.Vertices) != 2*SkinnedVertexFloats || b.Reduced != 1 || len(b.Indices) != 3 {
		t.Fatalf("build: %d floats, reduced %d", len(b.Vertices), b.Reduced)
	}
	v0 := b.Vertices[:SkinnedVertexFloats]
	if v0[0] != 1 || v0[5] != 1 || v0[6] != 0.25 || v0[7] != 0.75 ||
		v0[8] != 3 || v0[9] != 7 || v0[12] != 0.6 || v0[13] != 0.4 || v0[14] != 0 || v0[16] != 2 {
		t.Fatalf("vertex 0 = %v", v0)
	}
	v1 := b.Vertices[SkinnedVertexFloats:]
	bones := v1[8:12]
	wts := v1[12:16]
	wantBones := []float32{1, 3, 4, 5}
	wantW := []float32{0.3 / 0.85, 0.2 / 0.85, 0.2 / 0.85, 0.15 / 0.85}
	for i := range wantBones {
		if bones[i] != wantBones[i] || math.Abs(float64(wts[i]-wantW[i])) > 1e-6 {
			t.Fatalf("reduced vertex bones %v weights %v", bones, wts)
		}
	}
	// Layout covers exactly the vertex and every attribute fits the stride.
	last := SkinnedVertexLayout.Attrs[len(SkinnedVertexLayout.Attrs)-1]
	if last.Offset+int(last.Components)*4 != SkinnedVertexLayout.Stride {
		t.Fatalf("layout does not cover the stride: %+v", last)
	}
}

func TestSkinnedShaderDeclaresEveryLayoutLocation(t *testing.T) {
	vert, _ := GenerateGLSL(ShaderKey{Kind: ShaderStandard, Skinned: true})
	for _, a := range SkinnedVertexLayout.Attrs {
		if want := "layout(location = " + itoa(int(a.Location)) + ")"; !strings.Contains(vert, want) {
			t.Errorf("skinned shader lacks %s", want)
		}
	}
	// Σ wᵢ·(Mᵢ·pᵢ): one bone transform per influence position.
	for _, want := range []string{"uBones[bi.x] * vec4(aPos, 1.0)", "uBones[bi.w] * vec4(aSkinPos3, 1.0)", "mat3(uBones[bi.y]) * aSkinNrm1"} {
		if !strings.Contains(vert, want) {
			t.Errorf("skinned shader lacks %q", want)
		}
	}
}

func itoa(i int) string {
	if i < 10 {
		return string(rune('0' + i))
	}
	return string(rune('0'+i/10)) + string(rune('0'+i%10))
}

func TestActorPassUploadsBonePalette(t *testing.T) {
	dev := platform.NewNullRenderDevice()
	scene := NewScene(dev)
	defer scene.Close()

	model := &resources.SkinnedModel{Mesh: &resources.AM1{Bones: 2, Objects: []resources.AM1Object{{
		Colors:    [3][4]float32{{1, 1, 1, 1}},
		Triangles: []uint16{0, 1, 2},
		Vertices: []resources.AM1Vertex{
			{Influences: []resources.AM1Influence{{Bone: 0, Weight: 1}}},
			{Influences: []resources.AM1Influence{{Bone: 1, Weight: 1, Position: [3]float32{10, 0, 0}}}},
			{Influences: []resources.AM1Influence{{Bone: 1, Weight: 1, Position: [3]float32{0, 10, 0}}}},
		},
	}}}}
	sm := UploadSkinnedModel(dev, scene, model, nil)
	if len(sm.Parts) != 1 || sm.Bones != 2 {
		t.Fatalf("uploaded %+v", sm)
	}
	palette := [][16]float32{mgl32.Ident4(), mgl32.Translate3D(1, 2, 3)}
	scene.Actors = sm.Planes("joan", mgl32.Translate3D(100, 100, 0), palette)

	cam := NewCamera(Pose{PivotX: 100, PivotY: 100, PivotZ: 10, VDirDeg: 25, Distance: 300}, 640, 480)
	stats, err := scene.RenderFrame(cam, 640, 480, 1.0/30.0, 720, WeatherNone, rules.Parity())
	if err != nil {
		t.Fatal(err)
	}
	if stats.ActorDraws != 1 {
		t.Fatalf("ActorDraws = %d", stats.ActorDraws)
	}
	prog, err := scene.Shaders.Get(ShaderKey{Kind: ShaderStandard, Skinned: true, Fog: FogLinear, AlphaTest: true})
	if err != nil {
		t.Fatal(err)
	}
	ubo, ok := dev.BlockBindings[platform.NullBlockKey{Prog: prog, Block: BoneBlockName}]
	if !ok {
		t.Fatal("skinned program has no BoneBlock binding")
	}
	buf := dev.UniformBuffers[ubo]
	if len(buf) != BoneBlockSize {
		t.Fatalf("bone UBO size %d", len(buf))
	}
	// Bone 1 is the second mat4: column-major, translation at floats 12..14.
	f := func(i int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(buf[4*i:])) }
	if f(16+12) != 1 || f(16+13) != 2 || f(16+14) != 3 || f(0) != 1 {
		t.Fatalf("palette not uploaded column-major: bone1 t = %v %v %v", f(28), f(29), f(30))
	}
}

func TestMaterialDiffuseARGB(t *testing.T) {
	cases := []struct{ in, want [4]float32 }{
		{[4]float32{1, 0.59, 0.59, 0.59}, [4]float32{0.59, 0.59, 0.59, 1}}, // 3ds Max default diffuse, opaque
		{[4]float32{1, 1, 0, 0.85}, [4]float32{1, 0, 0.85, 1}},
		{[4]float32{0, 0.5, 0.5, 0.5}, [4]float32{0.5, 0.5, 0.5, 1}}, // zero alpha -> opaque
		{[4]float32{}, [4]float32{1, 1, 1, 1}},
	}
	for _, c := range cases {
		if got := MaterialDiffuse(c.in); got != c.want {
			t.Errorf("MaterialDiffuse(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}
