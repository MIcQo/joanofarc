package engine

import (
	"math"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
)

// Static object glows (i50 2(b)). The per-item setup 0x42F210 calls 0x49C710
// for an item whose type has HasLight2d (+0x1B1; only lantern01 ships it):
// a "glow2dlight" billboard of size Light2dRange (both width and height) at
// the item position plus the type offset turned by the item heading in
// 1/256 turn steps, created white (0x4877E0 -> 0x635260, render state 0xB).
// 0x487960 runs every frame: every glow first steps its fade without an
// occlusion test (0x486910(0)), then a round-robin pass runs 0x486910(1) on
// the glows from the cursor +0x56 until one with a billboard returns 1, so one
// occlusion test (0x486DE0) runs per frame. The fade target is 1 within 1000
// of the camera, falling linearly to 0 at 2500; the alpha +0x45 moves toward
// it (visible) or toward 0 (not visible) by 0.007 per game ms (DAT_00A500BA,
// frozen in a pause). The draw 0x486D10 colours the plane white with alpha
// trunc(alpha * 255).
//
// [PORT] The stage props are the port's world items here: the heading is the
// prop yaw HD and the position the prop position. The occlusion test is the
// camera-to-glow segment against the static stage meshes other than the
// glow's own object (0x486DE0 also tests sector polygons and the bodies'
// collision shapes, skipping bodies within 200 of the camera); a glow beyond
// 2500 counts as hidden as in 0x486DE0. The billboard draws additive
// (source alpha, one) without the depth test and without fog: render state
// 0xB as the renderer's RS table names it (rendering.RSAddNoZ). The texture
// is resolved like the thunder bolts (texture\misc first). A new glow starts
// at alpha 0, hidden, stamped with the game clock of its creation.

const (
	glowFull  float32 = 1000            // _DAT_009CF778
	glowZero  float32 = 2500            // _DAT_009CFF30
	glowSpan  float32 = 1500            // _DAT_009D3778
	glowRate  float32 = 0.007           // _DAT_009D3774 (0x3BE56041) per game ms
	glowTurns         = 40.743665431525 // 0x9D8640: 256 / 2pi
)

// glow is one glow object (0x4877E0 record).
type glow struct {
	pos     [3]float32 // +8, stage coordinates
	size    float32    // Light2dRange
	prop    int        // the .stg prop index of the owning object
	visible bool       // +0x44
	alpha   float32    // +0x45
	target  float32    // +0x49
	last    uint32     // +0x4D game clock of the last step
}

// glowSet is the glow manager (0x487960 cursor +0x56, 0-based here).
type glowSet struct {
	list   []glow
	cursor int
	// Occluded counts the occlusion tests that found the glow hidden (tests).
	Tests, Occluded int
	art             struct {
		ready bool
		quad  platform.MeshID
		tex   platform.TextureID
	}
}

// glowAngle is the 256-step angle of 0x576240: byte(__ftol(yaw * 256/2pi)).
func glowAngle(yawRad float32) byte {
	return byte(int32(float64(yawRad) * glowTurns))
}

// glowSinCos reads the quarter sine table 0xA640EC (sin(i * 2pi/256)): s by
// 0x5768D0, c by 0x576AC0 (the table at 64 - i).
func glowSinCos(b byte) (s, c float32) {
	a := float64(b) * 2 * math.Pi / 256
	return float32(math.Sin(a)), float32(math.Cos(a))
}

// glowPos is the 0x49C710 position for an object at p with heading yawRad
// and the type offset (x, y, z).
func glowPos(p [3]float32, yawRad, x, y, z float32) [3]float32 {
	s, c := glowSinCos(glowAngle(yawRad))
	return [3]float32{p[0] + c*x - s*y, p[1] + s*x + c*y, p[2] + z}
}

// initGlows creates the glows of the shown stage's objects (0x42F210 ->
// 0x49C710 per item).
func (ps *playSession) initGlows(e *Engine) {
	if ps.pv == nil || ps.pv.stage == nil || ps.pv.stage.Stage == nil || e == nil || e.FS == nil {
		return
	}
	types, err := loadObjectTypes(e.FS)
	if err != nil {
		return
	}
	gs := &glowSet{}
	for i, p := range ps.pv.stage.Stage.Props {
		ty, ok := types.Lookup(p.Path, p.ObjectFile)
		if !ok || !ty.Light2d.Has {
			continue
		}
		l := ty.Light2d
		yaw := float32(float64(p.HD) * math.Pi / 180)
		gs.list = append(gs.list, glow{
			pos: glowPos([3]float32{p.X, p.Y, p.Z}, yaw, l.X, l.Y, l.Z), size: float32(l.Range),
			prop: i, last: uint32(ps.mm.clock),
		})
	}
	if len(gs.list) > 0 {
		ps.glows = gs
	}
}

// step is 0x486910(occlusion) for g with the camera at eye and the game
// clock now; it returns 1 (true) when the occlusion pass reached a glow with
// a billboard.
func (gs *glowSet) step(g *glow, occlusion bool, eye [3]float32, now uint32, hidden func(*glow) bool) bool {
	d := float32(math.Sqrt(float64(sq(g.pos[0]-eye[0]) + sq(g.pos[1]-eye[1]) + sq(g.pos[2]-eye[2]))))
	switch {
	case d > glowZero:
		g.target = 0
	case d <= glowFull:
		g.target = 1
	default:
		g.target = 1 - (d-glowFull)/glowSpan
	}
	delta := float32(now-g.last) * glowRate
	fall := func() {
		if g.alpha > 0 {
			if g.alpha -= delta; g.alpha < 0 {
				g.alpha = 0
			}
			g.visible = false
		}
	}
	rise := func() {
		if g.target <= g.alpha {
			g.alpha = g.target
			return
		}
		if g.alpha += delta; g.alpha > g.target {
			g.alpha = g.target
		}
	}
	ret := false
	switch {
	case !occlusion:
		if g.visible {
			rise()
		} else if g.alpha > 0 {
			if g.alpha -= delta; g.alpha < 0 {
				g.alpha = 0
			}
		}
	case g.target == 0:
		fall()
	default:
		ret = true // every port glow owns its billboard (+0x51)
		gs.Tests++
		if hidden(g) {
			gs.Occluded++
			fall()
		} else {
			rise()
			g.visible = true
		}
	}
	g.last = now
	return ret
}

// update is 0x487960 for one frame.
func (gs *glowSet) update(eye [3]float32, now uint32, hidden func(*glow) bool) {
	n := len(gs.list)
	if n == 0 {
		return
	}
	for i := n - 1; i >= 0; i-- {
		gs.step(&gs.list[i], false, eye, now, hidden)
	}
	if gs.cursor >= n {
		gs.cursor = n - 1
	}
	start, i := gs.cursor, gs.cursor
	for {
		if gs.step(&gs.list[i], true, eye, now, hidden) {
			break
		}
		if i++; i >= n {
			i = 0
		}
		if i == start {
			break
		}
	}
	if gs.cursor = i + 1; gs.cursor >= n {
		gs.cursor = 0
	}
}

// stepGlows runs the glow manager on the game clock with the current camera.
func (ps *playSession) stepGlows() {
	gs := ps.glows
	if gs == nil || ps.pv == nil {
		return
	}
	eye := rendering.NewCamera(ps.pv.pose, 0, 0).EyePosition()
	gs.update([3]float32{eye[0], eye[1], eye[2]}, uint32(ps.mm.clock), func(g *glow) bool {
		return ps.glowHidden(g, eye)
	})
}

// glowHidden is the port's 0x486DE0 (see the file comment).
func (ps *playSession) glowHidden(g *glow, eye mgl32.Vec3) bool {
	a := [3]float32{eye[0], eye[1], eye[2]}
	d := sub3f(g.pos, a)
	if len3f(d) > glowZero {
		return true
	}
	cw := ps.camWorld
	if cw == nil {
		return false
	}
	if !cw.built {
		cw.build(cw.e)
	}
	for i := range cw.meshes {
		m := &cw.meshes[i]
		if m.prop == g.prop || !segSphere(a, d, m.c, m.r) {
			continue
		}
		for j := range m.tris {
			if t, ok := segTri(a, d, &m.tris[j]); ok && t < 1 {
				return true
			}
		}
	}
	return false
}

// glowPlanes appends the glow billboards (0x486D10: white, alpha
// trunc(alpha * 255), size Light2dRange).
func (wo *worldObjects) glowPlanes(out []rendering.RenderPlane) []rendering.RenderPlane {
	ps := wo.pv.play
	if ps == nil || ps.glows == nil {
		return out
	}
	gs := ps.glows
	for i := range gs.list {
		g := &gs.list[i]
		a := int32(g.alpha * 255)
		if a <= 0 {
			continue
		}
		if !gs.art.ready {
			wo.glowArt(gs)
		}
		if gs.art.tex == 0 || !wo.pv.cull.sphere(g.pos, cullRadius(g.size*0.71)) {
			continue
		}
		out = append(out, rendering.RenderPlane{
			Name: "glow2dlight", Type: rendering.PlaneParticles, Billboard: true,
			Mesh:  gs.art.quad,
			Model: mgl32.Translate3D(g.pos[0], g.pos[1], g.pos[2]).Mul4(mgl32.Scale3D(g.size, g.size, 1)),
			Tex0:  gs.art.tex, Diffuse: [4]float32{1, 1, 1, float32(a) / 255},
			Transparent: true, Unlit: true, NoDepth: true,
			Blend: [2]uint8{rendering.D3DBlendSrcAlpha, rendering.D3DBlendOne},
			Fog:   rendering.FogNone,
		})
	}
	return out
}

// glowArt loads the billboard quad and the glow2dlight texture (once; the
// load-time prewarm calls it).
func (wo *worldObjects) glowArt(gs *glowSet) {
	if gs.art.ready {
		return
	}
	gs.art.ready = true
	gs.art.quad = unitQuad(wo.pv.stage.Scene)
	if r := wo.pv.stage.ResolveTexture; r != nil {
		gs.art.tex = r("glow2dlight", "texture/misc", "TEXTURE")
	}
}
