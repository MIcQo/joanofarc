package engine

import (
	"encoding/binary"
	"math"
	"path"
	"strconv"
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/animation"
	"joanofarc/internal/engine/rng"
	"joanofarc/internal/entities"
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

	// Ground item emitter caches and live floor-item tracking (0x4A0160,
	// 0x42F210, 0x419950, 0x49DA30).
	itemEmitReady bool
	itemCatalogue *resources.ItemCatalogue
	itemEmitters  map[string][4]itemEmitterSlot
	itemAM2FX     map[string][]animation.ScheduledEffect
	floorFX       map[int32]bool
}

// itemEmitterSlot is one of the 4 HasEmitter slots of an item.res record
// (0x4A0160: +0x132 XYZ, +0x162 Direction, +0x172 Name, +0x182 LockType).
type itemEmitterSlot struct {
	name string
	off  [3]float32
	dir  float32
	lock uint8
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
	fx.syncFloorItemEmitters()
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
// scheduled effect starts an emitter on the actor (at its bone: the library
// bone ref through the actordef table, effectBones; the actor position for a
// world effect) delayed by the effect time; a looping clip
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
		bone := animation.EffectBone(a.effectBones(), e.Bone)
		s.attach = func() ([3]float32, bool) {
			if p, ok := boneWorldIndex(a, bone); ok {
				return p, true
			}
			return a.pos, true
		}
	}
}

// effectBones is the actordef bone table +0x14 of a (0x5B0620): the rig
// skeleton against the skeleton of the library of the unit's first action
// row; nil when no table is needed or the actor has no rig.
func (a *missionActor) effectBones() []int {
	if a.fxBonesSet {
		return a.fxBones
	}
	a.fxBonesSet = true
	c := a.char
	if c == nil || c.Rig == nil || c.Actions == nil || len(c.Actions.Actions) == 0 || c.Actions.Actions[0].Library == nil {
		return nil
	}
	a.fxBones = animation.EffectBoneMap(c.Rig.Skeleton, c.Actions.Actions[0].Library.Skeleton)
	return a.fxBones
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
// position (the offset turned by the actor yaw, rendering.updateParticle),
// scales it by the particle size (+0x28 = +0x1C) and colours it with the
// particle RGBA (0x5E95B0); the actor is drawn by the model path in the
// transparent pass (key 2) with the system's blend pair. The rotation is
// fixed at the spawn from the sequence Orientation (smoRotation). Every
// material gets RS 0x10000 | src | dst << 4 (lighting and alpha test off)
// and combine 0x20000 (rendering.ApplyParticleModel; FACTS h7 2,
// 0x681070) [C].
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
			// A fully faded additive core contributes nothing. Submitting
			// zero RGBA would trigger the standard plane's white material
			// default during the last live frames of Joan's energy attack.
			if ps.Def.Src == 5 && ps.Def.Dst == 2 && p.RGBA[3] == 0 {
				continue
			}
			mat := mgl32.Translate3D(p.Pos[0], p.Pos[1], p.Pos[2]).Mul4(rot).Mul4(mgl32.Scale3D(p.Size, p.Size, p.Size))
			n := len(out)
			out = m.appendPlanes(out, "particle", mat)
			rendering.ApplyParticleModel(out[n:], ps.Def.Src, ps.Def.Dst, p.RGBA)
		}
	}
	return out
}

// smoRotation is the model-particle orientation of 0x681070 from the
// sequence Orientation and OriR (rendering.SmoAngles). The matrix is
// 0x60BF40(yaw, pitch, roll): RotZ(yaw) · RotY(pitch) · RotX(roll) in column
// form (i55 Q5).
func smoRotation(o [3]float32, oriR float32) mgl32.Mat4 {
	yaw, pitch, roll := rendering.SmoAngles(o, oriR)
	return mgl32.HomogRotate3DZ(yaw).Mul4(mgl32.HomogRotate3DY(pitch)).Mul4(mgl32.HomogRotate3DX(roll))
}

// loadItemEmitters parses the 4 HasEmitter slots per item code from
// item/item.res (0x4A0160: +0x132 XYZ, +0x162 Direction, +0x172 Name,
// +0x182 LockType).
func (fx *particleFX) loadItemEmitters() {
	if fx.itemEmitReady {
		return
	}
	fx.itemEmitReady = true
	fx.itemEmitters = map[string][4]itemEmitterSlot{}
	if fx.wo == nil || fx.wo.e == nil || fx.wo.e.FS == nil {
		return
	}
	raw, err := fx.wo.e.FS.ReadFile("item/item.res")
	if err != nil {
		return
	}
	var code string
	var hasEmit bool
	var slotIdx int
	var slots [4]itemEmitterSlot
	flush := func() {
		if code != "" && hasEmit {
			fx.itemEmitters[strings.ToUpper(code)] = slots
		}
		code = ""
		hasEmit = false
		slotIdx = -1
		slots = [4]itemEmitterSlot{}
	}
	slotIdx = -1
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		upper := strings.ToUpper(line)
		if upper == "END" || strings.HasPrefix(upper, "ENDVERSION") {
			flush()
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon < 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(line[:colon]))
		v := strings.TrimSpace(line[colon+1:])
		switch k {
		case "code":
			code = v
		case "hasemitter":
			hasEmit = v != "" && v != "0"
		case "emittername":
			if hasEmit && slotIdx+1 < 4 {
				slotIdx++
				if !strings.EqualFold(v, "none") {
					slots[slotIdx].name = v
				}
			}
		case "emitterx":
			if hasEmit && slotIdx >= 0 && slotIdx < 4 {
				if f, err := strconv.ParseFloat(v, 32); err == nil {
					slots[slotIdx].off[0] = float32(f)
				}
			}
		case "emittery":
			if hasEmit && slotIdx >= 0 && slotIdx < 4 {
				if f, err := strconv.ParseFloat(v, 32); err == nil {
					slots[slotIdx].off[1] = float32(f)
				}
			}
		case "emitterz":
			if hasEmit && slotIdx >= 0 && slotIdx < 4 {
				if f, err := strconv.ParseFloat(v, 32); err == nil {
					slots[slotIdx].off[2] = float32(f)
				}
			}
		case "emitterdirection":
			if hasEmit && slotIdx >= 0 && slotIdx < 4 {
				if f, err := strconv.ParseFloat(v, 32); err == nil {
					slots[slotIdx].dir = float32(f)
				}
			}
		case "emitterlocktype":
			if hasEmit && slotIdx >= 0 && slotIdx < 4 {
				if n, err := strconv.Atoi(v); err == nil {
					slots[slotIdx].lock = uint8(n)
				}
			}
		}
	}
	flush()
}

// itemDefaultEffects returns the scheduled effects of the "default" clip in
// item/anim/<modelBase>.am2 (0x42F210 -> 0x5ABE30).
func (fx *particleFX) itemDefaultEffects(modelName string) []animation.ScheduledEffect {
	base := strings.TrimSuffix(path.Base(strings.ReplaceAll(modelName, "\\", "/")), path.Ext(modelName))
	if base == "" {
		return nil
	}
	key := strings.ToLower(base)
	if fx.itemAM2FX != nil {
		if cached, ok := fx.itemAM2FX[key]; ok {
			return cached
		}
	} else {
		fx.itemAM2FX = map[string][]animation.ScheduledEffect{}
	}
	var out []animation.ScheduledEffect
	if fx.wo != nil && fx.wo.e != nil && fx.wo.e.FS != nil {
		if cl, err := resources.LoadClipLibrary(fx.wo.e.FS, base, "item/anim"); err == nil && cl.Lib != nil {
			for _, clip := range cl.Lib.Clips {
				if strings.EqualFold(clip.Name, "default") {
					defs := make([]animation.EffectDef, len(cl.Lib.Effects))
					for i, e := range cl.Lib.Effects {
						defs[i] = animation.EffectDef{Time: e.Time, Ref: e.Ref, Script: e.Script, Flag: e.Flag}
					}
					out = animation.EffectsForClip(defs, clip.StartMs, clip.EndMs)
					break
				}
			}
		}
	}
	fx.itemAM2FX[key] = out
	return out
}

// removeTag deletes every emitter with tag (0x419950 / 0x5AAF10).
func (fx *particleFX) removeTag(tag string) {
	if fx == nil || tag == "" {
		return
	}
	for c := len(fx.systems) - 1; c >= 0; c-- {
		if fx.systems[c].tag == tag {
			fx.remove(c)
		}
	}
}

// syncFloorItemEmitters attaches persistent glare/ambient emitters to every
// visible floor item (0x42F210: "default" .AM2 looping clip effects +
// HasEmitter slots 0 and 1) and removes them when the item disappears
// (0x419950 / 0x5AAF10).
func (fx *particleFX) syncFloorItemEmitters() {
	if fx == nil || fx.wo == nil || fx.wo.pv == nil || fx.wo.pv.play == nil {
		return
	}
	ps := fx.wo.pv.play
	if ps.mp == nil || ps.mp.ents == nil || ps.mp.stage == nil {
		return
	}
	itemsCat := fx.itemCatalogue
	if itemsCat == nil && ps.mp.script != nil && ps.mp.script.unitsHost != nil {
		itemsCat = ps.mp.script.unitsHost.items
	}
	if itemsCat == nil && fx.wo.e != nil && fx.wo.e.FS != nil {
		itemsCat, _ = resources.LoadItems(fx.wo.e.FS)
		fx.itemCatalogue = itemsCat
	}
	if itemsCat == nil {
		return
	}
	fx.loadItemEmitters()
	if fx.floorFX == nil {
		fx.floorFX = map[int32]bool{}
	}
	o := ps.mp.stage.Origin
	sc := ps.mp.script
	seen := map[int32]bool{}
	ps.mp.ents.Items.ForEachLive(func(rec int32, it *entities.Item) {
		if it.Tail == nil {
			return
		}
		if sc != nil && sc.floor[rec].hidden {
			return
		}
		id := int(binary.LittleEndian.Uint16(it.Raw[0x0A:]))
		if id <= 0 || id > 250 {
			return
		}
		seen[rec] = true
		if fx.floorFX[rec] {
			return
		}
		def, ok := itemsCat.ByID(id)
		if !ok {
			return
		}
		p := itemPos(it)
		localPos := [3]float32{p[0] - o[0], p[1] - o[1], p[2]}
		yawRad := math.Float32frombits(binary.LittleEndian.Uint32(it.Raw[itemOffYaw:]))
		yawDeg := float32(float64(yawRad) * 180 / math.Pi)
		tag := "item:" + strconv.Itoa(int(rec))

		// 1. 0x42F210 -> 0x5ABE30("default", now, loop=1): AM2 glare effects
		// (e.g. food_heal, gold_heal, weapon_heal, enhancer_heal, letter_heal).
		if mdl := itemWorldModel(&def); mdl != "" {
			for _, e := range fx.itemDefaultEffects(mdl) {
				if s := fx.spawn(e.Script, localPos, [3]float32{}, 0, 0, 0, e.Flag); s != nil {
					s.tag = tag
				}
			}
		}

		// 2. 0x42F210 HasEmitter slots 0 & 1 (e.g. BigGreen on potions,
		// TorchFire01 on torches).
		if slots, ok := fx.itemEmitters[strings.ToUpper(def.Code)]; ok {
			for i := 0; i < 2; i++ {
				sl := slots[i]
				if sl.name == "" {
					continue
				}
				if s := fx.spawn(sl.name, localPos, sl.off, yawDeg+sl.dir, 0, 0, sl.lock); s != nil {
					s.tag = tag
				}
			}
		}
		fx.floorFX[rec] = true
	})

	for rec := range fx.floorFX {
		if !seen[rec] {
			fx.removeTag("item:" + strconv.Itoa(int(rec)))
			delete(fx.floorFX, rec)
		}
	}
}

// spawnItemPickupFX cleans up a picked-up floor item's persistent glare
// emitters (0x419950) and spawns its HasEmitter slot 2 pickup burst
// (0x49DA30: type +0x17A, e.g. weapon_eaten / gold_eaten / food_eaten).
func (fx *particleFX) spawnItemPickupFX(ps *playSession, rec int32, d *resources.ItemDef, worldPos [3]float32, yawRad float32) {
	if fx == nil || ps == nil || ps.mp == nil || ps.mp.stage == nil {
		return
	}
	fx.removeTag("item:" + strconv.Itoa(int(rec)))
	delete(fx.floorFX, rec)
	if d == nil {
		return
	}
	fx.loadItemEmitters()
	slots, ok := fx.itemEmitters[strings.ToUpper(d.Code)]
	if !ok {
		return
	}
	sl := slots[2]
	if sl.name == "" {
		return
	}
	o := ps.mp.stage.Origin
	localPos := [3]float32{worldPos[0] - o[0], worldPos[1] - o[1], worldPos[2]}
	yawDeg := float32(float64(yawRad) * 180 / math.Pi)
	// 0x49DA30 passes durMs = 0x1388 (5000 ms) in all 5 pickup branches.
	fx.spawn(sl.name, localPos, sl.off, yawDeg+sl.dir, 0, 5000, sl.lock)
}
