package rendering

import (
	"image"
	"image/draw"

	"joanofarc/internal/platform"
)

// Sprite2D owns a texture drawn through the virtual UI canvas.
type Sprite2D struct {
	device platform.RenderDevice
	tex    platform.TextureID
	w, h   float32
}

func NewSprite2D(scene *Scene, pixels *image.NRGBA) *Sprite2D {
	w, h := pixels.Bounds().Dx(), pixels.Bounds().Dy()
	if pixels.Stride != w*4 {
		packed := image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.Draw(packed, packed.Bounds(), pixels, pixels.Bounds().Min, draw.Src)
		pixels = packed
	}
	device := scene.State.Device()
	tex := device.CreateTexture2D(platform.TextureUpload{
		Width: w, Height: h, Format: platform.TexRGBA8, ClampToEdge: true,
		Mips: []platform.TextureMip{{Width: w, Height: h, Data: pixels.Pix[:w*h*4]}},
	})
	return &Sprite2D{device: device, tex: tex, w: float32(w), h: float32(h)}
}

func (s *Sprite2D) Draw(batch *Batch2D, x, y float32) {
	if s.tex != 0 {
		batch.DrawQuad(x, y, s.w, s.h, 0, 0, 1, 1, [4]float32{1, 1, 1, 1}, s.tex)
	}
}

func (s *Sprite2D) Close() {
	if s.tex != 0 {
		s.device.DeleteTexture(s.tex)
		s.tex = 0
	}
}
