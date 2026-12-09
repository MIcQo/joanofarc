package rendering

import (
	"image"
	"testing"

	"joanofarc/internal/platform"
)

func TestDrawQuadRotUV(t *testing.T) {
	dev := platform.NewNullRenderDevice()
	b := NewBatch2D(dev)
	// Source corners: TL(0,0) TR(1,0) BR(1,1) BL(0,1).
	b.DrawQuadRot(0, 0, 10, 20, 0, 0, 1, 1, 1, [4]float32{1, 1, 1, 1}, 0)
	uv := func(v int) [2]float32 { return [2]float32{b.verts[v*8+2], b.verts[v*8+3]} }
	// One clockwise quarter turn: the source's bottom-left lands on the destination's top-left.
	want := [4][2]float32{{0, 1}, {0, 0}, {1, 0}, {1, 1}}
	for i := range want {
		if uv(i) != want[i] {
			t.Fatalf("rot1 corner %d uv = %v, want %v", i, uv(i), want[i])
		}
	}
	b.Reset()
	b.DrawQuadRot(0, 0, 10, 20, 0, 0, 1, 1, 3, [4]float32{1, 1, 1, 1}, 0)
	want = [4][2]float32{{1, 0}, {1, 1}, {0, 1}, {0, 0}}
	for i := range want {
		if uv(i) != want[i] {
			t.Fatalf("rot3 corner %d uv = %v, want %v", i, uv(i), want[i])
		}
	}
	b.Reset()
	b.DrawQuadRot(0, 0, 10, 20, 0, 0, 1, 1, 4, [4]float32{1, 1, 1, 1}, 0)
	if uv(1) != [2]float32{1, 0} || b.QuadCount() != 1 {
		t.Fatal("rot 4 must equal rot 0")
	}
}

func TestTexture2DRegion(t *testing.T) {
	dev := platform.NewNullRenderDevice()
	sc := NewScene(dev)
	defer sc.Close()
	n := len(dev.Textures)
	tex := NewTexture2D(sc, image.NewNRGBA(image.Rect(0, 0, 64, 32)))
	if len(dev.Textures) != n+1 {
		t.Fatal("texture not uploaded")
	}
	tex.DrawRegion(sc.UI2D, 5, 6, 16, 8, 16, 8, 31, 15, 0, [4]float32{1, 1, 1, 1})
	if sc.UI2D.QuadCount() != 1 {
		t.Fatal("no quad queued")
	}
	// Inclusive source rectangle (16,8)-(31,15) of a 64x32 texture = u 0.25..0.5, v 0.25..0.5.
	v := sc.UI2D.verts
	if v[2] != 0.25 || v[3] != 0.25 || v[8+2] != 0.5 || v[16+3] != 0.5 {
		t.Fatalf("uv = %v", v[:24])
	}
	tex.Close()
	if len(dev.Textures) != n {
		t.Fatal("texture not freed")
	}
	tex.DrawRegion(sc.UI2D, 0, 0, 1, 1, 0, 0, 1, 1, 0, [4]float32{1, 1, 1, 1}) // closed texture draws nothing
	if sc.UI2D.QuadCount() != 1 {
		t.Fatal("closed texture drew")
	}
}
