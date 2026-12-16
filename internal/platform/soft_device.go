package platform

import (
	"context"
	"fmt"
	"math"
	"sync"
)

const (
	softOutputRate   = 44100
	softChunkFrames  = 1024 // ~23.2 ms at 44.1 kHz stereo
	softMaxGainClamp = 1.0
)

// pcmSink is a blocking stereo 16-bit PCM output stream owned by a softDevice
// or PlayPCM call.
type pcmSink interface {
	SampleRate() uint32
	Write(samples []int16) error
	Close() error
}

type softSource struct {
	playing  bool
	stream   bool
	clip     PCMClip
	chunks   [][]int16
	channels int
	rate     uint32
	pos      float64 // frame cursor within current clip or head stream chunk
	params   SourceParams
}

// softDevice implements Device by mixing NumSources 2D/3D sources into stereo
// 16-bit PCM and pushing chunks to an OS pcmSink on a background goroutine.
type softDevice struct {
	mu            sync.Mutex
	outRate       uint32
	linearClamped bool
	listenerPos   [3]float32
	listenerAt    [3]float32
	listenerUp    [3]float32
	clips         []PCMClip
	sources       [NumSources]softSource

	sink   pcmSink
	stopCh chan struct{}
	doneCh chan struct{}
	closed bool
}

// newSoftDevice creates a software-mixed Device backed by sink. When sink is
// nil, no background playback goroutine is started (useful for deterministic
// unit tests that call Render directly).
func newSoftDevice(sink pcmSink) *softDevice {
	rate := uint32(softOutputRate)
	if sink != nil && sink.SampleRate() > 0 {
		rate = sink.SampleRate()
	}
	d := &softDevice{
		outRate:    rate,
		listenerAt: [3]float32{0, 0, -1},
		listenerUp: [3]float32{0, 1, 0},
		sink:       sink,
	}
	if sink != nil {
		d.stopCh = make(chan struct{})
		d.doneCh = make(chan struct{})
		go d.pump()
	}
	return d
}

func (d *softDevice) pump() {
	defer close(d.doneCh)
	buf := make([]int16, softChunkFrames*2)
	for {
		select {
		case <-d.stopCh:
			return
		default:
		}
		d.Render(buf)
		if err := d.sink.Write(buf); err != nil {
			return
		}
	}
}

func (d *softDevice) Close() error {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return nil
	}
	d.closed = true
	for i := range d.sources {
		d.sources[i] = softSource{}
	}
	sink := d.sink
	stopCh := d.stopCh
	doneCh := d.doneCh
	d.mu.Unlock()

	if stopCh != nil {
		close(stopCh)
	}
	var err error
	if sink != nil {
		err = sink.Close()
	}
	if doneCh != nil {
		<-doneCh
	}
	return err
}

func (d *softDevice) SetDistanceModel(linearClamped bool) {
	d.mu.Lock()
	d.linearClamped = linearClamped
	d.mu.Unlock()
}

func (d *softDevice) SetListener(pos, at, up [3]float32) {
	d.mu.Lock()
	d.listenerPos = pos
	d.listenerAt = at
	d.listenerUp = up
	d.mu.Unlock()
}

func (d *softDevice) Upload(c PCMClip) (ClipID, error) {
	if (c.Channels != 1 && c.Channels != 2) || len(c.Samples) == 0 || len(c.Samples)%c.Channels != 0 {
		return 0, fmt.Errorf("audio: cannot upload %d samples in %d channels", len(c.Samples), c.Channels)
	}
	if c.Rate == 0 {
		return 0, fmt.Errorf("audio: unsupported sample rate %d Hz", c.Rate)
	}
	cp := PCMClip{
		Samples:  append([]int16(nil), c.Samples...),
		Channels: c.Channels,
		Rate:     c.Rate,
	}
	d.mu.Lock()
	d.clips = append(d.clips, cp)
	id := ClipID(len(d.clips))
	d.mu.Unlock()
	return id, nil
}

func (d *softDevice) Start(src int, clip ClipID, p SourceParams) {
	if src < 0 || src >= NumSources {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if clip < 1 || int(clip) > len(d.clips) {
		return
	}
	c := d.clips[clip-1]
	d.sources[src] = softSource{
		playing:  true,
		stream:   false,
		clip:     c,
		channels: c.Channels,
		rate:     c.Rate,
		pos:      0,
		params:   p,
	}
}

func (d *softDevice) Stop(src int) {
	if src < 0 || src >= NumSources {
		return
	}
	d.mu.Lock()
	d.sources[src] = softSource{}
	d.mu.Unlock()
}

func (d *softDevice) StartStream(src int, channels int, rate uint32, p SourceParams) {
	if src < 0 || src >= NumSources {
		return
	}
	if channels != 1 && channels != 2 {
		channels = 1
	}
	p.Loop = false
	d.mu.Lock()
	d.sources[src] = softSource{
		playing:  false,
		stream:   true,
		channels: channels,
		rate:     rate,
		pos:      0,
		params:   p,
	}
	d.mu.Unlock()
}

func (d *softDevice) QueueStream(src int, samples []int16) error {
	if src < 0 || src >= NumSources || len(samples) == 0 {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	s := &d.sources[src]
	if !s.stream || s.rate == 0 || s.channels == 0 {
		return nil
	}
	n := len(samples) - (len(samples) % s.channels)
	if n == 0 {
		return nil
	}
	chunk := make([]int16, n)
	copy(chunk, samples[:n])
	s.chunks = append(s.chunks, chunk)
	s.playing = true
	return nil
}

func (d *softDevice) StreamQueued(src int) int {
	if src < 0 || src >= NumSources {
		return 0
	}
	d.mu.Lock()
	n := len(d.sources[src].chunks)
	d.mu.Unlock()
	return n
}

func (d *softDevice) Busy(src int) bool {
	if src < 0 || src >= NumSources {
		return false
	}
	d.mu.Lock()
	busy := d.sources[src].playing
	d.mu.Unlock()
	return busy
}

func (d *softDevice) SetPosition(src int, pos [3]float32) {
	if src < 0 || src >= NumSources {
		return
	}
	d.mu.Lock()
	d.sources[src].params.Pos = pos
	d.mu.Unlock()
}

func (d *softDevice) SetGain(src int, g float32) {
	if src < 0 || src >= NumSources {
		return
	}
	d.mu.Lock()
	d.sources[src].params.Gain = g
	d.mu.Unlock()
}

// Render mixes len(dst)/2 interleaved stereo frames into dst.
func (d *softDevice) Render(dst []int16) {
	frames := len(dst) / 2
	if frames == 0 {
		return
	}
	mix := make([]float32, frames*2)

	d.mu.Lock()
	lPos := d.listenerPos
	lRight := listenerRight(d.listenerAt, d.listenerUp)
	linear := d.linearClamped
	outRate := float64(d.outRate)

	for i := range d.sources {
		s := &d.sources[i]
		if !s.playing || s.rate == 0 || s.channels == 0 {
			continue
		}
		gainL, gainR := sourceGains(s.params, s.channels, lPos, lRight, linear)
		step := float64(s.rate) / outRate
		if s.stream {
			mixStreamSource(s, mix, frames, step, gainL, gainR)
		} else {
			mixClipSource(s, mix, frames, step, gainL, gainR)
		}
	}
	d.mu.Unlock()

	for i := 0; i < frames*2; i++ {
		v := mix[i]
		if v > softMaxGainClamp {
			v = softMaxGainClamp
		} else if v < -softMaxGainClamp {
			v = -softMaxGainClamp
		}
		dst[i] = int16(math.Round(float64(v) * 32767.0))
	}
}

func mixClipSource(s *softSource, mix []float32, frames int, step float64, gainL, gainR float32) {
	samples := s.clip.Samples
	totalFrames := len(samples) / s.channels
	if totalFrames == 0 {
		s.playing = false
		return
	}
	for f := 0; f < frames; f++ {
		idx := int(s.pos)
		if idx >= totalFrames {
			if !s.params.Loop {
				s.playing = false
				return
			}
			s.pos = math.Mod(s.pos, float64(totalFrames))
			idx = int(s.pos)
		}
		frac := float32(s.pos - float64(idx))
		next := idx + 1
		if next >= totalFrames {
			if s.params.Loop {
				next = 0
			} else {
				next = totalFrames - 1
			}
		}
		if s.channels == 1 {
			a := float32(samples[idx]) / 32768.0
			b := float32(samples[next]) / 32768.0
			v := a + (b-a)*frac
			mix[f*2] += v * gainL
			mix[f*2+1] += v * gainR
		} else {
			al := float32(samples[idx*2]) / 32768.0
			ar := float32(samples[idx*2+1]) / 32768.0
			bl := float32(samples[next*2]) / 32768.0
			br := float32(samples[next*2+1]) / 32768.0
			mix[f*2] += (al + (bl-al)*frac) * gainL
			mix[f*2+1] += (ar + (br-ar)*frac) * gainR
		}
		s.pos += step
		if s.pos >= float64(totalFrames) {
			if s.params.Loop {
				s.pos = math.Mod(s.pos, float64(totalFrames))
			} else {
				s.playing = false
				return
			}
		}
	}
}

func mixStreamSource(s *softSource, mix []float32, frames int, step float64, gainL, gainR float32) {
	for f := 0; f < frames; f++ {
		for len(s.chunks) > 0 {
			chunkFrames := len(s.chunks[0]) / s.channels
			if chunkFrames == 0 || int(s.pos) >= chunkFrames {
				s.pos -= float64(chunkFrames)
				if s.pos < 0 {
					s.pos = 0
				}
				s.chunks = s.chunks[1:]
				continue
			}
			break
		}
		if len(s.chunks) == 0 {
			s.pos = 0
			s.playing = false
			return
		}
		cur := s.chunks[0]
		curFrames := len(cur) / s.channels
		idx := int(s.pos)
		frac := float32(s.pos - float64(idx))

		// Sample at idx and idx+1 (bridging into the next queued chunk when available).
		var l0, r0, l1, r1 float32
		if s.channels == 1 {
			l0 = float32(cur[idx]) / 32768.0
			if idx+1 < curFrames {
				l1 = float32(cur[idx+1]) / 32768.0
			} else if len(s.chunks) > 1 && len(s.chunks[1]) > 0 {
				l1 = float32(s.chunks[1][0]) / 32768.0
			} else {
				l1 = l0
			}
			v := l0 + (l1-l0)*frac
			mix[f*2] += v * gainL
			mix[f*2+1] += v * gainR
		} else {
			l0 = float32(cur[idx*2]) / 32768.0
			r0 = float32(cur[idx*2+1]) / 32768.0
			if idx+1 < curFrames {
				l1 = float32(cur[(idx+1)*2]) / 32768.0
				r1 = float32(cur[(idx+1)*2+1]) / 32768.0
			} else if len(s.chunks) > 1 && len(s.chunks[1]) >= 2 {
				l1 = float32(s.chunks[1][0]) / 32768.0
				r1 = float32(s.chunks[1][1]) / 32768.0
			} else {
				l1, r1 = l0, r0
			}
			mix[f*2] += (l0 + (l1-l0)*frac) * gainL
			mix[f*2+1] += (r0 + (r1-r0)*frac) * gainR
		}
		s.pos += step
		if int(s.pos) >= curFrames {
			s.pos -= float64(curFrames)
			s.chunks = s.chunks[1:]
			if len(s.chunks) == 0 {
				s.pos = 0
				s.playing = false
				return
			}
		}
	}
}

func listenerRight(at, up [3]float32) [3]float32 {
	// OpenAL right = normalize(at x up).
	rx := float64(at[1])*float64(up[2]) - float64(at[2])*float64(up[1])
	ry := float64(at[2])*float64(up[0]) - float64(at[0])*float64(up[2])
	rz := float64(at[0])*float64(up[1]) - float64(at[1])*float64(up[0])
	length := math.Sqrt(rx*rx + ry*ry + rz*rz)
	if length < 1e-6 {
		return [3]float32{1, 0, 0}
	}
	return [3]float32{float32(rx / length), float32(ry / length), float32(rz / length)}
}

func sourceGains(p SourceParams, channels int, lPos, lRight [3]float32, linearClamped bool) (float32, float32) {
	gain := p.Gain
	if gain <= 0 {
		return 0, 0
	}
	// Stereo clips and source-relative sources are 2D (no 3D attenuation or panning, S10 §3.1).
	if channels == 2 || p.Relative {
		return gain, gain
	}

	dx := float64(p.Pos[0] - lPos[0])
	dy := float64(p.Pos[1] - lPos[1])
	dz := float64(p.Pos[2] - lPos[2])
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)

	att := 1.0
	if linearClamped && p.MaxDist > p.RefDist {
		d := dist
		if d < float64(p.RefDist) {
			d = float64(p.RefDist)
		}
		if d > float64(p.MaxDist) {
			d = float64(p.MaxDist)
		}
		att = 1.0 - float64(p.Rolloff)*(d-float64(p.RefDist))/float64(p.MaxDist-p.RefDist)
		if att < 0 {
			att = 0
		} else if att > 1 {
			att = 1
		}
	}

	pan := 0.0
	if dist > 1e-6 {
		pan = (dx*float64(lRight[0]) + dy*float64(lRight[1]) + dz*float64(lRight[2])) / dist
		if pan < -1 {
			pan = -1
		} else if pan > 1 {
			pan = 1
		}
	}
	// Equal-power stereo pan: at pan=0 both channels receive sqrt(2)/2 (~-3 dB).
	angle := (pan + 1.0) * math.Pi * 0.25
	g := float64(gain) * att
	return float32(g * math.Cos(angle)), float32(g * math.Sin(angle))
}

// playPCMViaSink resamples and streams a single clip to sink until finished or
// ctx is canceled.
func playPCMViaSink(ctx context.Context, sink pcmSink, samples []int16, channels int, rate uint32) error {
	defer sink.Close()

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = sink.Close()
		case <-done:
		}
	}()

	dev := newSoftDevice(nil)
	dev.outRate = sink.SampleRate()
	if dev.outRate == 0 {
		dev.outRate = softOutputRate
	}
	id, err := dev.Upload(PCMClip{Samples: samples, Channels: channels, Rate: rate})
	if err != nil {
		return err
	}
	dev.Start(0, id, SourceParams{Gain: 1, Relative: true})

	buf := make([]int16, softChunkFrames*2)
	for dev.Busy(0) {
		if err := ctx.Err(); err != nil {
			return err
		}
		dev.Render(buf)
		if err := sink.Write(buf); err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if drainer, ok := sink.(interface{ Drain(context.Context) }); ok {
		drainer.Drain(ctx)
	}
	return ctx.Err()
}
