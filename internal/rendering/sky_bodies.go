package rendering

import (
	"math"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
)

// Moon billboard and sun lens flare (h7 section 2, i39 2.8).
//
// The render frame 0x44C800 calls 0x4A7980 every frame and, when the scatter
// sky is set up (0x614630), 0x4A7BA0 after the fog colour 0x614760. Both use
// the light system's direction +0x168 (ActiveLightState.LightDir), normalised,
// and both return at once in control mode 4 (RTS, DAT_00A5B9F8). Neither
// draws a sun billboard: the only billboard is "moon01".
//   - z >= 0 (the light points up: the sun is below the horizon): the moon
//     billboard (0x635260: 100 x 100, mode 0 camera aligned, white, RS 4,
//     combine 0x20002, pass key 1) is created once and moved every frame to
//     camera + dir * 1500.
//   - z < 0 (0x4A7BA0 only): the sun point camera - dir * far / 2 is
//     projected (0x6153C0); when its depth is below 1.0, it does not rain
//     (0x41BF10(1)) and the line of sight passes (0x4D30F0), the lens flare
//     0x6628A0(sx, sy, 1.0) is drawn; the moon billboard is deleted.
// With 0x614630 false a z < 0 frame neither moves nor deletes a moon that was
// created, so it stays where it was.

const (
	// MoonSize is the billboard width and height (0x42C80000).
	MoonSize float32 = 100
	// MoonDistance is the camera distance of the billboard (_DAT_009D3778).
	MoonDistance float32 = 1500
	// FlareFadePixels is the off-screen distance over which the flare fades
	// (0x662640(100, 0.0, 1.0, ...)).
	FlareFadePixels = 100
	// FlareAlpha is the base alpha of every flare element (0x4A5020).
	FlareAlpha = 0x55
	// FlareGrey is the RGB of every flare element (0x4A5020).
	FlareGrey = 170
	// FlareCanvasH is the height in pixels of the flare canvas [PORT]: the
	// original draws in screen pixels of its display mode; the port scales
	// the frame to a canvas 768 pixels high (the UI's 1024 x 768 at 4:3).
	FlareCanvasH = 768
)

// FlareElement is one LFLARE sprite of the sun flare (0x4A5020).
type FlareElement struct {
	Sprite string
	Size   int     // square size in pixels (sprite +0x1B8)
	Pos    float32 // position on the centre-to-sun axis (1 = at the sun)
}

// SunFlareElements are the five elements in draw order (constants
// 0x3F1EB852 = 0.62, 0x3EBD70A4 = 0.37, 0x3DE147AE = 0.11, 0xBE4CCCCD = -0.2).
var SunFlareElements = [5]FlareElement{
	{"sun01a", 220, 1.0},
	{"len03a", 198, 0.62},
	{"len02a", 352, 0.37},
	{"len03a", 462, 0.11},
	{"len01a", 330, -0.2},
}

// FlareQuad is one element drawn by 0x6628A0: the inclusive pixel rectangle
// (X1, Y1)-(X2, Y2) and the alpha byte.
type FlareQuad struct {
	Element        int
	X1, Y1, X2, Y2 int
	Alpha          uint8
}

// FlareStrength is k of the flare object (0x662640 / 0x6628A0): with ox the
// pixels by which sx lies left of 0 or right of w (likewise oy for h) and
// d = max(ox, oy), t = min(d / 100, 1) and k = 1 - t.
func FlareStrength(sx, sy, w, h int) float32 {
	off := func(v, lim int) int {
		switch {
		case v < 0:
			return -v
		case v > lim:
			return v - lim
		}
		return 0
	}
	d := max(off(sx, w), off(sy, h))
	t := float32(1.0-0.0) / float32(FlareFadePixels) * float32(d)
	if t > 1 {
		t = 1
	}
	return 1 - t
}

// FlareQuads is 0x6628A0(sx, sy, fade) on a w x h screen: element i is
// centred at W/2 + trunc((sx - W/2) * p), H/2 + trunc((sy - H/2) * p) (W/2,
// H/2 in integers), is size pixels square and has alpha trunc(0x55 * k *
// fade); an element whose rectangle lies wholly off screen is skipped.
func FlareQuads(sx, sy, w, h int, fade float32, dst []FlareQuad) []FlareQuad {
	k := FlareStrength(sx, sy, w, h)
	cx0, cy0 := w/2, h/2
	for i, e := range SunFlareElements {
		a := uint8(int32(float32(FlareAlpha) * k * fade))
		cx := int(int32(float32(sx-cx0)*e.Pos)) + cx0
		cy := int(int32(float32(sy-cy0)*e.Pos)) + cy0
		x1, y1 := cx-e.Size/2, cy-e.Size/2
		x2, y2 := x1-1+e.Size, y1-1+e.Size
		if x1 < w && y1 < h && x2 > -1 && y2 > -1 {
			dst = append(dst, FlareQuad{Element: i, X1: x1, Y1: y1, X2: x2, Y2: y2, Alpha: a})
		}
	}
	return dst
}

// FlareSprite is the source rectangle (inclusive pixels) of an LFLARE sprite
// in its atlas.
type FlareSprite struct {
	SX1, SY1, SX2, SY2 int
}

// SkyBodies holds the moon billboard and the sun flare of a scene.
type SkyBodies struct {
	// MoonTex is texture "moon01" (0 draws no moon).
	MoonTex platform.TextureID
	// FlareTex is the LFLARE atlas texture ("lflare", FlareW x FlareH) and
	// FlareSprites the source rectangles by sprite name (INTERFAC.SET table
	// LFLARE).
	FlareTex       platform.TextureID
	FlareW, FlareH int
	FlareSprites   map[string]FlareSprite
	// Frozen is control mode 4 (RTS, DAT_00A5B9F8): 0x4A7980 / 0x4A7BA0
	// return at once, so the moon keeps its last state.
	Frozen bool
	// SunClear is the flare gate of 0x4A7BA0 after the depth test: no rain
	// (0x41BF10(1)) and the line of sight 0x4D30F0 from the eye to the sun
	// point passes. Nil draws no flare.
	SunClear func(eye, sun [3]float32) bool

	moonOn  bool
	moonPos [3]float32
	quad    platform.MeshID
	flare   []FlareQuad
	batch   *Batch2D
}

// updateSkyBodies runs 0x4A7980 and 0x4A7BA0 for one frame: it moves or
// removes the moon and fills the frame's flare quads (canvas cw x ch).
func (s *Scene) updateSkyBodies(cam Camera, light ActiveLightState, cw, ch int) {
	b := &s.Sky
	b.flare = b.flare[:0]
	if b.Frozen {
		return
	}
	d := mgl32.Vec3(light.LightDir)
	if d.Len() == 0 {
		return // no light stage loaded
	}
	d = d.Normalize()
	eye := cam.EyePosition()
	if d[2] >= 0 {
		b.moonOn = true
		b.moonPos = [3]float32{d[0]*MoonDistance + eye[0], d[1]*MoonDistance + eye[1], d[2]*MoonDistance + eye[2]}
		return
	}
	if !light.scHave {
		return // 0x614630 false: 0x4A7BA0 does not run
	}
	b.moonOn = false
	half := cam.Far / 2
	sun := [3]float32{eye[0] - half*d[0], eye[1] - half*d[1], eye[2] - half*d[2]}
	sx, sy, depth, ok := projectD3D(cam.ViewProj(), sun, cw, ch)
	if !ok || depth >= 1 || b.SunClear == nil || !b.SunClear([3]float32{eye[0], eye[1], eye[2]}, sun) {
		return
	}
	b.flare = FlareQuads(sx, sy, cw, ch, 1.0, b.flare)
}

// projectD3D is D3DXVec3Project into a w x h viewport at (0, 0) followed by
// the __ftol of 0x6153C0: screen x, y truncated and the depth z in [0, 1]
// for points inside the view volume. ok is false when w is 0.
func projectD3D(vp mgl32.Mat4, p [3]float32, w, h int) (sx, sy int, depth float32, ok bool) {
	c := vp.Mul4x1(mgl32.Vec4{p[0], p[1], p[2], 1})
	if c[3] == 0 {
		return 0, 0, 0, false
	}
	nx, ny, nz := c[0]/c[3], c[1]/c[3], c[2]/c[3]
	x := (1 + nx) * float32(w) / 2
	y := (1 - ny) * float32(h) / 2
	return int(int32(x)), int(int32(y)), (nz + 1) / 2, true
}

// moonPlane is the moon billboard as a plane: camera aligned, RS 4 (no
// light, no Z, SRCALPHA / ONE), combine 0x20002 (colour MOD(TEX, DIFF),
// alpha SEL1(TEX)), white.
func (s *Scene) moonPlane() RenderPlane {
	b := &s.Sky
	if b.quad == 0 {
		b.quad = createBillboardQuad(s.State.Device())
		s.TrackMesh(b.quad)
	}
	m := SunMoonMaterial()
	st, _ := DecodeRS(m.RS)
	return RenderPlane{
		Name: "moon01", Type: PlaneBillboard, Billboard: true, Mesh: b.quad,
		Model:       mgl32.Translate3D(b.moonPos[0], b.moonPos[1], b.moonPos[2]).Mul4(mgl32.Scale3D(MoonSize, MoonSize, 1)),
		Diffuse:     [4]float32{1, 1, 1, 1},
		Tex0:        b.MoonTex,
		Transparent: true, NoDepth: !st.ZEnable, Unlit: !st.Lighting,
		Blend:   [2]uint8{uint8(st.SrcBlend), uint8(st.DstBlend)},
		Combine: m.Combine,
	}
}

// renderMoon draws the moon billboard after the sky meshes (pass key 1).
func (s *Scene) renderMoon(cam Camera, vp mgl32.Mat4, eye mgl32.Vec3, light ActiveLightState) error {
	if !s.Sky.moonOn || s.Sky.MoonTex == 0 {
		return nil
	}
	return s.renderStandardPlane(s.moonPlane(), cam, vp, eye, light, false, [4]float32{0, 0, 0, 1})
}

// renderFlare draws the frame's flare quads: 2D sprites of LensFlareMaterial
// (RS 4: SRCALPHA / ONE, no Z; combine 0x10033: colour and alpha MOD2X(TEX,
// DIFF)), linear filter, layer 9, over the whole window (canvas cw x ch).
func (s *Scene) renderFlare(winW, winH, cw, ch int) (int, error) {
	b := &s.Sky
	if len(b.flare) == 0 || b.FlareTex == 0 || b.FlareW <= 0 || b.FlareH <= 0 {
		return 0, nil
	}
	if b.batch == nil {
		b.batch = NewBatch2D(s.State.Device())
	}
	grey := float32(FlareGrey) / 255
	for _, q := range b.flare {
		sp, ok := b.FlareSprites[SunFlareElements[q.Element].Sprite]
		if !ok {
			continue
		}
		u0, v0 := float32(sp.SX1)/float32(b.FlareW), float32(sp.SY1)/float32(b.FlareH)
		u1, v1 := float32(sp.SX2+1)/float32(b.FlareW), float32(sp.SY2+1)/float32(b.FlareH)
		b.batch.DrawQuad(float32(q.X1), float32(q.Y1), float32(q.X2-q.X1+1), float32(q.Y2-q.Y1+1), u0, v0, u1, v1,
			[4]float32{grey, grey, grey, float32(q.Alpha) / 255}, b.FlareTex)
	}
	m := LensFlareMaterial()
	st, _ := DecodeRS(m.RS)
	col, alp := combineKey(m.Combine)
	return b.batch.flushCanvas(s.State, s.Shaders, ViewportRect{0, 0, winW, winH}, [2]float32{float32(cw), float32(ch)},
		ShaderKey{Kind: ShaderUI2D, ColorOp: col, AlphaOp: alp}, GLBlendFactor(st.SrcBlend), GLBlendFactor(st.DstBlend))
}

// flareCanvas is the flare canvas of a winW x winH frame [PORT]: 768 pixels
// high, as wide as the window's aspect.
func flareCanvas(winW, winH int) (int, int) {
	if winW <= 0 || winH <= 0 {
		return VirtualWidth, VirtualHeight
	}
	return int(math.Round(float64(FlareCanvasH) * float64(winW) / float64(winH))), FlareCanvasH
}

// createBillboardQuad is a unit quad in the XY plane centred on the origin
// (standard vertex layout, white vertex colour).
func createBillboardQuad(dev platform.RenderDevice) platform.MeshID {
	v := []float32{
		-0.5, -0.5, 0, 0, 0, 1, 0, 1, 1, 1, 1, 1,
		0.5, -0.5, 0, 0, 0, 1, 1, 1, 1, 1, 1, 1,
		0.5, 0.5, 0, 0, 0, 1, 1, 0, 1, 1, 1, 1,
		-0.5, 0.5, 0, 0, 0, 1, 0, 0, 1, 1, 1, 1,
	}
	return dev.CreateMesh(floatsToBytes(v), StandardVertexLayout, []uint32{0, 1, 2, 0, 2, 3}, false)
}
