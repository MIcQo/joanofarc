package engine

import (
	"encoding/binary"
	"math"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/animation"
	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// Dynamic grass on screen (docs/ghidra/i39 2.1): world.GrassField places the
// DYNGRASS.RES models on the gameplay RNG; each patch is drawn as merged
// two-bone meshes (one per source model object): bone 0 identity, bone 1 the
// wind offset W, vertex weights (w0, 1 - w0) with w0 = world.SwayWeight, so a
// vertex moves by k*(z/H)^2 * W. Model materials are kept, with the alpha-test
// nibble cleared (default alpha reference); the patch colour alpha is the
// distance fade.

// grassModel is the CPU copy of one grass model (.SMO of the object type).
type grassModel struct {
	smo  *resources.SMO
	h    float32 // H = max(1, highest vertex z)
	tex  []platform.TextureID
	diff [][4]float32
}

// grassPart is one merged mesh of a patch.
type grassPart struct {
	mesh platform.MeshID
	tex  platform.TextureID
	diff [4]float32
	// min/max bound the rest vertices (stage-local); sway bounds the wind
	// weight 1 - w0 of any vertex (a vertex moves by at most sway * |W|).
	min, max [3]float32
	sway     float32
}

// grassMeshPool caps the freed patch meshes kept for reuse.
const grassMeshPool = 256

// initGrass builds the field when CONFIG enables grass (+0x9F); the stage's
// blade-grass placeholder is dropped then, so only one grass is drawn.
func (wo *worldObjects) initGrass() {
	e, pv := wo.e, wo.pv
	if e == nil || e.FS == nil || pv == nil || pv.stage == nil || pv.stage.GRI == nil || pv.play == nil || pv.play.mp == nil || pv.play.mp.stage == nil || pv.play.cb == nil {
		return
	}
	if e.fe == nil {
		return
	}
	cfg := e.configDat()
	if cfg == nil || !cfg.GrassEnabled() || e.RNG == nil {
		return
	}
	defs, err := resources.LoadGrassDefs(e.FS)
	if err != nil {
		return
	}
	wo.objTypes, _ = loadObjectTypes(e.FS)
	ps := pv.play
	f := world.NewGrassField(pv.stage.GRI, defs, ps.cb.rng)
	o := ps.mp.stage.Origin
	f.OriginX, f.OriginY = int32(o[0]), int32(o[1])
	f.StageType = ps.scenario
	f.SetRadius(float32(cfg.GrassDrawDistance()))
	f.Density = int(cfg.GrassDensity())
	f.Enabled = true
	f.Resolve = func(p string) bool { return wo.grassModel(p) != nil }
	f.ModelSize = func(p string) (int, int) {
		m := wo.grassModel(p)
		if m == nil {
			return 0, 0
		}
		v, i := 0, 0
		for _, o := range m.smo.Objects {
			v += len(o.Vertices)
			i += len(o.Triangles)
		}
		return v, i
	}
	wo.grass = f
	// Load every model the stage's textures can place now, so play does not
	// upload meshes or textures mid-game.
	for _, tex := range pv.stage.GRI.Textures {
		for _, m := range f.ModelsFor(tex[0]) {
			wo.grassModel(m.Path)
		}
	}
	sc := pv.stage.Scene
	if sc.Grass != nil {
		sc.Grass.Destroy(sc.State.Device())
		sc.Grass = nil
	}
}

// grassModel loads (once) the model of an object type code: the .pro Model
// in the .pro's directory. nil when the type or model is missing (item type
// 0 in the original: the line draws nothing).
func (wo *worldObjects) grassModel(code string) *grassModel {
	key := strings.ToLower(code)
	if m, ok := wo.grassModels[key]; ok {
		return m
	}
	var m *grassModel
	if wo.objTypes != nil {
		if ty, ok := wo.objTypes.Lookup(code, ""); ok && ty.Proto.Model != "" {
			dir := path.Join("item", path.Dir(strings.ReplaceAll(ty.Code, "\\", "/")))
			if smo, _, err := resources.LoadSMO(wo.e.FS, ty.Proto.Model, dir); err == nil {
				m = &grassModel{smo: smo, h: 1}
				for _, o := range smo.Objects {
					for _, v := range o.Vertices {
						m.h = max(m.h, v.Position[2])
					}
				}
				ss := wo.pv.stage
				m.tex = make([]platform.TextureID, len(smo.Objects))
				m.diff = make([][4]float32, len(smo.Objects))
				for i, o := range smo.Objects {
					m.diff[i] = rendering.MaterialDiffuse(o.Colors[1])
					if t := int(o.TextureIndex); t >= 0 && t < len(smo.Textures) && ss.ResolveTexture != nil {
						m.tex[i] = ss.ResolveTexture(smo.Textures[t].Name, "TEXTURE", "TEXTURE/OBJECT", "model", "Object", "TEXTURE/ITEM")
					}
				}
			}
		}
	}
	wo.grassModels[key] = m
	return m
}

// tickGrass is the world-tick call of 0x464740 with the camera position
// (world units) and the scaled frame time; it also rebuilds the meshes of new
// patches and frees those of dropped ones.
func (wo *worldObjects) tickGrass(ps *playSession, dtMs int) {
	f := wo.grass
	if f == nil || ps.mp == nil || ps.mp.stage == nil {
		return
	}
	w, h := max(ps.fbW, 1), max(ps.fbH, 1)
	eye := rendering.NewCamera(ps.pv.pose, w, h).EyePosition()
	o := ps.mp.stage.Origin
	f.Tick(eye[0]+o[0], eye[1]+o[1], eye[2], dtMs)
	patches := f.Patches()
	for _, p := range patches {
		if _, ok := wo.grassMeshes[p]; !ok {
			wo.grassMeshes[p] = wo.buildPatch(p, o)
		}
	}
	if len(wo.grassMeshes) == len(patches) {
		return // every mesh belongs to a live patch: nothing to free
	}
	live := grassLivePool.Get().(map[*world.GrassPatch]bool)
	defer func() { clear(live); grassLivePool.Put(live) }()
	for _, p := range patches {
		live[p] = true
	}
	dev := wo.pv.stage.Scene.State.Device()
	for p, parts := range wo.grassMeshes {
		if !live[p] {
			for _, gp := range parts {
				if len(wo.grassFree) < grassMeshPool {
					wo.grassFree = append(wo.grassFree, gp.mesh) // rewritten by the next build
				} else {
					dev.DeleteMesh(gp.mesh)
				}
			}
			delete(wo.grassMeshes, p)
		}
	}
}

// grassBuild is the reusable scratch of buildPatch (patches are rebuilt as
// the camera moves; pooled so a build does not allocate its vertex arrays).
type grassBuild struct {
	groups []grassGroup
	index  map[[2]int]int // (model, object) -> groups index
	models map[string]int
	bytes  []byte
	box    []grassPart // bounds per group (min, max, sway only)
}

type grassGroup struct {
	verts []float32
	idx   []uint32
	tex   platform.TextureID
	diff  [4]float32
}

var grassLivePool = sync.Pool{New: func() any { return map[*world.GrassPatch]bool{} }}

var grassBuildPool = sync.Pool{New: func() any {
	return &grassBuild{index: map[[2]int]int{}, models: map[string]int{}}
}}

// buildPatch merges the patch instances into skinned meshes in stage-local
// coordinates (0x466560), one per (model, object).
func (wo *worldObjects) buildPatch(p *world.GrassPatch, origin [2]float32) []grassPart {
	if !p.HasActor() {
		return nil
	}
	b := grassBuildPool.Get().(*grassBuild)
	defer grassBuildPool.Put(b)
	clear(b.index)
	clear(b.models)
	b.box = b.box[:0]
	n := 0 // groups in use, in first-seen order
	for _, in := range p.Instances {
		m := wo.grassModel(in.Model)
		if m == nil {
			continue
		}
		mi, ok := b.models[in.Model]
		if !ok {
			mi = len(b.models)
			b.models[in.Model] = mi
		}
		// 0x60BF40(yaw, tilt, 0): about Z, then about the yawed local Y axis
		// (M row 1) [C i55 Q5], column form RotZ(yaw)·RotY(tilt).
		mat := grassMatrix(in.Pos[0]-origin[0], in.Pos[1]-origin[1], in.Pos[2], in.Yaw, in.Tilt)
		for oi, o := range m.smo.Objects {
			if len(o.Vertices) == 0 || len(o.Triangles) == 0 {
				continue
			}
			k := [2]int{mi, oi}
			gi, ok := b.index[k]
			if !ok {
				if n == len(b.groups) {
					b.groups = append(b.groups, grassGroup{})
				}
				gi = n
				n++
				b.index[k] = gi
				g := &b.groups[gi]
				g.verts, g.idx, g.tex, g.diff = g.verts[:0], g.idx[:0], m.tex[oi], m.diff[oi]
				inf := float32(math.Inf(1))
				b.box = append(b.box, grassPart{min: [3]float32{inf, inf, inf}, max: [3]float32{-inf, -inf, -inf}})
			}
			g := &b.groups[gi]
			base := uint32(len(g.verts) / rendering.SkinnedVertexFloats)
			for _, v := range o.Vertices {
				pp := mat.Mul4x1(mgl32.Vec4{v.Position[0], v.Position[1], v.Position[2], 1})
				nn := mat.Mul4x1(mgl32.Vec4{v.Normal[0], v.Normal[1], v.Normal[2], 0})
				w0 := world.SwayWeight(v.Position[2], m.h)
				bx := &b.box[gi]
				for i := 0; i < 3; i++ {
					bx.min[i], bx.max[i] = min(bx.min[i], pp[i]), max(bx.max[i], pp[i])
				}
				bx.sway = max(bx.sway, float32(math.Abs(float64(1-w0))))
				g.verts = append(g.verts,
					pp[0], pp[1], pp[2], nn[0], nn[1], nn[2], v.UV[0], v.UV[1],
					0, 1, 0, 0, // bones
					w0, 1-w0, 0, 0, // weights
					pp[0], pp[1], pp[2], 0, 0, 0, 0, 0, 0, // pos1..3
					nn[0], nn[1], nn[2], 0, 0, 0, 0, 0, 0, // nrm1..3
				)
			}
			for _, t := range o.Triangles {
				g.idx = append(g.idx, base+uint32(t))
			}
		}
	}
	dev := wo.pv.stage.Scene.State.Device()
	var out []grassPart
	for gi := 0; gi < n; gi++ {
		g := &b.groups[gi]
		b.bytes = appendF32Bytes(b.bytes[:0], g.verts)
		var id platform.MeshID
		if k := len(wo.grassFree); k > 0 && len(g.idx) > 0 {
			id = wo.grassFree[k-1]
			wo.grassFree = wo.grassFree[:k-1]
			dev.UpdateMesh(id, b.bytes, g.idx)
		} else {
			id = dev.CreateMesh(b.bytes, rendering.SkinnedVertexLayout, g.idx, false)
		}
		bx := b.box[gi]
		out = append(out, grassPart{mesh: id, tex: g.tex, diff: g.diff, min: bx.min, max: bx.max, sway: bx.sway})
	}
	return out
}

// appendF32Bytes is f32Bytes into dst (the device copies the vertex data).
func appendF32Bytes(dst []byte, v []float32) []byte {
	dst = slices.Grow(dst, 4*len(v))
	for _, f := range v {
		dst = binary.LittleEndian.AppendUint32(dst, math.Float32bits(f))
	}
	return dst
}

// grassPlanes draws the visible patches with the shared wind palette.
func (wo *worldObjects) grassPlanes(out []rendering.RenderPlane) []rendering.RenderPlane {
	f := wo.grass
	if f == nil {
		return out
	}
	w := f.Wind()
	wo.grassPal[0], wo.grassPal[1] = animation.Identity.Mat4(), [16]float32(mgl32.Translate3D(w[0], w[1], w[2]))
	pal := wo.grassPal[:] // every patch shares the frame's wind palette
	wind := mgl32.Vec3{w[0], w[1], w[2]}.Len()
	cull := &wo.pv.cull
	for _, p := range f.Patches() {
		if !p.Visible {
			continue
		}
		for _, gp := range wo.grassMeshes[p] {
			if cull.on {
				e := gp.sway*wind*1.01 + 1
				if !cull.box([3]float32{gp.min[0] - e, gp.min[1] - e, gp.min[2] - e}, [3]float32{gp.max[0] + e, gp.max[1] + e, gp.max[2] + e}) {
					cull.grass++
					continue
				}
			}
			d := gp.diff
			d[3] *= float32(p.Alpha) / 255
			out = append(out, rendering.RenderPlane{
				Name: "grass", Type: rendering.PlaneActor, Mesh: gp.mesh, Model: mgl32.Ident4(),
				Diffuse: d, Tex0: gp.tex, Transparent: p.Translucent || d[3] < 0.99,
				AlphaTest: true, DoubleSided: true, Fog: rendering.FogLinear, Bones: pal,
			})
		}
	}
	return out
}

// grassMatrix is T · RotZ(yaw) · RotY(tilt), the 0x60BF40 rotation with roll 0.
func grassMatrix(x, y, z, yaw, tilt float32) mgl32.Mat4 {
	return mgl32.Translate3D(x, y, z).Mul4(mgl32.HomogRotate3DZ(yaw)).Mul4(mgl32.HomogRotate3DY(tilt))
}
