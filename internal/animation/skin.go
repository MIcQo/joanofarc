package animation

import (
	"math"
	"strings"

	"joanofarc/internal/resources"
)

// Palette converts a pose (indexed by rig bone) into the GL bone palette
// consumed by rendering.RenderPlane.Bones: one column-major mat4 per bone.
// out is reused when it has the right length.
func Palette(pose []Affine, out [][16]float32) [][16]float32 {
	if len(out) != len(pose) {
		out = make([][16]float32, len(pose))
	}
	for i := range pose {
		out[i] = pose[i].Mat4()
	}
	return out
}

// SkinnedObject holds the CPU-skinned positions and normals of one .AM1 object.
type SkinnedObject struct {
	Positions [][3]float32
	Normals   [][3]float32
}

// SkinCPU skins every vertex exactly: p = Σ wᵢ·(Mᵢ·pᵢ), n = normalize(Σ wᵢ·Rᵢ·nᵢ)
// over all influences (up to 7), with pose indexed by mesh bone. This is the
// parity reference for the GPU path, which keeps the 4 heaviest influences.
func SkinCPU(m *resources.AM1, pose []Affine) []SkinnedObject {
	out := make([]SkinnedObject, len(m.Objects))
	for oi := range m.Objects {
		obj := &m.Objects[oi]
		so := SkinnedObject{Positions: make([][3]float32, len(obj.Vertices)), Normals: make([][3]float32, len(obj.Vertices))}
		for vi := range obj.Vertices {
			var p, n [3]float32
			for _, in := range obj.Vertices[vi].Influences {
				mtx := &pose[in.Bone]
				bp := mtx.Apply(in.Position)
				bn := mtx.ApplyDir(in.Normal)
				for k := 0; k < 3; k++ {
					p[k] = float32(in.Weight*bp[k]) + p[k]
					n[k] = float32(in.Weight*bn[k]) + n[k]
				}
			}
			if l := float32(math.Sqrt(float64(float32(n[0]*n[0]) + float32(n[1]*n[1]) + float32(n[2]*n[2])))); l > 0 {
				n = [3]float32{n[0] / l, n[1] / l, n[2] / l}
			}
			so.Positions[vi], so.Normals[vi] = p, n
		}
		out[oi] = so
	}
	return out
}

// Attachment returns the model-space transform of the named bone in pose
// (item.res AttachBoneName such as "bip01 R Hand", or a named node of a
// siege model such as "cannon"). "NONE" and unknown names report false.
// An attached item is drawn with actorModel · Attachment.
func Attachment(rig *Rig, pose []Affine, boneName string) (Affine, bool) {
	if boneName == "" || equalFoldTrim(boneName, "none") {
		return Affine{}, false
	}
	i, ok := rig.Skeleton.BoneIndex(boneName)
	if !ok || i >= len(pose) {
		return Affine{}, false
	}
	return pose[i], true
}

func equalFoldTrim(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}
