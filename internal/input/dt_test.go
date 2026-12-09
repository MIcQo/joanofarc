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

// TestSamplerMouseLookFrameRateIndependent documents the deviation: the
// original truncates each rendered frame's look to whole degrees and drops the
// remainder; the sampler carries it, so slow mouse motion survives at 500 fps
// and the total turn depends only on the total mouse travel, not the rate.
func TestSamplerMouseLookFrameRateIndependent(t *testing.T) {
	total := func(dt int) float64 {
		b, _ := FromDefaultK(sampleDefaultK)
		sp := NewSampler(b, SchemeFPS)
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
	a, b := total(33), total(2)
	if want := -1980 * 0.18; math.Abs(a-want) > 1 || math.Abs(b-want) > 1 {
		t.Fatalf("look 30 Hz %v, 500 Hz %v, want ~%v", a, b, want)
	}
	// Without the carry, 2 ms frames (0.36 deg each) would lose everything.
	b2, _ := FromDefaultK(sampleDefaultK)
	sp := NewSampler(b2, SchemeFPS)
	sp.RoundLook = false
	in := snap(nil, nil)
	in.MouseDX = 2
	sp.Feed(in)
	if f := sp.Tick(); math.Abs(float64(f.LookDeg)+0.36) > 1e-5 {
		t.Fatalf("unrounded look %v", f.LookDeg)
	}
}
