package rendering

import (
	"math"
	"sort"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// SkinnedVertexFloats is the float count of one skinned GPU vertex:
// pos0(3) nrm0(3) uv(2) boneIdx(4) boneWgt(4) pos1..3(9) nrm1..3(9).
const SkinnedVertexFloats = 34

// SkinnedVertexLayout matches the skinned shader inputs (skinAttribDecl):
// influence 0 uses locations 0/1, influences 1-3 use 7-9 (positions) and
// 10-12 (normals).
var SkinnedVertexLayout = platform.VertexLayout{
	Stride: SkinnedVertexFloats * 4,
	Attrs: []platform.VertexAttr{
		{Location: 0, Components: 3, Offset: 0},
		{Location: 1, Components: 3, Offset: 12},
		{Location: 2, Components: 2, Offset: 24},
		{Location: 5, Components: 4, Offset: 32},
		{Location: 6, Components: 4, Offset: 48},
		{Location: 7, Components: 3, Offset: 64},
		{Location: 8, Components: 3, Offset: 76},
		{Location: 9, Components: 3, Offset: 88},
		{Location: 10, Components: 3, Offset: 100},
		{Location: 11, Components: 3, Offset: 112},
		{Location: 12, Components: 3, Offset: 124},
	},
}

// MaterialDiffuse returns the RGBA diffuse colour of a .SMO/.AM1 object from
// its colour blocks. The blocks are stored alpha-first (A, R, G, B): component
// 0 is 1.0 in every .AM1 block and in 7,877 of 8,076 .SMO blocks. Their order
// is ambient, diffuse, specular (+ emissive in .SMO, always black) [S]: the
// values are the 3ds Max defaults 0.588 / 0.588 / 0.898, and block 0 is black
// on 178 .AM1 objects that are visibly lit in game, so it cannot be diffuse.
// A zero diffuse falls back to white, and a zero alpha to opaque.
func MaterialDiffuse(diffuseARGB [4]float32) [4]float32 {
	d := [4]float32{diffuseARGB[1], diffuseARGB[2], diffuseARGB[3], diffuseARGB[0]}
	if d == ([4]float32{}) {
		return [4]float32{1, 1, 1, 1}
	}
	if d[3] <= 0 {
		d[3] = 1
	}
	return d
}

// Textured actors start with white material RGB. The light constants already
// supply ambient and diffuse colour. Applying the mesh export colour as well
// darkens the texture and turns the English poleman completely black.
// Preserve opacity and leave later animation and gameplay tints intact.
func actorDiffuse(d [4]float32, tex platform.TextureID) [4]float32 {
	if tex != 0 {
		d[0], d[1], d[2] = 1, 1, 1
	}
	return d
}

// SkinnedBuild is the GPU vertex data of one .AM1 object.
type SkinnedBuild struct {
	Vertices []float32 // SkinnedVertexFloats per vertex
	Indices  []uint32
	// Reduced counts vertices that had more than MaxGPUInfluences influences
	// (4 heaviest kept, weights renormalised).
	Reduced int
}

// BuildSkinnedVertices converts one .AM1 object into skinned GPU vertices.
func BuildSkinnedVertices(obj *resources.AM1Object) SkinnedBuild {
	b := SkinnedBuild{Vertices: make([]float32, 0, len(obj.Vertices)*SkinnedVertexFloats)}
	infl := make([]resources.AM1Influence, 0, 8)
	for _, v := range obj.Vertices {
		infl = append(infl[:0], v.Influences...)
		if len(infl) > MaxGPUInfluences {
			b.Reduced++
			sort.SliceStable(infl, func(i, j int) bool { return infl[i].Weight > infl[j].Weight })
			infl = infl[:MaxGPUInfluences]
			sum := float32(0)
			for _, in := range infl {
				sum += in.Weight
			}
			if sum > 0 {
				for i := range infl {
					infl[i].Weight /= sum
				}
			}
		}
		var slot [MaxGPUInfluences]resources.AM1Influence
		copy(slot[:], infl)
		vx := b.Vertices
		vx = append(vx, slot[0].Position[:]...)
		vx = append(vx, slot[0].Normal[:]...)
		vx = append(vx, v.UV[:]...)
		for i := range slot {
			vx = append(vx, float32(slot[i].Bone))
		}
		for i := range slot {
			vx = append(vx, slot[i].Weight) // unused slots: weight 0
		}
		for i := 1; i < MaxGPUInfluences; i++ {
			vx = append(vx, slot[i].Position[:]...)
		}
		for i := 1; i < MaxGPUInfluences; i++ {
			vx = append(vx, slot[i].Normal[:]...)
		}
		b.Vertices = vx
	}
	b.Indices = make([]uint32, len(obj.Triangles))
	for i, ix := range obj.Triangles {
		b.Indices[i] = uint32(ix)
	}
	return b
}

// SkinnedMesh is a skinned model uploaded to the GPU: one mesh per object.
type SkinnedMesh struct {
	Parts   []SkinnedPart
	Bones   int
	Reduced int // vertices reduced to MaxGPUInfluences
	// MaxOffset is the largest bone-local influence offset and MaxWeight the
	// largest per-vertex weight sum: a skinned vertex lies within
	// MaxWeight * (|bone translation| + boneScale * MaxOffset) of the model
	// origin (Reach).
	MaxOffset, MaxWeight float32
	// MaxBone is the largest influence bone index (-1: none).
	MaxBone int
}

// Reach bounds the distance of every skinned vertex from the model origin
// when no bone of the palette sits farther than boneReach from it and no bone
// matrix scales by more than boneScale.
func (sm *SkinnedMesh) Reach(boneReach, boneScale float32) float32 {
	return max(sm.MaxWeight, 1) * (boneReach + boneScale*sm.MaxOffset)
}

// SkinnedPart is one uploaded .AM1 object.
type SkinnedPart struct {
	Mesh        platform.MeshID
	Tex0        platform.TextureID
	Diffuse     [4]float32
	Transparent bool
}

// UploadSkinnedModel uploads every object of m. The scene owns the meshes
// (and resolveTex the textures; it may be nil).
func UploadSkinnedModel(dev platform.RenderDevice, scene *Scene, m *resources.SkinnedModel, resolveTex func(name string, extraDirs ...string) platform.TextureID) *SkinnedMesh {
	sm := &SkinnedMesh{Bones: m.Mesh.Bones, MaxBone: -1}
	texIDs := make([]platform.TextureID, len(m.Mesh.Textures))
	for i, t := range m.Mesh.Textures {
		if len(t.Embedded) > 0 {
			if dec, err := resources.DecodeImageBytes(t.Embedded); err == nil {
				id := UploadTexture(dev, dec, false, false)
				scene.TrackTexture(id)
				texIDs[i] = id
				continue
			}
		}
		if t.Name != "" && resolveTex != nil {
			texIDs[i] = resolveTex(t.Name, "TEXTURE/UNIT", "TEXTURE/ITEM", "TEXTURE", "unit", "item")
		}
	}
	for oi := range m.Mesh.Objects {
		obj := &m.Mesh.Objects[oi]
		if len(obj.Vertices) == 0 || len(obj.Triangles) == 0 {
			continue
		}
		for vi := range obj.Vertices {
			var w float32
			for _, in := range obj.Vertices[vi].Influences {
				w += float32(math.Abs(float64(in.Weight)))
				sm.MaxOffset = max(sm.MaxOffset, vec3Len(in.Position))
				sm.MaxBone = max(sm.MaxBone, int(in.Bone))
			}
			sm.MaxWeight = max(sm.MaxWeight, w)
		}
		b := BuildSkinnedVertices(obj)
		sm.Reduced += b.Reduced
		id := dev.CreateMesh(floatsToBytes(b.Vertices), SkinnedVertexLayout, b.Indices, false)
		scene.TrackMesh(id)
		part := SkinnedPart{Mesh: id, Diffuse: MaterialDiffuse(obj.Colors[1])}
		if obj.TextureIndex >= 0 && int(obj.TextureIndex) < len(texIDs) {
			part.Tex0 = texIDs[obj.TextureIndex]
		}
		part.Diffuse = actorDiffuse(part.Diffuse, part.Tex0)
		part.Transparent = part.Diffuse[3] < 0.99
		sm.Parts = append(sm.Parts, part)
	}
	return sm
}

// RigidMesh is an uploaded .SMO drawn as an actor part, e.g. a weapon
// attached to a bone (S05 §3c: item.res AttachBoneName).
type RigidMesh struct {
	planes []RenderPlane
	// Radius is the largest vertex distance from the model origin.
	Radius float32
}

// UploadRigidModel uploads smo as actor planes; the scene owns the meshes.
func UploadRigidModel(dev platform.RenderDevice, scene *Scene, smo *resources.SMO, resolveTex func(name string, extraDirs ...string) platform.TextureID) *RigidMesh {
	planes := uploadSMOPlanes(dev, scene, smo, mgl32.Ident4(), PlaneActor, resolveTex)
	for i, p := range planes {
		planes[i].Diffuse = actorDiffuse(p.Diffuse, p.Tex0)
	}
	return &RigidMesh{planes: planes, Radius: SMORadius(smo)}
}

// SMORadius is the largest vertex distance of smo from its origin.
func SMORadius(smo *resources.SMO) float32 {
	var r float32
	for oi := range smo.Objects {
		for _, v := range smo.Objects[oi].Vertices {
			r = max(r, vec3Len(v.Position))
		}
	}
	return r
}

func vec3Len(v [3]float32) float32 {
	return float32(math.Sqrt(float64(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])))
}

// Planes returns the mesh's planes placed at model.
func (rm *RigidMesh) Planes(name string, model mgl32.Mat4) []RenderPlane {
	return rm.AppendPlanes(make([]RenderPlane, 0, len(rm.planes)), name, model)
}

// AppendPlanes appends the Planes of the mesh to out.
func (rm *RigidMesh) AppendPlanes(out []RenderPlane, name string, model mgl32.Mat4) []RenderPlane {
	for _, p := range rm.planes {
		p.Name, p.Model = name, model
		out = append(out, p)
	}
	return out
}

// Planes returns the actor planes of the mesh at model with the bone palette
// bones (one column-major matrix per mesh bone), ready for Scene.Actors.
func (sm *SkinnedMesh) Planes(name string, model mgl32.Mat4, bones [][16]float32) []RenderPlane {
	return sm.AppendPlanes(make([]RenderPlane, 0, len(sm.Parts)), name, model, bones)
}

// AppendPlanes appends the Planes of the mesh to out (no allocation once out
// has room; the per-frame actor list reuses its backing array).
func (sm *SkinnedMesh) AppendPlanes(out []RenderPlane, name string, model mgl32.Mat4, bones [][16]float32) []RenderPlane {
	for _, p := range sm.Parts {
		out = append(out, RenderPlane{
			Name:        name,
			Type:        PlaneActor,
			Mesh:        p.Mesh,
			Model:       model,
			Diffuse:     p.Diffuse,
			Tex0:        p.Tex0,
			Transparent: p.Transparent,
			AlphaTest:   true,
			Fog:         FogLinear,
			Bones:       bones,
		})
	}
	return out
}
