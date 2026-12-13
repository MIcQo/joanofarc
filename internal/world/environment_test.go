package world

import (
	"testing"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/resources"
)

func TestCylinders(t *testing.T) {
	a := Cylinder{X: 0, Y: 0, Z: 0, Radius: 15, Height: 78}
	b := Cylinder{X: 20, Y: 0, Z: 0, Radius: 15, Height: 78}
	if !a.Overlaps(b) || !b.Overlaps(a) {
		t.Fatal("20 apart with radii 15+15 must overlap")
	}
	if dx, dy := a.Separation(b); dx != -10 || dy != 0 {
		t.Fatalf("separation = (%v, %v), want (−10, 0)", dx, dy)
	}
	if a.Overlaps(Cylinder{X: 30, Radius: 15, Height: 78}) {
		t.Fatal("touching cylinders overlap")
	}
	if a.Overlaps(Cylinder{X: 5, Z: 78, Radius: 15, Height: 10}) {
		t.Fatal("stacked cylinders overlap")
	}
}

func TestDayCycleAndWeather(t *testing.T) {
	s := &resources.DaySchedule{
		RainProbability: 100, RainPercentage: 70,
		Stages: []resources.DayStage{{Name: "Night", StartTime: 1320, Duration: 480}, {Name: "Day", StartTime: 360, Duration: 960}},
	}
	d := NewDayCycle(s)
	if d.StageName() != "Night" || d.Minute != 1320 {
		t.Fatalf("start = %v at %v", d.StageName(), d.Minute)
	}
	// 3 real minutes at 1 game minute/s: 1320 + 180 = 1500 → 60 (wrapped), still night.
	if d.Advance(180_000) || d.StageName() != "Night" || d.Minute != 60 {
		t.Fatalf("after 3 min: %v at %v", d.StageName(), d.Minute)
	}
	if !d.Advance(300_000) || d.StageName() != "Day" {
		t.Fatalf("after 8 min: %v at %v", d.StageName(), d.Minute)
	}

	env := NewEnvironment(s, rng.New(7))
	if env.Weather.Kind != Rain || env.Weather.Intensity != 70 {
		t.Fatalf("100%% rain probability gave %+v", env.Weather)
	}
	s.RainProbability = 0
	env.Weather.Roll(s, rng.New(7))
	if env.Weather.Kind != Clear {
		t.Fatalf("0%% rain gave %+v", env.Weather)
	}
	// Same seed, same weather sequence.
	s.RainProbability = 50
	seq := func() (out []Precipitation) {
		r := rng.New(99)
		var w Weather
		for i := 0; i < 20; i++ {
			w.Roll(s, r)
			out = append(out, w.Kind)
		}
		return
	}
	a, b := seq(), seq()
	for i := range a {
		if a[i] != b[i] {
			t.Fatal("weather rolls are not deterministic")
		}
	}
}
