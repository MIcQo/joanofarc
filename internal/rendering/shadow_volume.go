package rendering

import (
	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// Stencil shadow volumes of the actors (i70 Q1: 0x5EE1D0 -> 0x5F1CC0 ->
// 0x5E3040). Only the stage's directional weather light casts (0x4A5020 is
// the only writer of the light's cast flag +0x54). An actor casts either a
// dynamic volume extruded on the CPU from its animated #S silhouette mesh or
// its pre-built #V volume.

const (
	// ShadowDynamicDist is the dynamic #S volume distance (0x9CF778).
	ShadowDynamicDist float32 = 1000
	// ShadowStaticDist is the static #V volume distance (0x9CFB6C).
	ShadowStaticDist float32 = 2000
	// ShadowSphereScale widens the caster's bounding sphere for the frustum
	// test of 0x5F1CC0 (0x9CF798).
	ShadowSphereScale float32 = 3
	// ShadowExtrude is the base extrusion length of the silhouette edges
	// (0x9D7280); 0x5E3040 adds the caster's ShadowCaster.Extra to it
	// (fld 0x9D7280; fadds 0x28(%ebp) at 0x5E32C6).
	ShadowExtrude float32 = 300
	// shadowFaceEps is the light-facing threshold of 0x5E3040 (double
	// 0x9D9748): a triangle with N . dir below it faces the light.
	shadowFaceEps = 1e-7
	// ShadowStencilRef is the stencil value of every drawn scene pixel and
	// the reference of the shadow quad: 1 << (bits - 1) for the 8-bit stencil
	// (0x5EE1D0 quad, 0x5EBAC0 REPLACE before the sector draw).
	ShadowStencilRef int32 = 128
	// ShadowHeightGate is the default caster height gate of 0x5F1CC0: the
	// actor frame z may sit at most this far above the camera pivot z.
	ShadowHeightGate float32 = 100
	// ShadowHeightGateOpen is the gate when the body's walk polygon has flag
	// +4 == 0; a polygon with the flag set uses 0.
	ShadowHeightGateOpen float32 = 300
)

// ShadowCaster is the shadow data of one actor, carried by the first plane of
// the actor (RenderPlane.Shadow). The plane's Model is the actor frame and
// its Bones the palette the silhouette is skinned with.
type ShadowCaster struct {
	// Silhouette is the #S mesh (nil: none); Volume the meshes of the #V
	// .SMO (empty: none).
	Silhouette *SilhouetteMesh
	Volume     []platform.MeshID
	// Sphere is the actor's world bounding sphere (centre, radius).
	Sphere [4]float32
	// Hero marks the controlled unit (DAT_00A5B9E8): shadow level 2 gives
	// it, and only it, the dynamic volume.
	Hero bool
	// HeightGate is the 0x5F1CC0 height limit (ShadowHeightGate, or
	// ShadowHeightGateOpen / 0 from the body's walk polygon).
	HeightGate float32
	// Extra is the extrusion length 0x5F1CC0 adds to ShadowExtrude
	// (0x5F1F94..0x5F1FBF): radius (+0x40) plus centre z (+0x3C) of the
	// bounding sphere of the actor model's mesh object (model +0xC), 0 when
	// the model has no object (ShadowSphereExtra).
	Extra float32
}

// ShadowSphereExtra is Extra for a skinned (.AM1) actor model: the model
// loader 0x5C0EF0 copies the sphere of the AM1 skeleton object (0x5C53B0)
// that the version 500 reader 0x5DC420 reads from the file header (the
// 16 bytes after the counts, the radius halved: fdivs 2.0), so the term is
// sphere z + sphere radius / 2, summed in float.
func ShadowSphereExtra(sphere [4]float32) float32 {
	return sphere[3]/2 + sphere[2]
}

// ShadowFrame is the per-frame caster state the engine hands to the scene.
type ShadowFrame struct {
	// RTS is control mode 4 (DAT_00A5B9F8): no height gate.
	RTS bool
	// CutOverride is mission 1 with a cut-scene running (DAT_00A58FA7 == 1,
	// DAT_00A5D384 != 0, 8-bit stencil > 3): every caster may take the
	// dynamic volume.
	CutOverride bool
}

// silVert is one skinned vertex of a silhouette mesh.
type silVert struct {
	n    int
	bone [MaxGPUInfluences]int32
	w    [MaxGPUInfluences]float32
	pos  [MaxGPUInfluences][3]float32
}

// SilhouetteMesh is a #S mesh kept on the CPU: 0x5E3040 extrudes it every
// frame from the current skinned positions.
type SilhouetteMesh struct {
	verts []silVert
	tris  []uint32 // welded indices
	// scratch of the per-frame build
	skinned []mgl32.Vec3
	vol     ShadowVolume
}

// NewSilhouetteMesh keeps the first object of a #S mesh (every shipped #S
// .AM1 has one). The weld map of 0x5E3040 (mesh +0x108) maps a vertex to the
// first earlier vertex with a bit-identical position. [PORT] the positions
// are compared through their skin inputs (bones, weights, bone-local
// positions): equal inputs give bit-identical skinned positions in every
// frame, which is what the original's first-frame compare finds for the split
// UV seams of the exported mesh.
func NewSilhouetteMesh(m *resources.AM1) *SilhouetteMesh {
	if m == nil || len(m.Objects) == 0 {
		return nil
	}
	obj := &m.Objects[0]
	if len(obj.Vertices) < 3 || len(obj.Triangles) < 3 {
		return nil
	}
	sm := &SilhouetteMesh{verts: make([]silVert, len(obj.Vertices))}
	for i, v := range obj.Vertices {
		sv := &sm.verts[i]
		for _, in := range v.Influences {
			if sv.n == MaxGPUInfluences {
				break
			}
			sv.bone[sv.n], sv.w[sv.n], sv.pos[sv.n] = in.Bone, in.Weight, in.Position
			sv.n++
		}
	}
	weld := make([]uint32, len(sm.verts))
	first := make(map[silVert]uint32, len(sm.verts))
	for i, v := range sm.verts {
		if j, ok := first[v]; ok {
			weld[i] = j
			continue
		}
		first[v] = uint32(i)
		weld[i] = uint32(i)
	}
	n := len(obj.Triangles) / 3 * 3
	sm.tris = make([]uint32, n)
	for i := 0; i < n; i++ {
		ix := int(obj.Triangles[i])
		if ix >= len(weld) {
			return nil
		}
		sm.tris[i] = weld[ix]
	}
	return sm
}

// skin evaluates the model-space positions with the bone palette (the same
// blend as the skinned vertex shader: sum of w * bone * position).
func (sm *SilhouetteMesh) skin(bones [][16]float32) []mgl32.Vec3 {
	if cap(sm.skinned) < len(sm.verts) {
		sm.skinned = make([]mgl32.Vec3, len(sm.verts))
	}
	out := sm.skinned[:len(sm.verts)]
	for i := range sm.verts {
		v := &sm.verts[i]
		var p mgl32.Vec3
		for k := 0; k < v.n; k++ {
			b := int(v.bone[k])
			if b < 0 || b >= len(bones) {
				continue
			}
			m := mgl32.Mat4(bones[b])
			q := m.Mul4x1(mgl32.Vec4{v.pos[k][0], v.pos[k][1], v.pos[k][2], 1})
			p = p.Add(q.Vec3().Mul(v.w[k]))
		}
		out[i] = p
	}
	return out
}

// ShadowVolume is the vertex and index output of one silhouette extrusion.
type ShadowVolume struct {
	Positions []mgl32.Vec3
	Indices   []uint32
	edges     map[[2]uint32]struct{}
	edgeList  [][2]uint32
}

// BuildShadowVolume is the extrusion of 0x5E3040 for a directional or point
// light: dir is the light direction in the mesh's space, pos the n vertex
// positions and tris the welded triangle list. A triangle (a, b, c) with
// distinct indices whose normal (b - a) x (c - b) has dot(N, dir) below 1e-7
// faces the light: it is emitted unchanged (front cap) and its edges are
// toggled into the edge set stored reversed (a->b as (b, a); an edge present
// in either orientation is removed). Every remaining edge (p, q) adds the
// side triangles (p, q, p+V) and (q, q+V, p+V), V = vertex count; vertex
// i >= V is source i - V moved by dir * extrude. No back cap.
func BuildShadowVolume(pos []mgl32.Vec3, tris []uint32, dir mgl32.Vec3, extrude float32, out *ShadowVolume) {
	nv := uint32(len(pos))
	out.Indices = out.Indices[:0]
	if out.edges == nil {
		out.edges = map[[2]uint32]struct{}{}
	}
	clear(out.edges)
	out.edgeList = out.edgeList[:0]
	for t := 0; t+2 < len(tris); t += 3 {
		a, b, c := tris[t], tris[t+1], tris[t+2]
		if a == b || b == c || a == c || a >= nv || b >= nv || c >= nv {
			continue
		}
		n := pos[b].Sub(pos[a]).Cross(pos[c].Sub(pos[b]))
		if float64(n.Dot(dir)) >= shadowFaceEps {
			continue
		}
		out.Indices = append(out.Indices, a, b, c)
		for _, e := range [3][2]uint32{{b, a}, {c, b}, {a, c}} {
			if _, ok := out.edges[e]; ok {
				delete(out.edges, e)
				continue
			}
			if _, ok := out.edges[[2]uint32{e[1], e[0]}]; ok {
				delete(out.edges, [2]uint32{e[1], e[0]})
				continue
			}
			out.edges[e] = struct{}{}
			out.edgeList = append(out.edgeList, e)
		}
	}
	// The side triangles follow the first insertion of each edge (the
	// original walks its sorted set 0x5E2C80; the order does not change the
	// stencil count).
	for _, e := range out.edgeList {
		if _, ok := out.edges[e]; !ok {
			continue
		}
		delete(out.edges, e) // an edge toggled back in is listed twice
		p, q := e[0], e[1]
		out.Indices = append(out.Indices, p, q, p+nv, q, q+nv, p+nv)
	}
	out.Positions = out.Positions[:0]
	out.Positions = append(out.Positions, pos...)
	off := dir.Mul(extrude)
	for _, p := range pos {
		out.Positions = append(out.Positions, p.Add(off))
	}
}

// shadowVolumeLayout is the position-only vertex layout of the volumes.
var shadowVolumeLayout = platform.VertexLayout{
	Stride: 12,
	Attrs:  []platform.VertexAttr{{Location: 0, Components: 3, Offset: 0}},
}

// shadowCasterMode is the volume 0x5F1CC0 draws for one caster.
type shadowCasterMode uint8

const (
	shadowNone shadowCasterMode = iota
	shadowDynamic
	shadowStatic
)

// selectShadowMode is the caster choice of 0x5F1CC0: the height gate (RTS
// mode, or actor z - pivot z <= HeightGate), then the dynamic #S volume
// within ShadowDynamicDist at shadow level 3 (level 2: the hero only) or under
// the mission 1 cut-scene override at any distance, else the static #V
// volume within ShadowStaticDist. d is the distance from the actor frame to
// the camera pivot (view +0xA4).
func selectShadowMode(c *ShadowCaster, level int, f ShadowFrame, actor, pivot mgl32.Vec3) shadowCasterMode {
	if !f.RTS && actor[2]-pivot[2] > c.HeightGate {
		return shadowNone
	}
	d := actor.Sub(pivot).Len()
	dynamic := false
	if d > ShadowDynamicDist || (level != 3 && (level != 2 || !c.Hero)) {
		dynamic = f.CutOverride
	} else {
		dynamic = true
	}
	if dynamic && c.Silhouette != nil {
		return shadowDynamic
	}
	if d <= ShadowStaticDist && len(c.Volume) > 0 {
		return shadowStatic
	}
	return shadowNone
}

// lightDirLocal takes the world light direction into the actor frame's space
// with the inverse frame matrix (0x5E320F..0x5E3299).
func lightDirLocal(model mgl32.Mat4, dir mgl32.Vec3) mgl32.Vec3 {
	inv := model.Inv()
	return inv.Mul4x1(dir.Vec4(0)).Vec3()
}

// shadowLightDir is the travel direction of the directional weather light:
// the opposite of the port's surface-to-sun vector SunDirection, so the
// volumes fall away from the lit sides the shading shows.
func shadowLightDir(light ActiveLightState) (mgl32.Vec3, bool) {
	d := mgl32.Vec3(light.SunDirection).Mul(-1)
	if !light.ShadowLight || d.Len() < 1e-6 {
		return mgl32.Vec3{}, false
	}
	return d.Normalize(), true
}

// dynamicShadowMesh uploads the vertex positions and indices of a built
// volume into the i-th pooled dynamic mesh of the frame.
func (s *Scene) dynamicShadowMesh(i int, v *ShadowVolume, scratch *[]float32) platform.MeshID {
	dev := s.State.Device()
	f := (*scratch)[:0]
	for _, p := range v.Positions {
		f = append(f, p[0], p[1], p[2])
	}
	*scratch = f
	b := floatsToBytes(f)
	if i < len(s.shadowDyn) {
		dev.UpdateMesh(s.shadowDyn[i], b, v.Indices)
		return s.shadowDyn[i]
	}
	id := dev.CreateMesh(b, shadowVolumeLayout, v.Indices, true)
	s.TrackMesh(id)
	s.shadowDyn = append(s.shadowDyn, id)
	return id
}

// shadowCasterVisible is the bounding sphere test of 0x5F1CC0 with the
// radius scaled by ShadowSphereScale.
func shadowCasterVisible(fr Frustum, c *ShadowCaster) bool {
	if c.Sphere[3] <= 0 {
		return true
	}
	return fr.IntersectsSphere([3]float32{c.Sphere[0], c.Sphere[1], c.Sphere[2]}, c.Sphere[3]*ShadowSphereScale)
}

// UploadShadowVolume uploads the objects of a #V .SMO (a closed volume,
// the same for every light) as position-only meshes; the scene owns them.
func UploadShadowVolume(dev platform.RenderDevice, scene *Scene, smo *resources.SMO) []platform.MeshID {
	if smo == nil {
		return nil
	}
	var out []platform.MeshID
	for oi := range smo.Objects {
		obj := &smo.Objects[oi]
		if len(obj.Vertices) == 0 || len(obj.Triangles) < 3 {
			continue
		}
		f := make([]float32, 0, 3*len(obj.Vertices))
		for _, v := range obj.Vertices {
			f = append(f, v.Position[0], v.Position[1], v.Position[2])
		}
		idx := make([]uint32, len(obj.Triangles)/3*3)
		for i := range idx {
			idx[i] = uint32(obj.Triangles[i])
		}
		id := dev.CreateMesh(floatsToBytes(f), shadowVolumeLayout, idx, false)
		scene.TrackMesh(id)
		out = append(out, id)
	}
	return out
}
