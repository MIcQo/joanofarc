package rendering

import (
	"slices"
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
	"joanofarc/internal/rules"
)

// The menu cameras draw after the world and before the 2-D UI, clear depth
// only, without fog, with their own point lights; the scene's fog mode and
// point lights are back afterwards.
func TestSubViewPass(t *testing.T) {
	dev := platform.NewNullRenderDevice()
	s := NewScene(dev)
	defer s.Close()
	s.FogMode = FogLinear
	world := []PointLight{{Att: [3]float32{1, 0, 0}, Range: 5}}
	s.PointLights = world
	s.SubViews = []SubView{{
		X1: 0x68, Y1: 0xC5, X2: 0x1BB, Y2: 0x22C,
		Pose: Pose{Distance: 300}, Near: SubViewNear, Far: SubViewFar,
		Light:  ActiveLightState{AmbientColor: [3]float32{0.8, 0.8, 0.8}},
		Planes: []RenderPlane{{Model: mgl32.Ident4()}, {Model: mgl32.Ident4(), Transparent: true}},
	}}
	clears := dev.ClearCalls
	st, err := s.RenderFrame(NewCamera(Pose{Distance: 100}, 1024, 768), 1024, 768, 0.016, 720, WeatherNone, rules.Parity())
	if err != nil {
		t.Fatal(err)
	}
	if st.SubViewDraws != 2 || dev.ClearCalls < clears+2 {
		t.Fatalf("sub view draws %d clears %d", st.SubViewDraws, dev.ClearCalls-clears)
	}
	i, j := slices.Index(st.PassOrder, "sub_views"), slices.Index(st.PassOrder, "ui_2d")
	if i < 0 || j < i {
		t.Fatalf("pass order %v", st.PassOrder)
	}
	if s.FogMode != FogLinear || len(s.PointLights) != 1 {
		t.Fatal("fog mode and point lights restored")
	}
}
