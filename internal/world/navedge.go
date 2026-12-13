package world

import "math"

// BlockingSide finds the wall side that stops a move from (fx, fy) to (tx, ty)
// in stage-local coordinates, for the wall slide of 0x6A9570 [C i34 3.1 step
// 2]. A wall side is a polygon side with no passable neighbour that the
// footprint rule (wallPasses) does not let through.
//
// With radius 0 the segment is tested against every wall side near it and the
// farthest crossing from the start wins (0x664C60, "keep the farthest accepted
// hit") [C]. With radius > 0 (0x671FB0) the wall side closest to the end point
// within the radius wins [H: the internal choice of 0x671FB0 is not decoded];
// when none is within the radius the segment test is used.
func (m *NavMesh) BlockingSide(fx, fy, tx, ty, radius float32) (a, b [2]float32, ok bool) {
	r := max(radius, 0)
	// z is unbounded: the wall search is planar.
	lo := [3]int32{int32(math.Floor(float64(min(fx, tx) - r))), int32(math.Floor(float64(min(fy, ty) - r))), math.MinInt32}
	hi := [3]int32{int32(math.Ceil(float64(max(fx, tx) + r))), int32(math.Ceil(float64(max(fy, ty) + r))), math.MaxInt32}
	cand := m.spatialIndex().candidates(lo, hi)
	bestCross, bestNear := float32(-1), float32(-1)
	var crossA, crossB, nearA, nearB [3]int32
	for _, idx := range cand {
		p := &m.Polys[idx]
		if p.State == PolyBlocked {
			continue
		}
		for k := range p.Verts {
			if nb := p.Neighbors[k]; nb >= 0 && m.Polys[nb].State != PolyBlocked {
				continue
			}
			sa, sb := m.side(p, k)
			if m.wallPasses(p, sa, sb) {
				continue
			}
			if r > 0 {
				if d2 := segDist2(tx, ty, sa, sb); d2 < r*r && (bestNear < 0 || d2 < bestNear) {
					bestNear, nearA, nearB = d2, sa, sb
				}
			}
			if t, hit := segParam(fx, fy, tx, ty, sa, sb); hit && t > bestCross {
				bestCross, crossA, crossB = t, sa, sb
			}
		}
	}
	switch {
	case bestNear >= 0:
		return pt2(nearA), pt2(nearB), true
	case bestCross >= 0:
		return pt2(crossA), pt2(crossB), true
	}
	return a, b, false
}

func pt2(p [3]int32) [2]float32 { return [2]float32{float32(p[0]), float32(p[1])} }

// segParam returns the parameter t in [0, 1] along (fx, fy)-(tx, ty) where it
// crosses side a-b, and whether it does.
func segParam(fx, fy, tx, ty float32, a, b [3]int32) (float32, bool) {
	dx, dy := float64(tx-fx), float64(ty-fy)
	ex, ey := float64(b[0]-a[0]), float64(b[1]-a[1])
	den := dx*ey - dy*ex
	if den == 0 {
		return 0, false
	}
	ax, ay := float64(a[0])-float64(fx), float64(a[1])-float64(fy)
	t := (ax*ey - ay*ex) / den
	u := (ax*dy - ay*dx) / den
	if t < 0 || t > 1 || u < 0 || u > 1 {
		return 0, false
	}
	return float32(t), true
}
