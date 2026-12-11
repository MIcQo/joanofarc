package rendering

import (
	"image"
	"image/draw"

	"joanofarc/internal/platform"
)

// Texture2D owns a full texture (typically a UI atlas) and draws sub-regions
// of it into the virtual UI canvas.
type Texture2D struct {
	device platform.RenderDevice
	tex    platform.TextureID
	W, H   int
}

// NewTexture2D uploads pixels as a clamped RGBA8 texture.
func NewTexture2D(scene *Scene, pixels *image.NRGBA) *Texture2D {
	w, h := pixels.Bounds().Dx(), pixels.Bounds().Dy()
	if pixels.Stride != w*4 {
		packed := image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.Draw(packed, packed.Bounds(), pixels, pixels.Bounds().Min, draw.Src)
		pixels = packed
	}
	device := scene.State.Device()
	tex := device.CreateTexture2D(platform.TextureUpload{
		Width: w, Height: h, Format: platform.TexRGBA8, ClampToEdge: true, Nearest: true, // h7 5.7: UI images use POINT filtering
		Mips: []platform.TextureMip{{Width: w, Height: h, Data: pixels.Pix[:w*h*4]}},
	})
	return &Texture2D{device: device, tex: tex, W: w, H: h}
}

// DrawRegion draws the inclusive pixel rectangle (sx1,sy1)-(sx2,sy2) of the
// texture into the destination rectangle. rot90 rotates the source region by
// that many quarter turns clockwise onto the destination (0 = upright).
func (t *Texture2D) DrawRegion(batch *Batch2D, dx, dy, dw, dh float32, sx1, sy1, sx2, sy2, rot90 int, color [4]float32) {
	if t == nil || t.tex == 0 {
		return
	}
	u0, v0 := float32(sx1)/float32(t.W), float32(sy1)/float32(t.H)
	u1, v1 := float32(sx2+1)/float32(t.W), float32(sy2+1)/float32(t.H)
	batch.DrawQuadRot(dx, dy, dw, dh, u0, v0, u1, v1, rot90, color, t.tex)
}

// DrawRegionFlipX is DrawRegion mirrored horizontally (swapped u range).
func (t *Texture2D) DrawRegionFlipX(batch *Batch2D, dx, dy, dw, dh float32, sx1, sy1, sx2, sy2 int, color [4]float32) {
	if t == nil || t.tex == 0 {
		return
	}
	u0, v0 := float32(sx2+1)/float32(t.W), float32(sy1)/float32(t.H)
	u1, v1 := float32(sx1)/float32(t.W), float32(sy2+1)/float32(t.H)
	batch.DrawQuadRot(dx, dy, dw, dh, u0, v0, u1, v1, 0, color, t.tex)
}

// Close releases the GPU texture.
func (t *Texture2D) Close() {
	if t != nil && t.tex != 0 {
		t.device.DeleteTexture(t.tex)
		t.tex = 0
	}
}

// NewHeadlessScene creates a Scene on an in-memory null device, for headless
// capture and for tests of layers above rendering (which may not import
// platform). The device is returned so callers can inspect uploaded textures.
func NewHeadlessScene() (*Scene, *platform.NullRenderDevice) {
	dev := platform.NewNullRenderDevice()
	return NewScene(dev), dev
}
