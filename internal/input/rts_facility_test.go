package input

import "testing"

// facWorld answers the kind-10 facility test with a fixed verdict.
type facWorld struct {
	*fakeWorld
	fac int32
	v   FacilityVerdict
	got [3]float32
}

func (w *facWorld) RTSFacility(p [3]float32, sel []int32) (int32, FacilityVerdict) {
	w.got = p
	return w.fac, w.v
}

// 0x44AC60 LAB_0044C25F: the facility test runs on the ground point before
// the move; kind 10 has no task, a stop gives no order at all.
func TestOrderFacilityKind10(t *testing.T) {
	w := &facWorld{fakeWorld: kindWorld(), fac: 3, v: FacilityOpen}
	r := NewRTS()
	r.Active, r.World = true, w
	r.Selected[2] = true
	ground := Pick{Ground: [3]float32{5, 6, 7}, OnMap: true}
	o, ok := r.Order(ground, false)
	if !ok || o.Kind != RTSKindFacility || o.Task != 0 || o.Target != 3 || w.got != ground.Ground {
		t.Fatalf("facility order %+v ok=%v", o, ok)
	}
	w.v = FacilityStop
	if _, ok := r.Order(ground, false); ok {
		t.Fatal("a stop verdict gives no order")
	}
	w.v = FacilityNone
	if o, ok := r.Order(ground, false); !ok || o.Task != TaskRTSMoveTo {
		t.Fatalf("no facility: move, got %+v", o)
	}
	// The plain world (no RTSFacilityWorld) moves.
	r.World = kindWorld()
	if o, _ := r.Order(ground, false); o.Task != TaskRTSMoveTo {
		t.Fatalf("plain world: %+v", o)
	}
}
