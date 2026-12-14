package platform

import (
	"bytes"
	"math"
	"testing"
)

func TestAudioTracerTimeline(t *testing.T) {
	m := NewMixer(NewFakeDevice(), true)
	var buf bytes.Buffer
	clock := int64(0)
	tr := NewAudioTracer(&buf, func() int64 { return clock })
	m.SetTrace(tr)
	m.SetListener([3]float32{0, 0, 0}, [3]float32{1, 0, 0}, [3]float32{0, 0, 1})
	clip, _ := m.Upload(PCMClip{Samples: []int16{0}, Channels: 1, Rate: 22050})
	clock = 100
	slot := m.PlaySFX(clip, SFXParams{SoundID: 42, Pos: [3]float32{300, 0, 0}, Gain: 1, RefDist: 100, MaxDist: 500, Rolloff: 1})
	clock = 150
	m.PlayMusic(clip, true)
	clock = 200
	m.StopSlot(slot)
	if err := tr.Flush(); err != nil {
		t.Fatal(err)
	}
	evs, err := ReadAudioTrace(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 3 {
		t.Fatalf("events = %+v", evs)
	}
	if e := evs[0]; e.T != 100 || e.Kind != "sfx" || e.Sound != 42 || math.Abs(e.DistGain-0.5) > 1e-9 {
		t.Fatalf("sfx start = %+v", e)
	}
	if e := evs[1]; e.Kind != "music" || e.DistGain != 1 || !e.Loop {
		t.Fatalf("music start = %+v", e)
	}
	if e := evs[2]; e.Op != "stop" || e.T != 200 || e.Sound != 42 {
		t.Fatalf("stop = %+v", e)
	}
	if g := DistanceGain(false, [3]float32{}, SourceParams{Pos: [3]float32{1e4, 0, 0}, RefDist: 1, MaxDist: 2, Rolloff: 1}); g != 1 {
		t.Fatalf("AL_NONE gain %v", g)
	}
}
