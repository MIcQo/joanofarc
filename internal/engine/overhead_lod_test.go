package engine

import "testing"

// The driver gate unit+0x22 < 3 of 0x43B890: classes 1 and 2 (<= 4000 units)
// get a bar, classes 3 and 4 do not [C i58 Q3, 0x508880].
func TestOverheadLOD(t *testing.T) {
	ref := [3]float32{100, 100, 0}
	for _, c := range []struct {
		dx   float32
		want bool
	}{{0, true}, {1999, true}, {3999, true}, {4001, false}, {7000, false}, {9000, false}} {
		if got := overheadLOD(ref, [3]float32{100 + c.dx, 100, 50}, true); got != c.want {
			t.Fatalf("dx %v: got %v want %v", c.dx, got, c.want)
		}
	}
	if overheadLOD(ref, ref, false) {
		t.Fatal("no controlled hero is class 4")
	}
}
