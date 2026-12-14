// Package world holds the stage-level game world (S07, doc 07 §3): the
// scenario → world → stage chain, entity population from .uni/.pla/.ter,
// navigation (.pfd polygons, portals, A*), ground height, collision cylinders,
// the day cycle and weather, and dynamic-grass placement.
package world

import (
	"math"
	"sync"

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
	ID   int32 // 1-based, as in the file
	Flag int32 // 1 = on a model surface (height from the polygon plane)
	BBox [6]int32
	// ModelRef is the eighth header int of the .pfd polygon (a 1-based index
	// into Models); the original loader 0x670980 reads and drops it.
	ModelRef int32
	Verts    []int32 // 0-based indices into NavMesh.Points, counter-clockwise
	// Neighbors[k] is the polygon across side k (Verts[k] → Verts[k+1 mod n]),
	// or -1 (0-based polygon index).
	Neighbors []int32
	State     int32
	// Room is the connected-component label +0x70 of the open polygons
	// (RecomputeRooms, 0x675660); -1 for blocked polygons.
	Room int32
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

// ModelRec is a footprint record of the physics world [C: array world+0x58E,
// stride 0x34, count world+0xB0A; writer 0x6AD270, lookup 0x4A2B20]: the two
// nav object ids at +0 / +4 (the stage's .PFD mesh and its "m" variant, the
// same object when no m.PFD exists, as in every shipped stage), the integer
// origin at +8 / +0xC, the same origin as floats at +0x10 / +0x14 and the
// world bounding box min / max at +0x1C..+0x30. One record is written per
// loaded stage (0x4F2F80); see StageFootprint.
type ModelRec struct {
	IDA, IDB int32
	OffI     [2]int32
	OffF     [2]float32
	BBox     [6]float32 // minX, minY, minZ, maxX, maxY, maxZ
}

// FindModel is 0x4A2B20: nil for id 0, else the first record whose id A or id B
// matches.
func FindModel(recs []ModelRec, id int32) *ModelRec {
	if id == 0 {
		return nil
	}
	for i := range recs {
		if recs[i].IDA == id || recs[i].IDB == id {
			return &recs[i]
		}
	}
	return nil
}

// wallPasses is the wall-side pass-through rule [C: 0x6718C0 l.81-104 /
// 0x671CB0]: a wall side within the radius is tolerated only when it is an
// axis-aligned edge on the footprint rectangle (bbox minus the integer
// origin) of the record found for polygon +0x6C. The .pfd loader 0x670980
// stores the owning nav object there (l.105, piVar6[0x1b] = this) and reads
// the file's eighth header int without keeping it, so the record is the
// mesh's own (Ref): the sides that pass are those on the stage rectangle.
func (m *NavMesh) wallPasses(a, b [3]int32) bool {
	r := FindModel(m.Footprints, m.Ref)
	if r == nil {
		return false
	}
	switch {
	case a[0] == b[0]:
		ax := float32(a[0])
		return ax == r.BBox[0]-float32(r.OffI[0]) || ax == r.BBox[3]-float32(r.OffI[0])
	case a[1] == b[1]:
		ay := float32(a[1])
		return ay == r.BBox[1]-float32(r.OffI[1]) || ay == r.BBox[4]-float32(r.OffI[1])
	}
	return false
}

// NavMesh is a stage's navigation data in stage-local coordinates.
type NavMesh struct {
	Points [][3]int32
	Polys  []NavPoly
	Models []string
	Grid   *resources.PFDGrid
	// Ref is the mesh's id in the footprint records (the nav object pointer
	// the original stores in polygon +0x6C and record +0 / +4); 0 = not
	// registered. Footprints are the records the wall pass-through rule, the
	// box state writer and the ground probe read; LoadWorld registers the
	// stage's record (RegisterFootprint), so an unregistered mesh has none
	// and every wall within the radius blocks.
	Ref        int32
	Footprints []ModelRec

	generation uint32

	// roomBatch > 0 holds back the room relabel of the state writers
	// (BatchStates); roomsStale marks that one is due.
	roomBatch  int
	roomsStale bool

	tree     *navTree // lazily built spatial index (navtree.go)
	treeOnce sync.Once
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
	m.RecomputeRooms() // 0x670980 ends with 0x675660
	return m
}

// RecomputeRooms is 0x675660 [C i55 Q1]: every polygon gets Room -1; then,
// for ids from the highest down, a polygon that is not blocked and has no
// label seeds a flood fill over its non-blocked neighbours (an intrusive
// stack through +0x44; narrow polygons included), labelling the component
// with the next number. Run after the load and after every polygon state
// write (gate block / unblock), so a closed gate can split a room in two.
func (m *NavMesh) RecomputeRooms() {
	for i := range m.Polys {
		m.Polys[i].Room = -1
	}
	pushed := make([]bool, len(m.Polys))
	var stack []int32
	n := int32(0)
	for i := len(m.Polys) - 1; i >= 0; i-- {
		if m.Polys[i].State == PolyBlocked || m.Polys[i].Room != -1 {
			continue
		}
		pushed[i] = true
		stack = append(stack[:0], int32(i))
		for len(stack) > 0 {
			j := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			p := &m.Polys[j]
			p.Room = n
			for _, nb := range p.Neighbors {
				if nb >= 0 && !pushed[nb] && m.Polys[nb].State != PolyBlocked {
					pushed[nb] = true
					stack = append(stack, nb)
				}
			}
		}
		n++
	}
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

// Contains reports whether (x, y) lies in polygon p (0x6718C0): blocked
// polygons never contain a point unless includeBlocked is set; the bounding box
// is inclusive and points on an edge count as inside [C: 0x6718C0 steps 1-3].
// With radius > 0 every side closer than radius is checked [C: step 4]: a side
// with a passable neighbour (state != blocked) walks into that neighbour
// (0x671CB0, each polygon visited once); a wall side fails.
// A wall side passes only when it lies exactly on its model's footprint
// rectangle (Footprints, see wallPasses); without records every wall blocks.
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
		cross := float32((x-x1)*float32(b[1]-a[1])) - float32((y-y1)*float32(b[0]-a[0]))
		if cross > 0 {
			return false
		}
	}
	if radius <= 0 {
		return true
	}
	r2 := radius * radius
	for k := range p.Verts {
		a, b := m.side(p, k)
		if segDist2(x, y, a, b) >= r2 {
			continue
		}
		nb := p.Neighbors[k]
		if nb >= 0 && m.Polys[nb].State != PolyBlocked {
			visited := map[int32]bool{p.ID - 1: true}
			if !m.clearance(&m.Polys[nb], x, y, radius, visited) {
				return false
			}
			continue
		}
		if m.wallPasses(a, b) {
			continue
		}
		return false
	}
	return true
}

// clearance is 0x671CB0: the radius walk over a neighbouring polygon. Already
// visited polygons pass.
func (m *NavMesh) clearance(p *NavPoly, x, y, radius float32, visited map[int32]bool) bool {
	if visited[p.ID-1] {
		return true
	}
	visited[p.ID-1] = true
	r2 := radius * radius
	for k := range p.Verts {
		a, b := m.side(p, k)
		if segDist2(x, y, a, b) >= r2 {
			continue
		}
		nb := p.Neighbors[k]
		if nb >= 0 && m.Polys[nb].State != PolyBlocked {
			if !m.clearance(&m.Polys[nb], x, y, radius, visited) {
				return false
			}
			continue
		}
		if m.wallPasses(a, b) {
			continue
		}
		return false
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
// SameFloorTolerance of z (0x66C020) [C]. Candidates come from the spatial
// index in DFS order (node, child 1, child 2) and are tested from the last to
// the first, so the winner is the last matching leaf in DFS order, not the
// highest id. The ground height is truncated toward zero (ftol).
func (m *NavMesh) FindPolygon(x, y, z, radius float32) *NavPoly {
	// 0x66C020 query box [C i55 Q3, dis 0x66C0FA..0x66C1B2]: x/y +- 1.0, z
	// +- (16.0 + 1.0), each truncated toward zero (__ftol); the radius only
	// reaches the per-polygon test. [PORT] z is not boxed: terrain (flag 0)
	// polygons have point z 0 in the shipped PFDs, so their boxes (rebuilt
	// from the points by 0x663CB0) sit at z 0 and the original's box only
	// matches them near z 0. 0x66C020 has one caller, the path request
	// 0x66CB40, which uses it only without a body polygon and falls back to
	// 0x66C710; the port's FindPolygon also stands in for the body polygon
	// the original keeps current (0x6AE8E0 / 0x6ADFD0), so it must find
	// terrain polygons at any height. The ground-height test below still
	// bounds z.
	x64, y64 := float64(x), float64(y)
	cand := m.spatialIndex().candidates(
		[3]int32{int32(x64 - 1.0), int32(y64 - 1.0), math.MinInt32},
		[3]int32{int32(x64 + 1.0), int32(y64 + 1.0), math.MaxInt32})
	for i := len(cand) - 1; i >= 0; i-- {
		p := &m.Polys[cand[i]]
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
// (0x66C710) [C]: a depth-first search of the spatial index. A node is entered
// only when its squared box distance is <= the best so far; a leaf's distance
// is the truncated minimum over its sides of the squared point-to-segment
// distance; strictly smaller replaces, so the earlier-visited wins ties; the
// nearer child (child 1 on ties) is visited first. There is no state test:
// blocked polygons are candidates too (0x66C710 / 0x675430) [C i55 Q3].
func (m *NavMesh) NearestPolygon(x, y float32) *NavPoly {
	t := m.spatialIndex()
	if len(t.nodes) == 0 {
		return nil
	}
	var best *NavPoly
	bestD := int64(0x7FFFFFFF)
	xi, yi := int64(x), int64(y)
	var visit func(ni int32)
	visit = func(ni int32) {
		n := &t.nodes[ni]
		if boxDist2(xi, yi, n) > bestD {
			return
		}
		if n.poly >= 0 {
			p := &m.Polys[n.poly]
			if len(p.Verts) == 0 {
				return
			}
			d := math.MaxFloat64
			for k := range p.Verts {
				a, b := m.side(p, k)
				d = math.Min(d, float64(segDist2(x, y, a, b)))
			}
			if di := int64(d); best == nil || di < bestD {
				best, bestD = p, di
			}
		}
		if n.c1 >= 0 {
			first, second := n.c1, n.c2
			if boxDist2(xi, yi, &t.nodes[n.c2]) < boxDist2(xi, yi, &t.nodes[n.c1]) {
				first, second = n.c2, n.c1
			}
			visit(first)
			visit(second)
		}
	}
	visit(0)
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

// SetBlocked writes a polygon's state +0x20 as the two run-time writers do
// (0x6AF710 for the polygon under a point, 0x6AFB10 for the polygons in a
// box): 1 for blocked, 0 for open, then the room labels are rebuilt
// (0x675660). Opening writes 0 even on a polygon the loader had marked
// narrow: neither writer recomputes that mark [C: dq 0x6AF710 l.53/59/91,
// 0x6AFB10 "*(poly + 0x20) = state"].
func (m *NavMesh) SetBlocked(id int32, blocked bool) {
	p := m.Poly(id)
	if p == nil {
		return
	}
	if blocked {
		p.State = PolyBlocked
	} else {
		p.State = PolyOpen
	}
	m.statesWritten()
}

// statesWritten is the 0x675660 call that ends both state writers; inside
// BatchStates it is held back to the end of the batch.
func (m *NavMesh) statesWritten() {
	if m.roomBatch > 0 {
		m.roomsStale = true
		return
	}
	m.RecomputeRooms()
}

// BatchStates runs fn and relabels the rooms once at its end when a state
// writer (SetBlocked, SetBoxState, SetPointState) wrote inside it. The
// original relabels after every write (0x6AF710 / 0x6AFB10 end with
// 0x675660); the labels are a pure function of the polygon states and no
// writer reads them, so one relabel after a run of writes gives the same
// labels [PORT: a stage show writes once per structure].
func (m *NavMesh) BatchStates(fn func()) {
	m.roomBatch++
	fn()
	m.roomBatch--
	if m.roomBatch == 0 && m.roomsStale {
		m.roomsStale = false
		m.RecomputeRooms()
	}
}

// BlockedWithin is the wall part of the polygon test 0x6718C0 (step 4) and
// its neighbour walk 0x671CB0 for a body of wall clearance radius standing
// at (x, y) on the open polygon p: it reports the blocked polygons behind
// the sides closer than radius, walking through open neighbours (each
// polygon once). hit is called with each such polygon's id and stops the
// walk by returning true; the result is whether it did.
func (m *NavMesh) BlockedWithin(p *NavPoly, x, y, radius float32, hit func(id int32) bool) bool {
	if p == nil || radius <= 0 {
		return false
	}
	return m.blockedWithin(p, x, y, radius, map[int32]bool{}, hit)
}

func (m *NavMesh) blockedWithin(p *NavPoly, x, y, radius float32, visited map[int32]bool, hit func(id int32) bool) bool {
	if visited[p.ID-1] {
		return false
	}
	visited[p.ID-1] = true
	r2 := radius * radius
	for k := range p.Verts {
		a, b := m.side(p, k)
		if segDist2(x, y, a, b) >= r2 {
			continue
		}
		nb := p.Neighbors[k]
		if nb < 0 {
			continue
		}
		if q := &m.Polys[nb]; q.State != PolyBlocked {
			if m.blockedWithin(q, x, y, radius, visited, hit) {
				return true
			}
		} else if hit(q.ID) {
			return true
		}
	}
	return false
}
