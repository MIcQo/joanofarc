package engine

import (
	"math"
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/animation"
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
	// clipLoop is emitter +0x1A == 2: started from the effect list of a
	// looping clip (0x5ABE30). The manager walk skips it; the owning actor's
	// draw steps it (0x5AD060 l.140-145) and the clip reset removes it
	// (0x5AAF10) [C i55 Q7].
	clipLoop bool
	// owner is the actor whose clip started the emitter (emitter +0x12), nil
	// for other emitters.
	owner *missionActor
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
// when it has ended. The walk's gate 0x4AEDE0 is the live-emitter count
// (count +0xC minus free slots +0x25), so it only skips an empty manager
// [C i55 Q7]. Emitters with +0x1A == 2 (clipLoop) are neither stepped nor
// removed here: the owner's draw 0x5AD060 steps them when the clock moved
// since its last draw, so the port steps them in the same walk only while
// the owning actor was drawn (missionActor.drawn, set by the render cull),
// and never removes them here [S: the draw runs once per rendered frame, the
// port's step once per world tick].
func (fx *particleFX) tick(dtMs int) {
	if fx == nil {
		return
	}
	fx.nowMs += uint32(dtMs)
	for c := len(fx.systems) - 1; c >= 0; c-- {
		s := fx.systems[c]
		if s.clipLoop {
			if s.owner != nil && s.owner.drawn {
				fx.stepAttached(s, dtMs)
			}
			continue
		}
		if fx.stepAttached(s, dtMs) {
			continue
		}
		fx.remove(c)
	}
}

// stepAttached moves an attached emitter to its owner and steps it once
// (0x41AB50); false when it has ended.
func (fx *particleFX) stepAttached(s *fxSystem, dtMs int) bool {
	if s.attach != nil {
		if p, ok := s.attach(); ok {
			s.sys.Pos = p
		} else {
			s.attach = nil
		}
	}
	return s.sys.Tick(fx.nowMs, dtMs, fx.inView(s.sys.Pos), fx.g)
}

// remove deletes emitter c (0x41BBF0: the later ones shift down) and frees
// its meshes.
func (fx *particleFX) remove(c int) {
	for _, m := range fx.systems[c].meshes {
		if m != 0 {
			fx.free = append(fx.free, m)
		}
	}
	copy(fx.systems[c:], fx.systems[c+1:])
	fx.systems[len(fx.systems)-1] = nil
	fx.systems = fx.systems[:len(fx.systems)-1]
}

// clipEffects is the effect half of the clip play 0x5ABE30 for actor a [C
// i55 Q7, h6 Q3.19]: the actor's emitters of an earlier looping clip go first
// (0x5AAF10 unowns and removes them on the animation reset), then every
// scheduled effect starts an emitter on the actor (at its bone, the actor
// position for a world effect) delayed by the effect time; a looping clip
// tags them clipLoop (+0x1A = 2, no end time), a one-shot clip gives them the
// end effect time + 5000 ms. 0x5ABE30 pushes the effect byte +0x3B (the AM2
// record's 59th byte, Flag) as the follow byte and yaw 0; a looping clip
// starts its emitters with delay 0 and no end, a one-shot clip delays them by
// the effect time [C i57 D49].
func (fx *particleFX) clipEffects(a *missionActor, effects []animation.ScheduledEffect, loop bool) {
	if fx == nil || a == nil {
		return
	}
	for c := len(fx.systems) - 1; c >= 0; c-- {
		if s := fx.systems[c]; s.owner == a && s.clipLoop {
			fx.remove(c)
		}
	}
	for _, e := range effects {
		delay, dur := e.DelayMs, e.ExpiresMs
		if loop {
			delay, dur = 0, 0
		}
		s := fx.spawn(e.Script, a.pos, [3]float32{}, 0, delay, dur, e.Flag)
		if s == nil {
			continue
		}
		s.owner, s.clipLoop = a, loop
		bone := e.Bone
		s.attach = func() ([3]float32, bool) {
			if p, ok := boneWorldIndex(a, bone); ok {
				return p, true
			}
			return a.pos, true
		}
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
	// create no GPU object after the loading screen. [PORT] pool size.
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
	if !ps.Started() || ps.Hidden {
		return out
	}
	lo, hi, ok := ps.Bounds()
	if !ok || !cull.box(lo, hi) {
		return out
	}
	out = fx.modelParticles(out, ps)
	if !ps.HasQuads() {
		return out
	}
	{
		for i, q := range ps.Seqs {
			d := q.Def
			if d.IsSmo || q.Live() == 0 {
				continue // model particles are drawn by modelParticles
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

// modelParticles draws the IsSmo sequences of a system [C i55 Q7]: the
// spawn 0x681070 gives each particle its own model actor (sequence Model,
// translucent, kind 2) and the update 0x662F60 puts it at the particle
// position, scales it by the particle size (+0x28 = +0x1C) and colours it
// with the particle RGBA (0x5E95B0); the actor is drawn by the model path in
// the transparent pass (key 2) with the system's blend pair. The rotation
// is fixed at the spawn from the sequence Orientation (smoRotation).
// Unlit as the quads: every material gets RS 0x10000 | src | dst << 4, and
// RS bit 0x10000 is lighting off (FACTS h7 2, 0x681070) [C]. [PORT] the
// combine word (seq +0x12C | 0x20000 | +0x130) is not mapped. [PORT] the velocity-offset rotation by the actor
// yaw (0x662F60 l.74-95) is not applied to the simulated position.
func (fx *particleFX) modelParticles(out []rendering.RenderPlane, ps *rendering.PSystem) []rendering.RenderPlane {
	if fx.wo == nil || fx.wo.pv == nil || fx.wo.pv.stage == nil {
		return out
	}
	for _, q := range ps.Seqs {
		d := q.Def
		if !d.IsSmo || q.Live() == 0 || d.Model == "" {
			continue
		}
		m := fx.wo.modelTex(d.Model+".SMO", "model", "texture/particle") // the particle textures live in texture\\particle
		if m == nil {
			continue
		}
		rot := smoRotation(d.Axis, d.OriR)
		for i := range q.Slots() {
			p := &q.Slots()[i]
			if !p.Alive() {
				continue
			}
			mat := mgl32.Translate3D(p.Pos[0], p.Pos[1], p.Pos[2]).Mul4(rot).Mul4(mgl32.Scale3D(p.Size, p.Size, p.Size))
			n := len(out)
			out = m.appendPlanes(out, "particle", mat)
			col := [4]float32{float32(p.RGBA[0]) / 255, float32(p.RGBA[1]) / 255, float32(p.RGBA[2]) / 255, float32(p.RGBA[3]) / 255}
			for j := n; j < len(out); j++ {
				out[j].Diffuse, out[j].Transparent, out[j].Unlit = col, true, true
				out[j].Blend = [2]uint8{ps.Def.Src, ps.Def.Dst}
			}
		}
	}
	return out
}

// smoRotation is the model-particle orientation of 0x681070 l.141-238 from
// the sequence Orientation (ox, oy, oz) and OriR [C i55 Q7, dis
// 0x6814F9..0x6818C1]; each setter overwrites the angle it sets:
//  1. ox > 0: yaw 0; ox < 0: yaw pi.
//  2. oy > 0: yaw pi/2; oy < 0: yaw -pi/2.
//  3. oz > 0: pitch -pi/2; oz < 0: pitch pi/2.
//  4. ox != 0 && oy != 0: yaw = +-acos(ox / |(ox, oy, 0)|), negative when
//     oy < 0.
//  5. ox != 0 && oz != 0: pitch = +-acos(|ox| / |(ox, 0, oz)|); else, when
//     oy != 0 && oz != 0: pitch = +-acos(|oy| / |(0, oy, oz)|); negative when
//     oz > 0.
//  6. OriR != 0: roll = OriR degrees.
//
// The matrix is 0x60BF40(yaw, pitch, roll): RotZ(yaw) · RotY(pitch) ·
// RotX(roll) in column form (i55 Q5).
func smoRotation(o [3]float32, oriR float32) mgl32.Mat4 {
	ox, oy, oz := o[0], o[1], o[2]
	var yaw, pitch, roll float32
	const hp = float32(math.Pi / 2)
	switch {
	case ox > 0:
		yaw = 0
	case ox < 0:
		yaw = math.Pi
	}
	switch {
	case oy > 0:
		yaw = hp
	case oy < 0:
		yaw = -hp
	}
	switch {
	case oz > 0:
		pitch = -hp
	case oz < 0:
		pitch = hp
	}
	// The dot / length / length quotient is float32, acos (0x7B2274) double.
	acos := func(dot, la, lb float32) float32 { return float32(math.Acos(float64(dot / la / lb))) }
	l3 := func(x, y, z float32) float32 { return float32(math.Sqrt(float64(x*x + y*y + z*z))) }
	if ox != 0 && oy != 0 {
		a := acos(ox, 1, l3(ox, oy, 0))
		if oy < 0 {
			a = -a
		}
		yaw = a
	}
	if ox == 0 || oz == 0 {
		if oy != 0 && oz != 0 {
			a := acos(oy*oy, l3(0, oy, 0), l3(0, oy, oz))
			if oz > 0 {
				a = -a
			}
			pitch = a
		}
	} else {
		a := acos(ox*ox, l3(ox, 0, 0), l3(ox, 0, oz))
		if oz > 0 {
			a = -a
		}
		pitch = a
	}
	if oriR != 0 {
		roll = oriR * 0.017453292 // fmuls 0x9CF884
	}
	return mgl32.HomogRotate3DZ(yaw).Mul4(mgl32.HomogRotate3DY(pitch)).Mul4(mgl32.HomogRotate3DX(roll))
}
