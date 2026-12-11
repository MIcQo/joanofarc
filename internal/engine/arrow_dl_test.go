package engine

import "testing"

// i33 1.4: arrows scale DL by the RANGE_DISTANCE fold (integer); a fold of 0
// keeps the plain DL [H].
func TestArrowDistanceLimit(t *testing.T) {
	if got := ArrowDistanceLimit(3000, 20); got != 600 {
		t.Fatalf("fold 20: %d", got)
	}
	if got := ArrowDistanceLimit(3000, 125); got != 3750 {
		t.Fatalf("fold 125: %d", got)
	}
	if got := ArrowDistanceLimit(3000, 0); got != 3000 {
		t.Fatalf("fold 0: %d", got)
	}
}
