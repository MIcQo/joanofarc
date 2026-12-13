package ui

import "testing"

// The quit confirmation (no title, flags 3) must stay inside its rectangle:
// FRAME_L / FRAME_R are stored sideways 48 x 272 and GOLDBAR is 540 px wide.
func TestRealPopupStaysInsideFrame(t *testing.T) {
	a := realAssets(t)
	l := Layout{W: 1024, H: 768}
	p := &Popup{Flags: 3, Body: "Do you really want to quit?\n(you will lose all unsaved progress)", Layer: 2}
	r := p.Rect(a, l)
	quads, missing := BuildPopup(a, l, p).Expand(a)
	if len(missing) != 0 {
		t.Fatalf("missing: %v", missing)
	}
	for _, q := range quads {
		if q.X < r.X || q.Y < r.Y || q.X+q.W > r.X+r.W || q.Y+q.H > r.Y+r.H {
			t.Errorf("quad outside popup %+v: %v", r, q)
		}
	}
}
