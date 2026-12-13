package ui

import "testing"

func xpFake() *fakeAssets {
	f := newFake().add(TableMGEXP, "EXPTEXT", 124, 32, 0, 0).add(TableMGEXP, "EXPTEXT2", 124, 32, 0, 0)
	for d := 0; d < 10; d++ {
		for _, k := range []string{"1", "2", "3"} {
			f.add(TableMGEXP, "E"+string(rune('0'+d))+"_"+k, 80, 52, 0, 0)
		}
	}
	return f
}

// The odometer rolls to the target, holds 1500 ms, flies out over 300 ms and
// pops; the next queued gain follows [C i58 Q1].
func TestXPOdometerSequence(t *testing.T) {
	var o XPOdometer
	o.Push(25)
	o.Push(7)
	if o.Len() != 2 {
		t.Fatal("queue")
	}
	// Roll 25: units 0->2->4->5 (+2 while the gap >= 2), then tens 0->2:
	// four frames; the fifth sees every digit match (state 1), the sixth
	// enters state 2.
	for i := 0; i < 4; i++ {
		o.Advance(XPFrameMs)
	}
	if e := o.q[0]; e.shown != 25 || e.state != 0 {
		t.Fatalf("roll %+v", e)
	}
	o.Advance(2 * XPFrameMs)
	if o.q[0].state != 2 {
		t.Fatalf("state %d", o.q[0].state)
	}
	o.Advance(1500 + XPFrameMs) // hold, then (2 digits) straight to state 4
	if o.q[0].state != 4 {
		t.Fatalf("after hold: state %d", o.q[0].state)
	}
	o.Advance(300)
	if o.Len() != 1 || o.q[0].target != 7 {
		t.Fatalf("pop: %+v", o.q)
	}
	for i := 0; i < 20; i++ {
		o.Push(1)
	}
	if o.Len() != 9 {
		t.Fatalf("queue cap %d", o.Len())
	}
}

// Frame length independence: 2 ms and 33 ms steps reach the same state.
func TestXPOdometerFrameIndependent(t *testing.T) {
	run := func(step int64, total int64) XPOdometer {
		var o XPOdometer
		o.Push(1234)
		o.Push(56)
		for el := int64(0); el < total; el += step {
			o.Advance(step)
		}
		return o
	}
	for _, total := range []int64{66, 660, 1980, 2310, 3960, 4290} {
		a, b := run(2, total), run(33, total)
		if a.now != b.now || a.Len() != b.Len() || (a.Len() > 0 && a.q[0] != b.q[0]) {
			t.Fatalf("t=%d: 2 ms %+v vs 33 ms %+v", total, a.q, b.q)
		}
	}
}

// Draw positions: digits at W-80-80i, y H-320; the label slides in from the
// right edge to W-125 over 200 ms.
func TestXPOdometerDraw(t *testing.T) {
	f := xpFake()
	var o XPOdometer
	if len(BuildXPOdometer(f, Default, &o).Cmds) != 0 {
		t.Fatal("empty queue draws nothing")
	}
	o.Push(30)
	o.Advance(XPFrameMs) // one frame: tens 0->2; label 2/200 in
	got := map[string][2]int{}
	for _, c := range BuildXPOdometer(f, Default, &o).Cmds {
		got[c.Sprite] = [2]int{c.X, c.Y}
	}
	if got["EXPTEXT"] != [2]int{1022, 768 - 260} {
		t.Fatalf("label %v", got)
	}
	if got["E0_1"] != [2]int{1024 - 80, 768 - 320} || got["E2_1"] != [2]int{1024 - 160, 768 - 320} {
		t.Fatalf("digits %v", got)
	}
}
