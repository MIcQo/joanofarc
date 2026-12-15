package engine

import (
	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/input"
	"joanofarc/internal/rendering"
)

// RTS camera validity probe 0x453930 (h4 sec 2.4; FACTS "RTS validity probe
// 0x453930 corners"). The candidate pose becomes the renderer camera
// (0x6140A0 save, 0x614040 set, 0x6141A0 rebuild); for the four screen
// corners (0, 0), (0, H-1), (W-1, 0), (W-1, H-1) the pick ray 0x6154D0 runs
// from the near (+0x44) to the far (+0x48) clip point. A corner passes when
//   - its ray meets world geometry that has a collision shape (0x5EF610
//     node list, 0x60DFD0 box test, node +0x38, 0x5D4A80 ray test): the
//     port's camera collision world (terrain grid and static stage meshes);
//   - the point of the ray's line at z = the pose's pivot z (0x60E6A0 line
//     parameter, not clamped to the segment; 0x60DE40 point) passes the
//     minimap test 0x717910.
// The first failing corner returns 0; all four pass returns 1. The RTS far
// clip is the view distance 8000.0 the entry 0x43F940 sets (+0x4C -> +0x48).

// rtsProbeCorners lists the four pixel corners in the original's order
// (dis 0x45393F-0x4539B6).
func rtsProbeCorners(w, h int) [4][2]float32 {
	x1, y1 := float32(w-1), float32(h-1)
	return [4][2]float32{{0, 0}, {0, y1}, {x1, 0}, {x1, y1}}
}

// pickRay is 0x6154D0 for the pixel (px, py) of a w x h view: the near and
// far clip points of the ray through it. The pixel maps to NDC as
// (px - w/2) / (w/2), as the original.
func pickRay(cam rendering.Camera, px, py float32, w, h int) (a, b [3]float32, ok bool) {
	inv := cam.ViewProj().Inv()
	hw, hh := float32(w)/2, float32(h)/2
	nx, ny := (px-hw)/hw, -(py-hh)/hh
	near := inv.Mul4x1(mgl32.Vec4{nx, ny, -1, 1})
	far := inv.Mul4x1(mgl32.Vec4{nx, ny, 1, 1})
	if near[3] == 0 || far[3] == 0 {
		return a, b, false
	}
	n, f := near.Vec3().Mul(1/near[3]), far.Vec3().Mul(1/far[3])
	return [3]float32{n[0], n[1], n[2]}, [3]float32{f[0], f[1], f[2]}, true
}

// rtsProbe is 0x453930 for the candidate pose p (installed as Camera.Valid).
func (ps *playSession) rtsProbe(p input.Pose) bool {
	cw := ps.camWorld
	if cw == nil || ps.mp == nil {
		return false
	}
	if !cw.built {
		cw.build(cw.e)
	}
	w, h := ps.fbW, ps.fbH
	if w <= 0 || h <= 0 {
		w, h = 1024, 768
	}
	cam := rendering.NewCamera(rendering.Pose{PivotX: p.X, PivotY: p.Y, PivotZ: p.Z, HDirDeg: p.HDir, VDirDeg: p.VDir,
		RollDeg: p.Roll, Distance: p.Dist}, w, h)
	cam.Near, cam.Far = rtsTranslucentNear, rtsTranslucentFar
	for _, c := range rtsProbeCorners(w, h) {
		a, b, ok := pickRay(cam, c[0], c[1], w, h)
		if !ok || !cw.segmentHitsWorld(a, b) {
			return false
		}
		// 0x60E6A0 returns 0 / -1 for a level ray and the point is then
		// never written; the RTS pitch is forced to pi/4, so a corner ray is
		// never level. The port refuses such a corner.
		dz := b[2] - a[2]
		if dz == 0 {
			return false
		}
		t := (p.Z - a[2]) / dz
		if !ps.minimapProbe(a[0]+(b[0]-a[0])*t, a[1]+(b[1]-a[1])*t) {
			return false
		}
	}
	return true
}

// minimapProbe is 0x717910(x, y, z) [C: dq 0x717910]: 1 with no minimap map
// (+0xE), no unit record for the bound unit (+8, the hero) or zoom +0xF
// != 0; else 0 outside RTS mode (DAT_00A5B9F8 != 4) or with a camera track
// playing, 0 when no world node box holds the point (0x429090; the port's
// one stage is 0..Size, as minimapJump), else the window test of 0x70FA70.
func (ps *playSession) minimapProbe(x, y float32) bool {
	if ps.mm.hasMap == nil || !ps.mm.hasMap() {
		return true
	}
	if ps.mp.ents == nil || ps.mm.zoom != 0 {
		return true
	}
	if _, ok := ps.mp.ents.Units.Get(ps.recno); !ok {
		return true
	}
	if ps.rts == nil || !ps.rts.Active || ps.camTrackPlaying() || ps.mp.stage == nil {
		return false
	}
	if st := ps.mp.stage; x < 0 || y < 0 || x > st.Size[0] || y > st.Size[1] {
		return false
	}
	return ps.mm.window != nil && ps.mm.window(x, y)
}

// segmentHitsWorld reports whether the segment a-b meets the terrain grid or
// any static stage mesh of the collision world (the 0x453930 corner test).
func (cw *cameraWorld) segmentHitsWorld(a, b [3]float32) bool {
	d := sub3f(b, a)
	n := int(len3f(d)/boomTerrainStep) + 1
	for i := 0; i <= n; i++ {
		t := float32(i) / float32(n)
		if g, ok := cw.ground(a[0]+d[0]*t, a[1]+d[1]*t); ok && a[2]+d[2]*t < g {
			return true
		}
	}
	for i := range cw.meshes {
		m := &cw.meshes[i]
		if !segSphere(a, d, m.c, m.r) {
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
