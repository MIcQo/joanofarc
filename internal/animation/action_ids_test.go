package animation

import "testing"

func TestLoopForAction(t *testing.T) {
	loops := map[int]bool{}
	for _, id := range []int{1, 4, 7, 9, 0xA, 0xB, 0xC, 0xD, 0x10, 0x43, 0x44, 0x45, 0x46, 0x54, 0x55, 0x56, 0x57, 0x59, 0x5A, 0x68, 0x69, 0x6A} {
		loops[id] = true
	}
	for id := 0; id < 0x70; id++ {
		if LoopForAction(id) != loops[id] {
			t.Errorf("id %#x loop = %v", id, LoopForAction(id))
		}
	}
	for _, n := range []string{"KNOCKDN", "KNOCKDN2", "KNOCKDN3", "H_DROP", "DNATKED"} {
		id, ok := ActionID(n)
		if !ok || LoopForAction(id) {
			t.Errorf("%s must not loop", n)
		}
	}
	if id, _ := ActionID("knockdn"); id != 0x40 {
		t.Error("case-insensitive lookup")
	}
	if id, ok := ActionID("NOPE"); ok || id != -1 || LoopsForMovement("NOPE") {
		t.Error("unknown name")
	}
}

func TestBlendForAction(t *testing.T) {
	cases := []struct {
		id, prev int
		want     bool
	}{
		{1, 0, true}, {1, 0x3A, false}, {7, 0x51, false}, {4, 0x65, false}, {4, 0x1C, true},
		{9, 0, false}, {0x10, 0, false},
		{0x43, 0, true}, {0x46, 0x4F, false}, {0x69, 0x52, false}, {0x69, 0x3A, true},
		{0x54, 0x4F, true}, {0x4F, 0, false}, {0x60, 0, false},
		{0x40, 0, true}, {0x4E, 0x4F, true},
	}
	for _, c := range cases {
		if got := BlendForAction(c.id, c.prev); got != c.want {
			t.Errorf("Blend(%#x,%#x) = %v", c.id, c.prev, got)
		}
	}
}

func TestIdleVariant(t *testing.T) {
	n := [3]int{}
	for i := 0; i < 1000; i++ {
		n[IdleVariant(float32(i)/1000, 0.2, 0.4)-1]++
	}
	if n[1] < 195 || n[1] > 205 || n[2] < 195 || n[2] > 205 || n[0] < 595 || n[0] > 605 {
		t.Errorf("distribution %v", n)
	}
	if IdleVariant(0.2, 0.2, 0.4) != 2 || IdleVariant(0.4, 0.2, 0.4) != 3 {
		t.Error("thresholds are <=, absolute")
	}
	if IdleStartOffsetMs(4, false) != 800 || IdleStartOffsetMs(4, true) != 0 {
		t.Error("idle offset")
	}
}

func TestActionIDExtra(t *testing.T) {
	if id, ok := ActionID("EXTRA3"); !ok || id != 0x6B+3 {
		t.Errorf("EXTRA3 = %#x %v", id, ok)
	}
}
