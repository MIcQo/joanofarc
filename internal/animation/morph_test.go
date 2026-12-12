package animation

import (
	"math"
	"testing"
)

func oneVertMorph() *Morph {
	fr := []MorphFrame{
		{Pos: [][3]float32{{10, 0, 0}}, Normal: [][3]float32{{0, 0, 1}}, DPos: [][3]float32{{10, 0, 0}}, DNormal: [][3]float32{{0, 0, 0}}},
		{Pos: [][3]float32{{0, 20, 0}}, Normal: [][3]float32{{0, 0, 1}}, DPos: [][3]float32{{0, 20, 0}}, DNormal: [][3]float32{{0, 0, 0}}},
	}
	return NewMorph([][3]float32{{0, 0, 0}}, [][3]float32{{0, 0, 1}}, fr)
}

func TestMorphInstant(t *testing.T) {
	m := oneVertMorph()
	m.SetWeights([]float32{0.5, 0.25}, 40)
	if m.Cur[0] != ([3]float32{5, 5, 0}) {
		t.Fatalf("cur = %v", m.Cur[0])
	}
	// 0x5C9120 also sets start = end = now, duration 0.
	if m.Start != 40 || m.End != 40 || m.Dur != 0 {
		t.Fatalf("times %d %d %d", m.Start, m.End, m.Dur)
	}
}

// TestMorphAnimWritesOut: an .MA-driven morph (instant sets every step)
// writes its vertices out on every new clock value (0x5C8960 with the
// 0x5C9120 times), following the weight curve.
func TestMorphAnimWritesOut(t *testing.T) {
	m := oneVertMorph()
	m.MA = &MorphAnim{Duration: 1000, Tracks: [][]MorphKey{{{T: 0, W: 0}, {T: 1000, W: 1}}, nil}}
	if !m.Step(500) {
		t.Fatal("no write-out")
	}
	if math.Abs(float64(m.Cur[0][0]-5)) > 1e-4 {
		t.Fatalf("t 500: %v", m.Cur[0])
	}
	if m.Step(500) {
		t.Fatal("second call at the same clock wrote out")
	}
	if !m.Step(750) || math.Abs(float64(m.Cur[0][0]-7.5)) > 1e-4 {
		t.Fatalf("t 750: %v", m.Cur[0])
	}
}

func TestMorphTimedStepsAndDropsLastStep(t *testing.T) {
	m := oneVertMorph()
	m.Last = 999
	m.BlendWeights([]float32{1, 0}, 1000, 100, 1000)
	if m.Last != 999 || m.Start != 1000 || m.End != 1100 {
		t.Fatalf("state %+v", m)
	}
	m.Step(1050)
	if math.Abs(float64(m.Cur[0][0]-5)) > 1e-5 {
		t.Fatalf("half = %v", m.Cur[0])
	}
	m.Step(1090)
	if math.Abs(float64(m.Cur[0][0]-9)) > 1e-5 {
		t.Fatalf("0.9 = %v", m.Cur[0])
	}
	// At or past the end a weighted blend (Target 0) is not completed.
	if !m.Step(1100) {
		t.Fatal("first end step must write out")
	}
	if math.Abs(float64(m.Cur[0][0]-9)) > 1e-5 {
		t.Fatalf("end must drop the last step: %v", m.Cur[0])
	}
	if m.Step(1200) {
		t.Fatal("finished blend writes out again")
	}
}

// TestMorphFrameLength: before the end, the stepped value depends only on
// the clock (2 ms vs 33 ms frames); the dropped last step is by design and
// is checked separately above.
func TestMorphFrameLength(t *testing.T) {
	run := func(step uint32) float32 {
		m := oneVertMorph()
		m.Last = 0
		m.BlendWeights([]float32{0, 1}, 100, 990, 100)
		for now := uint32(100); now <= 1089; now += step {
			m.Step(now)
		}
		m.Step(1089)
		return m.Cur[0][1]
	}
	a, b := run(2), run(33)
	if math.Abs(float64(a-b)) > 1e-3 {
		t.Fatalf("2 ms %v vs 33 ms %v", a, b)
	}
}

func TestMorphCatchUpUsesNewDuration(t *testing.T) {
	m := oneVertMorph()
	m.Last = 999
	m.BlendWeights([]float32{1, 0}, 1000, 100, 1000)
	m.Step(1050) // cur x = 5, pending delta still 10
	// New blend at 1080 over 20 ms: catch-up f = (1080 - 1050) / 20 = 1.5.
	m.BlendWeights([]float32{0, 0}, 1080, 20, 1060)
	if math.Abs(float64(m.Cur[0][0]-20)) > 1e-4 {
		t.Fatalf("catch-up cur = %v, want 5 + 1.5*10", m.Cur[0])
	}
	if math.Abs(float64(m.Delta[0][0]+20)) > 1e-4 {
		t.Fatalf("new delta = %v, want base - cur", m.Delta[0])
	}
	if m.Last != 1059 {
		t.Fatalf("last = %d, want now-1", m.Last)
	}
}

func TestMorphSettledTargetSnaps(t *testing.T) {
	m := oneVertMorph()
	m.BlendWeights([]float32{1, 0}, 10, 10, 5)
	m.Target = 2
	m.Step(30)
	if m.Cur[0] != ([3]float32{0, 20, 0}) || m.Settled != 2 {
		t.Fatalf("snap: %v settled %d", m.Cur[0], m.Settled)
	}
}

func TestMorphAnimWeights(t *testing.T) {
	a := &MorphAnim{Duration: 100, Tracks: [][]MorphKey{
		{{T: 0, W: 0}, {T: 50, W: 1}},
		{},
		{{T: 20, W: 0.5}},
	}}
	w := a.Weights(25, true, nil)
	// f = (50 - 25) / 50 = 0.5 -> 0.5*1 + 0.5*0
	if w[0] != 0.5 || w[1] != 0 || w[2] != 0.5 {
		t.Fatalf("w = %v", w)
	}
	if w = a.Weights(10, true, nil); w[2] != 0 {
		t.Fatalf("before first key = %v", w[2])
	}
	if w = a.Weights(125, true, nil); w[0] != 0.5 {
		t.Fatalf("loop wrap = %v", w)
	}
	if w = a.Weights(150, false, nil); w[0] != 1 || w[2] != 0.5 {
		t.Fatalf("non-loop end = %v", w)
	}
}

func TestSpeechWeights(t *testing.T) {
	names := []string{"rest", "Mouth_A", "mouth_o"}
	w := SpeechWeights("MOUTH_A[30]|mouth_o[50.9]", names) // stricmp names, integer atoi
	if math.Abs(float64(w[0]-0.2)) > 1e-6 || w[1] != 0.3 || w[2] != 0.5 {
		t.Fatalf("w = %v", w)
	}
	w = SpeechWeights("mouth_o", names)
	if w[0] != 0 || w[2] != 1 {
		t.Fatalf("plain = %v", w)
	}
	// An unknown name writes nowhere but its pct still counts; empty
	// tokens are skipped; a space is part of the name.
	w = SpeechWeights("||nope[40]| mouth_o[10]", names)
	if math.Abs(float64(w[0]-0.5)) > 1e-6 || w[2] != 0 {
		t.Fatalf("unknown = %v", w)
	}
	s, d := SpeechRowTiming(5000, 100, 400, 700)
	if s != 5300 || d != 300 {
		t.Fatalf("timing %d %d", s, d)
	}
}

func TestMorphNormals(t *testing.T) {
	if n := VertexType7Normal([3]float32{0, 3, 4}); math.Abs(float64(n[1]-0.6)) > 1e-6 {
		t.Fatalf("type7 = %v", n)
	}
	b := Affine{{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, 1, 5}}
	p, n := SkinnedMorphNormal(&b, [3]float32{0, 0, 0})
	if p[2] != 5 || n[2] != 1 {
		t.Fatalf("skinned %v %v", p, n)
	}
}
