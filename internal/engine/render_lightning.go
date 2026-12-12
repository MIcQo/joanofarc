package engine

import (
	"encoding/binary"
	"math"
	"strconv"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
)

// lightningRT is the thunder-bolt state of a play session (weather object
// 0x68A170 / 0x68C2A0 / 0x68C440, i39 2.5, i40 5.3/5.4). Every random draw
// uses the gameplay stream (the original's 0xA45FA8 = e.RNG.Sim).
type lightningRT struct {
	l rendering.Lightning
	// Visible are the bolts the last draw step returned (start <= now),
	// drawn by lightningPlanes; l.Gamma drives the scene's flash pass.
	Visible []*rendering.LightningBolt
	art     boltArt
}

// newLightningRT seeds the flash restore value with gamma. [H] 1.0 (the
// CONFIG gamma is not applied by the Go renderer either).
func newLightningRT(gp *resources.GameplayConfig, gamma float32) *lightningRT {
	return &lightningRT{l: rendering.Lightning{P: gp.Lightning, Gamma: gamma}}
}

// lightningCamera converts the session camera pose to the bolt placement
// input: Focus = pivot, Fwd = the view direction, Right = fwd x up on the
// ground plane, Dist = pose distance. [H] the sign of the original right
// vector (0x60C180) is taken as the viewer's right.
func lightningCamera(p rendering.Pose) rendering.LightningCamera {
	cam := rendering.Camera{Pose: p}
	f := cam.Forward()
	r := f.Cross([3]float32{0, 0, 1})
	if l := r.Len(); l > 1e-6 {
		r = r.Mul(1 / l)
	}
	return rendering.LightningCamera{
		Focus: [3]float32{p.PivotX, p.PivotY, p.PivotZ},
		Fwd:   [3]float32{f[0], f[1], f[2]},
		Right: [3]float32{r[0], r[1], r[2]},
		Dist:  p.Distance,
	}
}

// stepLightning runs the weather roll, the bolt tick and the scene-pass
// flash start in the original's frame order, once per simulation tick. [H]
// the original runs them once per rendered frame; Go folds them into the
// 30 Hz tick so the Sim stream stays frame-rate independent (the 0.001 roll
// is per call, so the strike rate per second follows the tick rate). [H] the kind 4 shelter area gate of
// 0x68A170 is not applied (no area kinds in the Go stage data yet).
func (ps *playSession) stepLightning() {
	lt := ps.lightning
	if lt == nil || ps.mp == nil || ps.pv == nil || ps.cb == nil || ps.cb.rng == nil {
		return
	}
	now := uint32(ps.mm.clock)
	// World update 0x4E5FC0 calls the weather roll (0x4E624D) before the bolt
	// tick (0x4E6257); the scene pass 0x5EBAC0 draws afterwards. Visible
	// points into the bolt slice and stays valid until the next step.
	if ps.raining() && !ps.heroDead() {
		lt.l.Trigger(now, lightningCamera(ps.pv.pose), ps.cb.rng)
	}
	for _, n := range lt.l.Tick(now, ps.cb.rng) {
		ps.audio.playCode(rendering.ThunderSound(n)) // 0x492C40("Thunder<n>"): Thunder1..3 are SOUND codes
	}
	lt.Visible = lt.l.Draw(now, lt.Visible[:0])
}

// boltArt is the bolt billboard data, loaded on the first bolt: the unit
// quad and the four thunder0N textures (texture\misc) with their sizes.
type boltArt struct {
	ready bool
	quad  platform.MeshID
	tex   [4]platform.TextureID
	size  [4][2]int
}

// lightningPlanes appends the visible thunder bolts (0x68C440: billboard
// thunder0N at the bolt position, texture size * s * 0.5, RS 0x11 =
// SRCALPHA/ONE without Z and with alpha test, LightningFlashMaterial) and
// hands the flash gamma to the scene.
func (wo *worldObjects) lightningPlanes(out []rendering.RenderPlane) []rendering.RenderPlane {
	ps := wo.pv.play
	sc := wo.pv.stage.Scene
	sc.GammaFlash = 0
	if ps == nil || ps.lightning == nil {
		return out
	}
	lt := ps.lightning
	if lt.l.Gamma > 1 {
		sc.GammaFlash = lt.l.Gamma
	}
	if len(lt.Visible) == 0 {
		return out
	}
	art := &lt.art
	if !art.ready {
		art.ready = true
		art.quad = unitQuad(sc)
		for i := range art.tex {
			name := "thunder0" + strconv.Itoa(i+1)
			if r := wo.pv.stage.ResolveTexture; r != nil {
				art.tex[i] = r(name, "texture/misc", "TEXTURE")
			}
			if wo.e != nil && wo.e.FS != nil {
				if b, err := wo.e.FS.ReadFile("texture/misc/" + name + ".dds"); err == nil && len(b) >= 20 {
					art.size[i] = [2]int{int(binary.LittleEndian.Uint32(b[16:])), int(binary.LittleEndian.Uint32(b[12:]))}
				}
			}
		}
	}
	for _, b := range lt.Visible {
		i := int(b.Tex) - 1
		if i < 0 || i >= len(art.tex) {
			continue
		}
		w, h := b.Size(art.size[i][0], art.size[i][1])
		if w <= 0 || h <= 0 {
			continue
		}
		out = append(out, rendering.RenderPlane{
			Name: "thunder", Type: rendering.PlaneParticles, Billboard: true,
			Mesh:  art.quad,
			Model: mgl32.Translate3D(b.Pos[0], b.Pos[1], b.Pos[2]).Mul4(mgl32.Scale3D(w, h, 1)),
			Tex0:  art.tex[i], Diffuse: [4]float32{1, 1, 1, 1},
			Transparent: true, Unlit: true, NoDepth: true, AlphaTest: true,
			Blend: [2]uint8{rendering.D3DBlendSrcAlpha, rendering.D3DBlendOne},
			Fog:   rendering.FogNone,
		})
	}
	return out
}

// unitQuad is a 1 x 1 quad in the XY plane centred on the origin (v = 0 at
// the top), white vertex colour, for billboards.
func unitQuad(sc *rendering.Scene) platform.MeshID {
	v := []float32{
		-0.5, -0.5, 0, 0, 0, 1, 0, 1, 1, 1, 1, 1,
		0.5, -0.5, 0, 0, 0, 1, 1, 1, 1, 1, 1, 1,
		0.5, 0.5, 0, 0, 0, 1, 1, 0, 1, 1, 1, 1,
		-0.5, 0.5, 0, 0, 0, 1, 0, 0, 1, 1, 1, 1,
	}
	b := make([]byte, 4*len(v))
	for i, f := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(f))
	}
	id := sc.State.Device().CreateMesh(b, rendering.StandardVertexLayout, []uint32{0, 1, 2, 0, 2, 3}, false)
	sc.TrackMesh(id)
	return id
}
