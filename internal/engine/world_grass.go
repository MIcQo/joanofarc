package engine

import (
	"path"
	"strings"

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
}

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
	live := map[*world.GrassPatch]bool{}
	for _, p := range f.Patches() {
		live[p] = true
		if _, ok := wo.grassMeshes[p]; !ok {
			wo.grassMeshes[p] = wo.buildPatch(p, o)
		}
	}
	dev := wo.pv.stage.Scene.State.Device()
	for p, parts := range wo.grassMeshes {
		if !live[p] {
			for _, gp := range parts {
				dev.DeleteMesh(gp.mesh)
			}
			delete(wo.grassMeshes, p)
		}
	}
}

// buildPatch merges the patch instances into skinned meshes in stage-local
// coordinates (0x466560), one per (model, object).
func (wo *worldObjects) buildPatch(p *world.GrassPatch, origin [2]float32) []grassPart {
	if !p.HasActor() {
		return nil
	}
	type group struct {
		verts []float32
		idx   []uint32
		tex   platform.TextureID
		diff  [4]float32
	}
	groups := map[[2]int]*group{}
	var order [][2]int
	modelIdx := map[string]int{}
	for _, in := range p.Instances {
		m := wo.grassModel(in.Model)
		if m == nil {
			continue
		}
		mi, ok := modelIdx[in.Model]
		if !ok {
			mi = len(modelIdx)
			modelIdx[in.Model] = mi
		}
		// 0x60BF40(yaw, tilt) [S: about Z, then the local X axis].
		mat := mgl32.Translate3D(in.Pos[0]-origin[0], in.Pos[1]-origin[1], in.Pos[2]).
			Mul4(mgl32.HomogRotate3DZ(in.Yaw)).Mul4(mgl32.HomogRotate3DX(in.Tilt))
		for oi, o := range m.smo.Objects {
			if len(o.Vertices) == 0 || len(o.Triangles) == 0 {
				continue
			}
			k := [2]int{mi, oi}
			g := groups[k]
			if g == nil {
				g = &group{tex: m.tex[oi], diff: m.diff[oi]}
				groups[k] = g
				order = append(order, k)
			}
			base := uint32(len(g.verts) / rendering.SkinnedVertexFloats)
			for _, v := range o.Vertices {
				pp := mat.Mul4x1(mgl32.Vec4{v.Position[0], v.Position[1], v.Position[2], 1})
				nn := mat.Mul4x1(mgl32.Vec4{v.Normal[0], v.Normal[1], v.Normal[2], 0})
				w0 := world.SwayWeight(v.Position[2], m.h)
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
	for _, k := range order {
		g := groups[k]
		id := dev.CreateMesh(f32Bytes(g.verts), rendering.SkinnedVertexLayout, g.idx, false)
		out = append(out, grassPart{mesh: id, tex: g.tex, diff: g.diff})
	}
	return out
}

// grassPlanes draws the visible patches with the shared wind palette.
func (wo *worldObjects) grassPlanes(out []rendering.RenderPlane) []rendering.RenderPlane {
	f := wo.grass
	if f == nil {
		return out
	}
	w := f.Wind()
	pal := [][16]float32{animation.Identity.Mat4(), [16]float32(mgl32.Translate3D(w[0], w[1], w[2]))}
	for _, p := range f.Patches() {
		if !p.Visible {
			continue
		}
		for _, gp := range wo.grassMeshes[p] {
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
