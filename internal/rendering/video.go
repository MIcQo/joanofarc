package rendering

import (
	"joanofarc/internal/platform"
)

// StreamTexture is a dynamic RGBA8 texture whose pixels are replaced every
// frame (movie frames, 0x6332B0's source). Draw it with Batch2D.DrawQuad using
// ID().
type StreamTexture struct {
	dev  platform.RenderDevice
	tex  platform.TextureID
	w, h int
}

// NewStreamTexture allocates a w x h texture (initially black, opaque).
func NewStreamTexture(dev platform.RenderDevice, w, h int) *StreamTexture {
	if w <= 0 || h <= 0 {
		return nil
	}
	black := make([]byte, w*h*4)
	for i := 3; i < len(black); i += 4 {
		black[i] = 255
	}
	tex := dev.CreateTexture2D(platform.TextureUpload{
		Width: w, Height: h, Format: platform.TexRGBA8, ClampToEdge: true,
		Mips: []platform.TextureMip{{Width: w, Height: h, Data: black}},
	})
	return &StreamTexture{dev: dev, tex: tex, w: w, h: h}
}

// ID is the GPU texture handle (0 after Close).
func (s *StreamTexture) ID() platform.TextureID { return s.tex }

// Size is the texture size in pixels.
func (s *StreamTexture) Size() (w, h int) { return s.w, s.h }

// Update uploads one full frame of RGBA8 pixels (stride w*4, len >= w*h*4).
func (s *StreamTexture) Update(rgba []byte) {
	if s.tex == 0 || len(rgba) < s.w*s.h*4 {
		return
	}
	s.dev.UpdateTexture2D(s.tex, s.w, s.h, rgba)
}

// Close frees the texture.
func (s *StreamTexture) Close() {
	if s == nil || s.tex == 0 {
		return
	}
	s.dev.DeleteTexture(s.tex)
	s.tex = 0
}

// FitRect is the aspect-preserving, centered placement of a srcW x srcH image
// inside a dstW x dstH area (black margins around it). [C: dis 0x6D5B6B-0x6D5C34] The original blits
// at ((W-w)/2, (H-h)/2) via 0x6332B0; whether w,h are the native size or an
// aspect-fit scale is ui-flow-audit Ghidra question 1, so the movie is scaled
// to fit the 1024x768 canvas until that is answered.
func FitRect(srcW, srcH, dstW, dstH float32) (x, y, w, h float32) {
	if srcW <= 0 || srcH <= 0 || dstW <= 0 || dstH <= 0 {
		return 0, 0, 0, 0
	}
	s := dstW / srcW
	if t := dstH / srcH; t < s {
		s = t
	}
	// 0x6D5B6B (i15 Q1): float32 factor, __ftol (truncation) of the float32
	// product, signed integer halving that rounds toward zero.
	iw, ih := int(float32(srcW*s)), int(float32(srcH*s))
	return float32((int(dstW) - iw) / 2), float32((int(dstH) - ih) / 2), float32(iw), float32(ih)
}
