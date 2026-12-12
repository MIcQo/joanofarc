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
// 0x41BAF0 emitter objects, stepped by 0x41BC60 -> 0x41AB50 from the world
// update) plus the weather emitters of 0x68A170: it runs the pscript systems
// of every trigger and draws their quads, one dynamic mesh per live sequence
// (i47).
//
// RNG: every particle random value comes from the gameplay generator
// 0xA45FA8 (Go e.RNG.Sim), as in the original (0x681070, 0x67F380,
// 0x67DAA0 ...). The draws happen where the original makes them: once per
// world update (one rendered frame in the original loop, one 30 Hz tick in
// the fixed mode), the weather emitters inside the weather step and the
// manager walk after it, after units and grass; an emitter out of view only
// skips steps through the original's lazy rule (PSystem.Tick), decided from
// the camera of the previous update, never from the renderer's cull (i47
// section 9).
type particleFX struct {
	wo      *worldObjects
	defs    map[string]*rendering.PSystemDef
	raw     map[string]*resources.ParticleSystem
	g       *rng.LCG
	nowMs   uint32
	systems []*fxSystem
	free    []platform.MeshID // dynamic meshes of ended sequences

	// view is the 6-plane frustum of the camera of the previous update (the
	// original tests 0x5AB470 against DAT_00A48CCC before 0x5634E0 moves
	// it); hasView false: everything counts as in view.
	view    rendering.Frustum
	hasView bool
	occ     rendering.Occluders // the stage anti-portals for that camera (0x615ED0)

	// weather are the rain, ripple and snow objects of the weather object
	// (0x68B380, 0x68B900, 0x68B600), stepped by the weather update, not by
	// the manager (nil until first needed).
	weather [3]*fxSystem

	// Draw scratch, reused every frame.
	ins   []rendering.ParticleQuadIn
	verts []rendering.ParticleVertex
	idx16 []uint16
	idx   []uint32
	bytes []byte
	tex   map[string]platform.TextureID

	// defend is the DEFEND record of animscr.res (block effect slot 5).
	defend *resources.AnimScript
	// dustAt is the terrain emitter clock per unit record (unit +0x3A4).
	dustAt map[int]uint32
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

// newParticleFX makes the manager; g is the gameplay generator (e.RNG.Sim).
func newParticleFX(wo *worldObjects, g *rng.LCG) *particleFX {
	fx := &particleFX{wo: wo, defs: map[string]*rendering.PSystemDef{}, tex: map[string]platform.TextureID{}, g: g}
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
	fs := &fxSystem{}
	fx.systems = append(fx.systems, fs)
	// The ID is the manager count after the insert (0x5857A0 then 0x417520),
	// so IDs repeat once emitters are removed.
	fs.sys = rendering.NewPSystem(d, pos, follow, fx.nowMs+uint32(max(delayMs, 0)), end, len(fx.systems))
	fs.meshes = make([]platform.MeshID, len(d.Seqs))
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

// tick is the manager walk 0x41BC60 for one world update of dtMs: the
// emitters from the last to the first (for c = count; c > 0; c--), each
// stepped once by 0x41AB50 and removed (0x41BBF0, the later ones shift down)
// when it has ended. [H] the gates 0x4AEDE0 and emitter +0x1A == 2 are not
// modelled (no port state maps to them).
func (fx *particleFX) tick(dtMs int) {
	if fx == nil {
		return
	}
	fx.nowMs += uint32(dtMs)
	for c := len(fx.systems) - 1; c >= 0; c-- {
		s := fx.systems[c]
		if s.attach != nil {
			if p, ok := s.attach(); ok {
				s.sys.Pos = p
			} else {
				s.attach = nil
			}
		}
		if s.sys.Tick(fx.nowMs, dtMs, fx.inView(s.sys.Pos), fx.g) {
			continue
		}
		for _, m := range s.meshes {
			if m != 0 {
				fx.free = append(fx.free, m)
			}
		}
		copy(fx.systems[c:], fx.systems[c+1:])
		fx.systems[len(fx.systems)-1] = nil
		fx.systems = fx.systems[:len(fx.systems)-1]
	}
}

// emitterCullRadius is the bounding sphere 0x41A930 gives the emitter plane
// (0x43480000 = 200.0), centred on the emitter position.
const emitterCullRadius = 200

// inView is 0x5AB470 for the emitter plane sphere: inside the six-plane
// frustum (0x6159F0) and not occluded by a stage anti-portal (0x615ED0)
// [C: i52 1].
func (fx *particleFX) inView(pos [3]float32) bool {
	if !fx.hasView {
		return true
	}
	return fx.view.IntersectsSphere(pos, emitterCullRadius) && !fx.occ.SphereOccluded(pos, emitterCullRadius)
}

// setView stores cam as the camera of the next update's visibility test,
// with the stage's anti-portal volumes for its eye.
func (fx *particleFX) setView(cam rendering.Camera) {
	if fx == nil {
		return
	}
	fx.view, fx.hasView = rendering.ExtractFrustum(cam.ViewProj()), true
	fx.occ = fx.occ[:0]
	if fx.wo != nil && fx.wo.pv != nil && fx.wo.pv.stage != nil {
		fx.occ = fx.wo.pv.stage.Scene.AppendOccluders(fx.occ, cam)
	}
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

// planes appends one transparent plane per sequence with live quad
// particles of every emitter whose last step built quads (a lazy step builds
// none). Emitters outside the frame's view frustum are not built; the
// renderer's cull never feeds back into the simulation.
func (fx *particleFX) planes(out []rendering.RenderPlane, cam rendering.Camera, cull *viewCull) []rendering.RenderPlane {
	if fx == nil {
		return out
	}
	dev := fx.wo.pv.stage.Scene.State.Device()
	view := rendering.ParticleView(cam)
	for _, s := range fx.systems {
		out = fx.systemPlanes(out, s, dev, &view, cull)
	}
	for _, s := range fx.weather {
		if s != nil {
			out = fx.systemPlanes(out, s, dev, &view, cull)
		}
	}
	return out
}

// systemPlanes appends the planes of one system.
func (fx *particleFX) systemPlanes(out []rendering.RenderPlane, s *fxSystem, dev platform.RenderDevice, view *rendering.ParticleQuadView, cull *viewCull) []rendering.RenderPlane {
	ps := s.sys
	// A sequence without live particles hands its mesh back to the pool
	// (long emitters such as the 40 s running dust would otherwise hold
	// one mesh each and drain it).
	for i, q := range ps.Seqs {
		if q.Live() == 0 && s.meshes[i] != 0 {
			fx.free = append(fx.free, s.meshes[i])
			s.meshes[i] = 0
		}
	}
	if !ps.Started() || ps.Hidden || !ps.HasQuads() {
		return out
	}
	lo, hi, ok := ps.Bounds()
	if !ok || !cull.box(lo, hi) {
		return out
	}
	{
		for i, q := range ps.Seqs {
			d := q.Def
			if d.IsSmo || q.Live() == 0 {
				continue // [H] model particles (IsSmo) are simulated but not drawn
			}
			fx.ins = q.QuadIns(fx.ins[:0])
			e := rendering.QuadEmitter(d)
			fx.verts, fx.idx16 = rendering.BuildParticleQuads(&e, view, fx.ins, fx.verts[:0], fx.idx16[:0])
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
