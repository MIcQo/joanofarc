package engine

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
// segment meets (0x60E3F0) is picked: a rigid model blocks unless the hit
// triangle's material has RS mode 1 (alpha blended); a skinned model blocks
// by its collision shape (kind 0 always, 1 sphere, 2 box, 3 cylinder).
// The port tests the terrain and the stage objects of the camera collision
// world (camera_collide.go) with the radius gate (boomMesh.ar).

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
// static stage mesh (the scene pick of 0x4D30F0, see the file comment). It
// leaves the translucency list alone.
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
		if m.ar <= sunSightMinRadius || !segSphere(a, d, m.c, m.r) {
			continue
		}
		for j := range m.tris {
			if t, ok := segTri(a, d, &m.tris[j]); ok && t <= 1 {
				return true
			}
		}
	}
	return false
}
