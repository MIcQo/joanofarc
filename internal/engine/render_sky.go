package engine

import (
	"path"
	"strings"

	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/physics"
)

// Per-frame inputs of the scene's sky bodies and texture effects
// (rendering/sky_bodies.go, resources/texteff.go):
//   - Scene.ClockMs is the game clock DAT_00A500BA, the time base of the
//     texture-effect matrices of 0x5FA360;
//   - Sky.Frozen is control mode 4 (RTS, DAT_00A5B9F8): 0x4A7980 and
//     0x4A7BA0 return at once;
//   - Sky.SunClear is the flare gate of 0x4A7BA0: no rain (0x41BF10(1)) and
//     the line of sight 0x4D30F0 from the eye to the sun point.
//
// 0x4D30F0 walks the sectors whose bounds the segment box meets
// (0x5EF610): a hit on the sector's static mesh (+0x38, pick 0x5D4A80)
// blocks; then every actor of the sector list that is not a unit (node
// type 0xB is skipped, so units never hide the sun) and whose world
// bounding radius (0x5ACC80) exceeds 200 (0x9CFCA0) and whose sphere the
// segment meets (0x60E3F0) is picked; an actor in the translucent mode
// (actor dword 0x3E, byte +0xF8, which 0x5AE590 writes: dis 0x4D32F9-
// 0x4D330E tests node +8 != 0xB and node +0xF8 == 0) is skipped too, so a
// camera-ghosted object never hides the sun. A rigid model blocks unless the hit
// triangle's material has RS mode 1 (alpha blended); a skinned model blocks
// by its collision shape (kind 0 always, 1 sphere, 2 box, 3 cylinder).
// The port tests the terrain, the static stage objects of the camera
// collision world (camera_collide.go) and the skinned structure models
// (segmentBlocked).

// syncSky hands the frame's clock, control mode and sun test to the scene.
func (pv *stagePreview) syncSky(e *Engine) {
	sc := pv.stage.Scene
	if e != nil && e.Clock != nil {
		sc.ClockMs = uint32(e.Clock.GameTimeMS)
	}
	ps := pv.play
	if ps == nil {
		sc.Sky.Frozen, sc.Sky.SunClear = false, nil
		return
	}
	sc.Sky.Frozen = ps.rts != nil && ps.rts.Active
	sc.Sky.SunClear = ps.sunClear
}

// sunClear is the 0x4A7BA0 gate after the depth test.
func (ps *playSession) sunClear(eye, sun [3]float32) bool {
	if ps.raining() {
		return false
	}
	cw := ps.camWorld
	if cw == nil {
		// No collision world (startPlay installs it): the depth test cannot
		// clear the sun, so the flare stays off rather than unoccluded.
		return false
	}
	if !cw.built {
		cw.build(cw.e)
	}
	return !cw.segmentBlocked(eye, sun)
}

// sunSightMinRadius is the actor radius 0x4D30F0 needs before it picks
// the actor (0x9CFCA0 = 200.0, strict).
const sunSightMinRadius float32 = 200

// segmentBlocked reports whether the segment a-b meets the terrain or a
// stage object (the scene pick of 0x4D30F0, see the file comment). It
// leaves the translucency list alone.
//   - A stage object listed translucent (isTranslucent) is never picked.
//   - A rigid stage object (boomMesh) is picked only when its actor radius
//     exceeds sunSightMinRadius and the segment meets its sphere; the pick
//     0x5D4A80 tests every triangle in order and reports the last one hit
//     (local_c = index + 1 for each hit), and the object blocks unless that
//     triangle's material has RS mode 1.
//   - A skinned structure model (skinnedBlocked) blocks by its collision
//     shape.
func (cw *cameraWorld) segmentBlocked(a, b [3]float32) bool {
	d := sub3f(b, a)
	if _, ok := cw.ground(a[0], a[1]); ok {
		l := len3f(d)
		n := int(l/boomTerrainStep) + 1
		for i := 0; i <= n; i++ {
			t := float32(i) / float32(n)
			if g, _ := cw.ground(a[0]+d[0]*t, a[1]+d[1]*t); a[2]+d[2]*t < g {
				return true
			}
		}
	}
	for i := range cw.meshes {
		m := &cw.meshes[i]
		if cw.isTranslucent(m.prop) || m.ar <= sunSightMinRadius || !segSphere(a, d, m.c, m.r) {
			continue
		}
		last := -1
		for j := range m.tris {
			if _, ok := segTri(a, d, &m.tris[j]); ok {
				last = j
			}
		}
		if last >= 0 && !m.tris[last].rs1 {
			return true
		}
	}
	return cw.skinnedBlocked(a, b)
}

// skinnedBlocked is the skinned-model branch of 0x4D30F0 (model type 7) for
// the structures of the combat world whose shown model is an .AM1 (the
// static .SMO props are boomMesh): the world radius 0x5ACC80 (model sphere
// radius, mesh.AM1.ModelSphere, times the scale) must exceed
// sunSightMinRadius and the segment meet that sphere (0x60E3F0); then the
// collision shape node +0xB8 decides: kind 0 blocks, a sphere, box or
// cylinder (0x6A0F90, 0x698970, 0x699EC0) blocks when the segment, taken
// into the node's frame, meets it. A removed structure has no node; one
// whose prop is listed translucent is skipped (actor dword 0x3E).
func (cw *cameraWorld) skinnedBlocked(a, b [3]float32) bool {
	cb := cw.ps.cb
	if cb == nil || cb.structs == nil || cw.e == nil || cw.e.FS == nil {
		return false
	}
	d := sub3f(b, a)
	ghost := cw.translucentStructs()
	for _, s := range cb.structs.All() {
		if s.Removed || ghost[s] {
			continue
		}
		c, r, ok := cw.skinnedSphere(s)
		if !ok {
			continue
		}
		scale := s.Scale
		if scale == 0 {
			scale = 1
		}
		pose := physics.Pose{Pos: cb.structLocal(s.Pos), Yaw: s.Yaw, Scale: scale}
		if r*scale <= sunSightMinRadius || !segSphere(a, d, pose.ToWorld(c), r*scale) {
			continue
		}
		// +0xB8 is 0 for a disabled collision and an open gate
		// (0x48D4B0(0)), as structProjectileHit reads it.
		if s.HitShape.Kind == physics.ShapeNone || s.CollisionOff ||
			s.Proto.Class == structure.ClassGate && s.State != structure.GateClosed {
			return true
		}
		if _, hit := physics.SweptSphere(physics.Solid{Shape: s.HitShape, Pose: pose}, a, b, 0); hit {
			return true
		}
	}
	return false
}

// isTranslucent reports .stg prop i in the translucent mode (the camera
// boom cast and the RTS volume of camera_collide.go list it), the
// actor[0x3E] != 0 of 0x4D30F0.
func (cw *cameraWorld) isTranslucent(i int) bool {
	return i >= 0 && i < len(cw.translucent) && cw.translucent[i]
}

// translucentStructs are the structures whose stage prop is listed
// translucent (nil when none is).
func (cw *cameraWorld) translucentStructs() map[*structure.Structure]bool {
	pv := cw.ps.pv
	if pv == nil || pv.objs == nil {
		return nil
	}
	var out map[*structure.Structure]bool
	for _, d := range pv.objs.structs {
		if cw.isTranslucent(d.pi) {
			if out == nil {
				out = map[*structure.Structure]bool{}
			}
			out[d.s] = true
		}
	}
	return out
}

// skinnedSphere is the model sphere of a structure's shown .AM1 model (the
// level model, as structFirstShowShape resolves it), cached by file; ok is
// false for a rigid or missing model.
func (cw *cameraWorld) skinnedSphere(s *structure.Structure) ([3]float32, float32, bool) {
	name := strings.TrimSpace(s.Model())
	if !strings.EqualFold(path.Ext(name), ".am1") {
		return [3]float32{}, 0, false
	}
	key := strings.ToLower(s.Proto.Dir + "/" + name)
	if cw.am1Spheres == nil {
		cw.am1Spheres = map[string][4]float32{}
	}
	sp, ok := cw.am1Spheres[key]
	if !ok {
		c, r, found := modelBoundSphere(cw.e.FS, s.Proto.Dir+"/"+name)
		if !found {
			c, r, found = modelBoundSphere(cw.e.FS, name)
		}
		sp = [4]float32{c[0], c[1], c[2], -1}
		if found {
			sp[3] = r
		}
		cw.am1Spheres[key] = sp
	}
	if sp[3] < 0 {
		return [3]float32{}, 0, false
	}
	return [3]float32{sp[0], sp[1], sp[2]}, sp[3], true
}
