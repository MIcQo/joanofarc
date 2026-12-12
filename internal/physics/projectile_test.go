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

// i43 [S+]: DL never removes a projectile; the launch point is still kept.
func TestProjectileDistanceLimitInert(t *testing.T) {
	pr := straightShot(resources.ProjectileParams{TL: 100000, DL: 1000})
	if pr.Launch != [3]float32{100, 50, 0} {
		t.Fatalf("launch %v", pr.Launch)
	}
	for i := 0; i < 300; i++ {
		pr.Step(10, nil)
	}
	if pr.Removed || pr.Pos[0]-100 < 1000 {
		t.Fatalf("removed %v at x %v", pr.Removed, pr.Pos[0])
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

// Frame-length independence: the TL removal agrees within one step between
// 2 ms and 33 ms frames.
func TestProjectileSweepFrameLength(t *testing.T) {
	run := func(dt int32) int32 {
		pr := straightShot(resources.ProjectileParams{TL: 3000, DL: 100})
		for !pr.Removed {
			pr.Step(dt, nil)
		}
		return pr.AgeMs
	}
	a, b := run(2), run(33)
	if a < 3000 || b < 3000 || math.Abs(float64(a-b)) > 33 {
		t.Fatalf("2 ms: %d ms, 33 ms: %d ms", a, b)
	}
}
