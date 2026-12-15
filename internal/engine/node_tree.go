package engine

// World node tree (BVH) of the node query 0x429090 [C i71 Q4a].
//
// 0x44A260 builds it lazily (world +0x7E == 0) over a copy of the node list
// with 0x548880(parent, a, b), recursive over A[a..b):
//   - cbox = AABB of the node box centres (0x60D3A0: (min + max) * 0.5);
//   - ext = cbox.max - cbox.min; axis = (ext.x < ext.y || ext.x < ext.z) ?
//     (ext.y < ext.z ? 2 : 1) : 0;
//   - b - a == 1: a leaf holding A[a];
//   - else the split is (a + b) / 2 when ext is 0 on every axis, otherwise
//     a + partition(A[a..b), centre[axis] < centre(cbox)[axis]) with the
//     in-place swap-with-last partition 0x5499B0;
//   - left = build(a, m), right = build(m, b).
//
// The query walk 0x54AD90 is pre-order with the inclusive overlap test
// 0x60D6B0: a node box that misses the query prunes its subtree, a leaf is
// emitted when its box overlaps, then left, then right. An inner box is the
// union of its leaves' boxes, so for any query the candidates are exactly
// the overlapping leaves in the tree's leaf order (left to right); the port
// keeps that order (treeOrder) and filters it per query.

// treeOrder is the leaf order of the world node tree, built on first use;
// the node list of a mission does not change after newNodeStream (0x54A040
// invalidates the tree only on a node add, 0x547BF0).
func (s *nodeStream) treeOrder() []*streamNode {
	if s.tree == nil && len(s.nodes) > 0 {
		s.tree = nodeTreeLeaves(s.nodes)
	}
	return s.tree
}

// candidates is 0x429090 for a box q: the nodes whose box overlaps q
// (inclusive), in the pre-order of the walk 0x54AD90.
func (s *nodeStream) candidates(q box3) []*streamNode {
	var out []*streamNode
	for _, n := range s.treeOrder() {
		if n.box.overlaps(q) {
			out = append(out, n)
		}
	}
	return out
}

// nodeTreeLeaves builds 0x548880 over a copy of nodes and returns its leaves
// left to right.
func nodeTreeLeaves(nodes []*streamNode) []*streamNode {
	a := append([]*streamNode(nil), nodes...)
	out := make([]*streamNode, 0, len(a))
	var build func(lo, hi int)
	build = func(lo, hi int) {
		if hi-lo == 1 {
			out = append(out, a[lo])
			return
		}
		cmin, cmax := nodeBoxCentre(a[lo].box), nodeBoxCentre(a[lo].box)
		for i := lo + 1; i < hi; i++ {
			c := nodeBoxCentre(a[i].box)
			for k := 0; k < 3; k++ {
				cmin[k] = min(cmin[k], c[k])
				cmax[k] = max(cmax[k], c[k])
			}
		}
		var ext [3]float32
		for k := range ext {
			ext[k] = cmax[k] - cmin[k]
		}
		axis := 0
		if ext[0] < ext[1] || ext[0] < ext[2] {
			axis = 1
			if ext[1] < ext[2] {
				axis = 2
			}
		}
		m := (lo + hi) / 2
		if ext != ([3]float32{}) {
			pivot := (cmin[axis] + cmax[axis]) * 0.5
			m = lo + partitionNodes(a[lo:hi], func(n *streamNode) bool { return nodeBoxCentre(n.box)[axis] < pivot })
		}
		build(lo, m)
		build(m, hi)
	}
	if len(a) > 0 {
		build(0, len(a))
	}
	return out
}

// partitionNodes is 0x5499B0: an element that passes left stays (i++), any
// other is swapped with the last unchecked one and the count shrinks; the
// result is the count of the left part. It is unstable: elements equal to
// the pivot go right.
func partitionNodes(a []*streamNode, left func(*streamNode) bool) int {
	i, n := 0, len(a)
	for i < n {
		if left(a[i]) {
			i++
			continue
		}
		if i != n-1 {
			a[i], a[n-1] = a[n-1], a[i]
		}
		n--
	}
	return n
}

// nodeBoxCentre is 0x60D3A0: the box midpoint, (min + max) * 0.5 per axis.
func nodeBoxCentre(b box3) [3]float32 {
	return [3]float32{(b.min[0] + b.max[0]) * 0.5, (b.min[1] + b.max[1]) * 0.5, (b.min[2] + b.max[2]) * 0.5}
}
