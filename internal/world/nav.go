// Package world holds the stage-level game world (S07, doc 07 §3): the
// scenario → world → stage chain, entity population from .uni/.pla/.ter,
// navigation (.pfd polygons, portals, A*), ground height, collision cylinders,
// the day cycle and weather, and dynamic-grass placement.
package world

import (
	"math"

	"joanofarc/internal/resources"
)

// Polygon states (+0x20 in the original polygon record, S07 §3.1).
const (
	PolyOpen    int32 = 0
	PolyBlocked int32 = 1  // set at run time (closed gates); never entered or matched
	PolyNarrow  int32 = -1 // connected sides average < NarrowSideLength
)

// NarrowSideLength is the post-load narrow-polygon threshold (0x670980): a
// polygon whose connected sides average less than this many units is marked
// PolyNarrow.
const NarrowSideLength = 170

// MinSearchRadius: the path search treats any unit radius below this as 0
// (0x66CE30), so only very large units (siege engines) avoid narrow polygons.
const MinSearchRadius = 200

// SameFloorTolerance is the ±z window that FindPolygon accepts between the
// query height and the polygon's ground height (0x66C020).
const SameFloorTolerance = 16

// NavPoly is one navigation polygon with its search scratch state.
type NavPoly struct {
	ID       int32 // 1-based, as in the file
	Flag     int32 // 1 = on a model surface (height from the polygon plane)
	BBox     [6]int32
	ModelRef int32
	Verts    []int32 // 0-based indices into NavMesh.Points, counter-clockwise
	// Neighbors[k] is the polygon across side k (Verts[k] → Verts[k+1 mod n]),
	// or -1 (0-based polygon index).
	Neighbors []int32
	State     int32
	// Class is the per-polygon class value (+0x64). The loader sets 1 for every
	// polygon; the search orders the open list by the largest class along the
	// path first, then by f.
	Class int16

	// Search scratch (generation-stamped, never cleared between searches).
	stamp      uint32
	parent     int32
	next       int32
	children   []int32
	closed     bool
	refX, refY int32
	refZ       int16
	g, f, h    int32
	classSum   int32
	classMax   int16
}

// NavMesh is a stage's navigation data in stage-local coordinates.
type NavMesh struct {
	Points [][3]int32
	Polys  []NavPoly
	Models []string
	Grid   *resources.PFDGrid

	generation uint32
}

// NewNavMesh builds the run-time mesh from a decoded .pfd: polygons, portal
// links (both directions unless SideB is 0) and the narrow-polygon marks.
func NewNavMesh(f *resources.PFD) *NavMesh {
	m := &NavMesh{Points: f.Points, Grid: f.Grid}
	for _, mdl := range f.Models {
		m.Models = append(m.Models, mdl.Path())
	}
	m.Polys = make([]NavPoly, len(f.Polys))
	for i, p := range f.Polys {
		np := &m.Polys[i]
		np.ID = int32(i + 1)
		np.Flag = p.Flag
		np.BBox = p.BBox
		np.ModelRef = p.ModelRef
		np.Class = 1
		np.parent, np.next = -1, -1
		np.Verts = make([]int32, len(p.Verts))
		np.Neighbors = make([]int32, len(p.Verts))
		for k, v := range p.Verts {
			np.Verts[k] = v - 1
			np.Neighbors[k] = -1
		}
	}
	link := func(poly, side, other int32) {
		if poly < 1 || int(poly) > len(m.Polys) || other < 1 || int(other) > len(m.Polys) {
			return
		}
		p := &m.Polys[poly-1]
		if side >= 1 && int(side) <= len(p.Neighbors) {
			p.Neighbors[side-1] = other - 1
		}
	}
	for _, e := range f.Edges {
		link(e.PolyA, e.SideA, e.PolyB)
		if e.SideB != 0 {
			link(e.PolyB, e.SideB, e.PolyA)
		}
	}
	for i := range m.Polys {
		p := &m.Polys[i]
		var sum float32
		n := 0
		for k := range p.Verts {
			if p.Neighbors[k] < 0 {
				continue
			}
			a, b := m.side(p, k)
			dx, dy := float64(b[0]-a[0]), float64(b[1]-a[1])
			sum += float32(math.Sqrt(dx*dx + dy*dy))
			n++
		}
		if sum < float32(n*NarrowSideLength) {
			p.State = PolyNarrow
		}
	}
	return m
}

// side returns the endpoints of side k of p.
func (m *NavMesh) side(p *NavPoly, k int) (a, b [3]int32) {
	return m.Points[p.Verts[k]], m.Points[p.Verts[(k+1)%len(p.Verts)]]
}

// Poly returns polygon id (1-based) or nil.
func (m *NavMesh) Poly(id int32) *NavPoly {
	if id < 1 || int(id) > len(m.Polys) {
		return nil
	}
	return &m.Polys[id-1]
}

// Contains reports whether (x, y) lies in polygon p (0x6718C0 with radius 0):
// blocked polygons never contain a point unless includeBlocked is set; points
// on an edge count as inside. With radius > 0 a point closer than radius to a
// wall side (no walkable neighbour) is rejected [H: the original also tests
// model footprints behind open sides].
func (m *NavMesh) Contains(p *NavPoly, x, y, radius float32, includeBlocked bool) bool {
	if !includeBlocked && p.State == PolyBlocked {
		return false
	}
	if x < float32(p.BBox[0]) || x > float32(p.BBox[3]) || y < float32(p.BBox[1]) || y > float32(p.BBox[4]) {
		return false
	}
	for k := range p.Verts {
		a, b := m.side(p, k)
		x1, y1 := float32(a[0]), float32(a[1])
		cross := (x-x1)*float32(b[1]-a[1]) - (y-y1)*float32(b[0]-a[0])
		if cross > 0 {
			return false
		}
		if radius > 0 {
			nb := p.Neighbors[k]
			wall := nb < 0 || m.Polys[nb].State == PolyBlocked
			if wall && segDist2(x, y, a, b) < radius*radius {
				return false
			}
		}
	}
	return true
}

func segDist2(x, y float32, a, b [3]int32) float32 {
	ax, ay := float64(a[0]), float64(a[1])
	dx, dy := float64(b[0])-ax, float64(b[1])-ay
	px, py := float64(x)-ax, float64(y)-ay
	t := 0.0
	if l := dx*dx + dy*dy; l > 0 {
		t = math.Max(0, math.Min(1, (px*dx+py*dy)/l))
	}
	ex, ey := px-t*dx, py-t*dy
	return float32(ex*ex + ey*ey)
}

// PolyHeight is the ground height in polygon p at (x, y) (0x664180): terrain
// polygons (Flag 0) read the triangulated height grid; model polygons use the
// plane through their first three vertices.
func (m *NavMesh) PolyHeight(p *NavPoly, x, y float32) float32 {
	if p.Flag == 0 && m.Grid != nil && m.Grid.CellW != 0 && m.Grid.CellH != 0 {
		return m.GridHeight(x, y)
	}
	return m.planeHeight(p, x, y)
}

// GridHeight samples the height grid at (x, y). Each cell is split into two
// triangles and the split diagonal alternates with cell parity: odd cells
// (cx+cy odd) split along (1,0)–(0,1), even cells along (0,0)–(1,1).
func (m *NavMesh) GridHeight(x, y float32) float32 {
	g := m.Grid
	if g == nil || g.CellW == 0 || g.CellH == 0 {
		return 0
	}
	fx := x / float32(g.CellW)
	fy := y / float32(g.CellH)
	cx, cy := int32(fx), int32(fy) // __ftol truncates toward zero
	return gridTriangle(g, fx, fy, (cx+cy)&1 == 0)
}

// gridTriangle is 0x4C7B70: fx, fy in cell units; even selects the diagonal.
// The cell index is clamped to the grid but the fraction is not, so points
// outside the grid extrapolate the edge triangle's plane.
func gridTriangle(g *resources.PFDGrid, fx, fy float32, even bool) float32 {
	w, h := int(g.Cols)-1, int(g.Rows)-1
	if w < 1 || h < 1 {
		return 0
	}
	ix := int(int32(fx))
	if ix >= w {
		ix = w - 1
	}
	if ix < 0 {
		ix = 0
	}
	iy := int(int32(fy))
	if iy >= h {
		iy = h - 1
	}
	if iy < 0 {
		iy = 0
	}
	u := float64(fx - float32(ix))
	v := float64(fy - float32(iy))
	h00 := float64(g.At(ix, iy))
	h10 := float64(g.At(ix+1, iy))
	h01 := float64(g.At(ix, iy+1))
	h11 := float64(g.At(ix+1, iy+1))
	var z float64
	if !even {
		if u+v > 1 {
			z = (1-u)*(h01-h11) + (1-v)*(h10-h11) + h11
		} else {
			z = (h01-h00)*v + (h10-h00)*u + h00
		}
	} else {
		if v-u > 0 {
			z = (h11-h01)*u + (1-v)*(h00-h01) + h01
		} else {
			z = (h11-h10)*v + (1-u)*(h00-h10) + h10
		}
	}
	return float32(z)
}

func (m *NavMesh) planeHeight(p *NavPoly, x, y float32) float32 {
	if len(p.Verts) < 3 {
		if len(p.Verts) == 0 {
			return 0
		}
		return float32(m.Points[p.Verts[0]][2])
	}
	v0, v1, v2 := m.Points[p.Verts[0]], m.Points[p.Verts[1]], m.Points[p.Verts[2]]
	ax, ay := int64(v0[0]-v1[0]), int64(v0[1]-v1[1])
	bx, by := int64(v2[0]-v1[0]), int64(v2[1]-v1[1])
	px, py := float64(x-float32(v1[0])), float64(y-float32(v1[1]))
	z1 := float64(v1[2])
	det := ax*by - ay*bx
	if det == 0 {
		if ax == 0 && ay == 0 {
			return float32(z1)
		}
		// Degenerate plane: project onto v0 − v1 [S: divisor read as |A|²].
		t := (float64(ay)*py + float64(ax)*px) / float64(ax*ax+ay*ay)
		return float32(float64(v0[2]-v1[2])*t + z1)
	}
	// Barycentric in (A = v0 − v1, B = v2 − v1) about v1.
	t := float64(ax)*py - float64(ay)*px
	r := float64(by)*px - float64(bx)*py
	return float32((float64(v2[2]-v1[2])*t+float64(v0[2]-v1[2])*r)/float64(det) + z1)
}

// FindPolygon returns the polygon containing (x, y) whose ground is within
// SameFloorTolerance of z (0x66C020), preferring the highest id where
// polygons overlap (bridges over terrain), or nil.
func (m *NavMesh) FindPolygon(x, y, z, radius float32) *NavPoly {
	for i := len(m.Polys) - 1; i >= 0; i-- {
		p := &m.Polys[i]
		if !m.Contains(p, x, y, radius, false) {
			continue
		}
		hz := int32(m.PolyHeight(p, x, y))
		if float32(hz-SameFloorTolerance) <= z && z <= float32(hz+SameFloorTolerance) {
			return p
		}
	}
	return nil
}

// NearestPolygon is the fallback when no polygon contains the point
// (0x66C710): the polygon whose vertex centroid is closest in 2D [H: the
// original queries its spatial index].
func (m *NavMesh) NearestPolygon(x, y float32) *NavPoly {
	var best *NavPoly
	bestD := math.MaxFloat64
	for i := range m.Polys {
		p := &m.Polys[i]
		if p.State == PolyBlocked {
			continue
		}
		cx, cy, _ := m.centroid(p)
		dx, dy := float64(x)-float64(cx), float64(y)-float64(cy)
		if d := dx*dx + dy*dy; d < bestD {
			best, bestD = p, d
		}
	}
	return best
}

// centroid is the integer vertex average the search uses as a polygon's
// reference point (0x664920; C division truncates toward zero).
func (m *NavMesh) centroid(p *NavPoly) (x, y int32, z int16) {
	n := int32(len(p.Verts))
	if n == 0 {
		return 0, 0, 0
	}
	var sx, sy, sz int32
	for _, v := range p.Verts {
		pt := m.Points[v]
		sx += pt[0]
		sy += pt[1]
		sz += pt[2]
	}
	return sx / n, sy / n, int16(sz / n)
}

// GroundHeight is the gameplay ground height at a stage-local point: the
// height of the polygon found for (x, y, z), else the height grid.
func (m *NavMesh) GroundHeight(x, y, z float32) float32 {
	if p := m.FindPolygon(x, y, z, 0); p != nil {
		return m.PolyHeight(p, x, y)
	}
	return m.GridHeight(x, y)
}

// SetBlocked opens or blocks a polygon (gates, scripted barriers).
func (m *NavMesh) SetBlocked(id int32, blocked bool) {
	p := m.Poly(id)
	if p == nil {
		return
	}
	if blocked {
		p.State = PolyBlocked
		return
	}
	p.State = PolyOpen
	var sum float32
	n := 0
	for k := range p.Verts {
		if p.Neighbors[k] < 0 {
			continue
		}
		a, b := m.side(p, k)
		dx, dy := float64(b[0]-a[0]), float64(b[1]-a[1])
		sum += float32(math.Sqrt(dx*dx + dy*dy))
		n++
	}
	if sum < float32(n*NarrowSideLength) {
		p.State = PolyNarrow
	}
}
