package engine

import (
	"math"
	"testing"

	"joanofarc/internal/input"
	"joanofarc/internal/physics"
)

// TestWatchtowerRampsWalkable: Joan driven up the narrow (12-25 unit wide)
// Watchtower01 ramps of S1L1 reaches the platform. The hero body moves with
// wall radius 0 (point in polygon) [C i58 Q5]; the earlier cylinder-radius
// clearance of 15 blocked these ramps.
func TestWatchtowerRampsWalkable(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	o := ps.mp.stage.Origin
	for _, c := range []struct {
		foot, top [2]float32
		z0, zTop  float32
	}{
		{[2]float32{2698, 9590}, [2]float32{2758, 9640}, -52, 26},      // polys 584-593, tower at (2769, 9650)
		{[2]float32{10307, 13531}, [2]float32{10234, 13557}, 535, 613}, // polys 365-374, tower at (10221, 13563)
	} {
		ps.pos = [3]float32{c.foot[0] - o[0], c.foot[1] - o[1], c.z0}
		ps.heading = float32(math.Atan2(float64(c.top[1]-c.foot[1]), float64(c.top[0]-c.foot[0])) * 180 / math.Pi)
		ps.placeHero()
		for i := 0; i < 60; i++ {
			ps.locomote(input.Intent{Forward: 1}, 33)
		}
		if d := ps.pos[2] - c.zTop; d < -0.5 || d > 0.5 {
			t.Fatalf("ramp at %v: hero stopped at %v, want platform z %v", c.foot, ps.pos, c.zTop)
		}
		// And back down: the body falls behind the ramp surface, so the move
		// must query at the ground height (navPos), else the hero freezes at
		// the ramp head.
		top, up := ps.pos, ps.heading
		for _, dh := range []float32{180, 150} { // 210 runs into a platform corner at the second tower
			ps.pos, ps.heading = top, up+dh
			ps.body = physics.Body{Z: ps.pos[2] / physics.UnitsPerMetre, OnGround: true}
			ps.placeHero()
			for i := 0; i < 150; i++ {
				ps.locomote(input.Intent{Forward: 1}, 33)
			}
			if ps.pos[2] > c.zTop-40 || !ps.body.OnGround {
				t.Fatalf("ramp at %v, turn %v: hero stuck at %v (on ground %v), want off the tower", c.foot, dh, ps.pos, ps.body.OnGround)
			}
		}
	}
}
