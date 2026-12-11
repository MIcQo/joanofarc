package platform

import (
	"math"
	"testing"
)

func newTestMixer(linear bool) (*Mixer, *FakeDevice) {
	d := NewFakeDevice()
	return NewMixer(d, linear), d
}

func sfx(id int, x float32, steal bool) SFXParams {
	return SFXParams{SoundID: id, Pos: [3]float32{x, 0, 0}, Gain: 1, RefDist: 100, MaxDist: 1500, Rolloff: 1, Steal: steal}
}

func TestDistanceModelFollowsOption(t *testing.T) {
	_, d := newTestMixer(true)
	if !d.ModelSet || !d.Linear {
		t.Fatal("3D sound on must select AL_LINEAR_DISTANCE_CLAMPED")
	}
	_, d = newTestMixer(false)
	if !d.ModelSet || d.Linear {
		t.Fatal("3D sound off must select AL_NONE")
	}
}

func TestSlotsStealFarthestOnlyOnPositionalPath(t *testing.T) {
	m, d := newTestMixer(true)
	m.SetListener([3]float32{0, 0, 0}, [3]float32{1, 0, 0}, [3]float32{0, 0, 1})
	for i := 0; i < SFXSlots; i++ {
		if slot := m.PlaySFX(1, sfx(i+1, float32(100*(i+1)), false)); slot != i+1 {
			t.Fatalf("play %d got slot %d", i, slot)
		}
	}
	// Full: a non-positional path (no Steal) fails, the pool is unchanged.
	if slot := m.PlaySFX(1, sfx(99, 5, false)); slot != 0 {
		t.Fatalf("full pool without steal returned slot %d", slot)
	}
	if len(d.Stops) != 0 {
		t.Fatalf("failed play stopped %v", d.Stops)
	}
	// The positional path stops the farthest slot (12, x=1200) and reuses it.
	if slot := m.PlaySFX(2, sfx(100, 50, true)); slot != 12 {
		t.Fatalf("steal took slot %d, want the farthest (12)", slot)
	}
	if got := m.Slot(12); got.SoundID != 100 || got.Pos[0] != 50 {
		t.Fatalf("slot 12 = %+v", got)
	}
	if len(d.Stops) != 1 || d.Stops[0] != 11 {
		t.Fatalf("device stops = %v, want source 11", d.Stops)
	}
}

func TestStealTieGoesToLaterSlot(t *testing.T) {
	m, _ := newTestMixer(true)
	for i := 0; i < SFXSlots; i++ {
		m.PlaySFX(1, sfx(i+1, 500, false)) // all equidistant
	}
	if got := m.FarthestSlot(); got != 12 {
		t.Fatalf("tie went to slot %d, want the later slot 12", got)
	}
}

func TestTwoDSoundsPlayAtListenerPosition(t *testing.T) {
	m, d := newTestMixer(true)
	m.SetListener([3]float32{7, 8, 9}, [3]float32{1, 0, 0}, [3]float32{0, 0, 1})
	p := sfx(1, 0, false)
	p.AtListener = true
	if m.PlaySFX(1, p) == 0 {
		t.Fatal("2D play failed")
	}
	if got := d.Starts[0].Params.Pos; got != [3]float32{7, 8, 9} {
		t.Fatalf("2D source at %v, want listener position", got)
	}
	if d.Starts[0].Params.Relative {
		t.Fatal("SFX sources are not SOURCE_RELATIVE")
	}
}

func TestSFXSourceParametersAndGain(t *testing.T) {
	m, d := newTestMixer(true)
	m.SetVolumes(77, 39, 50)
	p := SFXParams{SoundID: 3, Pos: [3]float32{1, 2, 3}, Gain: 0.5, RefDist: 70, MaxDist: 5000, Rolloff: 2, Loop: true}
	m.PlaySFX(1, p)
	sp := d.Starts[0].Params
	if sp.RefDist != 70 || sp.MaxDist != 5000 || sp.Rolloff != 2 || !sp.Loop {
		t.Fatalf("source params %+v", sp)
	}
	// gain = volume(0..100) * GAIN * 0.01
	if want := float32(50) * 0.5 * 0.01; sp.Gain != want {
		t.Fatalf("gain = %v, want %v", sp.Gain, want)
	}
}

func TestVolumeChangeRevolumesActiveSlotsWithoutRowGain(t *testing.T) {
	m, d := newTestMixer(true)
	m.PlaySFX(1, SFXParams{SoundID: 1, Gain: 0.5, RefDist: 1, MaxDist: 2, Rolloff: 1})
	m.SetVolumes(77, 39, 60)
	// 0x45F6B0 overwrites the gain with v*0.01 (the row GAIN is dropped) [C].
	if got, want := d.Gains[0], float32(60)*0.01; got != want {
		t.Fatalf("slot gain after SetVolumes = %v, want %v", got, want)
	}
}

func TestMusicAndEnvGainsFollowOptions(t *testing.T) {
	m, d := newTestMixer(true)
	m.SetVolumes(77, 39, 100)
	m.PlayMusic(1, true)
	m.PlayEnv(1, 2, true)
	if got, want := d.Gains[MusicSource], float32(77)*0.01; got != want {
		t.Fatalf("music gain %v, want %v", got, want)
	}
	if got, want := d.Gains[EnvSource0+1], float32(39)*0.01; got != want {
		t.Fatalf("env gain %v, want %v", got, want)
	}
	if !d.Starts[0].Params.Relative {
		t.Fatal("music source must be SOURCE_RELATIVE")
	}
	m.SetMusicFade(0.25)
	if got, want := d.Gains[MusicSource], float32(77)*0.01*0.25; got != want {
		t.Fatalf("faded music gain %v, want %v", got, want)
	}
	m.SetEnvFade(1, 0.5)
	if got, want := d.Gains[EnvSource0+1], float32(39)*0.01*0.5; got != want {
		t.Fatalf("faded env gain %v, want %v", got, want)
	}
	m.SetVolumes(0, 0, 100)
	if d.Gains[MusicSource] != 0 || d.Gains[EnvSource0+1] != 0 {
		t.Fatal("zero option volumes must silence music and env")
	}
}

func TestFocusLossMutesAndRestores(t *testing.T) {
	m, d := newTestMixer(true)
	m.SetVolumes(77, 39, 100)
	m.PlayMusic(1, true)
	m.PlayEnv(0, 2, true)
	m.PlaySFX(3, SFXParams{SoundID: 1, Gain: 1, RefDist: 1, MaxDist: 2, Rolloff: 1})
	m.SetMuted(true)
	if d.Gains[MusicSource] != 0 || d.Gains[EnvSource0] != 0 || d.Gains[0] != 0 {
		t.Fatalf("focus loss left gains %v", d.Gains[:EnvSource0+1])
	}
	// New sounds started while muted stay silent too.
	m.PlaySFX(3, SFXParams{SoundID: 2, Gain: 1, RefDist: 1, MaxDist: 2, Rolloff: 1})
	if d.Gains[1] != 0 {
		t.Fatal("sound started while muted is audible")
	}
	m.SetMuted(false)
	if d.Gains[MusicSource] != float32(77)*0.01 || d.Gains[EnvSource0] != float32(39)*0.01 {
		t.Fatalf("focus gain did not restore the saved volumes: %v", d.Gains[:EnvSource0+1])
	}
	if d.Gains[0] != 1 || d.Gains[1] != 1 {
		t.Fatalf("sfx gains not restored on focus regain: %v %v", d.Gains[0], d.Gains[1])
	}
}

func TestUpdateReapsFinishedSlots(t *testing.T) {
	m, d := newTestMixer(true)
	for i := 0; i < SFXSlots; i++ {
		m.PlaySFX(1, sfx(i+1, 1, false))
	}
	d.Finish(4)
	if m.FreeSlot() != 0 {
		t.Fatal("slot freed before the reaper ran")
	}
	m.Update()
	if m.FreeSlot() != 5 {
		t.Fatalf("free slot = %d, want 5 after reaping source 4", m.FreeSlot())
	}
}

func TestDuplicatePositionTest(t *testing.T) {
	m, d := newTestMixer(true)
	m.PlaySFX(1, sfx(1, 40, false))
	if !m.ActiveAt([3]float32{40, 0, 0}) || m.ActiveAt([3]float32{41, 0, 0}) {
		t.Fatal("ActiveAt must match exact positions only")
	}
	d.Finish(0)
	m.Update()
	if m.ActiveAt([3]float32{40, 0, 0}) {
		t.Fatal("a finished source must not suppress a new sound")
	}
}

func TestListenerFromCamera(t *testing.T) {
	// yaw 0, pitch 90 deg: at = (0,0,-1), up = (1,0,0); position = target - dist*at.
	pos, at, up := ListenerFromCamera([3]float32{10, 20, 30}, 100, 0, float32(math.Pi/2))
	near := func(a, b [3]float32) bool {
		for i := range a {
			if math.Abs(float64(a[i]-b[i])) > 1e-4 {
				return false
			}
		}
		return true
	}
	if !near(at, [3]float32{0, 0, -1}) || !near(up, [3]float32{1, 0, 0}) || !near(pos, [3]float32{10, 20, 130}) {
		t.Fatalf("pos %v at %v up %v", pos, at, up)
	}
	m, d := newTestMixer(true)
	m.SetListener(pos, at, up)
	if d.Listener.Pos != pos || d.Listener.At != at || d.Listener.Up != up {
		t.Fatal("listener not forwarded to the device")
	}
}

func TestMixerPCMStream(t *testing.T) {
	dev := NewFakeDevice()
	m := NewMixer(dev, true)
	m.SetVolumes(0x4D, 39, 100)
	if err := m.QueueStream([]int16{1, 2}); err != nil || dev.StreamedSamples(MusicSource) != 0 {
		t.Fatal("queueing without a started stream must be a no-op")
	}
	m.PlayStream(2, 44100)
	if len(dev.StreamStarts) != 1 {
		t.Fatalf("stream starts = %d", len(dev.StreamStarts))
	}
	st := dev.StreamStarts[0]
	if st.Src != MusicSource || st.Channels != 2 || st.Rate != 44100 || !st.Params.Relative || st.Params.Loop {
		t.Fatalf("stream start = %+v", st)
	}
	if g := st.Params.Gain; g < 0.769 || g > 0.771 {
		t.Fatalf("gain %v, want 0.77", g)
	}
	m.QueueStream([]int16{1, 2, 3, 4})
	m.QueueStream([]int16{5, 6})
	if n := m.StreamQueued(); n != 2 {
		t.Fatalf("queued chunks %d, want 2", n)
	}
	if dev.StreamedSamples(MusicSource) != 6 || !m.Streaming() {
		t.Fatal("samples lost")
	}
	// An underrun (source stopped by the device) must not drop the stream state.
	dev.Finish(MusicSource)
	m.Update()
	if !m.Streaming() {
		t.Fatal("Update reaped a running stream")
	}
	m.SetVolumes(40, 39, 100)
	if g := dev.Gains[MusicSource]; g < 0.399 || g > 0.401 {
		t.Fatalf("stream gain after SetVolumes = %v", g)
	}
	m.StopStream()
	if m.Streaming() || dev.StreamedSamples(MusicSource) != 0 {
		t.Fatal("stream not released")
	}
}
