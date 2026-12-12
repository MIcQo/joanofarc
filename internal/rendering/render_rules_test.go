package rendering

import (
	"math"
	"testing"

	"joanofarc/internal/resources"
)

// testLCG is the original generator (0x5905A0), as rng.LCG.
type testLCG struct{ seed uint32 }

func (g *testLCG) Next15() uint32 {
	g.seed = g.seed*0x15A4E35 + 1
	return (g.seed >> 16) & 0x7FFF
}

// fixedRand returns the queued values, then an LCG stream (so the texture
// redraw loop always ends).
type fixedRand struct {
	v    []uint32
	tail testLCG
}

func (f *fixedRand) Next15() uint32 {
	if len(f.v) == 0 {
		return f.tail.Next15()
	}
	r := f.v[0]
	f.v = f.v[1:]
	return r
}

func TestOrigRandHelpers(t *testing.T) {
	if got := randInt(&fixedRand{v: []uint32{32766}}, 2, 5); got != 4 {
		t.Fatalf("randInt(2,5) r=32766 = %d, want 4 (b only at r=32767)", got)
	}
	if got := randInt(&fixedRand{v: []uint32{32767}}, 2, 5); got != 5 {
		t.Fatalf("randInt(2,5) r=32767 = %d, want 5", got)
	}
	if got := rand01(&fixedRand{v: []uint32{32767}}); got < 0.9999999 || got > 1 {
		t.Fatalf("rand01(32767) = %v, want ~1 (x 1/32767)", got)
	}
	if got := randF(&fixedRand{v: []uint32{32767}}, 0.7, 1.3); math.Abs(got-1.3) > 1e-6 {
		t.Fatalf("randF top = %v", got)
	}
	if got := randRange(&fixedRand{v: []uint32{32767}}, 3); got != 2 {
		t.Fatalf("randRange(3) = %d", got)
	}
}

func TestFlickerMode1Phases(t *testing.T) {
	f := LightFlicker{Mode: 1, Min: 0.5, Max: 1.5, Speed: 2}
	// First call: no phase -> rising phase starts, length from base 500 ms.
	g := &fixedRand{v: []uint32{16384, 32767}} // rand01 ~0.5 for the length, 1.0 for the value
	f.Step(1000, 33, g)
	if f.Dir != 1 || f.PhaseStart != 1000 {
		t.Fatalf("phase start: %+v", f)
	}
	// length = trunc(500 + (0.50002 - 0.25) * 0.5 * 500) = 562
	if f.PhaseLen != 562 {
		t.Fatalf("len = %d, want 562", f.PhaseLen)
	}
	if f.Value != 0.5 { // amplitude 0 -> min
		t.Fatalf("value = %v, want min", f.Value)
	}
	// Half way: amplitude (max-min) * 0.5^4 = 0.0625; rand01 = 1 -> +0.03125.
	f.Step(1000+281, 33, &fixedRand{v: []uint32{32767}})
	want := float32(0.5 + 0.5*float64(float32(float32(math.Pow(281.0/562.0, 2))*float32(math.Pow(281.0/562.0, 2)))))
	if math.Abs(float64(f.Value-want)) > 1e-4 {
		t.Fatalf("mid value = %v, want ~%v", f.Value, want)
	}
	// Past the end: falling phase, amplitude max-min.
	f.Step(1000+600, 33, &fixedRand{v: []uint32{0, 32767}})
	if f.Dir != -1 || f.PhaseStart != 1600 {
		t.Fatalf("phase end: %+v", f)
	}
	if f.Value != 1.0 { // min + 0.5 * 1.0 (upper half only)
		t.Fatalf("end value = %v, want 1.0", f.Value)
	}
	// A falling phase that overshoots wraps (unsigned) and restarts falling.
	f.Step(1600+uint32(f.PhaseLen)+5, 33, &fixedRand{})
	if f.Dir != -1 {
		t.Fatalf("overshoot dir = %d", f.Dir)
	}
	// Exactly at t = 0 of a falling phase: rising phase restarts.
	f.Step(f.PhaseStart+uint32(f.PhaseLen), 33, &fixedRand{})
	if f.Dir != 1 {
		t.Fatalf("t=0 dir = %d", f.Dir)
	}
}

func TestFlickerMode1NeverBelowMinNorAboveHalf(t *testing.T) {
	f := LightFlicker{Mode: 1, Min: 2, Max: 4, Speed: 4}
	g := &testLCG{seed: 7}
	for now := uint32(1); now < 20000; now += 33 {
		f.Step(now, 33, g)
		if f.Value < 2 || f.Value > 3.0001 {
			t.Fatalf("value %v out of [min, min+(max-min)/2]", f.Value)
		}
	}
}

// TestFlickerMode2FrameLength: within one ramp the value depends only on the
// summed ms (2 ms vs 33 ms frames). At the bounds the clamp eats the
// overshoot, so a full bounce is frame-length dependent as in the original.
func TestFlickerMode2FrameLength(t *testing.T) {
	a := LightFlicker{Mode: 2, Min: 0, Max: 100, Speed: 10, Dir: 1, Value: 0}
	b := a
	for i := 0; i < 33*2; i++ {
		a.Step(0, 2, nil)
	}
	for i := 0; i < 4; i++ {
		b.Step(0, 33, nil)
	}
	if math.Abs(float64(a.Value-b.Value)) > 1e-3 || math.Abs(float64(a.Value)-1.32) > 1e-3 {
		t.Fatalf("2ms %v vs 33ms %v, want 1.32", a.Value, b.Value)
	}
	c := LightFlicker{Mode: 2, Min: 0, Max: 1, Speed: 10, Dir: 1, Value: 0.99}
	c.Step(0, 33, nil)
	if c.Value != 1 {
		t.Fatalf("clamp = %v", c.Value)
	}
	c.Step(0, 33, nil)
	if c.Dir != -1 || c.Value >= 1 {
		t.Fatalf("bounce: %+v", c)
	}
}

func testLightning() *Lightning {
	return &Lightning{P: resources.LightningParams{MinDist: 1500, Range: 800, MinH: 200, MaxH: 250, Life: 300, Flash: 150, Interval: 100, Var: 0.6, Gamma: 2.0}, Gamma: 1}
}

func TestLightningBurstTimeline(t *testing.T) {
	l := testLightning()
	cam := LightningCamera{Focus: [3]float32{0, 0, 10}, Fwd: [3]float32{1, 0, 0}, Right: [3]float32{0, 1, 0}, Dist: 200}
	// trigger rand01 = 1.0 (> 0.999), n = randInt(2,5) with r=0 -> 2.
	// bolt 1: tex r=16384 -> 2; s r=16384 -> ~1.0; side r=0 -> subtract; offset r=0 -> 1.
	// gap r=0 -> f32(0.7) * 100 = 69.99999 -> 69 ms. bolt 2: tex r=16384 -> 2 (same, redraw) r=0 -> 1; s r=32767 -> 1.3.
	g := &fixedRand{v: []uint32{32767, 0, 16384, 16384, 0, 0, 0, 16384, 0, 32767, 0, 0, 0}}
	if n := l.Trigger(1000, cam, g); n != 2 {
		t.Fatalf("burst = %d", n)
	}
	if len(l.Bolts) != 2 {
		t.Fatalf("bolts = %d", len(l.Bolts))
	}
	b1, b2 := l.Bolts[0], l.Bolts[1]
	if b1.Tex != 2 || b2.Tex != 1 {
		t.Fatalf("textures %d %d", b1.Tex, b2.Tex)
	}
	if b1.Start != 1000 || b1.End != 1000+300 || b1.FlashEnd != 1000+150 {
		t.Fatalf("bolt1 %+v", b1)
	}
	if b2.Start != b1.End+69 {
		t.Fatalf("bolt2 start %d, want %d", b2.Start, b1.End+69)
	}
	if b2.End != b2.Start+uint32(ftol(300*float64(b2.S))) {
		t.Fatalf("bolt2 end %d", b2.End)
	}
	// Position: eye = focus - fwd*200 = (-200,0,10); + fwd*(800*s+1500) - right*1.
	wantX := float32(-200) + float32(800)*b1.S + 1500
	if math.Abs(float64(b1.Pos[0]-wantX)) > 0.01 || b1.Pos[1] != -1 || math.Abs(float64(b1.Pos[2]-(50*b1.S+200+10))) > 0.01 {
		t.Fatalf("bolt1 pos %v", b1.Pos)
	}

	// Flash starts at the first draw with start <= now, one bolt at a time.
	var out []*LightningBolt
	out = l.Draw(1000, out[:0])
	if len(out) != 1 || !l.Bolts[0].Flashing || l.Gamma != 2 {
		t.Fatalf("draw: %d bolts, gamma %v", len(out), l.Gamma)
	}
	if th := l.Tick(1150, &fixedRand{}); len(th) != 0 {
		t.Fatalf("thunder before flash end")
	}
	th := l.Tick(1151, &fixedRand{v: []uint32{32767}})
	if len(th) != 1 || th[0] != 3 || l.Gamma != 1 {
		t.Fatalf("thunder %v gamma %v", th, l.Gamma)
	}
	l.Tick(1301, &fixedRand{})
	if len(l.Bolts) != 1 {
		t.Fatalf("bolt1 not deleted")
	}
	l.Draw(b2.Start, out[:0])
	l.Shutdown()
	if len(l.Bolts) != 0 || l.Gamma != 1 {
		t.Fatalf("shutdown: %d bolts, gamma %v", len(l.Bolts), l.Gamma)
	}
}

func TestLightningTriggerThreshold(t *testing.T) {
	l := testLightning()
	g := &fixedRand{v: []uint32{32735}} // 32735 * 3.0518e-5 = 0.99902 > 0.999
	if l.Trigger(0, LightningCamera{}, g) == 0 {
		t.Fatal("0.99902 must trigger")
	}
	l = testLightning()
	if l.Trigger(0, LightningCamera{}, &fixedRand{v: []uint32{32733}}) != 0 { // 0.99896
		t.Fatal("0.99896 must not trigger")
	}
}

// TestLightningFrameLength: a fixed burst gives the same bolt life whether
// the clock advances by 2 ms or 33 ms (the per-frame trigger roll itself is
// per call in the original and is not part of this check).
func TestLightningFrameLength(t *testing.T) {
	run := func(step uint32) (uint32, uint32) {
		l := testLightning()
		l.Burst(0, 1, LightningCamera{}, &fixedRand{v: []uint32{0, 16384, 0, 0, 0}})
		var flashOff, gone uint32
		for now := uint32(0); now < 2000; now += step {
			l.Draw(now, nil)
			if th := l.Tick(now, &fixedRand{}); len(th) > 0 && flashOff == 0 {
				flashOff = now
			}
			if len(l.Bolts) == 0 && gone == 0 {
				gone = now
			}
		}
		return flashOff, gone
	}
	f2, g2 := run(2)
	f33, g33 := run(33)
	if f2 > f33 || f33-f2 >= 33 || g2 > g33 || g33-g2 >= 33 {
		t.Fatalf("2 ms (%d,%d) vs 33 ms (%d,%d)", f2, g2, f33, g33)
	}
}

func TestParticleQuadModes(t *testing.T) {
	view := &ParticleQuadView{R: [3]float32{1, 0, 0}, U: [3]float32{0, 0, 1}, CamPos: [3]float32{0, -100, 0}}
	p := []ParticleQuadIn{{Pos: [3]float32{10, 0, 0}, Vel: [3]float32{0, 0, 5}, Size: 4, RGBA: [4]uint8{1, 2, 3, 4}, Frame: 1}}

	// Mode 1: c0 = -R-U written first, then c2 = -R+U, c1 = R-U, c3 = R+U.
	e := &ParticleQuadEmitter{Mode: QuadCamera, Frames: 4}
	v, idx := BuildParticleQuads(e, view, p, nil, nil)
	if len(v) != 4 || len(idx) != 6 {
		t.Fatalf("%d verts %d idx", len(v), len(idx))
	}
	want := [4][3]float32{{8, 0, -2}, {8, 0, 2}, {12, 0, -2}, {12, 0, 2}}
	for i := range want {
		if v[i].Pos != want[i] {
			t.Fatalf("mode1 v%d = %v, want %v", i, v[i].Pos, want[i])
		}
	}
	if v[0].ARGB != 0x04010203 {
		t.Fatalf("colour %08X", v[0].ARGB)
	}
	if v[0].U != 0.25 || v[2].U != 0.5 || v[1].V != 1 || v[0].V != 0 {
		t.Fatalf("uv %v %v %v", v[0], v[1], v[2])
	}
	if idx[0] != 0 || idx[1] != 1 || idx[2] != 2 || idx[3] != 2 || idx[4] != 1 || idx[5] != 3 {
		t.Fatalf("idx %v", idx)
	}

	// Mode 0 with axis +Z: default XY quad untouched.
	e = &ParticleQuadEmitter{Mode: QuadFixed, Axis: [3]float32{0, 0, 2}}
	v, _ = BuildParticleQuads(e, view, p, nil, nil)
	if v[0].Pos != ([3]float32{8, 2, 0}) {
		t.Fatalf("mode0 v0 = %v", v[0].Pos)
	}
	// Mode 0 with axis +X: +Z turned to +X (rotation about +Y by 90 deg).
	e = &ParticleQuadEmitter{Mode: QuadFixed, Axis: [3]float32{1, 0, 0}}
	v, _ = BuildParticleQuads(e, view, []ParticleQuadIn{{Size: 2}}, nil, nil)
	for _, vx := range v {
		if math.Abs(float64(vx.Pos[0])) > 1e-5 {
			t.Fatalf("mode0 +X quad not in the YZ plane: %v", vx.Pos)
		}
	}

	// Mode 3: zero cross product skips the particle.
	e = &ParticleQuadEmitter{Mode: QuadVelocity}
	still := []ParticleQuadIn{{Pos: [3]float32{0, -50, 0}, Vel: [3]float32{0, 1, 0}, Size: 2}}
	if v, _ = BuildParticleQuads(e, view, still, nil, nil); len(v) != 0 {
		t.Fatalf("mode3 degenerate drawn")
	}
	// Mode 3: quad long axis along the velocity.
	v, _ = BuildParticleQuads(e, view, p, nil, nil)
	if len(v) != 4 {
		t.Fatal("mode3 skipped")
	}
	if dz := v[0].Pos[2] - v[1].Pos[2]; math.Abs(float64(dz)) < 1 {
		t.Fatalf("mode3 not velocity aligned: %v %v", v[0].Pos, v[1].Pos)
	}

	// Mode 2: YZ quad turned about Z by yaw 90 deg -> XZ quad.
	view2 := *view
	view2.Yaw = float32(math.Pi / 2)
	e = &ParticleQuadEmitter{Mode: QuadYaw}
	v, _ = BuildParticleQuads(e, &view2, []ParticleQuadIn{{Size: 2}}, nil, nil)
	if math.Abs(float64(v[0].Pos[1])) > 1e-5 || math.Abs(float64(v[0].Pos[0]+1)) > 1e-5 {
		t.Fatalf("mode2 v0 = %v", v[0].Pos)
	}

	// Mode 4: axis Z locked.
	e = &ParticleQuadEmitter{Mode: QuadAxis, Axis: [3]float32{0, 0, 1}}
	v, _ = BuildParticleQuads(e, view, []ParticleQuadIn{{Size: 2}, {Size: 2, Pos: [3]float32{5, 0, 0}}}, nil, nil)
	if len(v) != 8 {
		t.Fatalf("mode4 %d verts", len(v))
	}
}

func TestSpinStep(t *testing.T) {
	a := SpinStep(0, 1, 0.25) // quarter turn per 0.25 s at 1 turn/s
	if math.Abs(float64(a)-math.Pi/2) > 1e-4 {
		t.Fatalf("spin = %v", a)
	}
	if a := SpinStep(6.2, 1, 0.1); a >= float32(2*math.Pi) || a < 0 {
		t.Fatalf("wrap = %v", a)
	}
	if a := SpinStep(0.1, -1, 0.1); a < 0 {
		t.Fatalf("negative wrap = %v", a)
	}
}

// TestSpinStepFrameLength: 2 ms vs 33 ms frames give the same angle within
// one turn (the wrap only applies once per call, so a step must stay below
// one turn).
func TestSpinStepFrameLength(t *testing.T) {
	a, b := float32(0), float32(0)
	for i := 0; i < 66; i++ {
		a = SpinStep(a, 0.5, 0.002)
	}
	for i := 0; i < 4; i++ {
		b = SpinStep(b, 0.5, 0.033)
	}
	if math.Abs(float64(a-b)) > 1e-4 {
		t.Fatalf("2 ms %v vs 33 ms %v", a, b)
	}
}

func TestSelectionIndicator(t *testing.T) {
	for shape, want := range map[int]string{4: "select2", 5: "select2", 6: "select2", 9: "select2", 8: "select3", 11: "select3", 10: "select4", 1: "select", 3: "select"} {
		if got := SelectionModel(shape); got != want {
			t.Fatalf("shape %d -> %s, want %s", shape, got, want)
		}
	}
	if SelectionVisible(2, true, true) || SelectionVisible(7, true, true) || SelectionVisible(1, false, true) || SelectionVisible(1, true, false) {
		t.Fatal("hidden cases shown")
	}
	if !SelectionVisible(1, true, true) {
		t.Fatal("selected unit hidden")
	}
}

func TestTranslucentStickyFlags(t *testing.T) {
	def := []Material{{RS: 0, Layer: 1, Flags: 0x200}, {RS: 8, Layer: 1, Flags: 0x002}}
	cur := append([]Material(nil), def...)
	for i := range cur {
		cur[i] = TranslucentOn(cur[i])
		if cur[i].RS != 1 || cur[i].Layer != 2 || cur[i].Flags&0xF00 != 0x100 {
			t.Fatalf("on: %+v", cur[i])
		}
	}
	TranslucentOff(cur, def)
	if cur[0].RS != 0 || cur[1].RS != 8 || cur[0].Layer != 1 {
		t.Fatalf("off: %+v", cur)
	}
	if cur[0].Flags != 0x100 || cur[1].Flags != 0x102 {
		t.Fatalf("flags must stay soft: %+v", cur)
	}
	// Count mismatch: all from definition material 0.
	cur = []Material{TranslucentOn(def[1])}
	TranslucentOff(cur, def)
	if cur[0].RS != 0 {
		t.Fatalf("mismatch restore: %+v", cur[0])
	}
	if TranslucentColour(true, TranslucentAlpha) != 0x60FFFFFF || TranslucentColour(true, 0xAA) != 0xAAFFFFFF || TranslucentColour(false, 0) != 0xFFFFFFFF {
		t.Fatal("colours")
	}
}

func TestSectorFade(t *testing.T) {
	if a, f, ok := SectorFade(1450, 0x312); !ok || a != 255 || f != 0x312 {
		t.Fatalf("near: %d %x %v", a, f, ok)
	}
	if a, f, ok := SectorFade(2261, 0x312); !ok || a != 127 || f != 0x012 {
		t.Fatalf("mid: %d %x %v", a, f, ok)
	}
	if a, _, ok := SectorFade(3072, 0); !ok || a != 0 {
		t.Fatalf("far edge: %d %v", a, ok)
	}
	if _, _, ok := SectorFade(3072.5, 0); ok {
		t.Fatal("beyond 3072 drawn")
	}
}
