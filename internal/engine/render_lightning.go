package engine

import (
	"encoding/binary"
	"math"
	"strconv"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// lightningRT is the thunder-bolt state of a play session (weather object
// 0x68A170 / 0x68C2A0 / 0x68C440, i39 2.5, i40 5.3/5.4). Every random draw
// uses the gameplay stream (the original's 0xA45FA8 = e.RNG.Sim).
type lightningRT struct {
	l rendering.Lightning
	// Visible are the bolts the last draw step returned (start <= now),
	// drawn by lightningPlanes.
	Visible []*rendering.LightningBolt
	art     boltArt
	// ramp is the device gamma ramp state: the scene maps every frame
	// through it, as the device keeps the last SetGammaRamp table.
	ramp rendering.GammaRamp
	// cfg returns the CONFIG video values (+0xA8 brightness, +0xAC
	// contrast, +0xB0 gamma), nil for a fixed ramp; cfgGamma is the last
	// CONFIG gamma seen.
	cfg      func() (bright, contrast, gamma float32)
	cfgGamma float32
	// flashGamma lets the flash gamma LG_G reach the scene ramp (config
	// video.lightning_flash_gamma, off by default [PORT]).
	flashGamma bool
}

// newLightningRT seeds the screen ramp with the CONFIG video values
// (bright, contrast, gamma: CONFIG +0xA8/+0xAC/+0xB0). The original applies
// them at start-up: 0x420EA0 loads CONFIG.DAT (0x45AAF0), then the resource
// load 0x479720 -> 0x46F3A0 builds the option menu (0x73BA80), whose video
// page constructor 0x748B10 calls 0x602A50 / 0x602AD0 / 0x602B50 and the
// table build 0x602CD0 (SetGammaRamp, flags 1). The device is always
// exclusive full screen (present params Windowed 0, 0x5F6C00), where D3D8
// applies the ramp to the presented frame, so the original's on-screen image
// carries it. The flash saves this gamma (DAT_00A52717) and restores it.
func newLightningRT(gp *resources.GameplayConfig, bright, contrast, gamma float32) *lightningRT {
	ramp := rendering.ConfigGammaRamp(bright, contrast, gamma)
	return &lightningRT{l: rendering.Lightning{P: gp.Lightning, Gamma: ramp.Gamma}, ramp: ramp, cfgGamma: gamma}
}

// sceneRamp is the gamma ramp the scene applies: 0x602B50 (clamp) +
// 0x602CD0 (table) of the current gamma with the renderer's brightness,
// contrast and channel offsets. The video options apply live (0x74A700
// calls the same setters and rebuilds the table), so a changed CONFIG
// value is picked up here; a changed CONFIG gamma replaces the current one
// like the setter does (a flash still restores its own saved value).
func (lt *lightningRT) sceneRamp() *rendering.GammaRamp {
	lt.l.GammaChanged = false
	if lt.cfg != nil {
		b, c, g := lt.cfg()
		lt.ramp.Bright, lt.ramp.Contrast = rendering.ClampBrightness(b), rendering.ClampContrast(c)
		if g != lt.cfgGamma {
			lt.cfgGamma, lt.l.Gamma = g, g
		}
	}
	g := lt.l.Gamma
	if !lt.flashGamma {
		g = lt.cfgGamma // [PORT] the flash gamma swap is off: only the CONFIG gamma applies
	}
	lt.ramp.Gamma = rendering.ClampGamma(g)
	return &lt.ramp
}

// worldFrozen reports that the world tick is not running (pause speed 0, the
// close confirmation, a paused script driver, a stopped script).
func (ps *playSession) worldFrozen(e *Engine) bool {
	if e != nil && (e.Paused() || e.CloseConfirm) {
		return true
	}
	if ps.mp == nil {
		return false
	}
	if sc := ps.mp.script; sc != nil {
		if sc.failure != nil || (sc.driver.Paused != nil && sc.driver.Paused()) {
			return true
		}
	}
	return false
}

// shutdownLightning is 0x68C6C0: the gamma of every flashing bolt is restored
// and those bolts are deleted; the others stay (and stay drawn).
func (ps *playSession) shutdownLightning() {
	lt := ps.lightning
	if lt == nil {
		return
	}
	lt.l.Shutdown()
	vis := lt.Visible[:0]
	now := uint32(ps.mm.clock)
	for i := range lt.l.Bolts {
		if lt.l.Bolts[i].Start <= now {
			vis = append(vis, &lt.l.Bolts[i])
		}
	}
	lt.Visible = vis
}

// lightningCamera converts the session camera pose to the bolt placement
// input: Focus = pivot, Fwd = the view direction, Right = fwd x up on the
// ground plane, Dist = pose distance. [H] (i57 r47) the sign of the original right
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

// stepLightning is the weather block of the world update 0x4E5FC0, in its
// order: 0x68A170(kind 1) steps the rain emitter, rolls for a strike and
// steps the ripple emitter; 0x68C2A0 ticks the bolts; 0x68A170(kind 2) steps
// the snow emitter. It runs once per world update (one rendered frame in
// the original loop, one tick in the fixed mode) with that update's dtMs
// [C 0x4E5FC0 at 0x4E624D / 0x4E6257]. Every random draw uses the gameplay
// stream. The frame time of 0x68A170 is the real dt realMs (DAT_00A500B6,
// 0x4E5FC0 l.67-80); the bolt tick runs on the game clock. A hero inside an
// UMBRELLA place (kind 4, 167 in the shipped .pla files) makes no strike
// roll, as the rain step is skipped (stepWeatherFX) [C i57 D48].
func (ps *playSession) stepLightning(realMs int) {
	if ps.mp == nil || ps.pv == nil || ps.cb == nil || ps.cb.rng == nil {
		return
	}
	lt := ps.lightning
	now := uint32(ps.mm.clock)
	rain := ps.raining()
	snow := ps.mp.env != nil && ps.mp.env.Weather.Kind == world.Snow
	ps.stepWeatherFX(1, rain, realMs, func() {
		if lt != nil {
			lt.l.Trigger(now, lightningCamera(ps.pv.pose), ps.cb.rng)
		}
	})
	if lt != nil {
		for _, n := range lt.l.Tick(now, ps.cb.rng) {
			ps.audio.playCode(rendering.ThunderSound(n)) // 0x492C40("Thunder<n>"): Thunder1..3 are SOUND codes
		}
	}
	ps.stepWeatherFX(2, snow, realMs, nil)
	if lt != nil {
		// The scene pass 0x5EBAC0 draws afterwards. Visible points into the
		// bolt slice and stays valid until the next step.
		lt.Visible = lt.l.Draw(now, lt.Visible[:0])
	}
}

// boltArt is the bolt billboard data, loaded on the first bolt: the unit
// quad and the four thunder0N textures (texture\misc) with their sizes.
type boltArt struct {
	ready bool
	quad  platform.MeshID
	tex   [4]platform.TextureID
	size  [4][2]int
}

// boltArt returns the bolt billboard data, loading it on first use; the
// load-time prewarm (worldObjects.prewarm) calls it so no bolt texture or
// quad is created mid-game.
func (wo *worldObjects) boltArt(lt *lightningRT) *boltArt {
	art := &lt.art
	if art.ready {
		return art
	}
	art.ready = true
	sc := wo.pv.stage.Scene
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
	return art
}

// lightningPlanes appends the visible thunder bolts (0x68C440: billboard
// thunder0N at the bolt position, texture size * s * 0.5, RS 0x11 =
// SRCALPHA/ONE without Z and with alpha test, LightningFlashMaterial) and
// hands the gamma ramp to the scene.
func (wo *worldObjects) lightningPlanes(out []rendering.RenderPlane) []rendering.RenderPlane {
	ps := wo.pv.play
	sc := wo.pv.stage.Scene
	sc.Ramp = nil
	if ps == nil || ps.lightning == nil {
		return out
	}
	lt := ps.lightning
	if ps.worldFrozen(wo.e) {
		// 0x4D48F0 calls 0x68C6C0 while the world is not running (DAT_00A500D2
		// == 0): the flash gamma is restored and the flashing bolts deleted.
		// [PORT] the same for the movie / quit-confirm / failed-script freezes
		// of the world tick.
		ps.shutdownLightning()
	}
	sc.Ramp = lt.sceneRamp()
	if len(lt.Visible) == 0 {
		return out
	}
	art := wo.boltArt(lt)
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
