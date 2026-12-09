package physics

import (
	"testing"

	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// The same simulated time must give the same result at the original loop's
// 2 ms frames as at the 33 ms nominal tick (1980 ms = 60 x 33 = 990 x 2).
const dtTestMs = 1980

func TestMoverStepDTFrameRateIndependent(t *testing.T) {
	run := func(dt int) *Mover {
		m := &Mover{Pos: [3]float32{0, 0, 0}, Speed: 6, TurnRate: 3}
		m.Follow([][3]float32{{0, 0, 0}, {300, 0, 0}, {300, 200, 0}})
		for elapsed := 0; elapsed < dtTestMs; elapsed += dt {
			m.StepDT(nil, dt)
		}
		return m
	}
	a, b := run(33), run(2)
	for i := 0; i < 2; i++ {
		if !near(float64(a.Pos[i]), float64(b.Pos[i]), 0.01) {
			t.Fatalf("30 Hz pos %v vs 500 Hz pos %v", a.Pos, b.Pos)
		}
	}
	if a.Pos[0] != 300 { // 6 u/tick x 60 ticks = 360 > 300: first leg done
		t.Fatalf("pos %v", a.Pos)
	}
	// Step is StepDT at the nominal tick.
	m1, m2 := &Mover{Speed: 6}, &Mover{Speed: 6}
	m1.Follow([][3]float32{{0, 0, 0}, {100, 0, 0}})
	m2.Follow([][3]float32{{0, 0, 0}, {100, 0, 0}})
	m1.Step(nil)
	m2.StepDT(nil, DefaultTickMs)
	if m1.Pos != m2.Pos {
		t.Fatalf("Step %v != StepDT(33) %v", m1.Pos, m2.Pos)
	}
}

func TestMoverArrivalClampAtSmallDT(t *testing.T) {
	m := &Mover{Speed: 6}
	m.Follow([][3]float32{{0, 0, 0}, {5, 0, 0}})
	n := 0
	for !m.StepDT(nil, 2) {
		n++
		if n > 100 {
			t.Fatal("never arrived")
		}
	}
	if m.Pos[0] != 5 {
		t.Fatalf("lands exactly on the waypoint, got %v", m.Pos)
	}
}

func TestDriveDTFrameRateIndependent(t *testing.T) {
	def := resources.UnitDef{RunSpeed: 5, WalkSpeed: 3, ShiftBackSpeed: 2}
	run := func(dt int) [3]float32 {
		pos := [3]float32{}
		for elapsed := 0; elapsed < dtTestMs; elapsed += dt {
			r := DriveDT(nil, def, pos, 30, DriveInput{Forward: 1}, world.Cylinder{Radius: 15, Height: 78}, nil, dt)
			pos = r.Pos
		}
		return pos
	}
	a, b := run(33), run(2)
	if d := Speed(def, Run) * 60; !near(float64(a[0]*a[0]+a[1]*a[1]), float64(d*d), 1) {
		t.Fatalf("30 Hz distance: pos %v want %v", a, d)
	}
	for i := 0; i < 2; i++ {
		if !near(float64(a[i]), float64(b[i]), 0.01) {
			t.Fatalf("30 Hz %v vs 500 Hz %v", a, b)
		}
	}
}

func TestBodyFallFrameRateIndependent(t *testing.T) {
	fall := func(dt int) Body {
		b := Body{Z: 50}
		for elapsed := 0; elapsed < dtTestMs; elapsed += dt {
			b.Step(0, 1, float32(dt)/1000)
		}
		return b
	}
	a, b := fall(33), fall(2)
	want := 50 - 0.5*9.81*1.98*1.98
	if !near(float64(a.Z), want, 1e-3) || !near(float64(b.Z), want, 1e-3) {
		t.Fatalf("Z 30 Hz %v, 500 Hz %v, want %v", a.Z, b.Z, want)
	}
	if !near(float64(a.VZ), float64(b.VZ), 1e-3) {
		t.Fatalf("VZ %v vs %v", a.VZ, b.VZ)
	}
}
