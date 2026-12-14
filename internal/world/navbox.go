package world

import (
	"math"

	"joanofarc/internal/resources"
)

// Footprint records and the walk-polygon state writers of the physics world
// [C: dq.py f / dis.sh of 0x6AD270, 0x47AD40, 0x4F2F80, 0x6AAE70, 0x6AB4E0,
// 0x6AFB10, 0x6AF710, 0x6AAC10].

// StageFootprint is the record the stage loader 0x4F2F80 writes through
// 0x6AD270(idA, idB, stage +0x44, stage +0x48, stage +0x08) for mesh id ref:
// the bounds are the node box the .wor CreateNode parser 0x47AD40 builds
// (centre x, y and WIDTH, LENGTH times 32.0, heading a from HD in degrees):
//
//	half x = |cos a| * width / 2 + |sin a| * length / 2
//	half y = |cos a| * length / 2 + |sin a| * width / 2
//	z from -5000.0 to 5000.0
//
// and the integer origin is __ftol of the box minimum (dis 0x47B270: fld
// minY; __ftol; fld minX; __ftol).
func StageFootprint(n resources.WorldNode, ref int32) ModelRec {
	cx, cy := n.X*resources.WorldNodeUnit, n.Y*resources.WorldNodeUnit
	w, l := float32(n.Width)*resources.WorldNodeUnit, float32(n.Length)*resources.WorldNodeUnit
	a := float64(float32(float64(n.HD) * 0.017453292519943295)) // double 0x3F91DF46A2529D39, stored as float
	ca, sa := math.Abs(math.Cos(a)), math.Abs(math.Sin(a))
	hx := sa*float64(l/2) + ca*float64(w/2)
	hy := sa*float64(w/2) + ca*float64(l/2)
	minX, minY := float32(float64(cx)-hx), float32(float64(cy)-hy)
	maxX, maxY := float32(hx+float64(cx)), float32(hy+float64(cy))
	r := ModelRec{IDA: ref, IDB: ref, OffI: [2]int32{int32(minX), int32(minY)},
		BBox: [6]float32{minX, minY, -5000, maxX, maxY, 5000}}
	r.OffF = [2]float32{float32(r.OffI[0]), float32(r.OffI[1])}
	return r
}

// RegisterFootprint is 0x6AD270 for this mesh: the record is appended unless
// one with the same id pair exists, and the mesh takes the record's id.
func (m *NavMesh) RegisterFootprint(r ModelRec) {
	m.Ref = r.IDA
	for i := range m.Footprints {
		if m.Footprints[i].IDA == r.IDA && m.Footprints[i].IDB == r.IDB {
			return
		}
	}
	m.Footprints = append(m.Footprints, r)
}

// record is the mesh's own footprint record (nil when not registered).
func (m *NavMesh) record() *ModelRec { return FindModel(m.Footprints, m.Ref) }

// GroundProbe is the global polygon search 0x6AAE70 as the clear-ground
// probe 0x693170 and the point state writer 0x6AF710 call it (last argument
// 1: blocked polygons are found too): the footprint records whose bounding
// rectangle holds the world point (x, y) (inclusive) run the per-mesh search
// 0x6731D0 at the point minus the record's float origin. nil when no record
// holds the point or no polygon does.
func (m *NavMesh) GroundProbe(x, y, z float32) *NavPoly {
	r := m.record()
	if r == nil || !(r.BBox[0] <= x && x <= r.BBox[3] && r.BBox[1] <= y && y <= r.BBox[4]) {
		return nil
	}
	return m.globalPolygon(x-r.OffF[0], y-r.OffF[1], z, true)
}

// NavBox is the box argument of the state writer 0x6AFB10: Min / Max are
// the six floats of the item type's bounding box (+0x1C7, or +0x1D7 for a
// unit type). With Oriented set the box is in the frame of the item matrix
// (rotation about +Z by Yaw, uniform Scale, translation Pos, all in world
// coordinates); without it the box is already in world coordinates (the
// original passes a null matrix and adds the item position to both corners,
// 0x493060 for an item without rotation).
type NavBox struct {
	Min, Max [3]float32
	Oriented bool
	Pos      [3]float32
	Yaw      float32 // radians
	Scale    float32
}

// boxPolys is the polygon iterator 0x6AB4E0 over this mesh's record: the
// polygons with any vertex (allVerts false) or every vertex (allVerts true)
// inside the box. A vertex is (x, y) plus the record's integer origin, with
// z = the terrain height 0x664180 for a flag-0 polygon and the vertex z for
// a flag-1 polygon.
//
// World-aligned box: the record's bounding box must overlap the box
// (0x60D6B0, inclusive) and the vertex minus the origin must lie in it
// (0x60D5F0, inclusive). Oriented box: P1 = M(Max), P0 = M(Min); three
// planes through P1 with the matrix's axis vectors as normals
// (D3DXPlaneFromPointNormal, no normalising); d_i = plane_i(P0) gives the
// range [min(0, d_i), max(0, d_i)] and a vertex is inside when its three
// plane values are in range (inclusive). The record prefilter is the box
// translation +- max(|Min|, |Max|) in x and y and translation.z + Min.z ..
// + Max.z.
func (m *NavMesh) boxPolys(b NavBox, allVerts bool) []int32 {
	r := m.record()
	if r == nil {
		return nil
	}
	overlap := func(lo, hi [3]float32) bool {
		return lo[0] <= r.BBox[3] && r.BBox[0] <= hi[0] && lo[1] <= r.BBox[4] && r.BBox[1] <= hi[1] &&
			lo[2] <= r.BBox[5] && r.BBox[2] <= hi[2]
	}
	vertex := func(p *NavPoly, k int) [3]float32 {
		pt := m.Points[p.Verts[k]]
		x, y := float32(pt[0]), float32(pt[1])
		z := float32(pt[2])
		if p.Flag == 0 {
			z = m.GridHeight(x, y)
		}
		return [3]float32{x, y, z}
	}
	var inside func(p *NavPoly, k int) bool
	if !b.Oriented {
		if !overlap(b.Min, b.Max) {
			return nil
		}
		lo := [3]float32{b.Min[0] - float32(r.OffI[0]), b.Min[1] - float32(r.OffI[1]), b.Min[2]}
		hi := [3]float32{b.Max[0] - float32(r.OffI[0]), b.Max[1] - float32(r.OffI[1]), b.Max[2]}
		inside = func(p *NavPoly, k int) bool {
			v := vertex(p, k)
			return lo[0] <= v[0] && v[0] <= hi[0] && lo[1] <= v[1] && v[1] <= hi[1] && lo[2] <= v[2] && v[2] <= hi[2]
		}
	} else {
		sn, cs := math.Sincos(float64(b.Yaw))
		s, c := float32(sn)*b.Scale, float32(cs)*b.Scale
		axis := [3][3]float32{{c, s, 0}, {-s, c, 0}, {0, 0, b.Scale}} // matrix rows 0..2
		xf := func(v [3]float32) [3]float32 {
			return [3]float32{
				float32(v[0]*axis[0][0]) + float32(v[1]*axis[1][0]) + b.Pos[0],
				float32(v[0]*axis[0][1]) + float32(v[1]*axis[1][1]) + b.Pos[1],
				float32(v[2]*axis[2][2]) + b.Pos[2]}
		}
		p1, p0 := xf(b.Max), xf(b.Min)
		length := func(v [3]float32) float32 {
			return float32(math.Sqrt(float64(float32(v[0]*v[0]) + float32(v[1]*v[1]) + float32(v[2]*v[2]))))
		}
		rad := max(length(b.Min), length(b.Max))
		if !overlap([3]float32{b.Pos[0] - rad, b.Pos[1] - rad, b.Pos[2] + b.Min[2]},
			[3]float32{b.Pos[0] + rad, b.Pos[1] + rad, b.Pos[2] + b.Max[2]}) {
			return nil
		}
		var d, lo, hi [3]float32
		for i := range 3 {
			n := axis[i]
			d[i] = -(float32(n[0]*p1[0]) + float32(n[1]*p1[1]) + float32(n[2]*p1[2]))
			if v := float32(n[0]*p0[0]) + float32(n[1]*p0[1]) + float32(n[2]*p0[2]) + d[i]; v <= 0 {
				lo[i] = v
			} else {
				hi[i] = v
			}
		}
		inside = func(p *NavPoly, k int) bool {
			v := vertex(p, k)
			v[0] += float32(r.OffI[0])
			v[1] += float32(r.OffI[1])
			for i := range 3 {
				n := axis[i]
				if f := float32(n[0]*v[0]) + float32(n[1]*v[1]) + float32(n[2]*v[2]) + d[i]; f < lo[i] || hi[i] < f {
					return false
				}
			}
			return true
		}
	}
	var out []int32
	for i := range m.Polys {
		p := &m.Polys[i]
		hit := allVerts
		for k := range p.Verts {
			if in := inside(p, k); in != allVerts {
				hit = in
				break
			}
		}
		if hit {
			out = append(out, p.ID)
		}
	}
	return out
}

// SetBoxState is 0x6AFB10(box, matrix, layer, state, allVerts): the polygons
// in the box take state (blocked or open). Blocking collects the polygons
// that are not yet blocked and is refused as a whole, with nothing written,
// when a body stands on one of them (body +0x20E == polygon and +0x212 ==
// mesh; occupied reports that for the layer's bodies); opening collects the
// blocked ones. The room labels are rebuilt after the writes (0x675660).
// ok is false only for a refused block; written lists the polygon ids whose
// state changed.
//
// layer is the original's argument: 0 = the mesh the main character's body
// uses and its bodies (0x6B1DD0 == 0), 1 = the other bodies' mesh, -1 = both
// passes. The two are the same mesh while no "m" .PFD exists, so the layer
// only selects the bodies occupied must look at.
func (m *NavMesh) SetBoxState(b NavBox, layer int, blocked, allVerts bool, occupied func(p *NavPoly, layer int) bool) (ok bool, written []int32) {
	for _, id := range m.boxPolys(b, allVerts) {
		p := m.Poly(id)
		if blocked == (p.State == PolyBlocked) {
			continue
		}
		if blocked && occupied != nil {
			if layer == -1 && (occupied(p, 0) || occupied(p, 1)) || layer != -1 && occupied(p, layer) {
				return false, nil
			}
		}
		written = append(written, id)
	}
	for _, id := range written {
		if blocked {
			m.Poly(id).State = PolyBlocked
		} else {
			m.Poly(id).State = PolyOpen
		}
	}
	if len(written) > 0 { // relabelling unchanged states changes nothing
		m.statesWritten()
	}
	return true, written
}

// SetPointState is 0x6AF710(x, y, z, layer, state): the polygon the global
// search 0x6AAE70 finds at the world point takes state, unless a body of the
// layer stands on it (tested for blocking and opening alike), which refuses
// the write. The result is the polygon id, 0 when none was found or the
// write was refused.
func (m *NavMesh) SetPointState(x, y, z float32, layer int, blocked bool, occupied func(p *NavPoly, layer int) bool) int32 {
	p := m.GroundProbe(x, y, z)
	if p == nil {
		return 0
	}
	if occupied != nil {
		if layer == -1 && (occupied(p, 1) || occupied(p, 0)) || layer != -1 && occupied(p, layer) {
			return 0
		}
	}
	m.SetBlocked(p.ID, blocked)
	return p.ID
}
