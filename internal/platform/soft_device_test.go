package platform

import (
	"context"
	"errors"
	"math"
	"sync"
	"testing"
)

func TestSoftDeviceUploadValidation(t *testing.T) {
	d := newSoftDevice(nil)
	defer d.Close()

	if _, err := d.Upload(PCMClip{Samples: nil, Channels: 1, Rate: 22050}); err == nil {
		t.Fatal("expected error for empty samples")
	}
	if _, err := d.Upload(PCMClip{Samples: []int16{1, 2, 3}, Channels: 2, Rate: 22050}); err == nil {
		t.Fatal("expected error for odd stereo sample count")
	}
	if _, err := d.Upload(PCMClip{Samples: []int16{1, 2, 3}, Channels: 3, Rate: 22050}); err == nil {
		t.Fatal("expected error for 3 channels")
	}
	if _, err := d.Upload(PCMClip{Samples: []int16{1, 2}, Channels: 1, Rate: 0}); err == nil {
		t.Fatal("expected error for zero sample rate")
	}

	id1, err := d.Upload(PCMClip{Samples: []int16{1000, 2000}, Channels: 1, Rate: 44100})
	if err != nil || id1 != 1 {
		t.Fatalf("first upload = (%d, %v), want (1, nil)", id1, err)
	}
	id2, err := d.Upload(PCMClip{Samples: []int16{1000, -1000}, Channels: 2, Rate: 44100})
	if err != nil || id2 != 2 {
		t.Fatalf("second upload = (%d, %v), want (2, nil)", id2, err)
	}
}

func TestSoftDevicePlaybackAndLooping(t *testing.T) {
	d := newSoftDevice(nil)
	defer d.Close()

	// 4 frames of constant stereo signal (L=16384, R=-16384) at 44100 Hz.
	clip := PCMClip{
		Samples:  []int16{16384, -16384, 16384, -16384, 16384, -16384, 16384, -16384},
		Channels: 2,
		Rate:     44100,
	}
	id, err := d.Upload(clip)
	if err != nil {
		t.Fatal(err)
	}

	// One-shot playback finishes after 4 frames.
	d.Start(0, id, SourceParams{Gain: 0.5, Relative: true, Loop: false})
	if !d.Busy(0) {
		t.Fatal("expected source 0 to be busy after Start")
	}
	out := make([]int16, 8*2) // 8 stereo frames
	d.Render(out)
	if d.Busy(0) {
		t.Fatal("expected one-shot source 0 to finish after rendering 8 frames of a 4-frame clip")
	}
	for f := 0; f < 4; f++ {
		if out[f*2] < 7000 || out[f*2+1] > -7000 {
			t.Fatalf("frame %d = (%d, %d), want (~8192, ~-8192)", f, out[f*2], out[f*2+1])
		}
	}
	for f := 4; f < 8; f++ {
		if out[f*2] != 0 || out[f*2+1] != 0 {
			t.Fatalf("tail frame %d = (%d, %d), want (0, 0)", f, out[f*2], out[f*2+1])
		}
	}

	// Looping playback stays busy across multiple render calls.
	d.Start(1, id, SourceParams{Gain: 1, Relative: true, Loop: true})
	d.Render(out)
	if !d.Busy(1) {
		t.Fatal("expected looping source 1 to stay busy")
	}
	for f := 0; f < 8; f++ {
		if out[f*2] < 15000 || out[f*2+1] > -15000 {
			t.Fatalf("loop frame %d = (%d, %d), want (~16384, ~-16384)", f, out[f*2], out[f*2+1])
		}
	}
	d.Stop(1)
	if d.Busy(1) {
		t.Fatal("expected source 1 not busy after Stop")
	}
}

func TestSoftDeviceResampling(t *testing.T) {
	d := newSoftDevice(nil)
	defer d.Close()

	// 4 frames at 22050 Hz should play for 8 frames at 44100 Hz.
	id, err := d.Upload(PCMClip{
		Samples:  []int16{16000, 16000, 16000, 16000},
		Channels: 1,
		Rate:     22050,
	})
	if err != nil {
		t.Fatal(err)
	}
	d.Start(0, id, SourceParams{Gain: 1, Relative: true})

	out := make([]int16, 4*2) // 4 frames at 44100 Hz = half of clip
	d.Render(out)
	if !d.Busy(0) {
		t.Fatal("expected 22050 Hz clip to still be busy halfway through")
	}
	d.Render(out)
	if d.Busy(0) {
		t.Fatal("expected 22050 Hz clip to finish after 8 output frames")
	}
}

func TestSoftDeviceDistanceAndPanning(t *testing.T) {
	d := newSoftDevice(nil)
	defer d.Close()

	d.SetDistanceModel(true)
	// Listener at origin, facing +X, up +Z -> right is +X x +Z = (0, -1, 0).
	d.SetListener([3]float32{0, 0, 0}, [3]float32{1, 0, 0}, [3]float32{0, 0, 1})

	samples := make([]int16, 32)
	for i := range samples {
		samples[i] = 20000
	}
	id, err := d.Upload(PCMClip{Samples: samples, Channels: 1, Rate: 44100})
	if err != nil {
		t.Fatal(err)
	}

	// Source to listener's right (0, -50, 0) within RefDist=100, MaxDist=200.
	d.Start(0, id, SourceParams{
		Pos:     [3]float32{0, -50, 0},
		Gain:    1,
		RefDist: 100,
		MaxDist: 200,
		Rolloff: 1,
	})
	out := make([]int16, 8*2)
	d.Render(out)
	if out[1] <= out[0] {
		t.Fatalf("right-side source should be louder in right channel: L=%d R=%d", out[0], out[1])
	}
	if math.Abs(float64(out[0])) > 10 {
		t.Fatalf("hard-right source should have near-zero left channel, got L=%d R=%d", out[0], out[1])
	}

	// Move beyond MaxDist -> attenuated to 0 under AL_LINEAR_DISTANCE_CLAMPED.
	d.SetPosition(0, [3]float32{0, -300, 0})
	d.Render(out)
	if out[0] != 0 || out[1] != 0 {
		t.Fatalf("beyond MaxDist expected silence, got L=%d R=%d", out[0], out[1])
	}

	// Disable distance model (AL_NONE) -> no attenuation at distance 300.
	d.SetDistanceModel(false)
	d.Render(out)
	if out[1] < 15000 {
		t.Fatalf("with AL_NONE expected unattenuated right signal, got L=%d R=%d", out[0], out[1])
	}
}

func TestSoftDeviceStreaming(t *testing.T) {
	d := newSoftDevice(nil)
	defer d.Close()

	d.StartStream(MusicSource, 2, 44100, SourceParams{Gain: 1, Relative: true})
	if d.Busy(MusicSource) || d.StreamQueued(MusicSource) != 0 {
		t.Fatal("fresh stream should be idle with 0 queued chunks")
	}

	chunk1 := []int16{10000, 10000, 10000, 10000} // 2 stereo frames
	chunk2 := []int16{20000, 20000, 20000, 20000} // 2 stereo frames
	if err := d.QueueStream(MusicSource, chunk1); err != nil {
		t.Fatal(err)
	}
	if err := d.QueueStream(MusicSource, chunk2); err != nil {
		t.Fatal(err)
	}
	if !d.Busy(MusicSource) || d.StreamQueued(MusicSource) != 2 {
		t.Fatalf("busy=%v queued=%d, want true/2", d.Busy(MusicSource), d.StreamQueued(MusicSource))
	}

	// Render 2 frames -> consumes chunk1, chunk2 remains.
	out := make([]int16, 2*2)
	d.Render(out)
	if d.StreamQueued(MusicSource) != 1 {
		t.Fatalf("after chunk1 queued=%d, want 1", d.StreamQueued(MusicSource))
	}
	if out[0] < 9000 || out[0] > 11000 {
		t.Fatalf("chunk1 sample = %d, want ~10000", out[0])
	}

	// Render 2 more frames -> consumes chunk2, stream underruns (Busy=false).
	d.Render(out)
	if d.StreamQueued(MusicSource) != 0 || d.Busy(MusicSource) {
		t.Fatalf("after drain busy=%v queued=%d, want false/0", d.Busy(MusicSource), d.StreamQueued(MusicSource))
	}
	if out[0] < 19000 || out[0] > 21000 {
		t.Fatalf("chunk2 sample = %d, want ~20000", out[0])
	}

	// Queueing after underrun restarts playback.
	if err := d.QueueStream(MusicSource, chunk1); err != nil {
		t.Fatal(err)
	}
	if !d.Busy(MusicSource) || d.StreamQueued(MusicSource) != 1 {
		t.Fatalf("after restart busy=%v queued=%d, want true/1", d.Busy(MusicSource), d.StreamQueued(MusicSource))
	}

	d.Stop(MusicSource)
	if d.Busy(MusicSource) || d.StreamQueued(MusicSource) != 0 {
		t.Fatal("Stop must clear queued stream chunks")
	}
}

type fakePCMSink struct {
	mu      sync.Mutex
	rate    uint32
	written int
	drained bool
	closed  bool
	writeCh chan struct{}
}

func (f *fakePCMSink) SampleRate() uint32 { return f.rate }

func (f *fakePCMSink) Write(samples []int16) error {
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return errors.New("closed")
	}
	f.written += len(samples)
	ch := f.writeCh
	f.mu.Unlock()
	if ch != nil {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	return nil
}

func (f *fakePCMSink) Drain(context.Context) {
	f.mu.Lock()
	f.drained = true
	f.mu.Unlock()
}

func (f *fakePCMSink) Close() error {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	return nil
}

func TestSoftDevicePumpAndPlayPCMViaSink(t *testing.T) {
	sink := &fakePCMSink{rate: 44100, writeCh: make(chan struct{}, 1)}
	d := newSoftDevice(sink)
	<-sink.writeCh
	if err := d.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	sink.mu.Lock()
	if sink.written == 0 || !sink.closed {
		t.Fatalf("written=%d closed=%v, want >0 and true", sink.written, sink.closed)
	}
	sink.mu.Unlock()

	pcmSink := &fakePCMSink{rate: 44100}
	if err := playPCMViaSink(context.Background(), pcmSink, make([]int16, 128), 1, 22050); err != nil {
		t.Fatalf("playPCMViaSink: %v", err)
	}
	pcmSink.mu.Lock()
	if pcmSink.written == 0 || !pcmSink.drained || !pcmSink.closed {
		t.Fatalf("written=%d drained=%v closed=%v", pcmSink.written, pcmSink.drained, pcmSink.closed)
	}
	pcmSink.mu.Unlock()
}
