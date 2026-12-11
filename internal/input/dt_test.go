package input

import (
	"math"
	"testing"
)

// 1980 ms = 60 nominal 33 ms ticks = 990 original 2 ms frames.
const dtTestMs = 1980

func TestFollowCameraFrameRateIndependent(t *testing.T) {
	cases := []struct {
		name  string
		setup func(c *Camera) *Frame
		got   func(c *Camera) float32
	}{
		{"zoom out", func(c *Camera) *Frame {
			f := &Frame{}
			f.Down[ActZoomOut] = true
			return f
		}, func(c *Camera) float32 { return c.Follow.Dist }},
		{"strafe drift", func(c *Camera) *Frame {
			c.StrafeDrift, c.MoveAngle = true, 180
			return &Frame{}
		}, func(c *Camera) float32 { return c.YawOffset }},
		{"shift centre", func(c *Camera) *Frame {
			c.ShiftCentre, c.YawOffset = true, 100
			f := &Frame{}
			f.Down[ActCenterCamera] = true
			return f
		}, func(c *Camera) float32 { return c.YawOffset }},
	}
	for _, tc := range cases {
		run := func(dt int) float32 {
			c := NewCamera()
			f := tc.setup(c)
			ms := dtTestMs
			if tc.name == "zoom out" {
				ms = 198 // stay inside [80, 350]
			}
			for e := 0; e < ms; e += dt {
				c.Update(f, [3]float32{}, 0, dt)
			}
			return tc.got(c)
		}
		a, b := run(33), run(2)
		if math.Abs(float64(a-b)) > 0.05 {
			t.Errorf("%s: 30 Hz %v vs 500 Hz %v", tc.name, a, b)
		}
	}
}

// TestSamplerMouseLookFrameRate: with the exact (unrounded) look the total turn
// depends only on the mouse travel, 2 ms vs 33 ms frames alike. The
// original-faithful default (RoundLook, 0x431790) truncates every poll and
// keeps no remainder, so 2 ms frames (0.36 deg) turn nothing while 33 ms
// frames (5.94 deg) turn 5 deg each: deliberately rate dependent, as the
// original.
func TestSamplerMouseLookFrameRateIndependent(t *testing.T) {
	total := func(dt int, round bool) float64 {
		b, _ := FromDefaultK(sampleDefaultK)
		sp := NewSampler(b, SchemeFPS)
		sp.RoundLook = round
		var sum float64
		for e := 0; e < dtTestMs; e += dt {
			in := snap(nil, nil)
			in.MouseDX = float64(dt) // 1 px/ms
			sp.Feed(in)
			f := sp.Tick()
			sum += float64(f.LookDeg)
		}
		return sum
	}
	a, b := total(33, false), total(2, false)
	if want := -1980 * 0.18; math.Abs(a-want) > 1e-3*math.Abs(want) || math.Abs(b-want) > 1e-3*math.Abs(want) {
		t.Fatalf("exact look 30 Hz %v, 500 Hz %v, want %v", a, b, want)
	}
	if r33, r2 := total(33, true), total(2, true); r33 != -300 || r2 != 0 {
		t.Fatalf("per-poll truncation: 33 ms %v (want -300), 2 ms %v (want 0)", r33, r2)
	}
}
