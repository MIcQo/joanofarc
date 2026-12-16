//go:build windows

package platform

import (
	"context"
	"testing"
	"time"
)

func TestWindowsDirectAudioDevice(t *testing.T) {
	dev, err := OpenOpenALDevice()
	if err != nil {
		t.Skipf("Windows audio output device unavailable (likely headless runner): %v", err)
	}
	defer dev.Close()

	// Upload and play a brief silent clip (~50 ms at 22050 Hz mono).
	id, err := dev.Upload(PCMClip{
		Samples:  make([]int16, 1102),
		Channels: 1,
		Rate:     22050,
	})
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	dev.SetDistanceModel(true)
	dev.SetListener([3]float32{0, 0, 0}, [3]float32{1, 0, 0}, [3]float32{0, 0, 1})
	dev.Start(0, id, SourceParams{Gain: 0.5, RefDist: 100, MaxDist: 1000, Rolloff: 1})
	if !dev.Busy(0) {
		t.Fatal("expected source 0 to be busy after Start")
	}

	// Exercise the streaming path used by movies.
	dev.StartStream(MusicSource, 2, 44100, SourceParams{Gain: 0.5, Relative: true})
	if err := dev.QueueStream(MusicSource, make([]int16, 2048)); err != nil {
		t.Fatalf("QueueStream: %v", err)
	}
	if !dev.Busy(MusicSource) {
		t.Fatal("expected music stream source to be busy after QueueStream")
	}

	time.Sleep(30 * time.Millisecond)
	dev.Stop(0)
	dev.Stop(MusicSource)
}

func TestWindowsPlayPCM(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// ~25 ms of silence at 22050 Hz mono.
	err := PlayPCM(ctx, make([]int16, 551), 1, 22050)
	if err != nil {
		t.Skipf("Windows PlayPCM unavailable (likely headless runner): %v", err)
	}
}
