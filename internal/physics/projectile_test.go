package physics

import (
	"math"
	"testing"

	"joanofarc/internal/resources"
)

// i33 1.5: ZE is not a launch offset; the launch height is a fixed stand-in.
func TestLaunchPointIgnoresZE(t *testing.T) {
	p := resources.ProjectileParams{ZE: 500}
	if got := LaunchPoint(p, [3]float32{1, 2, 3}); got != [3]float32{1, 2, 3 + LaunchHeight} {
		t.Fatalf("launch point %v", got)
	}
}

// straightShot flies along +X at 10 m/s (461 units/s) with no gravity.
func straightShot(p resources.ProjectileParams) *Projectile {
	return NewProjectile("ARW", p, [3]float32{100, 50, 400}, Launch{Velocity: [3]float32{10, 0, 0}})
}

// i33 1.3: the sweep removes a projectile once its planar distance from the
// launch point exceeds DL; the launch height does not count.
func TestProjectileDistanceLimitSweep(t *testing.T) {
	pr := straightShot(resources.ProjectileParams{TL: 100000, DL: 1000})
	if pr.Launch != [3]float32{100, 50, 0} {
		t.Fatalf("launch %v", pr.Launch)
	}
	for i := 0; i < 300 && !pr.Removed; i++ {
		pr.Step(10, nil)
	}
	if !pr.Removed || !pr.Landed {
		t.Fatal("never swept")
	}
	d := math.Hypot(float64(pr.Pos[0]-100), float64(pr.Pos[1]-50))
	if d <= 1000 || d > 1000+461*0.01+1e-3 {
		t.Fatalf("swept at planar distance %v", d)
	}
	from, to := pr.Step(10, nil)
	if from != to {
		t.Fatal("a swept projectile must not move")
	}
}

func TestProjectileLifetimeSweep(t *testing.T) {
	pr := straightShot(resources.ProjectileParams{TL: 100, DL: 100000})
	pr.Step(100, nil)
	if pr.Removed {
		t.Fatal("removed at age == TL (the original needs launch + TL < clock)")
	}
	pr.Step(1, nil) // age 101: the sweep runs before the next step
	if pr.Removed {
		t.Fatal("removed during the step that passed TL")
	}
	pr.Step(1, nil)
	if !pr.Removed {
		t.Fatal("not removed after TL")
	}
}

// Frame-length independence: the removal distance agrees within one step of
// travel between 2 ms and 33 ms frames.
func TestProjectileSweepFrameLength(t *testing.T) {
	run := func(dt int32) (float64, int32) {
		pr := straightShot(resources.ProjectileParams{TL: 100000, DL: 3000})
		for !pr.Removed {
			pr.Step(dt, nil)
		}
		return float64(pr.Pos[0] - 100), pr.AgeMs
	}
	a, ta := run(2)
	b, tb := run(33)
	if math.Abs(a-b) > 461*0.033+1e-3 || math.Abs(float64(ta-tb)) > 33 {
		t.Fatalf("2 ms: %v at %d ms, 33 ms: %v at %d ms", a, ta, b, tb)
	}
}
