package input

import "testing"

// Kind 8 has no != target test: a selected target above level 2 gets task 10
// too (0x44F750 l.340-372, i57 row 10).
func TestRTSFollowIncludesSelectedTarget(t *testing.T) {
	w := kindWorld()
	r := kindRTS(w, 4, 10) // knight (level 3) and the level-4 target itself
	o, ok := r.Order(pickUnit(10, true), false)
	if !ok || o.Kind != RTSKindFollow || len(o.Units) != 2 {
		t.Fatalf("follow %+v", o)
	}
	has := map[int32]bool{}
	for _, u := range o.Units {
		has[u] = true
	}
	if !has[4] || !has[10] {
		t.Fatalf("followers %v", o.Units)
	}
}
