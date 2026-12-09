package input

import (
	"math"
	"testing"
)

func TestShiftCentreEaseStepsAndSnaps(t *testing.T) {
	c := NewCamera()
	c.ShiftCentre = true
	c.YawOffset = 170
	f := &Frame{}
	f.Down[ActCenterCamera] = true
	// dt = 2 ms (one original frame): 40 deg per call, the short way.
	c.Update(f, [3]float32{}, 0, 2)
	if c.YawOffset != 130 || c.CentreState() != 2 {
		t.Fatalf("offset %v state %d", c.YawOffset, c.CentreState())
	}
	for i := 0; i < 3; i++ {
		c.Update(f, [3]float32{}, 0, 2)
	}
	if c.YawOffset != 10 {
		t.Fatalf("offset %v", c.YawOffset)
	}
	c.Update(f, [3]float32{}, 0, 2)
	if c.YawOffset != 0 || c.CentreState() != 2 {
		t.Fatalf("held keeps easing forever: %v %d", c.YawOffset, c.CentreState())
	}
	// Negative offsets go the other way; release finishes then frees.
	c.YawOffset = -100
	c.Update(&Frame{}, [3]float32{}, 0, 2)
	if c.CentreState() != 1 || c.YawOffset != -60 {
		t.Fatalf("returning: %v %d", c.YawOffset, c.CentreState())
	}
	c.Update(&Frame{}, [3]float32{}, 0, 2)
	c.Update(&Frame{}, [3]float32{}, 0, 2)
	if c.CentreState() != 0 || c.YawOffset != 0 {
		t.Fatalf("free: %v %d", c.YawOffset, c.CentreState())
	}
	// At the 30 Hz tick the step (660 deg) snaps at once.
	c.YawOffset = 179
	c.Update(f, [3]float32{}, 0, 33)
	if c.YawOffset != 0 {
		t.Fatalf("30 Hz: %v", c.YawOffset)
	}
}

func TestResetPoseFPSPitchZero(t *testing.T) {
	c := NewCamera()
	c.ResetPose(true)
	c.Update(&Frame{}, [3]float32{}, 0, 33)
	if c.Pose.VDir != 0 || c.Pose.Dist != 187.5 {
		t.Fatalf("fps pose %+v", c.Pose)
	}
	k := NewCamera()
	k.ForcePitch = true
	k.ResetPose(false)
	k.Update(&Frame{}, [3]float32{}, 0, 33)
	if k.Pose.VDir != 11 {
		t.Fatalf("k pitch %v", k.Pose.VDir)
	}
	k.Mounted = true
	k.Update(&Frame{}, [3]float32{}, 0, 33)
	if k.Pose.VDir != 15 {
		t.Fatalf("mounted pitch %v", k.Pose.VDir)
	}
}

func TestEdgeScrollDirections(t *testing.T) {
	c := NewCamera()
	c.ScreenW, c.ScreenH = 1024, 768
	// Camera forward = +x, right = +y (fx,fy)=(1,0), (rx,ry)=(0,-1) as in updateRTS.
	fx, fy, rx, ry := float32(1), float32(0), float32(0), float32(-1)
	chk := func(name string, cx, cy int, wx, wy float64) {
		t.Helper()
		f := &Frame{CursorX: float64(cx), CursorY: float64(cy)}
		dx, dy, ok := c.edgeDir(f, fx, fy, rx, ry)
		if !ok || math.Abs(float64(dx)-wx) > 0.01 || math.Abs(float64(dy)-wy) > 0.01 {
			t.Fatalf("%s: got (%v,%v,%v) want (%v,%v)", name, dx, dy, ok, wx, wy)
		}
	}
	chk("top centre = forward", 512, 0, 1, 0)
	chk("bottom centre = backward", 512, 767, -1, 0)
	// Right edge centre: base = right rotated by +0.0225 rad.
	chk("right", 1023, 384, math.Sin(0.0225)*1, -math.Cos(0.0225))
	// Top-right corner by the formula: theta = -(atan2(-384,512)+pi/2) = -53.13 deg
	// (i2's prose sanity figure of 33.7 deg does not follow from its own formula).
	a := 53.13 * math.Pi / 180
	chk("top-right corner", 1023, 0, math.Cos(a), -math.Sin(a))
	if _, _, ok := c.edgeDir(&Frame{CursorX: 512, CursorY: 384}, fx, fy, rx, ry); ok {
		t.Fatal("dead zone")
	}
}
