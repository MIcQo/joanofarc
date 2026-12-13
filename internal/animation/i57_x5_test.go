package animation

import (
	"math"
	"testing"
)

// A singular matrix yields the DLL's 0xCCCCCCCC fill, not the identity
// (i57 D12); a regular one still inverts.
func TestD3DInverseSingularFill(t *testing.T) {
	var z d3dMat
	got := d3dInverse(&z)
	for i := range got {
		for j := range got[i] {
			if math.Float32bits(got[i][j]) != 0xCCCCCCCC {
				t.Fatalf("[%d][%d] = %v", i, j, got[i][j])
			}
		}
	}
	tiny := d3dMat{{1e-12, 0, 0, 0}, {0, 1e-12, 0, 0}, {0, 0, 1e-12, 0}, {0, 0, 0, 1e-12}} // 1/det overflows float32
	if g := d3dInverse(&tiny); math.Float32bits(g[0][0]) != 0xCCCCCCCC {
		t.Fatalf("overflowing reciprocal: %v", g[0][0])
	}
	m := d3dMat{{2, 0, 0, 0}, {0, 4, 0, 0}, {0, 0, 1, 0}, {1, 2, 3, 1}}
	inv := d3dInverse(&m)
	if p := d3dMul(&m, &inv); math.Abs(float64(p[0][0]-1)) > 1e-6 || math.Abs(float64(p[3][0])) > 1e-6 {
		t.Fatalf("inverse %v", p)
	}
}
