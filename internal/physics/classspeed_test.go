package physics

import (
	"math"
	"testing"

	"joanofarc/internal/resources"
)

func TestDistanceClassAndFactor(t *testing.T) {
	cases := []struct {
		d       float32
		hero    bool
		present bool
		class   int
	}{
		{0, false, true, 1}, {2000, false, true, 1}, {2001, false, true, 2}, {4000, false, true, 2},
		{4001, false, true, 3}, {8000, false, true, 3}, {8001, false, true, 4},
		{9000, true, true, 1}, {0, false, false, 4},
	}
	for _, c := range cases {
		if got := DistanceClass(c.d*c.d, c.hero, c.present); got != c.class {
			t.Errorf("dist %v hero %v present %v: class %d want %d", c.d, c.hero, c.present, got, c.class)
		}
	}
	if ClassSpeedFactor(1, 5) != 1 || ClassSpeedFactor(2, 5) != 1.4 || ClassSpeedFactor(2, 20) != 1 ||
		ClassSpeedFactor(3, 5) != 1.8 || ClassSpeedFactor(4, 30) != 1.8 {
		t.Fatal("class speed factors")
	}
	def := resources.UnitDef{RunSpeed: 5}
	base := Speed(def, Run)
	if got := SpeedClass(def, Run, 1); got != base {
		t.Fatalf("class 1 %v != %v", got, base)
	}
	if got := SpeedClass(def, Run, 3); math.Abs(float64(got/base)-1.8) > 1e-5 {
		t.Fatalf("class 3 ratio %v", got/base)
	}
	// Frame-length independence: the per-tick distance scales with the frame
	// time, so 500 x 2 ms covers what 30.3 x 33 ms does.
	s := SpeedClass(def, Run, 2)
	a, b := s*TickScale(33)*1000/33, s*TickScale(2)*1000/2
	if math.Abs(float64(a-b)) > 1e-3 {
		t.Fatalf("per-second %v vs %v", a, b)
	}
}
