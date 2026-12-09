package world

import "math"

// SearchOptions are the caller arguments of the path search (0x66CB40 →
// 0x66CE30).
type SearchOptions struct {
	// Radius is the unit radius. Values below MinSearchRadius count as 0; a
	// non-zero radius skips narrow polygons.
	Radius float32
	// MaxIterations bounds the number of polygons expanded (0 = DefaultMaxIterations).
	MaxIterations int
	// Lane and SizeBias shape f: f = g + h − (bboxW + bboxH)·(id mod 3 == Lane ? 6 : 4)·SizeBias.
	// The standard caller passes Lane −1 (never matches) and the nav object's
	// bias field, which the constructor zeroes.
	Lane     int32
	SizeBias int32
}

// DefaultMaxIterations is used when SearchOptions.MaxIterations is 0.
const DefaultMaxIterations = 4096

// DefaultSearch is the standard caller's argument set.
var DefaultSearch = SearchOptions{Lane: -1}

// RoutePoint is one waypoint. Portal points keep their portal segment (A, B)
// so smoothing can slide them along it.
type RoutePoint struct {
	Pos      [3]float32
	Portal   bool
	A, B     [3]int32
	PolyFrom int32 // polygon id on the start side of the portal (0 for end points)
}

// Route is a path result. Points are stored goal-first, as in the original
// route object (0x66E8D0 indexes from the end): Points[0] is the goal and the
// last point is the start.
type Route struct {
	Points []RoutePoint
	// Reached is false when the goal polygon was not reached; the route then
	// leads towards the expanded polygon closest to the goal (by h + g/16) and
	// carries no start point.
	Reached bool
	// Expanded counts polygons taken off the open list.
	Expanded int
	// Polys lists the polygon ids from the goal side to the start side.
	Polys []int32
}

// Walk returns the points in travel order (start first).
func (r *Route) Walk() [][3]float32 {
	out := make([][3]float32, len(r.Points))
	for i, p := range r.Points {
		out[len(r.Points)-1-i] = p.Pos
	}
	return out
}

// dist2D is 0x590410 → 0x5903D0: integer Euclidean distance, truncated.
func dist2D(x1, y1, x2, y2 int32) int32 {
	dx, dy := int64(x2-x1), int64(y2-y1)
	return int32(math.Sqrt(float64(dx*dx + dy*dy)))
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// precedes is the open-list order (0x664B00 → 0x66FCA0): a sorts before or
// together with b when its class maximum is lower, or equal with f ≤ b.f.
func precedes(a, b *NavPoly) bool {
	return cmpNodes(a.f, a.classMax, b.f, b.classMax) < 1
}

func cmpNodes(fa int32, ca int16, fb int32, cb int16) int32 {
	if ca == cb {
		return fa - fb
	}
	return int32(ca) - int32(cb)
}

func (o SearchOptions) bias(p *NavPoly) int32 {
	mult := int32(4)
	if p.ID%3 == o.Lane {
		mult = 6
	}
	return (abs32(p.BBox[3]-p.BBox[0]) + abs32(p.BBox[4]-p.BBox[1])) * mult * o.SizeBias
}

// visit is 0x664920: stamp the polygon, reset its links and recompute its
// reference point, then attach it under parent (−1 = none).
func (m *NavMesh) visit(idx int32, stamp uint32, parent int32) {
	p := &m.Polys[idx]
	p.stamp = stamp
	p.parent = -1
	p.next = -1
	p.refX, p.refY, p.refZ = m.centroid(p)
	p.children = p.children[:0]
	p.closed = false
	m.reparent(idx, parent)
}

// reparent is 0x664EB0.
func (m *NavMesh) reparent(idx, parent int32) {
	p := &m.Polys[idx]
	if p.parent == parent {
		return
	}
	if p.parent >= 0 {
		old := &m.Polys[p.parent]
		for k := len(old.children) - 1; k >= 0; k-- {
			if old.children[k] == idx {
				old.children = append(old.children[:k], old.children[k+1:]...)
				break
			}
		}
		p.parent = -1
	}
	if parent >= 0 {
		m.Polys[parent].children = append(m.Polys[parent].children, idx)
		p.parent = parent
	}
}

// propagate is 0x66DDB0: after a polygon's cost improved, recompute its
// descendants' g, f and class terms (their open-list positions are not
// re-sorted, as in the original).
func (m *NavMesh) propagate(idx int32, o SearchOptions) {
	p := &m.Polys[idx]
	for _, ci := range p.children {
		c := &m.Polys[ci]
		c.g = p.g + dist2D(p.refX, p.refY, c.refX, c.refY)
		c.f = c.g + c.h - o.bias(c)
		c.classSum = p.classSum + int32(c.Class)
		c.classMax = max(c.Class, p.classMax)
		m.propagate(ci, o)
	}
}

// FindPath searches from the start polygon towards (gx, gy, gz). start is the
// unit position; startPoly is the polygon found for it (FindPolygon, falling
// back to NearestPolygon). Coordinates are stage-local.
func (m *NavMesh) FindPath(startPoly *NavPoly, sx, sy, sz, gx, gy, gz float32, o SearchOptions) *Route {
	route := &Route{}
	if startPoly == nil {
		return route
	}
	if o.Radius < MinSearchRadius {
		o.Radius = 0
	}
	if o.MaxIterations <= 0 {
		o.MaxIterations = DefaultMaxIterations
	}
	// Generation stamps: the first search clears every stamp and starts at 1.
	if m.generation == 0 {
		for i := range m.Polys {
			m.Polys[i].stamp = 0
		}
		m.generation = 1
	}
	stamp := m.generation
	m.generation++

	goalX, goalY, goalZ := int32(gx), int32(gy), int32(gz)
	startX, startY, startZ := int32(sx), int32(sy), int32(sz)
	route.Points = append(route.Points, RoutePoint{Pos: [3]float32{float32(goalX), float32(goalY), float32(goalZ)}})

	found, best := m.search(startPoly, startX, startY, gx, gy, goalX, goalY, stamp, o, route)
	if found == trivialPath {
		// The start polygon already contains the goal: no portals.
		route.Reached = true
		route.Polys = append(route.Polys, startPoly.ID)
		route.Points = append(route.Points, RoutePoint{Pos: [3]float32{float32(startX), float32(startY), float32(startZ)}})
		return route
	}
	if found >= 0 {
		route.Reached = true
		m.appendPortals(route, found)
		route.Points = append(route.Points, RoutePoint{Pos: [3]float32{float32(startX), float32(startY), float32(startZ)}})
		return route
	}
	if best >= 0 {
		m.appendPartial(route, best, goalX, goalY)
	}
	return route
}

const trivialPath = -2

// search runs the A* loop. It returns the index of the polygon that contains
// the goal (or −1) and, on failure, the best partial target (or −1).
func (m *NavMesh) search(startPoly *NavPoly, startX, startY int32, gx, gy float32, goalX, goalY int32, stamp uint32, o SearchOptions, route *Route) (found, best int32) {
	startIdx := startPoly.ID - 1
	if m.Contains(startPoly, gx, gy, 0, false) {
		return trivialPath, -1
	}
	m.visit(startIdx, stamp, -1)
	sp := &m.Polys[startIdx]
	sp.g = 0
	sp.h = dist2D(goalX, goalY, startX, startY)
	sp.f = sp.g + sp.h - o.bias(sp)
	sp.classSum = int32(sp.Class)
	sp.classMax = max(sp.Class, 0)

	open, closed := startIdx, int32(-1)
	for budget := o.MaxIterations; open >= 0 && budget > 0; budget-- {
		cur := open
		cp := &m.Polys[cur]
		open = cp.next
		cp.next = -1
		route.Expanded++
		if m.Contains(cp, gx, gy, 0, false) {
			return cur, -1
		}
		for k := range cp.Verts {
			nb := cp.Neighbors[k]
			if nb < 0 || nb == cp.parent {
				continue
			}
			np := &m.Polys[nb]
			if np.State == PolyBlocked || (np.State == PolyNarrow && o.Radius > 0) {
				continue
			}
			var stepFromX, stepFromY int32
			if cur == startIdx {
				stepFromX, stepFromY = startX, startY
			} else {
				stepFromX, stepFromY = cp.refX, cp.refY
			}
			if np.stamp != stamp {
				m.visit(nb, stamp, cur)
				np.g = cp.g + dist2D(np.refX, np.refY, stepFromX, stepFromY)
				np.h = dist2D(goalX, goalY, np.refX, np.refY)
				np.f = np.g + np.h - o.bias(np)
				np.classSum = cp.classSum + int32(np.Class)
				np.classMax = max(np.Class, cp.classMax)
				open = m.insertOpen(open, nb, false)
				continue
			}
			g := cp.g + dist2D(np.refX, np.refY, stepFromX, stepFromY)
			h := np.h
			f := g + h - o.bias(np)
			// The original adds the neighbour's own running sum here.
			sum := cp.classSum + np.classSum
			cmax := max(np.Class, cp.classMax)
			if cmpNodes(f, cmax, np.f, np.classMax) >= 0 {
				continue
			}
			m.reparent(nb, cur)
			np.g, np.h, np.f, np.classSum, np.classMax = g, h, f, sum, cmax
			if !np.closed {
				open = m.removeOpen(open, nb)
				open = m.insertOpen(open, nb, true)
			}
			if len(np.children) > 0 {
				m.propagate(nb, o)
			}
		}
		cp.next = closed
		closed = cur
		cp.closed = true
	}

	// Not reached: pick the polygon minimising h + g/16, closed list first.
	best = -1
	var bestScore int32
	for _, head := range []int32{closed, open} {
		for i := head; i >= 0; i = m.Polys[i].next {
			p := &m.Polys[i]
			score := p.h + p.g/16
			if best < 0 || score < bestScore {
				best, bestScore = i, score
			}
		}
	}
	return -1, best
}

// insertOpen puts idx into the sorted open list. A re-insert after a cost
// improvement goes to the front when its f is ≤ the head's f; otherwise both
// cases walk to the first node it precedes.
func (m *NavMesh) insertOpen(head, idx int32, reinsert bool) int32 {
	p := &m.Polys[idx]
	if head < 0 {
		p.next = -1
		return idx
	}
	h := &m.Polys[head]
	if (reinsert && p.f <= h.f) || (!reinsert && precedes(p, h)) {
		p.next = head
		return idx
	}
	at := head
	for {
		nx := m.Polys[at].next
		if nx < 0 || precedes(p, &m.Polys[nx]) {
			break
		}
		at = nx
	}
	p.next = m.Polys[at].next
	m.Polys[at].next = idx
	return head
}

func (m *NavMesh) removeOpen(head, idx int32) int32 {
	p := &m.Polys[idx]
	if head == idx {
		h := p.next
		p.next = -1
		return h
	}
	at := head
	for at >= 0 {
		nx := m.Polys[at].next
		if nx == idx {
			m.Polys[at].next = p.next
			break
		}
		if nx < 0 {
			// Not on the list: the original then splices nothing in and only
			// clears the link.
			break
		}
		at = nx
	}
	p.next = -1
	return head
}

// appendPortals walks from polygon idx up the parent chain, adding the
// midpoint of each portal crossed (goal side first).
func (m *NavMesh) appendPortals(route *Route, idx int32) {
	for i := idx; i >= 0; {
		p := &m.Polys[i]
		if len(route.Polys) == 0 || route.Polys[len(route.Polys)-1] != p.ID {
			route.Polys = append(route.Polys, p.ID)
		}
		if p.parent < 0 {
			break
		}
		for k := range p.Verts {
			if p.Neighbors[k] != p.parent {
				continue
			}
			a, b := m.side(p, k)
			route.Points = append(route.Points, RoutePoint{
				Pos: [3]float32{
					float32(a[0]+b[0]) / 2,
					float32(a[1]+b[1]) / 2,
					float32(a[2]+b[2]) / 2,
				},
				Portal: true, A: a, B: b, PolyFrom: m.Polys[p.parent].ID,
			})
			break
		}
		i = p.parent
	}
}

// appendPartial adds the best polygon's reference point, the points where the
// line from it to the goal leaves the polygon (each side that crosses further
// along that line than the previous one adds a point, 0x66DF30/0x66FC50), and
// the portals back to the start.
func (m *NavMesh) appendPartial(route *Route, idx int32, goalX, goalY int32) {
	p := &m.Polys[idx]
	route.Points = append(route.Points, RoutePoint{Pos: [3]float32{float32(p.refX), float32(p.refY), float32(p.refZ)}})
	prevNum, prevDen := int64(0), int64(1)
	for k := range p.Verts {
		a, b := m.side(p, k)
		den, ua, ub := segCross(p.refX, p.refY, goalX, goalY, a[0], a[1], b[0], b[1])
		if den == 0 || ub < 0 || ub > den || ua*prevDen <= prevNum*den {
			continue
		}
		z := a[2] + mulDiv(b[2]-a[2], ub, den)
		y := a[1] + mulDiv(b[1]-a[1], ub, den)
		x := a[0] + mulDiv(b[0]-a[0], ub, den)
		route.Points = append(route.Points, RoutePoint{Pos: [3]float32{float32(x), float32(y), float32(z)}})
		prevNum, prevDen = ua, den
	}
	m.appendPortals(route, idx)
}

// segCross is 0x66DF30 for segments P1→P2 and P3→P4: den = |cross|, ua is the
// numerator along P1→P2 and ub along P3→P4 (both sign-adjusted with den).
func segCross(x1, y1, x2, y2, x3, y3, x4, y4 int32) (den, ua, ub int64) {
	d := int64(y2-y1)*int64(x4-x3) - int64(x2-x1)*int64(y4-y3)
	a := int64(y3-y1)*int64(x4-x3) - int64(x3-x1)*int64(y4-y3)
	b := int64(x2-x1)*int64(y3-y1) - int64(y2-y1)*int64(x3-x1)
	if d < 0 {
		d, a, b = -d, -a, -b
	}
	return d, a, b
}

func mulDiv(v int32, num, den int64) int32 {
	return int32(int64(v) * num / den)
}

// Smooth straightens a route in place [H: approximation of 0x66ECE0, a funnel
// pass over the portal segments whose helpers were not decoded]. Walking from
// the start, each portal point slides along its portal (kept width/2 away from
// the portal ends) to where the line from the previous point to the next
// point crosses it. Points closer than 0.5 units in x and y to their
// predecessor are dropped, as in the original.
func (r *Route) Smooth(width float32) {
	n := len(r.Points)
	for i := n - 2; i >= 1; i-- { // travel order: index n−1 is the start
		p := &r.Points[i]
		if !p.Portal {
			continue
		}
		prev := r.Points[i+1].Pos
		next := r.Points[i-1].Pos
		p.Pos = portalCrossing(prev, next, p.A, p.B, width/2)
	}
	out := r.Points[:0]
	for i, p := range r.Points {
		if i > 0 {
			q := out[len(out)-1].Pos
			if math.Abs(float64(p.Pos[0]-q[0])) < 0.5 && math.Abs(float64(p.Pos[1]-q[1])) < 0.5 {
				continue
			}
		}
		out = append(out, p)
	}
	r.Points = out
}

// portalCrossing returns the point on segment a–b (shrunk by margin at each
// end) closest to where the line from→to crosses it.
func portalCrossing(from, to [3]float32, a, b [3]int32, margin float32) [3]float32 {
	ax, ay, az := float64(a[0]), float64(a[1]), float64(a[2])
	dx, dy, dz := float64(b[0])-ax, float64(b[1])-ay, float64(b[2])-az
	l := math.Hypot(dx, dy)
	lo, hi := 0.5, 0.5
	if l > 0 && l > 2*float64(margin) {
		lo, hi = float64(margin)/l, 1-float64(margin)/l
	}
	t := 0.5
	ex, ey := float64(to[0]-from[0]), float64(to[1]-from[1])
	if den := ex*dy - ey*dx; den != 0 {
		t = (ex*(float64(from[1])-ay) - ey*(float64(from[0])-ax)) / den
	}
	t = math.Max(lo, math.Min(hi, t))
	return [3]float32{float32(ax + t*dx), float32(ay + t*dy), float32(az + t*dz)}
}
