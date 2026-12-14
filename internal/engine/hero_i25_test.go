package engine

import (
	"math"
	"testing"

	"joanofarc/internal/input"
)

// An attack clip moves the hero by its root travel (clip rendered in place) and
// the travel is the same at 2 ms and 33 ms frames [i25 section 4].
func TestHeroAttackRootMotionFrameLength(t *testing.T) {
	t.Parallel()
	run := func(dt int) (pos [3]float32, heading float32) {
		ps := bootPlayTest(t, BootOptions{})
		settle(ps)
		ps.heading = 0
		start := ps.pos
		if !ps.startCombo('A') {
			t.Fatal("no light attack")
		}
		if !ps.hero.anim.Pinned() {
			t.Fatal("attack clip must play in place (PinRoot)")
		}
		for ms := 0; ms < 1500; ms += dt {
			ps.locomote(input.Intent{}, dt)
		}
		_ = start
		return ps.pos, ps.heading
	}
	a, _ := run(33)
	b, _ := run(2)
	if math.Abs(float64(a[0]-b[0])) > 0.5 || math.Abs(float64(a[1]-b[1])) > 0.5 {
		t.Fatalf("33 ms %v vs 2 ms %v", a, b)
	}
	ps := bootPlayTest(t, BootOptions{})
	settle(ps)
	if math.Hypot(float64(a[0]-ps.pos[0]), float64(a[1]-ps.pos[1])) < 5 {
		t.Fatalf("attack did not move the hero: %v -> %v", ps.pos, a)
	}
}
