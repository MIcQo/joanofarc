package ui

import "testing"

// Lifecycle of the hit-combo widget [C i58 Q2].
func TestHitComboWidget(t *testing.T) {
	var c ComboWidget
	count := 1
	c.Hit(count, 0)
	if c.Active {
		t.Fatal("one hit opens nothing")
	}
	count = 2
	c.Hit(count, 1000)
	c.Step(1499, false, &count)
	if c.State != 1 {
		t.Fatalf("ramp %+v", c)
	}
	c.Step(1500, false, &count)
	if c.State != 3 || c.Shown != 2 {
		t.Fatalf("open %+v", c)
	}
	count = 3
	c.Step(1600, false, &count) // a new hit restarts the 2000 ms
	c.Step(3599, false, &count)
	if count != 3 || c.State != 3 {
		t.Fatalf("closed early %+v", c)
	}
	c.Step(3600, false, &count)
	if count != 0 || c.State != 5 {
		t.Fatalf("close %+v count %d", c, count)
	}
	c.Step(3899, false, &count)
	if c.Active {
		t.Fatalf("fade %+v", c)
	}
	// RTS while open: counter zeroed, the widget never opens again.
	count = 2
	c.Hit(count, 5000)
	c.Step(5010, true, &count)
	count = 5
	c.Hit(count, 6000)
	if count != 5 || !c.Active || c.State != 0 {
		t.Fatalf("RTS quirk %+v", c)
	}
	f := newFake().add(TableMGEXP, "COMBO1", 200, 28, 0, 0)
	if len(BuildHitCombo(f, Default, &c, 6000).Cmds) != 0 {
		t.Fatal("dead widget draws")
	}
}

// 2 ms vs 33 ms ticks close the widget at the same game time.
func TestHitComboFrameIndependent(t *testing.T) {
	run := func(step uint32) (closeAt uint32) {
		var c ComboWidget
		count := 2
		c.Hit(count, 0)
		for now := step; now < 5000; now += step {
			c.Step(now, false, &count)
			if c.State == 5 {
				return c.T0
			}
		}
		return 0
	}
	if a, b := run(2), run(33); a != b || a != 2000 {
		t.Fatalf("fade start 2 ms %d vs 33 ms %d", a, b)
	}
}

// Geometry at full size: COMBO1 at (824, H-455), units digit 784..864.
func TestHitComboDraw(t *testing.T) {
	f := newFake().add(TableMGEXP, "COMBO1", 200, 28, 0, 0)
	c := ComboWidget{Active: true, State: 3, Shown: 12}
	got := map[string]Cmd{}
	for _, cm := range BuildHitCombo(f, Default, &c, 0).Cmds {
		got[cm.Sprite] = cm
	}
	if g := got["COMBO1"]; g.X != 824 || g.Y != 768-455 || g.DstW != 200 {
		t.Fatalf("COMBO1 %+v", g)
	}
	if g := got["C2-1"]; g.X != 784 || g.Y != 282 || g.DstH != 62 {
		t.Fatalf("units %+v", g)
	}
	if g := got["C1-1"]; g.X != 704 {
		t.Fatalf("tens %+v", g)
	}
}
