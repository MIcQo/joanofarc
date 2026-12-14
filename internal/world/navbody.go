package world

import "math"

// Body polygon relocation 0x6AE8E0 [C i69 Q1]. The physics body keeps its
// polygon (+0x20E, mesh record +0x212, floor +0x218) and re-derives it from
// the previous one instead of a stateless lookup.

// BodyRingDepth is the deepest ring 0x6AE8E0 searches (d = 0..3) [C i68 Q3].
const BodyRingDepth = 3

// Global-search constants of 0x6AAE70 / 0x6AE8E0 [C i69 Q1, lldb reads].
const (
	// globalAbovePrefer is double 0x9CF788: the floor above z wins only when
	// it is less than 4.0 above z and closer than the floor below.
	globalAbovePrefer = 4.0
	// GlobalAcceptZ is double 0x9DD790: 0x6AE8E0 accepts the global result
	// directly when |h - z| <= 30.0 (corrects h2 Q2.22, which read it as 0).
)

// Relocate is 0x6AE8E0 for a body that was on polygon prev and is now at
// (x, y, z), for the port's one mesh per stage. It returns the new polygon
// (nil = off-mesh) and its floor (0 when off-mesh; the original writes 0 or
// -5000 by world +0xB1C, not modelled).
//
//  1. With a previous polygon, rings d = 0..3 are searched by 0x673D00: a
//     depth-limited DFS over the neighbour links with no visited set that tests
//     only the polygons reached in exactly d steps, the first hit in side order
//     winning. The test is 0x6718C0 with blocked polygons excluded [C]. The
//     radius is 0 for the hero (type 0) and units on foot (type 1) [C i69 Q1];
//     the size term max(+0x27E, +0x282) (/ 3 for types 6 / 7) of vehicles and
//     mounts is not modelled.
//  2. The first ring hit is always accepted [S i69 Q1]: the acceptance
//     clauses are h - prevFloor <= 0.0 (float 0x9CF5C4) or h < z, else the
//     slope probe 0x6ACCF0 = nz / |nxy| > 0, and the containment winding forces
//     nz > 0 for every polygon that can contain the point.
//  3. With a previous polygon and no ring hit, the body is off-mesh: the global
//     result of 0x6AAE70 is dropped when it is in the body's own mesh record
//     (0x6AE8E0 `local_40 == local_10 && local_20 == 0`), and with one record
//     it always is [C]. The next relocation (prev == nil) finds it again.
//  4. Without a previous polygon, the global search GlobalPolygon runs. With a
//     single record the 30.0 acceptance and the nearest-record fallback
//     0x6AB1B0 (which returns a record, never a polygon) always land on the
//     same record, so the result is accepted as is [C i69 Q1].
func (m *NavMesh) Relocate(prev *NavPoly, x, y, z float32) (*NavPoly, float32) {
	var p *NavPoly
	if prev != nil {
		for d := 0; d <= BodyRingDepth && p == nil; d++ {
			p = m.ring(prev, x, y, d)
		}
	} else {
		p = m.GlobalPolygon(x, y, z)
	}
	if p == nil {
		return nil, 0
	}
	return p, m.PolyHeight(p, x, y)
}

// GlobalPolygon is the global body-polygon search 0x6AAE70 / 0x6731D0 for one
// mesh record [C i69 Q1]: a 2-D spatial query (x +- 1.0, y +- 1.0, no z
// window) whose results are visited from last to first; every polygon that
// contains (x, y) (radius 0, blocked excluded) gives h = PolyHeight. below is
// the highest h <= z, above the lowest h > z, the first one kept on ties. The
// result is below, unless above exists and either there is no below or above
// is less than 4.0 above z and closer than below (dis 0x6AB04A..0x6AB090).
// It is not FindPolygon (0x66C020, the planner's +-17 box), which stays the
// planner-side lookup.
func (m *NavMesh) GlobalPolygon(x, y, z float32) *NavPoly { return m.globalPolygon(x, y, z, false) }

// globalPolygon is 0x6731D0 with its last argument, which reaches the
// polygon test 0x6718C0 as "blocked polygons count too": the body
// relocation 0x6AE8E0 passes 0, the clear-ground probe 0x693170 and the
// point state writer 0x6AF710 pass 1 (dis 0x6931B0: push 1; dq 0x6AF710).
func (m *NavMesh) globalPolygon(x, y, z float32, includeBlocked bool) *NavPoly {
	x64, y64 := float64(x), float64(y)
	cand := m.spatialIndex().candidates(
		[3]int32{int32(x64 - 1.0), int32(y64 - 1.0), math.MinInt32},
		[3]int32{int32(x64 + 1.0), int32(y64 + 1.0), math.MaxInt32})
	var below, above *NavPoly
	var hb, ha float32
	for i := len(cand) - 1; i >= 0; i-- {
		p := &m.Polys[cand[i]]
		if !m.Contains(p, x, y, 0, includeBlocked) {
			continue
		}
		h := m.PolyHeight(p, x, y)
		if h <= z {
			if below == nil || h > hb {
				below, hb = p, h
			}
		} else if above == nil || h < ha {
			above, ha = p, h
		}
	}
	if above != nil && (below == nil ||
		(math.Abs(float64(ha)-float64(z)) < globalAbovePrefer && float64(z)-float64(hb) > float64(ha)-float64(z))) {
		return above
	}
	return below
}

// ring is 0x673D00: the first polygon reached from p in exactly d neighbour
// steps (no visited set, so a path may come back) that contains (x, y),
// blocked polygons excluded.
func (m *NavMesh) ring(p *NavPoly, x, y float32, d int) *NavPoly {
	if d == 0 {
		if m.Contains(p, x, y, 0, false) {
			return p
		}
		return nil
	}
	for _, nb := range p.Neighbors {
		if nb < 0 {
			continue
		}
		if hit := m.ring(&m.Polys[nb], x, y, d-1); hit != nil {
			return hit
		}
	}
	return nil
}
