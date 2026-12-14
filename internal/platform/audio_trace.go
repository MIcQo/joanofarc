package platform

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"math"
)

// AudioEvent is one line of an audio event timeline (docs/09 §3.4: which
// sound, when, which source type, distance gain), written by an AudioTracer
// and compared exactly by `joa-tools audiotrace`.
type AudioEvent struct {
	// T is the game clock in ms at the event (the tracer's clock).
	T int64 `json:"t"`
	// Op is "start" or "stop".
	Op string `json:"op"`
	// Kind is the source type: "sfx", "music" or "env".
	Kind string `json:"kind"`
	// Src is the device source index (SFX slot 0..11, music, env 0..2).
	Src int `json:"src"`
	// Sound is the SOUND row id of an SFX (-1 for music and env).
	Sound int `json:"sound"`
	// Clip is the uploaded clip handle (start only).
	Clip int `json:"clip,omitempty"`
	// Gain is the source gain before the focus mute; DistGain the distance
	// attenuation of the configured model at the listener (1 for relative
	// sources and AL_NONE).
	Gain     float32    `json:"gain,omitempty"`
	DistGain float64    `json:"dist_gain,omitempty"`
	Pos      [3]float32 `json:"pos,omitempty"`
	Loop     bool       `json:"loop,omitempty"`
}

// AudioTracer writes the mixer's starts and stops as JSON lines.
type AudioTracer struct {
	w   *bufio.Writer
	enc *json.Encoder
	now func() int64
	err error
}

// SetTrace attaches t to the mixer (nil detaches).
func (m *Mixer) SetTrace(t *AudioTracer) { m.trace = t }

// NewAudioTracer writes events to w, stamping them with now().
func NewAudioTracer(w io.Writer, now func() int64) *AudioTracer {
	bw := bufio.NewWriter(w)
	return &AudioTracer{w: bw, enc: json.NewEncoder(bw), now: now}
}

// Flush writes buffered events and returns the first write error.
func (t *AudioTracer) Flush() error {
	if t == nil {
		return nil
	}
	if err := t.w.Flush(); t.err == nil {
		t.err = err
	}
	return t.err
}

func (t *AudioTracer) emit(ev AudioEvent) {
	if t.err == nil {
		t.err = t.enc.Encode(ev)
	}
}

func (t *AudioTracer) start(m *Mixer, kind string, src, sound int, clip ClipID, gain float32, p SourceParams) {
	if t == nil {
		return
	}
	t.emit(AudioEvent{T: t.now(), Op: "start", Kind: kind, Src: src, Sound: sound, Clip: int(clip),
		Gain: gain, DistGain: DistanceGain(m.linear, m.listener, p), Pos: p.Pos, Loop: p.Loop})
}

func (t *AudioTracer) stop(src, sound int) {
	if t == nil {
		return
	}
	t.emit(AudioEvent{T: t.now(), Op: "stop", Kind: "sfx", Src: src, Sound: sound})
}

// DistanceGain is the OpenAL distance attenuation of a source at the
// listener: AL_LINEAR_DISTANCE_CLAMPED (linear) clamps the distance to
// [RefDist, MaxDist] and gives 1 - Rolloff*(d-RefDist)/(MaxDist-RefDist);
// AL_NONE gives 1. Relative sources measure from the listener itself.
func DistanceGain(linear bool, listener [3]float32, p SourceParams) float64 {
	if !linear {
		return 1
	}
	o := listener
	if p.Relative {
		o = [3]float32{}
	}
	d := dist3(o, p.Pos)
	ref, mx := float64(p.RefDist), float64(p.MaxDist)
	if mx <= ref {
		return 1
	}
	d = math.Max(ref, math.Min(d, mx))
	return math.Max(0, 1-float64(p.Rolloff)*(d-ref)/(mx-ref))
}

// ReadAudioTrace decodes an AudioTracer file.
func ReadAudioTrace(r io.Reader) ([]AudioEvent, error) {
	dec := json.NewDecoder(bufio.NewReader(r))
	var out []AudioEvent
	for {
		var ev AudioEvent
		if err := dec.Decode(&ev); err == io.EOF {
			return out, nil
		} else if err != nil {
			return nil, fmt.Errorf("audio trace event %d: %w", len(out)+1, err)
		}
		out = append(out, ev)
	}
}
