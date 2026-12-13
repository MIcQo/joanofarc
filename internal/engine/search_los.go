package engine

import (
	"math"

	"joanofarc/internal/gameplay/structure"
)

// Search line of sight 0x560D80 [C i56 Q2]: the ray from the searcher's
// feet raised by ftol(type +0x109 x 0.8) to the candidate's feet is tested
// against the obstacle quads of the searcher's sector (+0x339), from the
// last record to the first; a hit (0x530F20) blocks the sight. The quads are
//   - the anti-portals of map\<step>.por (0x559470 via 0x5593E0): the text
//     points T0..T3 stored as c0 = T0, c1 = T1, c2 = T3, c3 = T2, offset by
//     the sector origin (+0x44 / +0x48: the port's stage-local frame is the
//     file's, as the renderer's occluder reads it), always enabled;
//   - the gate quads of 0x48D4B0 (gates with notBlock 0 and no
//     HasBoundingBox): one per edge of the walk polygon under the gate
//     (0x6AF710), from the int vertex z - 50 to z + 50 + type +0x26, enabled
//     while the gate's blockers are in (closed).
//
// Each record holds the plane of c0, c1, c2 (D3DXPlaneFromPoints, then
// normalised) and the edges c1-c0, c2-c1, c3-c2, c0-c3; all arithmetic is
// float32. [PORT] the port loads one stage, so every quad of the stage is
// tested (the original only those of the searcher's sector).
type losQuad struct {
	c    [4][3]float32
	e    [4][3]float32
	n    [3]float32
	d    float32
	gate *structure.Structure // nil: an anti-portal
}

// losGateBand is the 50 units 0x48D4B0 extends a gate quad below the polygon
// vertex and above it (plus the type's +0x26).
const losGateBand = 50

// newLOSQuad builds the 0x74-byte record of corners c (0x60D920 -> 0x768FF8,
// 0x7680A8).
func newLOSQuad(c [4][3]float32, gate *structure.Structure) losQuad {
	q := losQuad{c: c, gate: gate}
	n := cross3f(sub3f(c[1], c[0]), sub3f(c[2], c[0]))
	if l := float32(math.Sqrt(float64(dot3f(n, n)))); l > 0 {
		n = [3]float32{n[0] / l, n[1] / l, n[2] / l}
	}
	q.n, q.d = n, -dot3f(n, c[0])
	for i := range q.e {
		q.e[i] = sub3f(c[(i+1)%4], c[i])
	}
	return q
}

// hits is 0x530F20: the segment from -> to crosses the quad's plane at 0 < t
// < 1 inside all four edges.
func (q *losQuad) hits(from, to [3]float32) bool {
	if q.gate != nil && (!q.gate.Blockers || q.gate.Removed) {
		return false
	}
	dir := sub3f(to, from)
	den := dot3f(q.n, dir)
	if den == 0 {
		return false
	}
	t := -(dot3f(q.n, from) + q.d) / den
	if !(0 < t && t < 1) {
		return false
	}
	p := [3]float32{from[0] + dir[0]*t, from[1] + dir[1]*t, from[2] + dir[2]*t}
	for i := range q.e {
		if dot3f(cross3f(q.e[i], sub3f(p, q.c[i])), q.n) < 0 {
			return false
		}
	}
	return true
}

// losQuads builds the stage's quads once: the anti-portals, then the gate
// quads in structure order.
func (rt *aiRuntime) losQuads() []losQuad {
	if rt.losBuilt {
		return rt.losSet
	}
	rt.losBuilt = true
	ps := rt.ps
	if ps == nil {
		return nil
	}
	if ps.pv != nil && ps.pv.stage != nil && ps.pv.stage.Scene != nil {
		for _, ap := range ps.pv.stage.Scene.AntiPortals {
			t := ap.Corners
			rt.losSet = append(rt.losSet, newLOSQuad([4][3]float32{t[0], t[1], t[3], t[2]}, nil))
		}
	}
	if rt.cb == nil || rt.cb.structs == nil || ps.mp == nil || ps.mp.stage == nil || ps.mp.stage.Nav == nil {
		return rt.losSet
	}
	nav := ps.mp.stage.Nav
	for _, s := range rt.cb.structs.All() {
		if s.Proto == nil || s.Proto.Class != structure.ClassGate || s.Proto.NotBlock || s.Proto.HasBox {
			continue
		}
		g := rt.cb.structLocal(s.Pos)
		poly := nav.FindPolygon(g[0], g[1], g[2], 0)
		if poly == nil {
			continue
		}
		top := float32(losGateBand + s.Proto.Height)
		n := len(poly.Verts)
		for i := 0; i < n; i++ {
			a, b := nav.Points[poly.Verts[i]], nav.Points[poly.Verts[(i+1)%n]]
			ax, ay, az := float32(a[0]), float32(a[1]), float32(a[2])
			bx, by, bz := float32(b[0]), float32(b[1]), float32(b[2])
			rt.losSet = append(rt.losSet, newLOSQuad([4][3]float32{
				{ax, ay, az - losGateBand}, {bx, by, bz - losGateBand},
				{bx, by, bz + top}, {ax, ay, az + top},
			}, s))
		}
	}
	return rt.losSet
}

// searchRay is 0x560D80 for searcher me and candidate c: true when the
// sight is clear. The eye raise is ftol(type +0x109 x 0.8) (fild, fmuls
// 0x9D727C, dis 0x54B91A-0x54B936), added as a float (fild).
func (rt *aiRuntime) searchRay(me, c *aiEnt) bool {
	qs := rt.losQuads()
	if len(qs) == 0 {
		return true
	}
	from, to := rt.stagePos(me), rt.stagePos(c)
	if cu := rt.cb.get(me.rec); cu != nil {
		from[2] += float32(int32(float64(int16(cu.height)) * float64(float32(0.8))))
	}
	for i := len(qs) - 1; i >= 0; i-- {
		if qs[i].hits(from, to) {
			return false
		}
	}
	return true
}
