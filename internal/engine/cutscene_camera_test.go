package engine

import (
	"testing"

	"joanofarc/internal/input"
)

// The cut-scene blend depends on elapsed game time only (2 ms vs 33 ms ticks).
func TestCutCameraBlendFrameIndependent(t *testing.T) {
	run := func(step int) input.Pose {
		cc := cutCamera{from: input.Pose{X: 0, HDir: 170, Dist: 100}, to: input.Pose{X: 100, HDir: -170, Dist: 300}, dur: 5200}
		var p input.Pose
		for tt := 0; tt < 2600; tt += step {
			cc.t += float64(step)
			p = lerpPose(cc.from, cc.to, float32(smooth(cc.t/cc.dur)))
		}
		return p
	}
	a, b := run(2), run(26)
	if a.X < 49 || a.X > 51 || a.Dist < 199 || a.Dist > 201 || a.HDir < 179 && a.HDir > -179 {
		t.Fatalf("mid blend %+v", a)
	}
	if d := a.X - b.X; d > 0.01 || d < -0.01 {
		t.Fatalf("2 ms %+v vs 26 ms %+v", a, b)
	}
}
