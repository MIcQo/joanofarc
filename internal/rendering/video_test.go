package rendering

import (
	"testing"

	"joanofarc/internal/platform"
)

func TestFitRect(t *testing.T) {
	cases := []struct {
		sw, sh, dw, dh float32
		x, y, w, h     float32
	}{
		{640, 480, 1024, 768, 0, 0, 1024, 768},   // 4:3 fills the canvas
		{1280, 720, 1024, 768, 0, 96, 1024, 576}, // 16:9 letterboxed
		{320, 480, 1024, 768, 256, 0, 512, 768},  // portrait pillarboxed
		{800, 450, 1024, 768, 0, 96, 1024, 576},  // INTRO: float32 1.28 product reaches 1024 (i15 Q1)
		{512, 288, 1024, 768, 0, 96, 1024, 576},
		{0, 0, 1024, 768, 0, 0, 0, 0},
	}
	for _, c := range cases {
		x, y, w, h := FitRect(c.sw, c.sh, c.dw, c.dh)
		if x != c.x || y != c.y || w != c.w || h != c.h {
			t.Errorf("FitRect(%v,%v) = %v,%v,%v,%v want %v,%v,%v,%v", c.sw, c.sh, x, y, w, h, c.x, c.y, c.w, c.h)
		}
	}
}

func TestStreamTextureUpdate(t *testing.T) {
	dev := platform.NewNullRenderDevice()
	st := NewStreamTexture(dev, 2, 2)
	if st.ID() == 0 {
		t.Fatal("no texture")
	}
	px := []byte{1, 2, 3, 255, 4, 5, 6, 255, 7, 8, 9, 255, 10, 11, 12, 255}
	st.Update(px)
	st.Update(px[:4]) // too short: ignored
	if dev.TextureUpdates != 1 {
		t.Fatalf("updates = %d, want 1", dev.TextureUpdates)
	}
	got := dev.Textures[st.ID()].Mips[0].Data
	if string(got) != string(px) {
		t.Fatalf("texture data %v", got)
	}
	st.Close()
	if _, ok := dev.Textures[st.ID()]; ok || st.ID() != 0 {
		t.Fatal("texture not freed")
	}
	if NewStreamTexture(dev, 0, 4) != nil {
		t.Fatal("zero-size texture must be nil")
	}
}
