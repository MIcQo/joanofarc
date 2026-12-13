package world

// navNode is one node of the polygon spatial index: a median-split AABB tree
// built lazily on the first query (0x6745E0 → 0x6747A0, pathsp.cpp). Leaves
// hold exactly one polygon (index into NavMesh.Polys); inner nodes hold none.
type navNode struct {
	min, max [3]int32
	c1, c2   int32 // child node indices, -1 for a leaf
	poly     int32 // polygon index for a leaf, else -1
}

type navTree struct {
	nodes []navNode
}

// spatialIndex returns the mesh's tree, building it on first use.
func (m *NavMesh) spatialIndex() *navTree {
	m.treeOnce.Do(func() { m.tree = buildNavTree(m) })
	return m.tree
}

// buildNavTree builds the tree exactly as 0x6747A0: elements are polygons 1..n
// in id order; the axis is chosen from the centroid extents and the elements
// are partitioned in place by 0x674FC0 (unstable swap partition).
func buildNavTree(m *NavMesh) *navTree {
	t := &navTree{}
	n := len(m.Polys)
	if n == 0 {
		return t
	}
	elems := make([]int32, n)
	for i := range elems {
		elems[i] = int32(i)
	}
	t.build(m, elems, 0, n)
	return t
}

func polyBox(p *NavPoly) (lo, hi [3]int32) {
	return [3]int32{p.BBox[0], p.BBox[1], p.BBox[2]}, [3]int32{p.BBox[3], p.BBox[4], p.BBox[5]}
}

// build creates the node for elems[lo:hi] and returns its index.
func (t *navTree) build(m *NavMesh, elems []int32, lo, hi int) int32 {
	idx := int32(len(t.nodes))
	t.nodes = append(t.nodes, navNode{c1: -1, c2: -1, poly: -1})
	var nmin, nmax, cmin, cmax [3]int32
	for i := lo; i < hi; i++ {
		pmin, pmax := polyBox(&m.Polys[elems[i]])
		for k := 0; k < 3; k++ {
			c := (pmin[k] + pmax[k]) / 2 // C integer division
			if i == lo {
				nmin[k], nmax[k], cmin[k], cmax[k] = pmin[k], pmax[k], c, c
				continue
			}
			nmin[k], nmax[k] = min(nmin[k], pmin[k]), max(nmax[k], pmax[k])
			cmin[k], cmax[k] = min(cmin[k], c), max(cmax[k], c)
		}
	}
	t.nodes[idx].min, t.nodes[idx].max = nmin, nmax
	if hi-lo == 1 {
		t.nodes[idx].poly = elems[lo]
		return idx
	}
	dx, dy, dz := cmax[0]-cmin[0], cmax[1]-cmin[1], cmax[2]-cmin[2]
	axis := 0
	if dx < dy || dx < dz {
		axis = 1
		if dy < dz {
			axis = 2
		}
	}
	var mid int
	if dx == 0 && dy == 0 && dz == 0 {
		mid = (lo + hi) / 2
	} else {
		// 0x674FC0 with comparator 0x6750B0: keep elements whose doubled
		// centroid is below the centre of the CENTROID box (built at
		// 0x674AB9..0x674AE4 from the centroid min/max, not the node's polygon
		// box) [C i55 Q3]; swap the others to the end and re-test the
		// swapped-in one.
		i, end := lo, hi
		for i < end {
			pmin, pmax := polyBox(&m.Polys[elems[i]])
			c := (pmin[axis]+pmax[axis])/2*2 - (cmin[axis] + cmax[axis])
			if c < 0 {
				i++
			} else {
				end--
				elems[i], elems[end] = elems[end], elems[i]
			}
		}
		mid = i
		// With a non-zero extent on the axis the min-centroid element goes
		// left and the max-centroid one right, so neither side is empty; the
		// original has no guard because it cannot occur.
		if mid == lo || mid == hi {
			panic("world: one-sided nav tree partition")
		}
	}
	c1 := t.build(m, elems, lo, mid)
	c2 := t.build(m, elems, mid, hi)
	t.nodes[idx].c1, t.nodes[idx].c2 = c1, c2
	return idx
}

// candidates appends the leaf polygons whose boxes overlap the query box on
// all three axes, visiting node, child 1, child 2 (0x6752C0 [C i55 Q3]): per
// axis (nmin <= q0 <= nmax) || (q0 <= nmin <= q1).
func (t *navTree) candidates(qmin, qmax [3]int32) []int32 {
	var out []int32
	if len(t.nodes) == 0 {
		return out
	}
	var visit func(ni int32)
	visit = func(ni int32) {
		n := &t.nodes[ni]
		for k := 0; k < 3; k++ {
			ok := (n.min[k] <= qmin[k] && qmin[k] <= n.max[k]) || (qmin[k] <= n.min[k] && n.min[k] <= qmax[k])
			if !ok {
				return
			}
		}
		if n.poly >= 0 {
			out = append(out, n.poly)
		}
		if n.c1 >= 0 {
			visit(n.c1)
			visit(n.c2)
		}
	}
	visit(0)
	return out
}

// boxDist2 is 0x663AD0: squared point-to-box distance in x/y (ints).
func boxDist2(x, y int64, n *navNode) int64 {
	var dx, dy int64
	if x < int64(n.min[0]) {
		dx = int64(n.min[0]) - x
	} else if x > int64(n.max[0]) {
		dx = x - int64(n.max[0])
	}
	if y < int64(n.min[1]) {
		dy = int64(n.min[1]) - y
	} else if y > int64(n.max[1]) {
		dy = y - int64(n.max[1])
	}
	return dx*dx + dy*dy
}
