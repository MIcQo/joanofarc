package rendering

import (
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
	"joanofarc/internal/rules"
)

// TestSubViewUnderlay: a 2-D underlay marked before the sub views draws in
// its own pass ahead of them, the rest after; without a mark the order is
// sub views then one 2-D flush. Same-texture quads do not merge across the
// mark.
func TestSubViewUnderlay(t *testing.T) {
	dev := platform.NewNullRenderDevice()
	scene := NewScene(dev)
	defer scene.Close()
	tri := dev.CreateMesh(floatsToBytes([]float32{
		0, 0, 0, 0, 0, 1, 0, 0, 1, 1, 1, 1,
		50, 0, 0, 0, 0, 1, 1, 0, 1, 1, 1, 1,
		0, 50, 0, 0, 0, 1, 0, 1, 1, 1, 1, 1,
	}), StandardVertexLayout, []uint32{0, 1, 2}, false)
	scene.TrackMesh(tri)
	view := SubView{X1: 100, Y1: 100, X2: 400, Y2: 300, Pose: Pose{Distance: 200}, Near: 8, Far: 520,
		Planes: []RenderPlane{{Mesh: tri, Model: mgl32.Ident4()}}}
	cam := NewCamera(Pose{Distance: 300}, 1024, 768)

	scene.UI2D.DrawRect(0, 0, 1024, 768, [4]float32{0, 0, 0, 1}) // backdrop
	scene.UI2D.MarkUnderlay()
	scene.UI2D.DrawRect(90, 90, 320, 220, [4]float32{1, 1, 1, 1}) // frame, same (white) texture
	if len(scene.UI2D.runs) != 2 {
		t.Fatalf("runs %d, want 2 (no merge across the mark)", len(scene.UI2D.runs))
	}
	scene.SubViews = []SubView{view}
	stats, err := scene.RenderFrame(cam, 1024, 768, 1.0/30.0, 768, WeatherNone, rules.Parity())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"ui_2d_under", "sub_views", "ui_2d"}
	if got := stats.PassOrder[len(stats.PassOrder)-3:]; got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("pass order tail %v, want %v", got, want)
	}
	if stats.UI2DDraws != 2 || stats.SubViewDraws != 1 {
		t.Fatalf("draws: ui %d sub %d", stats.UI2DDraws, stats.SubViewDraws)
	}
	if scene.UI2D.HasUnderlay() || scene.UI2D.QuadCount() != 0 {
		t.Fatal("the flush resets the mark and the queue")
	}

	// No mark: sub views, then the whole batch.
	scene.UI2D.DrawRect(0, 0, 1024, 768, [4]float32{0, 0, 0, 1})
	scene.SubViews = []SubView{view}
	stats, err = scene.RenderFrame(cam, 1024, 768, 1.0/30.0, 768, WeatherNone, rules.Parity())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range stats.PassOrder {
		if p == "ui_2d_under" {
			t.Fatal("no underlay pass without a mark")
		}
	}
	if stats.UI2DDraws != 1 {
		t.Fatalf("ui draws %d", stats.UI2DDraws)
	}
}
