package engine

import (
	"encoding/binary"
	"math"
	"path"
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/animation"
	"joanofarc/internal/engine/rng"
	"joanofarc/internal/entities"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
	"joanofarc/internal/world/particles"
)

// worldObjects draws the live world objects the static stage bake does not:
//   - destructible structures (docs/ghidra/i31 1, i30b G1): the model of the
//     current damage level, the wall ghost and add-model, the fades of
//     0x5AB6E0 and the tower fire emitters;
//   - items lying on the ground (drops and unique death drops);
//   - the dynamic grass of world.GrassField (i39 2.1), one merged two-bone
//     mesh per patch swayed by the global wind.
//
// The static .stg props of the structures are taken out of the sector bake so
// each structure is drawn once, from its live state.
type worldObjects struct {
	e  *Engine
	pv *stagePreview

	models map[string]*weaponModel
	// anims are the clip libraries of skinned structure models (ANIM\ +
	// model name, i31 1.2 0x4A39F0), keyed like models.
	anims map[*weaponModel]*structAnim

	structsReady bool
	structs      []*structDraw
	views        []structure.View
	// structProps are the .stg prop indices drawn as structures.
	structProps map[int]bool
	// props are the skinned (.AM1) stage objects that are not structures
	// (tents, flags): the static bake draws .SMO models only.
	propsReady bool
	props      []propDraw

	items       *resources.ItemCatalogue
	itemsLoaded bool
	// initialItems are the floor items present when the mission started:
	// the stage bake already draws them [H].
	initialItems map[int32][3]float32

	psDefs map[string]*resources.ParticleSystem
	fires  map[int][]*particles.System
	cos    *rng.LCG
	quads  map[[2]int]platform.MeshID
	bbs    []particles.Billboard

	grass       *world.GrassField
	grassModels map[string]*grassModel
	grassMeshes map[*world.GrassPatch][]grassPart
	objTypes    *resources.ObjectTypes

	// palArena holds this frame's copied bone palettes (framePalette).
	palArena [][16]float32
	// grassFree are freed patch meshes reused by buildPatch; grassPal is the
	// frame's wind palette.
	grassFree []platform.MeshID
	grassPal  [2][16]float32
}

// framePalette copies pal into the frame's palette arena: the planes keep the
// slice until the frame is drawn, and the next frame reuses the arena (a
// grown arena leaves the earlier slices on the old array, still intact).
func (wo *worldObjects) framePalette(pal [][16]float32) [][16]float32 {
	n := len(wo.palArena)
	wo.palArena = append(wo.palArena, pal...)
	return wo.palArena[n:len(wo.palArena):len(wo.palArena)]
}

// structDraw is one structure drawn by the port, matched to its .stg prop.
type structDraw struct {
	s    *structure.Structure
	prop resources.StageProp
}

// newWorldObjects makes the drawer of a mission preview.
func (e *Engine) newWorldObjects(pv *stagePreview) *worldObjects {
	wo := &worldObjects{e: e, pv: pv, models: map[string]*weaponModel{}, fires: map[int][]*particles.System{},
		quads: map[[2]int]platform.MeshID{}, grassModels: map[string]*grassModel{}, grassMeshes: map[*world.GrassPatch][]grassPart{}}
	if e.RNG != nil {
		wo.cos = rng.New(e.RNG.Cosmetic.Seed() ^ 0x46495245) // tower fire particles [H] private cosmetic stream
	} else {
		wo.cos = rng.New(0x46495245)
	}
	wo.initGrass()
	wo.prewarm()
	return wo
}

// prewarm matches the structures and uploads every damage-level model and
// the tower fire textures during the load, so play does not upload meshes
// or textures mid-game.
func (wo *worldObjects) prewarm() {
	if wo.pv == nil || wo.pv.stage == nil {
		return
	}
	wo.matchStructures()
	wo.matchProps()
	fire := false
	for _, d := range wo.structs {
		p := d.s.Proto
		for l := 0; l <= len(p.Levels); l++ {
			wo.model(p.ModelAt(l), p.Dir)
		}
		fire = fire || p.Struction == structure.StructTower
	}
	if !fire || wo.pv.stage.ResolveTexture == nil {
		return
	}
	for _, n := range [...]string{structure.FireEmitter, structure.SmokeEmitter} {
		if def := wo.particleDef(n); def != nil {
			for _, q := range def.Sequences {
				if q.IsSmo == 0 && q.Texture != "" {
					wo.pv.stage.ResolveTexture(q.Texture, "texture/particle", "TEXTURE")
				}
			}
		}
	}
}

// ---- hooks ------------------------------------------------------------------

// planes appends the world object planes (nil-safe).
func (wo *worldObjects) planes(out []rendering.RenderPlane) []rendering.RenderPlane {
	if wo == nil || wo.pv == nil || wo.pv.stage == nil {
		return out
	}
	wo.palArena = wo.palArena[:0]
	out = wo.structurePlanes(out)
	out = wo.propPlanes(out)
	out = wo.groundItemPlanes(out)
	out = wo.firePlanes(out)
	out = wo.grassPlanes(out)
	return out
}

// tick runs the per-tick parts (grass on the gameplay RNG, fire particles)
// with dtMs of game time (nil-safe).
func (wo *worldObjects) tick(ps *playSession, dtMs int) {
	if wo == nil || ps == nil {
		return
	}
	wo.tickGrass(ps, dtMs)
	wo.tickFires(ps, dtMs)
}

// close frees the GPU meshes the drawer owns (nil-safe).
func (wo *worldObjects) close() {
	if wo == nil || wo.pv == nil || wo.pv.stage == nil {
		return
	}
	dev := wo.pv.stage.Scene.State.Device()
	for p, parts := range wo.grassMeshes {
		for _, gp := range parts {
			dev.DeleteMesh(gp.mesh)
		}
		delete(wo.grassMeshes, p)
	}
	for _, id := range wo.grassFree {
		dev.DeleteMesh(id)
	}
	wo.grassFree = nil
}

// ---- models -----------------------------------------------------------------

// model loads (once) a .SMO or .AM1 model by name, searching dir first.
func (wo *worldObjects) model(name, dir string) *weaponModel {
	name = strings.TrimSpace(name)
	if name == "" || strings.EqualFold(name, "none") {
		return nil
	}
	key := strings.ToLower(dir + "|" + name)
	if m, ok := wo.models[key]; ok {
		return m
	}
	if wo.e == nil || wo.e.FS == nil {
		return nil
	}
	ss := wo.pv.stage
	dev := ss.Scene.State.Device()
	var m *weaponModel
	switch strings.ToLower(path.Ext(name)) {
	case ".am1":
		if sk, err := resources.LoadSkinnedModel(wo.e.FS, name, dir); err == nil {
			sm := rendering.UploadSkinnedModel(dev, ss.Scene, sk, ss.ResolveTexture)
			pal := make([][16]float32, sk.Mesh.Bones)
			for i := range pal {
				pal[i] = animation.Identity.Mat4()
			}
			m = &weaponModel{skinned: sm, palette: pal}
			base := strings.TrimSuffix(name, path.Ext(name))
			if cl, err := resources.LoadClipLibrary(wo.e.FS, base, path.Join(dir, "anim"), dir); err == nil {
				if lib, err := animation.NewLibrary(base, cl); err == nil {
					var skel *animation.Skeleton
					if sk.Skeleton != nil {
						skel = animation.NewSkeleton(sk.Skeleton)
					}
					rig := animation.NewRig(skel, sk.Mesh.Bones)
					if wo.anims == nil {
						wo.anims = map[*weaponModel]*structAnim{}
					}
					wo.anims[m] = &structAnim{lib: lib, rig: rig, pose: make([]animation.Affine, rig.Bones())}
				}
			}
		}
	default:
		if smo, _, err := resources.LoadSMO(wo.e.FS, name, dir); err == nil {
			m = &weaponModel{rigid: rendering.UploadRigidModel(dev, ss.Scene, smo, ss.ResolveTexture)}
		}
	}
	wo.models[key] = m
	return m
}

// fadePlanes applies a fade alpha (0..255) to planes: vertex alpha scales the
// diffuse and the soft alpha reference keeps the fade from being cut at 0x80
// (the fade sets material flags 0x100, 0x5AB6E0).
func fadePlanes(ps []rendering.RenderPlane, alpha uint8) {
	if alpha >= 255 {
		return
	}
	for i := range ps {
		d := ps[i].Diffuse
		if d == ([4]float32{}) {
			d = [4]float32{1, 1, 1, 1}
		}
		d[3] *= float32(alpha) / 255
		ps[i].Diffuse, ps[i].Transparent = d, true
		ps[i].AlphaRef = rendering.AlphaRef(rendering.FlagSoftAlpha)
	}
}

// ---- structures -------------------------------------------------------------

func (wo *worldObjects) structureSet() (*structure.Set, *combatSim) {
	ps := wo.pv.play
	if ps == nil || ps.cb == nil || ps.cb.structs == nil {
		return nil, nil
	}
	return ps.cb.structs, ps.cb
}

// matchStructures pairs each structure with its .stg prop on the shown stage
// (same ObjectName, same stage-local x/y) and removes the prop's baked planes.
// Structures of other stages have no prop here and are not drawn.
func (wo *worldObjects) matchStructures() {
	if wo.structsReady {
		return
	}
	set, cb := wo.structureSet()
	if set == nil {
		return
	}
	wo.structsReady = true
	ss := wo.pv.stage
	if ss.Stage == nil {
		return
	}
	for _, s := range set.All() {
		l := cb.structLocal(s.Pos)
		for i, p := range ss.Stage.Props {
			if !strings.EqualFold(p.ObjectName, s.Name) || absf(p.X-l[0]) > 1 || absf(p.Y-l[1]) > 1 || wo.structProps[i] {
				continue
			}
			if wo.structProps == nil {
				wo.structProps = map[int]bool{}
			}
			wo.structProps[i] = true
			wo.structs = append(wo.structs, &structDraw{s: s, prop: p})
			removeBakedProp(ss.Scene, p)
			break
		}
	}
}

// removeBakedProp drops the sector planes the static bake made for prop.
func removeBakedProp(sc *rendering.Scene, p resources.StageProp) {
	for _, sec := range sc.Sectors {
		kept := sec.Planes[:0]
		for _, pl := range sec.Planes {
			if pl.HasBounds && strings.EqualFold(pl.Name, p.ObjectName) &&
				absf((pl.Min[0]+pl.Max[0])/2-p.X) < 1 && absf((pl.Min[1]+pl.Max[1])/2-p.Y) < 1 {
				continue
			}
			kept = append(kept, pl)
		}
		sec.Planes = kept
	}
}

func absf(v float32) float32 { return float32(math.Abs(float64(v))) }

// structMatrix is the prop transform (as the stage bake) at the structure's
// position and yaw.
func structMatrix(l [3]float32, d *structDraw) mgl32.Mat4 {
	sc := d.prop.Scale
	if sc <= 0 {
		sc = 1
	}
	return mgl32.Translate3D(l[0], l[1], l[2]).
		Mul4(mgl32.HomogRotate3DZ(d.s.Yaw)).
		Mul4(mgl32.HomogRotate3DY(float32(float64(d.prop.VD) * math.Pi / 180))).
		Mul4(mgl32.Scale3D(sc, sc, sc))
}

// structurePlanes draws every matched structure's views at the combat clock.
// Skinned structure models (gates, doors) play the view's clip from the
// model's ANIM\ library.
func (wo *worldObjects) structurePlanes(out []rendering.RenderPlane) []rendering.RenderPlane {
	wo.matchStructures()
	set, cb := wo.structureSet()
	if set == nil {
		return out
	}
	cull := &wo.pv.cull
	for _, d := range wo.structs {
		wo.views = d.s.Views(set.Clock, wo.views[:0])
		mat := structMatrix(cb.structLocal(d.s.Pos), d)
		for _, v := range wo.views {
			m := wo.model(v.Model, d.s.Proto.Dir)
			if m == nil {
				continue
			}
			a := wo.anims[m]
			if !cull.model(m, a, mat, &cull.structures) {
				continue
			}
			first := len(out)
			if a != nil && m.skinned != nil {
				// The palette is copied: the planes keep the slice and every
				// structure of the model shares the clip library's buffer.
				pal := wo.framePalette(a.palette(v, set.Clock))
				out = m.skinned.AppendPlanes(out, "structure", mat, pal)
			} else {
				out = m.appendPlanes(out, "structure", mat)
			}
			fadePlanes(out[first:], v.Alpha)
		}
	}
	return out
}

// ---- tower fire ---------------------------------------------------------------

func (wo *worldObjects) particleDef(name string) *resources.ParticleSystem {
	if wo.psDefs == nil {
		wo.psDefs = map[string]*resources.ParticleSystem{}
		if wo.e != nil && wo.e.FS != nil {
			if m, err := resources.LoadParticleSystems(wo.e.FS); err == nil {
				wo.psDefs = m
			}
		}
	}
	return wo.psDefs[strings.ToUpper(name)]
}

// tickFires starts the tower fire emitters of burning towers once (0x490110:
// towerfire.txt and towerfiresmoke.txt at the item position; nothing removes
// them) and steps every running system by dtMs.
func (wo *worldObjects) tickFires(ps *playSession, dtMs int) {
	set, cb := wo.structureSet()
	if set == nil {
		return
	}
	for _, d := range wo.structs {
		s := d.s
		if !s.Fire || wo.fires[s.ID] != nil {
			continue
		}
		l := cb.structLocal(s.Pos)
		var sys []*particles.System
		for _, n := range [...]string{structure.FireEmitter, structure.SmokeEmitter} {
			if def := wo.particleDef(n); def != nil {
				sys = append(sys, particles.New(def, l)) // [H] the script offsets are not rotated by the item yaw
			}
		}
		wo.fires[s.ID] = sys
	}
	dt := float32(dtMs) / 1000
	for _, sys := range wo.fires {
		for _, p := range sys {
			p.Step(dt, wo.cos)
		}
	}
}

// quad returns the particle quad mesh showing frame of an n-frame horizontal
// strip texture [H: strip layout read from fireseq, 2560 x 256 = 10 frames].
func (wo *worldObjects) quad(n, frame int) platform.MeshID {
	if n < 1 {
		n, frame = 1, 0
	}
	k := [2]int{n, frame}
	if id, ok := wo.quads[k]; ok {
		return id
	}
	u0, u1 := float32(frame)/float32(n), float32(frame+1)/float32(n)
	v := []float32{
		-0.5, -0.5, 0, 0, 0, 1, u0, 1, 1, 1, 1, 1,
		0.5, -0.5, 0, 0, 0, 1, u1, 1, 1, 1, 1, 1,
		0.5, 0.5, 0, 0, 0, 1, u1, 0, 1, 1, 1, 1,
		-0.5, 0.5, 0, 0, 0, 1, u0, 0, 1, 1, 1, 1,
	}
	sc := wo.pv.stage.Scene
	id := sc.State.Device().CreateMesh(f32Bytes(v), rendering.StandardVertexLayout, []uint32{0, 1, 2, 0, 2, 3}, false)
	sc.TrackMesh(id)
	wo.quads[k] = id
	return id
}

func f32Bytes(v []float32) []byte {
	b := make([]byte, 4*len(v))
	for i, f := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(f))
	}
	return b
}

// firePlanes draws the live fire particles as camera-facing quads [H:
// FollowCamera modes and the additive blend of the scripts are not modelled;
// plain alpha blending].
func (wo *worldObjects) firePlanes(out []rendering.RenderPlane) []rendering.RenderPlane {
	ss := wo.pv.stage
	for _, sys := range wo.fires {
		for _, p := range sys {
			wo.bbs = p.Billboards(wo.bbs[:0])
			n := 1
			for _, q := range p.Def.Sequences {
				n = max(n, q.TextureNumber)
			}
			for _, b := range wo.bbs {
				if b.Model || b.Size <= 0 {
					continue
				}
				var tex platform.TextureID
				if ss.ResolveTexture != nil {
					tex = ss.ResolveTexture(b.Texture, "texture/particle", "TEXTURE")
				}
				out = append(out, rendering.RenderPlane{
					Name: "particle", Type: rendering.PlaneParticles, Billboard: true,
					Mesh:        wo.quad(n, b.Frame%n),
					Model:       mgl32.Translate3D(b.Pos[0], b.Pos[1], b.Pos[2]).Mul4(mgl32.Scale3D(b.Size, b.Size, b.Size)),
					Diffuse:     b.Color,
					Tex0:        tex,
					Transparent: true,
					Fog:         rendering.FogLinear,
				})
			}
		}
	}
	return out
}

// ---- ground items -------------------------------------------------------------

// groundItemPlanes draws the items lying on the floor (tail record +0xA2 set)
// that appeared during the mission: drops and unique death drops. The item
// takes the item.res Model at its position +0x56 with heading 0 [H: the
// drop writes no heading]; object types (ids >= 250) are drawn by the stage.
func (wo *worldObjects) groundItemPlanes(out []rendering.RenderPlane) []rendering.RenderPlane {
	ps := wo.pv.play
	if ps == nil || ps.mp == nil || ps.mp.ents == nil || ps.mp.stage == nil {
		return out
	}
	if !wo.itemsLoaded {
		wo.itemsLoaded = true
		if wo.e != nil && wo.e.FS != nil {
			wo.items, _ = resources.LoadItems(wo.e.FS)
		}
		wo.initialItems = map[int32][3]float32{}
		ps.mp.ents.Items.ForEachLive(func(rec int32, it *entities.Item) {
			if it.Tail != nil {
				wo.initialItems[rec] = itemPos(it)
			}
		})
	}
	if wo.items == nil {
		return out
	}
	o := ps.mp.stage.Origin
	ps.mp.ents.Items.ForEachLive(func(rec int32, it *entities.Item) {
		if it.Tail == nil {
			return
		}
		p := itemPos(it)
		if q, ok := wo.initialItems[rec]; ok && q == p {
			return
		}
		id := int(binary.LittleEndian.Uint16(it.Raw[0x0A:]))
		if id <= 0 || id >= 250 {
			return
		}
		def, ok := wo.items.ByID(id)
		if !ok {
			return
		}
		name := strings.TrimSpace(def.Raw["model"])
		if name == "" || strings.EqualFold(name, "none") {
			name = strings.TrimSpace(def.Raw["modelname"])
		}
		m := wo.model(name, "item")
		if m == nil {
			return
		}
		out = append(out, m.planes("item", mgl32.Translate3D(p[0]-o[0], p[1]-o[1], p[2]))...)
	})
	return out
}

func itemPos(it *entities.Item) [3]float32 {
	var p [3]float32
	for k := range p {
		p[k] = math.Float32frombits(binary.LittleEndian.Uint32(it.Raw[itemOffPos+4*k:]))
	}
	return p
}

// tickWorldObjects is the play tick hook (nil-safe without a preview).
func (ps *playSession) tickWorldObjects(dtMs int) {
	if ps.pv != nil {
		ps.pv.objs.tick(ps, dtMs)
	}
}

// structAnim is the clip library of a skinned structure model.
type structAnim struct {
	lib  *animation.Library
	rig  *animation.Rig
	pose []animation.Affine
	pal  [][16]float32
}

// palette is the bone palette of view v at clock: the view's clip at
// clock - ClipStart, held on its last frame (structure clips do not loop
// [H]); an unknown clip shows the library's first frame [H].
func (a *structAnim) palette(v structure.View, clock uint32) [][16]float32 {
	clip, ok := a.lib.Clip(v.Clip)
	t := float32(clock - v.ClipStart)
	if !ok {
		if len(a.lib.Clips) > 0 {
			clip = a.lib.Clips[0]
		}
		t = 0
	}
	a.rig.SampleClip(a.lib, clip, t, a.pose)
	a.pal = animation.Palette(a.pose, a.pal)
	return a.pal
}
