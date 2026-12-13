package physics

import "testing"

func TestHorseGaitSwitchesAfterOneSecond(t *testing.T) {
	var h HorseMove
	c, a, ok := h.Step(true, 33)
	if !ok || c != 5 || a != 40 {
		t.Fatalf("walk: %v %v %v", c, a, ok)
	}
	var last float32
	for i := 0; i < 40; i++ {
		last, _, _ = h.Step(true, 33)
	}
	if last != HorseGallopCap {
		t.Fatalf("after ~1.3 s: cap %v", last)
	}
	if c, a, _ := h.Step(true, 33); c != 10 || a != 55 {
		t.Fatalf("gallop %v %v", c, a)
	}
	if _, _, ok := h.Step(false, 33); ok {
		t.Fatal("stop")
	}
	if c, _, _ := h.Step(true, 33); c != 5 {
		t.Fatal("stop clears the stamp")
	}
}

func TestHorseGallopBoundary(t *testing.T) {
	var h HorseMove
	h.Step(true, 0)
	if c, _, _ := h.Step(true, 999); c != 5 {
		t.Fatalf("999 ms: %v", c)
	}
	if c, _, _ := h.Step(true, 1); c != 10 {
		t.Fatalf("1000 ms: %v", c)
	}
}

func TestAirSteer(t *testing.T) {
	st := false
	if h := AirSteer(0, 90, 1, &st); h != 0 || st {
		t.Fatal("ascending: no steer")
	}
	if h := AirSteer(0, 90, -1, &st); h != 30 || !st {
		t.Fatalf("limited to 30: %v", h)
	}
	if h := AirSteer(30, 90, -1, &st); h != 30 {
		t.Fatal("once per jump")
	}
	st = false
	if h := AirSteer(10, 350, -1, &st); h != 350 {
		t.Fatalf("shorter way round: %v", h)
	}
	st = false
	if h := AirSteer(0, 20, -1, &st); h != 20 {
		t.Fatalf("within limit: %v", h)
	}
}
