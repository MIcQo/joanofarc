package rendering

import (
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
)

// blade is a two-point blade 40 units long along +z.
var blade = [][3]float32{{0, 0, 40}, {0, 0, 0}}

// swingAt moves the weapon along +x at 1 unit per ms.
func swingAt(now uint32) mgl32.Mat4 { return mgl32.Translate3D(float32(now), 0, 0) }

// runTrail steps a trail started at t0 for a durMs swing with frames of dt
// ms until end, and returns it.
func runTrail(t0, durMs, dt, end uint32) *SlashTrail {
	tr := NewSlashTrail(blade)
	tr.Start(t0, durMs)
	for now := t0; now <= end; now += dt {
		tr.Step(now, swingAt(now))
	}
	return tr
}

func TestSlashTrailSamplesAndRibbon(t *testing.T) {
	if NewSlashTrail(blade[:1]) != nil {
		t.Fatal("one blade point: no trail")
	}
	tr := NewSlashTrail(blade)
	tr.Start(1000, 0)
	if tr.dur != SlashTrailSwingMs || !tr.Active() {
		t.Fatalf("start dur %d active %v", tr.dur, tr.Active())
	}
	// Frames 2 ms apart: a sample every 18 ms (16 ms must have passed).
	for now := uint32(1000); now <= 1100; now += 2 {
		tr.Step(now, swingAt(now))
	}
	if len(tr.samples) == 0 || tr.samples[0].stamp != 1090 {
		t.Fatalf("head stamp %v", tr.samples)
	}
	for i := 1; i < len(tr.samples); i++ {
		if d := tr.samples[i-1].stamp - tr.samples[i].stamp; d != 18 {
			t.Fatalf("sample gap %d", d)
		}
	}
	// 18 units between samples (m = 18 > 2, k = 8): Hermite rows at s = 1/8
	// .. 7/8, seven per gap.
	if want := len(tr.samples) + 7*(len(tr.samples)-1); tr.rows != want {
		t.Fatalf("rows %d, want %d", tr.rows, want)
	}
	if tr.u[0] != 0 || tr.u[1] != 1/float32(tr.rows) {
		t.Fatalf("u %v", tr.u[:2])
	}
	// The newest row is the blade at the newest sample.
	if tr.ribbon[0] != (mgl32.Vec3{1090, 0, 40}) || tr.ribbon[1] != (mgl32.Vec3{1090, 0, 0}) {
		t.Fatalf("head row %v %v", tr.ribbon[0], tr.ribbon[1])
	}
	// The plane: RS 7 additive, unlit, two sided, white.
	dev := platform.NewNullRenderDevice()
	sc := NewScene(dev)
	defer sc.Close()
	ps := tr.AppendPlane(nil, sc, 7)
	if len(ps) != 1 || !ps[0].Transparent || !ps[0].Unlit || !ps[0].DoubleSided || ps[0].Blend != [2]uint8{5, 2} || ps[0].Tex0 != 7 {
		t.Fatalf("plane %+v", ps)
	}
}

// The lifetime trim moves the straddling tail toward its newer neighbour:
// on a straight swing the tail stays on the swept line inside the window.
func TestSlashTrailTrim(t *testing.T) {
	tr := runTrail(1000, 5000, 2, 1400)
	if n := len(tr.samples); n < 8 || n > 10 {
		t.Fatalf("samples %d in the 150 ms window", n)
	}
	for _, s := range tr.samples {
		if s.p[0][1] != 0 || s.p[0][2] != 40 {
			t.Fatalf("sample off the line %v", s.p[0])
		}
		if s.p[0][0] < 1400-SlashTrailLife-20 {
			t.Fatalf("sample older than the window %v", s.p[0])
		}
	}
}

// After the swing the trail empties and hides.
func TestSlashTrailEnds(t *testing.T) {
	tr := runTrail(1000, 300, 2, 1300)
	if !tr.Active() {
		t.Fatal("still swinging at the end")
	}
	for now := uint32(1302); now < 1500; now += 2 {
		tr.Step(now, swingAt(now))
	}
	if tr.Active() || tr.rows != 0 {
		t.Fatalf("active %v rows %d after the swing", tr.Active(), tr.rows)
	}
}

// Frame length: with 2 ms and 33 ms frames the trail covers the same span of
// the swing (the samples stay within the 150 ms window plus one frame and
// one sample period), lies on the same swept line, and is gone within four
// 33 ms frames after the swing ends. The original steps the trail once per
// drawn frame (0x687880 from the actor draw), so its sample spacing follows
// the frame length above 16 ms; the port keeps that.
func TestSlashTrailFrameLengthEquivalence(t *testing.T) {
	type res struct {
		head, tail float32
		endMs      uint32
	}
	run := func(dt uint32) res {
		tr := NewSlashTrail(blade)
		tr.Start(990, 594)
		var r res
		for now := uint32(990); now <= 2000; now += dt {
			tr.Step(now, swingAt(now))
			if now == 1386 { // a common frame of both rates (990 + 198*2)
				r.head = tr.samples[0].p[0][0]
				r.tail = tr.samples[len(tr.samples)-1].p[0][0]
				for _, s := range tr.samples {
					if s.p[0][1] != 0 || s.p[0][2] != 40 {
						t.Fatalf("dt %d: sample off the line %v", dt, s.p[0])
					}
				}
			}
			if !tr.Active() && r.endMs == 0 {
				r.endMs = now
			}
		}
		return r
	}
	a, b := run(2), run(33)
	if a.head != 1386 || b.head != 1386 {
		t.Fatalf("head %v / %v, want the blade at the frame", a.head, b.head)
	}
	for _, r := range []res{a, b} {
		if r.tail < 1386-SlashTrailLife-33-17 || r.tail > r.head {
			t.Fatalf("tail %v outside the window", r.tail)
		}
	}
	if a.endMs == 0 || b.endMs == 0 {
		t.Fatalf("trail never ended: %d %d", a.endMs, b.endMs)
	}
	// The swing ends at 1584; the tail empties over three sample ticks
	// (trim(1) + sample, trim(1), trim(1)), each more than 16 ms and at most
	// one frame apart.
	for _, r := range []res{a, b} {
		if r.endMs <= 1584 || r.endMs > 1584+4*33 {
			t.Fatalf("end %d ms (2 ms: %d, 33 ms: %d)", r.endMs, a.endMs, b.endMs)
		}
	}
}
