package engine

import (
	"math"
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
)

// particleFX is the emitter manager of the port (the array 0xA57078 of
// 0x41BAF0 emitter objects, stepped by 0x41AB50 from the world tick): it
// runs the pscript systems of every trigger and draws their quads, one
// dynamic mesh per live sequence (i47).
//
// RNG: the original draws every particle random value from the gameplay
// generator 0xA45FA8 (0x681070, 0x67F380, 0x67DAA0 ...), once per render
// frame and only for visible emitters, so its draw count depends on the frame
// rate and the camera. The port keeps the gameplay stream fixed and runs the
// particles on a private stream derived from the cosmetic seed [H: stream
// choice, see i47 section 1].
type particleFX struct {
	wo      *worldObjects
	defs    map[string]*rendering.PSystemDef
	raw     map[string]*resources.ParticleSystem
	g       *rng.LCG
	nowMs   uint32
	acc     int // world ms not yet stepped
	nextID  int
	systems []*fxSystem
	free    []platform.MeshID // dynamic meshes of ended sequences

	// Draw scratch, reused every frame.
	ins   []rendering.ParticleQuadIn
	verts []rendering.ParticleVertex
	idx16 []uint16
	idx   []uint32
	bytes []byte
	tex   map[string]platform.TextureID

	// defend is the DEFEND record of animscr.res (block effect slot 5).
	defend *resources.AnimScript
}

// fxSystem is one running system and its per-sequence meshes.
type fxSystem struct {
	sys    *rendering.PSystem
	meshes []platform.MeshID
	// attach, when set, moves the emitter every tick (0x41B0D0 attached
	// emitters); ok false detaches it.
	attach func() ([3]float32, bool)
	// tag identifies owner-kept emitters (tower fire) so they are not
	// spawned twice; "" for fire-and-forget effects.
	tag string
}

func newParticleFX(wo *worldObjects, seed uint32) *particleFX {
	fx := &particleFX{wo: wo, defs: map[string]*rendering.PSystemDef{}, tex: map[string]platform.TextureID{},
		g: rng.New(seed ^ 0x50415254)} // [H] private stream of the cosmetic seed
	if wo != nil && wo.e != nil && wo.e.FS != nil {
		if m, err := resources.LoadParticleSystems(wo.e.FS); err == nil {
			fx.raw = m
		}
		if c, err := resources.LoadAnimScripts(wo.e.FS); err == nil {
			if h, ok := c.ByCode("DEFEND"); ok {
				fx.defend = &h
			}
		}
	}
	return fx
}

// fxKey is the lookup key of a script name ("towerfire.txt", "Joan_B").
func fxKey(name string) string {
	n := strings.TrimSpace(name)
	if i := strings.LastIndexByte(n, '.'); i >= 0 && strings.EqualFold(n[i:], ".txt") {
		n = n[:i]
	}
	return strings.ToUpper(n)
}

// def returns the compiled script, nil when it does not exist (0x4C2060
// returns 0 and the original skips the effect silently).
func (fx *particleFX) def(name string) *rendering.PSystemDef {
	k := fxKey(name)
	if d, ok := fx.defs[k]; ok {
		return d
	}
	var d *rendering.PSystemDef
	if ps := fx.raw[k]; ps != nil {
		d = rendering.CompileParticleSystem(ps)
	}
	fx.defs[k] = d
	return d
}

// spawn is 0x41BAF0 / 0x41A740: the emitter is placed at base +
// Rz(yawDeg) * offset, starts delayMs after now and ends durMs after now
// (0 = until removed). It returns nil for an unknown script.
func (fx *particleFX) spawn(name string, base, offset [3]float32, yawDeg float32, delayMs, durMs int, follow uint8) *fxSystem {
	if fx == nil {
		return nil
	}
	d := fx.def(name)
	if d == nil {
		return nil
	}
	pos := rotOffset(base, offset, yawDeg)
	end := uint32(0)
	if durMs != 0 {
		end = fx.nowMs + uint32(durMs)
	}
	fx.nextID++
	fs := &fxSystem{sys: rendering.NewPSystem(d, pos, follow, fx.nowMs+uint32(max(delayMs, 0)), end, fx.nextID)}
	fs.meshes = make([]platform.MeshID, len(d.Seqs))
	fx.systems = append(fx.systems, fs)
	return fs
}

// rotOffset is base + Rz(yawDeg) * off (0x41A740 with 0x576AC0 cos and
// 0x5768D0 sin of the heading).
func rotOffset(base, off [3]float32, yawDeg float32) [3]float32 {
	s, c := math.Sincos(float64(yawDeg) * math.Pi / 180)
	return [3]float32{
		float32(c)*off[0] - float32(s)*off[1] + base[0],
		float32(s)*off[0] + float32(c)*off[1] + base[1],
		off[2] + base[2],
	}
}

// byTag returns the running emitter with tag, nil when none.
func (fx *particleFX) byTag(tag string) *fxSystem {
	if fx == nil {
		return nil
	}
	for _, s := range fx.systems {
		if s.tag == tag {
			return s
		}
	}
	return nil
}

// tagged reports whether an emitter with tag runs.
func (fx *particleFX) tagged(tag string) bool {
	if fx == nil {
		return true
	}
	for _, s := range fx.systems {
		if s.tag == tag {
			return true
		}
	}
	return false
}

// fxStepMs is the particle step: the world time is run in whole 33 ms
// steps (the remainder carries over) so the effects do not depend on the
// frame length [H: the original steps once per rendered frame with the
// frame time, about 2 ms at its 500 fps loop; its byte colour truncation
// (i30c Gap 2) therefore fades faster there than here].
const fxStepMs = 33

// tick runs dtMs of game time in fxStepMs steps.
func (fx *particleFX) tick(dtMs int) {
	if fx == nil {
		return
	}
	fx.acc += dtMs
	for fx.acc >= fxStepMs {
		fx.acc -= fxStepMs
		fx.step(fxStepMs)
	}
}

// step steps every emitter by dtMs and drops the ended ones.
func (fx *particleFX) step(dtMs int) {
	fx.nowMs += uint32(dtMs)
	kept := fx.systems[:0]
	for _, s := range fx.systems {
		if s.attach != nil {
			if p, ok := s.attach(); ok {
				s.sys.Pos = p
			} else {
				s.attach = nil
			}
		}
		if s.sys.Tick(fx.nowMs, dtMs, fx.g) {
			kept = append(kept, s)
			continue
		}
		for _, m := range s.meshes {
			if m != 0 {
				fx.free = append(fx.free, m)
			}
		}
	}
	for i := len(kept); i < len(fx.systems); i++ {
		fx.systems[i] = nil
	}
	fx.systems = kept
}

// texture resolves a particle texture once.
func (fx *particleFX) texture(name string) platform.TextureID {
	if id, ok := fx.tex[name]; ok {
		return id
	}
	var id platform.TextureID
	if ss := fx.wo.pv.stage; ss.ResolveTexture != nil && name != "" {
		id = ss.ResolveTexture(name, "texture/particle", "TEXTURE")
	}
	fx.tex[name] = id
	return id
}

// prewarm uploads the textures of every script so a first effect does not
// upload mid-game.
func (fx *particleFX) prewarm() {
	if fx == nil || fx.wo == nil || fx.wo.pv == nil || fx.wo.pv.stage == nil {
		return
	}
	for _, ps := range fx.raw {
		for i := range ps.Sequences {
			if q := &ps.Sequences[i]; q.IsSmo == 0 {
				fx.texture(strings.TrimSpace(q.Texture))
			}
		}
	}
	// Dynamic mesh pool, so the first effects (stage emitters, a first hit)
	// create no GPU object after the loading screen. [H] pool size.
	if sc := fx.wo.pv.stage.Scene; sc != nil && sc.State != nil {
		dev := sc.State.Device()
		for len(fx.free) < fxMeshPool {
			id := dev.CreateMesh(nil, rendering.StandardVertexLayout, nil, true)
			sc.TrackMesh(id)
			fx.free = append(fx.free, id)
		}
	}
}

// fxMeshPool is the number of dynamic particle meshes made while loading.
const fxMeshPool = 24

func (fx *particleFX) mesh(dev platform.RenderDevice) platform.MeshID {
	if n := len(fx.free); n > 0 {
		id := fx.free[n-1]
		fx.free = fx.free[:n-1]
		return id
	}
	id := dev.CreateMesh(nil, rendering.StandardVertexLayout, nil, true)
	fx.wo.pv.stage.Scene.TrackMesh(id)
	return id
}

// emitterCullRadius is the bounding sphere 0x41A930 gives the emitter plane
// (0x43480000 = 200.0), used while the emitter has no live particle.
const emitterCullRadius = 200

// planes appends one transparent plane per sequence with live quad
// particles. Emitters outside the frame's view frustum are not built and are
// marked invisible (their next updates take the lazy period).
func (fx *particleFX) planes(out []rendering.RenderPlane, cam rendering.Camera, cull *viewCull) []rendering.RenderPlane {
	if fx == nil || len(fx.systems) == 0 {
		return out
	}
	dev := fx.wo.pv.stage.Scene.State.Device()
	view := rendering.ParticleView(cam)
	for _, s := range fx.systems {
		ps := s.sys
		if !ps.Started() {
			continue
		}
		lo, hi, ok := ps.Bounds()
		if !ok {
			ps.Visible = cull.sphere(ps.Pos, emitterCullRadius)
			continue
		}
		if ps.Visible = cull.box(lo, hi); !ps.Visible {
			continue
		}
		for i, q := range ps.Seqs {
			d := q.Def
			if d.IsSmo || q.Live() == 0 {
				continue // [H] model particles (IsSmo) are simulated but not drawn
			}
			fx.ins = q.QuadIns(fx.ins[:0])
			e := rendering.QuadEmitter(d)
			fx.verts, fx.idx16 = rendering.BuildParticleQuads(&e, &view, fx.ins, fx.verts[:0], fx.idx16[:0])
			if len(fx.idx16) == 0 {
				continue
			}
			fx.idx = fx.idx[:0]
			for _, x := range fx.idx16 {
				fx.idx = append(fx.idx, uint32(x))
			}
			fx.bytes = rendering.PackParticleVertices(fx.bytes[:0], fx.verts)
			if s.meshes[i] == 0 {
				s.meshes[i] = fx.mesh(dev)
			}
			dev.UpdateMesh(s.meshes[i], fx.bytes, fx.idx)
			l, h, _ := q.Bounds()
			out = append(out, rendering.RenderPlane{
				Name: "particle", Type: rendering.PlaneParticles, WorldQuads: true,
				Mesh: s.meshes[i], Model: mgl32.Ident4(),
				Diffuse: [4]float32{1, 1, 1, 1}, Tex0: fx.texture(d.Texture),
				Transparent: true, Unlit: true, Blend: [2]uint8{ps.Def.Src, ps.Def.Dst},
				Min: l, Max: h, HasBounds: true,
			})
		}
	}
	return out
}
