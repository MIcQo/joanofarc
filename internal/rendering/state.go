// Package rendering implements the OpenGL 3.3 rendering pipeline, shader
// permutations, lighting/scattering stages, terrain & grass, anti-portal
// sector culling, z-pass stencil shadows, water reflections, and 2D virtual
// canvas batching (docs/06-rendering-pipeline.md, S02).
//
// This package is 100% pure Go with zero CGO dependencies: all GPU calls flow
// through platform.RenderDevice (docs/07-go-architecture.md §3).
package rendering

import (
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// StateCache wraps a platform.RenderDevice and suppresses redundant pipeline
// state transitions within a frame (mirroring the original D3D8 state cache
// at 0x5F7CA0/0x5F8110/0x5F8250, doc 06 §2).
type StateCache struct {
	dev platform.RenderDevice

	validProg  bool
	prog       platform.ProgramID
	validFBO   bool
	fbo        platform.FramebufferID
	validTex   [8]bool
	tex        [8]platform.TextureID
	validVP    bool
	vp         [4]int
	validDepth bool
	depthTest  bool
	depthWrite bool
	depthFunc  platform.CompareFunc
	validBlend bool
	blendOn    bool
	blendSrc   platform.BlendFactor
	blendDst   platform.BlendFactor
	validCull  bool
	cull       platform.CullMode
	validMask  bool
	colorMask  [4]bool
	validStenc bool
	stencil    platform.StencilState
	validPoly  bool
	poly       [3]float32

	RedundantSkipped int
}

// NewStateCache constructs a StateCache over dev.
func NewStateCache(dev platform.RenderDevice) *StateCache {
	return &StateCache{dev: dev}
}

// Device returns the underlying RenderDevice.
func (s *StateCache) Device() platform.RenderDevice {
	return s.dev
}

// Reset invalidates all cached pipeline state (called at frame start or after
// external state changes).
func (s *StateCache) Reset() {
	s.validProg = false
	s.validFBO = false
	s.validTex = [8]bool{}
	s.validVP = false
	s.validDepth = false
	s.validBlend = false
	s.validCull = false
	s.validMask = false
	s.validStenc = false
	s.validPoly = false
}

func (s *StateCache) UseProgram(id platform.ProgramID) {
	if s.validProg && s.prog == id {
		s.RedundantSkipped++
		return
	}
	s.validProg = true
	s.prog = id
	s.dev.UseProgram(id)
}

func (s *StateCache) BindFramebuffer(id platform.FramebufferID) {
	if s.validFBO && s.fbo == id {
		s.RedundantSkipped++
		return
	}
	s.validFBO = true
	s.fbo = id
	s.dev.BindFramebuffer(id)
}

func (s *StateCache) BindTexture(unit int, id platform.TextureID) {
	if unit >= 0 && unit < len(s.tex) {
		if s.validTex[unit] && s.tex[unit] == id {
			s.RedundantSkipped++
			return
		}
		s.validTex[unit] = true
		s.tex[unit] = id
	}
	s.dev.BindTexture(unit, id)
}

func (s *StateCache) SetViewport(x, y, w, h int) {
	vp := [4]int{x, y, w, h}
	if s.validVP && s.vp == vp {
		s.RedundantSkipped++
		return
	}
	s.validVP = true
	s.vp = vp
	s.dev.SetViewport(x, y, w, h)
}

func (s *StateCache) SetDepthState(test, write bool, fn platform.CompareFunc) {
	if s.validDepth && s.depthTest == test && s.depthWrite == write && s.depthFunc == fn {
		s.RedundantSkipped++
		return
	}
	s.validDepth = true
	s.depthTest = test
	s.depthWrite = write
	s.depthFunc = fn
	s.dev.SetDepthState(test, write, fn)
}

func (s *StateCache) SetBlendState(enabled bool, src, dst platform.BlendFactor) {
	if s.validBlend && s.blendOn == enabled && (!enabled || (s.blendSrc == src && s.blendDst == dst)) {
		s.RedundantSkipped++
		return
	}
	s.validBlend = true
	s.blendOn = enabled
	s.blendSrc = src
	s.blendDst = dst
	s.dev.SetBlendState(enabled, src, dst)
}

func (s *StateCache) SetCullState(mode platform.CullMode) {
	if s.validCull && s.cull == mode {
		s.RedundantSkipped++
		return
	}
	s.validCull = true
	s.cull = mode
	s.dev.SetCullState(mode)
}

func (s *StateCache) SetColorMask(r, g, b, a bool) {
	m := [4]bool{r, g, b, a}
	if s.validMask && s.colorMask == m {
		s.RedundantSkipped++
		return
	}
	s.validMask = true
	s.colorMask = m
	s.dev.SetColorMask(r, g, b, a)
}

func (s *StateCache) SetStencilState(st platform.StencilState) {
	if s.validStenc && s.stencil == st {
		s.RedundantSkipped++
		return
	}
	s.validStenc = true
	s.stencil = st
	s.dev.SetStencilState(st)
}

// UploadTexture converts a decoded resources.Texture into a GPU TextureID,
// preserving DXT1/3/5 mip chains with an automatic RGBA8 level-0 fallback when
// S3TC is unavailable on the host driver.
func UploadTexture(dev platform.RenderDevice, tex *resources.Texture, clamp, nearest bool) platform.TextureID {
	if tex == nil || tex.Width <= 0 || tex.Height <= 0 || len(tex.Mips) == 0 {
		return CreateSolidTexture(dev, 255, 255, 255, 255)
	}
	up := platform.TextureUpload{
		Width:       tex.Width,
		Height:      tex.Height,
		ClampToEdge: clamp,
		Nearest:     nearest,
	}
	switch tex.Format {
	case resources.FormatDXT1:
		up.Format = platform.TexDXT1
	case resources.FormatDXT3:
		up.Format = platform.TexDXT3
	case resources.FormatDXT5:
		up.Format = platform.TexDXT5
	default:
		up.Format = platform.TexRGBA8
	}
	up.Mips = make([]platform.TextureMip, len(tex.Mips))
	for i, m := range tex.Mips {
		up.Mips[i] = platform.TextureMip{
			Width:  m.Width,
			Height: m.Height,
			Data:   m.Data,
		}
	}
	if up.Format != platform.TexRGBA8 {
		if cap, ok := dev.(interface{ SupportsS3TC() bool }); !ok || !cap.SupportsS3TC() {
			if rgba, err := tex.RGBA(); err == nil {
				up.FallbackRGBA = rgba.Pix
			}
		}
	}
	return dev.CreateTexture2D(up)
}

// CreateSolidTexture uploads a 1x1 RGBA8 texture with the given colour.
func CreateSolidTexture(dev platform.RenderDevice, r, g, b, a uint8) platform.TextureID {
	return dev.CreateTexture2D(platform.TextureUpload{
		Width:       1,
		Height:      1,
		Format:      platform.TexRGBA8,
		ClampToEdge: true,
		Nearest:     true,
		Mips: []platform.TextureMip{{
			Width:  1,
			Height: 1,
			Data:   []byte{r, g, b, a},
		}},
	})
}
