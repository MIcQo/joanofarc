package engine

import (
	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/rendering"
)

// View-frustum culling of the per-frame actor planes (units, weapons,
// structures, skinned props, grass patches), done before the bone poses are
// sampled. Every bound is conservative (built from the model's vertex radius
// and the animation library's bone reach), and only the four side planes of
// the frame's camera are tested, so a culled object would have drawn no pixel:
// the frame is unchanged, minus the draw calls.

// viewCull is the frame's side-plane frustum and the culled counts.
type viewCull struct {
	on bool
	f  rendering.Frustum
	// cam is the frame's camera (zero when the refresh had none).
	cam    rendering.Camera
	hasCam bool
	// Culled counts of the last refresh.
	units, structures, props, grass int
}

// reset arms the cull for a frame drawn with cam into a winW x winH target
// (on false: cull nothing).
func (c *viewCull) reset(on bool, cam rendering.Camera, winW, winH int) {
	*c = viewCull{on: on, cam: cam, hasCam: on}
	if on {
		c.f = cam.SideFrustum(winW, winH)
	}
}

// camera returns the frame's camera; without one (a refresh not tied to a
// camera) the preview's pose stands in.
func (c *viewCull) camera(pv *stagePreview) rendering.Camera {
	if c != nil && c.hasCam {
		return c.cam
	}
	return rendering.NewCamera(pv.pose, 0, 0)
}

// sphere reports whether a sphere may be visible.
func (c *viewCull) sphere(center [3]float32, r float32) bool {
	return c == nil || !c.on || c.f.IntersectsSphere(center, r)
}

// matScale bounds the linear scale of m (its largest column length; exact
// for rotation times uniform scale).
func matScale(m mgl32.Mat4) float32 {
	var s float32
	for c := 0; c < 3; c++ {
		v := mgl32.Vec3{m[4*c], m[4*c+1], m[4*c+2]}
		s = max(s, v.Len())
	}
	return s
}

func matPos(m mgl32.Mat4) [3]float32 { return [3]float32{m[12], m[13], m[14]} }

// cullRadius widens a bound against float rounding.
func cullRadius(r float32) float32 { return r*1.01 + 1 }

// reach bounds the distance of the weapon's vertices from its attach point
// under a bone matrix of scale boneScale.
func (w *weaponModel) reach(boneScale float32) float32 {
	switch {
	case w == nil:
		return 0
	case w.rigid != nil:
		return w.rigid.Radius * boneScale
	case w.skinned != nil:
		return w.skinned.Reach(0, 1) * boneScale // identity rest palette
	}
	return 0
}

// actorRadius bounds a unit and its attached weapons around its model
// origin; ok is false when the animation has no bound.
func (a *missionActor) actorRadius() (float32, bool) {
	r, s, ok := a.anim.Reach()
	if !ok || a.mesh == nil {
		return 0, false
	}
	rad := a.mesh.Reach(r, s)
	for _, w := range a.weapons {
		rad = max(rad, r+w.mesh.reach(s))
	}
	return cullRadius(rad * matScale(a.model)), true
}

// unit reports whether unit a may be visible this frame; a cull is counted.
func (c *viewCull) unit(a *missionActor) bool {
	if c == nil || !c.on {
		return true
	}
	rad, ok := a.actorRadius()
	if !ok || c.sphere(matPos(a.model), rad) {
		return true
	}
	c.units++
	return false
}

// modelRadius bounds model m drawn at mat (skinned models with their clip
// library anim, else the identity rest palette); ok false: no bound.
func modelRadius(m *weaponModel, anim *structAnim, mat mgl32.Mat4) (float32, bool) {
	var r float32
	switch {
	case m == nil:
		return 0, false
	case m.skinned != nil && anim != nil:
		br, ok := anim.lib.Reach()
		if !ok {
			return 0, false
		}
		r = m.skinned.Reach(br, anim.lib.BoneScale())
	default:
		r = m.reach(1)
	}
	return cullRadius(r * matScale(mat)), true
}

// model reports whether model m at mat may be visible; n counts a cull.
func (c *viewCull) model(m *weaponModel, anim *structAnim, mat mgl32.Mat4, n *int) bool {
	if c == nil || !c.on {
		return true
	}
	r, ok := modelRadius(m, anim, mat)
	if !ok || c.sphere(matPos(mat), r) {
		return true
	}
	*n++
	return false
}

// box reports whether an axis-aligned box may be visible.
func (c *viewCull) box(min, max [3]float32) bool {
	return c == nil || !c.on || c.f.IntersectsAABB(min, max)
}
