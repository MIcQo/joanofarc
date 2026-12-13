package world

// Body polygon relocation 0x6AE8E0 [C structure, S acceptance: i68 Q3]. The
// physics body keeps its polygon (+0x20E, mesh record +0x212, floor +0x218)
// and re-derives it from the previous one on every position set and physics
// step, instead of a stateless lookup.

// BodyRingDepth is the deepest ring 0x6AE8E0 searches (d = 0..3) [C i68 Q3].
const BodyRingDepth = 3

// Relocate is 0x6AE8E0 for a body that was on polygon prev with floor
// prevFloor and is now at (x, y, z). It returns the new polygon (nil =
// off-mesh) and its floor (0 when off-mesh; the original writes 0 or -5000 by
// +0xB1C, not modelled).
//
//  1. With a previous polygon, rings d = 0..3 are searched by 0x673D00: a
//     depth-limited DFS over the neighbour links with no visited set that tests
//     only the polygons reached in exactly d steps, the first hit in side order
//     winning. The test is 0x6718C0 with blocked polygons excluded [C]. The
//     radius is 0 [H i68 Q3: 0x6AE8E0's param_8 looks like the body size term
//     max(+0x27E, +0x282) / 1 or / 3 by kind; the 0x6AE610 argument shuffle
//     is not traced].
//  2. A hit with h = floor at (x, y) is accepted when h <= prevFloor or h < z
//     [S]. The other acceptances (slope probe 0x6ACCF0 > 0; param_4 != 0 for
//     kinds other than 9-11, 13-17 and 19) are not modelled: such a hit falls
//     through to step 3 [H].
//  3. The global search 0x6AAE70 (floor candidates below / above per record,
//     same-record result dropped when the body had a polygon) and 0x6AB1B0
//     are stood in by FindPolygon(x, y, z, 0) [S stand-in, i68 Q3].
func (m *NavMesh) Relocate(prev *NavPoly, prevFloor, x, y, z float32) (*NavPoly, float32) {
	if prev != nil {
		for d := 0; d <= BodyRingDepth; d++ {
			hit := m.ring(prev, x, y, d)
			if hit == nil {
				continue
			}
			if h := m.PolyHeight(hit, x, y); h-prevFloor <= 0 || h < z {
				return hit, h
			}
			break // the first ring hit decides (0x6AE8E0 l.44-159)
		}
	}
	p := m.FindPolygon(x, y, z, 0)
	if p == nil {
		return nil, 0
	}
	return p, m.PolyHeight(p, x, y)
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
