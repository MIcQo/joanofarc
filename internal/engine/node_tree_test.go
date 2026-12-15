package engine

import (
	"testing"

	"joanofarc/internal/world"
)

func treeNode(x0, x1 float32) *streamNode {
	return &streamNode{stage: &world.Stage{}, box: box3{min: [3]float32{x0, 0, -nodeBoxHalfZ}, max: [3]float32{x1, 1000, nodeBoxHalfZ}}}
}

// 0x548880 / 0x5499B0 [C i71 Q4a]: the leaf order follows the centre split,
// not the node list; equal centres split at (a + b) / 2 and keep the list.
func TestNodeTreeLeafOrder(t *testing.T) {
	a, b, c := treeNode(2000, 3000), treeNode(0, 1000), treeNode(500, 1500)
	// Centres 2500, 500, 1000; pivot 1500: A swaps with C -> [C B | A]; then
	// [C B] pivot 750: C swaps with B -> [B | C]. Leaves B, C, A.
	got := nodeTreeLeaves([]*streamNode{a, b, c})
	if len(got) != 3 || got[0] != b || got[1] != c || got[2] != a {
		t.Fatalf("leaf order %v", got)
	}
	d, e := treeNode(0, 1000), treeNode(0, 1000)
	if got := nodeTreeLeaves([]*streamNode{d, e}); got[0] != d || got[1] != e {
		t.Fatal("equal centres did not keep the list order")
	}
}

// 0x54A2C0 takes the first candidate of 0x429090 when no loaded sector
// holds the point: with overlapping boxes the tree order (smaller centre
// first here) decides, not the node list.
func TestNodeLookupUsesTreeOrder(t *testing.T) {
	c, b := treeNode(500, 1500), treeNode(0, 1000)
	s := &nodeStream{nodes: []*streamNode{c, b}, links: map[int32]*streamNode{}, sectors: map[int32]sectorRef{}}
	n, _, found := s.lookup(7, [3]float32{700, 10, 0})
	if found || n != b {
		t.Fatalf("lookup gave %v (found %v), want the tree's first candidate", n, found)
	}
	if got := s.candidates(box3{min: [3]float32{1200, 10, 0}, max: [3]float32{1200, 10, 0}}); len(got) != 1 || got[0] != c {
		t.Fatalf("candidates %v", got)
	}
}
