package input

import (
	"math"
	"testing"
)

// i63 Q7.2 step 7: the follow target jumps to the new hero with no smoothing
// and the camera keeps its yaw (K/J: no ease, the offset stays).
func TestRetargetKeepsYawAndJumpsPivot(t *testing.T) {
	c := NewCamera()
	c.ResetPose(false)
	c.ShiftCentre = true
	c.Update(&Frame{}, [3]float32{0, 0, 0}, 30, 33)
	yaw := c.Pose.HDir
	c.Retarget([3]float32{500, -200, 10}, 120, false)
	if c.Pose.X != 500 || c.Pose.Y != -200 || c.Pose.Z != 10+c.Follow.PivotHeight {
		t.Fatalf("pivot %v,%v,%v did not jump", c.Pose.X, c.Pose.Y, c.Pose.Z)
	}
	for i := 0; i < 30; i++ {
		c.Update(&Frame{}, [3]float32{500, -200, 10}, 120, 33)
	}
	if d := wrap180(c.Pose.HDir - yaw); math.Abs(float64(d)) > 1e-3 {
		t.Fatalf("K/J yaw moved by %v after the switch", d)
	}
}

// Step 8 (FPS): 0x436190(1) eases the yaw to the new hero heading; the ease
// takes the same game time at 2 ms and 33 ms frames (within one frame).
func TestRetargetFPSEaseFrameLength(t *testing.T) {
	run := func(dt int) int {
		c := NewCamera()
		c.ResetPose(true)
		c.Update(&Frame{}, [3]float32{}, 0, dt)
		c.Retarget([3]float32{}, 170, true)
		if c.CentreState() == centreFree {
			t.Fatal("FPS switch must start the ease")
		}
		ms := 0
		for c.CentreState() != centreFree && ms < 10000 {
			c.Update(&Frame{}, [3]float32{}, 170, dt)
			ms += dt
		}
		if math.Abs(float64(wrap180(c.Pose.HDir-170))) > 1e-3 {
			t.Fatalf("dt %d: yaw %v did not reach the heading", dt, c.Pose.HDir)
		}
		return ms
	}
	a, b := run(2), run(33)
	if a-b > 33 || b-a > 33 {
		t.Fatalf("ease %d ms at 2 ms frames, %d ms at 33 ms frames", a, b)
	}
}
