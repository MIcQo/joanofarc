package engine

import "testing"

// TestOverheadSize: the bar size grows with view depth (0.24 x 0.06 per
// near-plane multiple, near 4.0), keeping a 4:1 bar of constant screen size
// [C i59, 0x4FB320].
func TestOverheadSize(t *testing.T) {
	w, h := overheadSize(400)
	if w != 24 || h != 6 {
		t.Fatalf("size at depth 400 = %v x %v, want 24 x 6", w, h)
	}
	if w2, h2 := overheadSize(800); w2 != 2*w || h2 != 2*h {
		t.Fatalf("size at depth 800 = %v x %v, want twice the depth-400 size", w2, h2)
	}
}
