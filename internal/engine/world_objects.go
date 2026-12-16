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
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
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

	overhead overheadArt // overhead HP bar art (overhead_bars.go)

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
	// the stage bake already draws them [PORT].
	initialItems map[int32][3]float32

	// fx runs and draws every particle emitter (particles.go); tower fire
	// emitters carry the tag "fire:<structure id>".
	fx *particleFX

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

	// lights are the stage light groups stepped by 0x4B0780 (render_flicker.go).
	lights []lightGroup
	// morphs are the morph-animated decorations (render_morph.go); morphMs
	// is their clock outside play.
	morphs  []*decorMorph
	morphMs float64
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
	node *nodeScene
	s    *structure.Structure
	prop resources.StageProp
	pi   int // .stg index of prop (the key of the translucency list)
	// cell is the structure's scene sector link (index + 1, 0 = none,
	// render_actor_fx.go objectSector).
	cell int
	// pal holds each view part's (0..2) last valid bone palette so an
	// instance keeps its own pose on an unknown clip (0x5B4A60) without
	// sharing mutable palette state across structures of the same model.
	pal [3][][16]float32
}

// newWorldObjects makes the drawer of a mission preview.
func (e *Engine) newWorldObjects(pv *stagePreview) *worldObjects {
	wo := &worldObjects{e: e, pv: pv, models: map[string]*weaponModel{},
		grassModels: map[string]*grassModel{}, grassMeshes: map[*world.GrassPatch][]grassPart{}}
	g := rng.New(0) // [PORT] engine without streams (tests): a fixed generator
	if e.RNG != nil {
		g = e.RNG.Sim // particles draw from the gameplay stream 0xA45FA8 (i47 section 9)
	}
	wo.fx = newParticleFX(wo, g)
	wo.stageFX() // stage CreateParticle emitters (particles_hooks.go)
	if pv != nil {
		wo.loadLightGroups()  // CreateLight groups (render_flicker.go)
		wo.loadItemLights()   // HasLight object types (render_flicker.go)
		wo.setupDecorMorphs() // .MDA / .MA decorations (render_morph.go)
	}
	wo.initGrass()
	wo.prewarm()
	if pv != nil {
		pivot := [3]float32{pv.pose.PivotX, pv.pose.PivotY, pv.pose.PivotZ}
		wo.fx.devSpawn(pivot) // JOA_FX (particles_dev.go)
		wo.devSelect(pivot)   // JOA_SELECT (particles_dev.go)
		wo.devBolt()          // JOA_BOLT (particles_dev.go)
		wo.devGhost(pivot)    // JOA_GHOST (particles_dev.go)
		wo.devHand(pivot)     // JOA_HAND (particles_dev.go)
	}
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
	for _, d := range wo.structs {
		p := d.s.Proto
		for l := 0; l <= len(p.Levels); l++ {
			wo.model(p.ModelAt(l), p.Dir)
		}
	}
	wo.fx.prewarm()
	if wo.pv.play != nil {
		for _, n := range [...]string{"select", "select2", "select3", "select4"} {
			wo.model(n+".SMO", "model") // RTS selection indicators (render_select.go)
		}
		if lt := wo.pv.play.lightning; lt != nil {
			wo.boltArt(lt) // thunder bolt quad and textures (render_lightning.go)
		}
		if gs := wo.pv.play.glows; gs != nil {
			wo.glowArt(gs) // glow billboard quad and texture (glow_play.go)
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
	wo.stepDecorMorphs(wo.morphClock())
	out = wo.structurePlanes(out)
	out = wo.propPlanes(out)
	out = wo.groundItemPlanes(out)
	out = wo.fx.planes(out, wo.pv.cull.camera(wo.pv), &wo.pv.cull)
	out = wo.selectionPlanes(out)   // render_select.go
	out = wo.shotPlanes(out)        // arrows and siege shots in flight (shot_draw.go)
	out = wo.lightningPlanes(out)   // thunder bolts and flash (render_lightning.go)
	out = wo.overheadBarPlanes(out) // overhead HP bars 0x4FB320 (overhead_bars.go)
	out = wo.glowPlanes(out)        // object glows (glow_play.go)
	out = wo.grassPlanes(out)
	return out
}

// morphClock is the game clock of the decoration morphs: the play clock,
// else the preview's own frame-time clock.
func (wo *worldObjects) morphClock() uint32 {
	if ps := wo.pv.play; ps != nil {
		return uint32(ps.mm.clock)
	}
	if wo.e != nil {
		wo.morphMs += float64(wo.e.RenderDT()) * 1000
	}
	return uint32(wo.morphMs)
}

// tick runs the per-update parts in the world update order of 0x4E5FC0:
// grass (0x464740, gameplay RNG), the weather block (0x68A170 rain and
// ripple, bolt tick 0x68C2A0, 0x68A170 snow) and the emitter manager walk
// 0x41BC60 with the tower fire starts, all with dtMs of game time
// (nil-safe).
func (wo *worldObjects) tick(ps *playSession, dtMs int) {
	if ps == nil {
		return
	}
	if wo != nil {
		wo.tickGrass(ps, dtMs)
	}
	ps.stepLightning(wo.realMs(dtMs))
	if wo != nil {
		wo.tickFires(ps, dtMs)
	}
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
	return wo.modelTex(name, dir)
}

// modelTex is model with extra texture directories searched first for a
// rigid model's textures (the cache is keyed by them too).
func (wo *worldObjects) modelTex(name, dir string, texDirs ...string) *weaponModel {
	name = strings.TrimSpace(name)
	if name == "" || strings.EqualFold(name, "none") {
		return nil
	}
	key := strings.ToLower(dir + "|" + name)
	if len(texDirs) > 0 {
		key += "|" + strings.ToLower(strings.Join(texDirs, ","))
	}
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
			res := ss.ResolveTexture
			if len(texDirs) > 0 && res != nil {
				base := ss.ResolveTexture
				res = func(n string, extra ...string) platform.TextureID {
					return base(n, append(append([]string(nil), texDirs...), extra...)...)
				}
			}
			m = &weaponModel{rigid: rendering.UploadRigidModel(dev, ss.Scene, smo, res)}
		}
	}
	wo.models[key] = m
	return m
}

// fadePlanes applies a fade alpha (0..255) to planes: vertex alpha scales the
// diffuse and the soft alpha reference keeps the fade from being cut at 0x80
// (the fade sets material flags 0x100, 0x5AB6E0).
func fadePlanes(ps []rendering.RenderPlane, alpha uint8) {
	if alpha == math.MaxUint8 {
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
// Neighbours are matched separately when their scene is attached.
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
			wo.structs = append(wo.structs, &structDraw{s: s, prop: p, pi: i})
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
		local := cb.structLocal(d.s.Pos)
		mat := structMatrix(local, d)
		sec := wo.pv.play.objectSector(&d.cell, local)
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
				// The palette is copied into the frame arena and cached per
				// structure instance/part so one broken box or animated gate
				// never overwrites the rest pose of other instances sharing m.
				var prev [][16]float32
				if v.Part >= 0 && v.Part < len(d.pal) {
					prev = d.pal[v.Part]
				}
				sampled := a.palette(v, set.Clock, prev)
				if v.Part >= 0 && v.Part < len(d.pal) && v.Clip != "" {
					if _, ok := a.lib.Clip(v.Clip); ok {
						d.pal[v.Part] = append(d.pal[v.Part][:0], sampled...)
					}
				}
				pal := wo.framePalette(sampled)
				out = m.skinned.AppendPlanes(out, "structure", mat, pal)
			} else {
				out = m.appendPlanes(out, "structure", mat)
			}
			fadePlanes(out[first:], v.Alpha)
			setPlaneSector(out[first:], sec)
		}
	}
	return out
}

// ---- tower fire ---------------------------------------------------------------

// tickFires starts the tower fire emitters of burning towers once (0x490110:
// towerfire.txt and towerfiresmoke.txt at the item position, no end time;
// nothing removes them) and steps every particle emitter by dtMs.
func (wo *worldObjects) tickFires(ps *playSession, dtMs int) {
	if set, cb := wo.structureSet(); set != nil {
		for _, d := range wo.structs {
			s := d.s
			if !s.Fire {
				continue
			}
			tag := "fire:" + strconv.Itoa(s.ID)
			if wo.fx.tagged(tag) {
				continue
			}
			l := cb.structLocal(s.Pos)
			for _, n := range [...]string{structure.FireEmitter, structure.SmokeEmitter} {
				// [H] (i57 r26) the script offsets are not rotated by the item yaw.
				if f := wo.fx.spawn(n, l, [3]float32{}, 0, 0, 0, 0); f != nil {
					f.tag = tag
				}
			}
		}
	}
	wo.fx.tick(dtMs)
	// The camera of this update (already moved by the play step) is the one
	// the next update's emitters are tested against: the original moves the
	// camera (0x5634E0) after the manager walk.
	if wo.fx != nil && ps.pv != nil {
		wo.fx.setView(rendering.NewCamera(ps.pv.pose, max(ps.fbW, 1), max(ps.fbH, 1)))
	}
}

// ---- ground items -------------------------------------------------------------

// groundItemPlanes draws the items lying on the floor (tail record +0xA2 set)
// that appeared during the mission: drops and unique death drops. The item
// takes the item.res Model at its position +0x56 with heading 0 [H: the
// drop writes no heading], or the angles drop_item_on_floor gave it; object
// types (ids >= 250) are drawn by the stage.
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
		at := mgl32.Translate3D(p[0]-o[0], p[1]-o[1], p[2])
		var startClock uint32
		if sc := ps.mp.script; sc != nil {
			fl := sc.floor[rec]
			if fl.hidden {
				return // model hidden at the drop (0x42CF20(0), placeUniqueDrop)
			}
			startClock = fl.spawnClock
			at = at.Mul4(anglesRotation(sc.floorPose(rec, p).angles)) // drop_item_on_floor (drop_floor.go)
		}
		// 0x42F210 starts the "default" clip looping (0x5ABE30(..., 1, 0, 0)) on
		// every skinned (.AM1) item with an ANIM\ clip library; 0x4903B0 (item
		// update) is empty so rigid (.SMO) items stay at their static floor pose.
		if a := wo.anims[m]; a != nil && m.skinned != nil {
			pal := wo.framePalette(a.loopPalette("default", uint32(ps.mm.clock), startClock))
			out = m.skinned.AppendPlanes(out, "item", at, pal)
		} else {
			out = append(out, m.planes("item", at)...)
		}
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

// realMs is the real frame time of a world update of dtMs game time (the
// game dt divided by the clock speed; DAT_00A500B6 for 0x68A170). Speed 1,
// 0 or no engine: dtMs.
func (wo *worldObjects) realMs(dtMs int) int {
	if wo == nil || wo.e == nil || wo.e.Clock == nil {
		return dtMs
	}
	if s := wo.e.Clock.TimeScale; s > 0 && s != 1 {
		return int(math.Round(float64(dtMs) / float64(s)))
	}
	return dtMs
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
// clock - ClipStart, held on its last frame (gate clips play with
// 0x5ABE30(.., loop 0) [C i56 row 26]). An unknown clip name makes 0x5B4A60
// return 0 ("Cannot find a action for ACTION_ID"), so no clip is started and
// that instance keeps its own prior pose (prev); an instance that never had a
// clip shows the library's first frame at t = 0.
func (a *structAnim) palette(v structure.View, clock uint32, prev [][16]float32) [][16]float32 {
	clip, ok := a.lib.Clip(v.Clip)
	t := float32(clock - v.ClipStart)
	if !ok {
		if len(prev) == len(a.pose) && len(prev) > 0 {
			return prev
		}
		if len(a.lib.Clips) > 0 {
			clip = a.lib.Clips[0]
		}
		t = 0
	}
	a.rig.SampleClip(a.lib, clip, t, a.pose)
	a.pal = animation.Palette(a.pose, a.pal)
	return a.pal
}

// loopPalette samples clipName looping from start (0x42F210 -> 0x5ABE30 with
// loop=1) for skinned ground items.
func (a *structAnim) loopPalette(clipName string, clock, start uint32) [][16]float32 {
	clip, ok := a.lib.Clip(clipName)
	if !ok {
		if len(a.lib.Clips) == 0 {
			return a.pal
		}
		clip = a.lib.Clips[0]
	}
	t := float32(clock - start)
	if dur := clip.DurationMs(); dur > 0 {
		t = float32(math.Mod(float64(t), float64(dur)))
	}
	a.rig.SampleClip(a.lib, clip, t, a.pose)
	a.pal = animation.Palette(a.pose, a.pal)
	return a.pal
}
