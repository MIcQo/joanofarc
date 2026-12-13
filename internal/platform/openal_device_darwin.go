//go:build darwin && cgo

package platform

/*
#cgo CFLAGS: -Wno-deprecated-declarations
#cgo LDFLAGS: -framework OpenAL
#include <stdlib.h>
#include <OpenAL/al.h>
#include <OpenAL/alc.h>
*/
import "C"

import (
	"fmt"
	"unsafe"
)

// openALDevice is the long-lived OpenAL context behind the Mixer (i7 section 1):
// one device, one context, NumSources sources, doppler off.
type openALDevice struct {
	dev     *C.ALCdevice
	ctx     *C.ALCcontext
	sources [NumSources]C.ALuint
	buffers []C.ALuint
	// stream holds the queued stream buffers per source (QueueStream),
	// released as they are processed and on Stop.
	stream    [NumSources][]C.ALuint
	streamFmt [NumSources]C.ALenum
	streamHz  [NumSources]C.ALsizei
}

// OpenOpenALDevice opens the original's device name "DirectSound3D"
// (alcOpenDevice at 0x7A9420) and falls back to the default output device
// when the implementation does not know that name (always the case outside
// Windows [PORT]), creates the context, disables doppler and allocates the
// sources.
func OpenOpenALDevice() (Device, error) {
	name := C.CString("DirectSound3D")
	dev := C.alcOpenDevice(name)
	C.free(unsafe.Pointer(name))
	if dev == nil {
		dev = C.alcOpenDevice(nil)
	}
	if dev == nil {
		return nil, fmt.Errorf("audio: OpenAL could not open an output device")
	}
	ctx := C.alcCreateContext(dev, nil)
	if ctx == nil {
		C.alcCloseDevice(dev)
		return nil, fmt.Errorf("audio: OpenAL could not create a context (0x%x)", int(C.alcGetError(dev)))
	}
	if C.alcMakeContextCurrent(ctx) == C.ALC_FALSE {
		C.alcDestroyContext(ctx)
		C.alcCloseDevice(dev)
		return nil, fmt.Errorf("audio: OpenAL could not activate the context")
	}
	d := &openALDevice{dev: dev, ctx: ctx}
	C.alGetError()
	C.alGenSources(C.ALsizei(NumSources), &d.sources[0])
	if err := openALError("allocate sources"); err != nil {
		d.Close()
		return nil, err
	}
	C.alDopplerFactor(0)
	C.alDopplerVelocity(343.0)
	C.alListenerf(C.AL_GAIN, 1)
	return d, nil
}

func (d *openALDevice) Close() error {
	for i := range d.sources {
		C.alSourceStop(d.sources[i])
		C.alSourcei(d.sources[i], C.AL_BUFFER, 0)
		d.freeStream(i)
	}
	C.alDeleteSources(C.ALsizei(NumSources), &d.sources[0])
	if len(d.buffers) > 0 {
		C.alDeleteBuffers(C.ALsizei(len(d.buffers)), &d.buffers[0])
	}
	C.alcMakeContextCurrent(nil)
	C.alcDestroyContext(d.ctx)
	C.alcCloseDevice(d.dev)
	return nil
}

func (d *openALDevice) SetDistanceModel(linearClamped bool) {
	if linearClamped {
		C.alDistanceModel(C.AL_LINEAR_DISTANCE_CLAMPED)
	} else {
		C.alDistanceModel(C.AL_NONE)
	}
}

func (d *openALDevice) SetListener(pos, at, up [3]float32) {
	C.alListener3f(C.AL_POSITION, C.ALfloat(pos[0]), C.ALfloat(pos[1]), C.ALfloat(pos[2]))
	o := [6]C.ALfloat{C.ALfloat(at[0]), C.ALfloat(at[1]), C.ALfloat(at[2]), C.ALfloat(up[0]), C.ALfloat(up[1]), C.ALfloat(up[2])}
	C.alListenerfv(C.AL_ORIENTATION, &o[0])
}

func (d *openALDevice) Upload(c PCMClip) (ClipID, error) {
	if (c.Channels != 1 && c.Channels != 2) || len(c.Samples) == 0 || len(c.Samples)%c.Channels != 0 {
		return 0, fmt.Errorf("audio: cannot upload %d samples in %d channels", len(c.Samples), c.Channels)
	}
	var buf C.ALuint
	C.alGenBuffers(1, &buf)
	if err := openALError("allocate buffer"); err != nil {
		return 0, err
	}
	format := C.ALenum(C.AL_FORMAT_MONO16)
	if c.Channels == 2 {
		format = C.AL_FORMAT_STEREO16
	}
	C.alBufferData(buf, format, unsafe.Pointer(&c.Samples[0]), C.ALsizei(len(c.Samples)*2), C.ALsizei(c.Rate))
	if err := openALError("upload samples"); err != nil {
		C.alDeleteBuffers(1, &buf)
		return 0, err
	}
	d.buffers = append(d.buffers, buf)
	return ClipID(len(d.buffers)), nil // ids start at 1
}

func (d *openALDevice) Start(src int, clip ClipID, p SourceParams) {
	if clip < 1 || int(clip) > len(d.buffers) {
		return
	}
	s := d.sources[src]
	C.alSourceStop(s)
	C.alSourcei(s, C.AL_BUFFER, 0) // unqueue
	C.alSourcei(s, C.AL_BUFFER, C.ALint(d.buffers[clip-1]))
	C.alSourcef(s, C.AL_PITCH, 1) // no pitch calls after the defaults (i7 section 1)
	C.alSourcef(s, C.AL_GAIN, C.ALfloat(p.Gain))
	C.alSourcef(s, C.AL_REFERENCE_DISTANCE, C.ALfloat(p.RefDist))
	C.alSourcef(s, C.AL_MAX_DISTANCE, C.ALfloat(p.MaxDist))
	C.alSourcef(s, C.AL_ROLLOFF_FACTOR, C.ALfloat(p.Rolloff))
	loop, rel := C.ALint(C.AL_FALSE), C.ALint(C.AL_FALSE)
	if p.Loop {
		loop = C.AL_TRUE
	}
	if p.Relative {
		rel = C.AL_TRUE
	}
	C.alSourcei(s, C.AL_LOOPING, loop)
	C.alSourcei(s, C.AL_SOURCE_RELATIVE, rel)
	C.alSource3f(s, C.AL_POSITION, C.ALfloat(p.Pos[0]), C.ALfloat(p.Pos[1]), C.ALfloat(p.Pos[2]))
	C.alSourcePlay(s)
}

func (d *openALDevice) Stop(src int) {
	s := d.sources[src]
	C.alSourceStop(s)
	C.alSourcei(s, C.AL_BUFFER, 0)
	d.freeStream(src)
}

func (d *openALDevice) freeStream(src int) {
	if n := len(d.stream[src]); n > 0 {
		C.alDeleteBuffers(C.ALsizei(n), &d.stream[src][0])
		d.stream[src] = d.stream[src][:0]
	}
}

func (d *openALDevice) StartStream(src int, channels int, rate uint32, p SourceParams) {
	d.Stop(src)
	s := d.sources[src]
	d.streamFmt[src] = C.ALenum(C.AL_FORMAT_MONO16)
	if channels == 2 {
		d.streamFmt[src] = C.AL_FORMAT_STEREO16
	}
	d.streamHz[src] = C.ALsizei(rate)
	rel := C.ALint(C.AL_FALSE)
	if p.Relative {
		rel = C.AL_TRUE
	}
	C.alSourcef(s, C.AL_PITCH, 1)
	C.alSourcef(s, C.AL_GAIN, C.ALfloat(p.Gain))
	C.alSourcef(s, C.AL_REFERENCE_DISTANCE, C.ALfloat(p.RefDist))
	C.alSourcef(s, C.AL_MAX_DISTANCE, C.ALfloat(p.MaxDist))
	C.alSourcef(s, C.AL_ROLLOFF_FACTOR, C.ALfloat(p.Rolloff))
	C.alSourcei(s, C.AL_LOOPING, C.AL_FALSE)
	C.alSourcei(s, C.AL_SOURCE_RELATIVE, rel)
	C.alSource3f(s, C.AL_POSITION, C.ALfloat(p.Pos[0]), C.ALfloat(p.Pos[1]), C.ALfloat(p.Pos[2]))
}

// reapStream unqueues and deletes the buffers the source finished playing.
func (d *openALDevice) reapStream(src int) {
	s := d.sources[src]
	var n C.ALint
	C.alGetSourcei(s, C.AL_BUFFERS_PROCESSED, &n)
	for ; n > 0 && len(d.stream[src]) > 0; n-- {
		var b C.ALuint
		C.alSourceUnqueueBuffers(s, 1, &b)
		C.alDeleteBuffers(1, &b)
		d.stream[src] = d.stream[src][1:]
	}
}

func (d *openALDevice) QueueStream(src int, samples []int16) error {
	if len(samples) == 0 || d.streamHz[src] == 0 {
		return nil
	}
	d.reapStream(src)
	var buf C.ALuint
	C.alGenBuffers(1, &buf)
	if err := openALError("allocate stream buffer"); err != nil {
		return err
	}
	C.alBufferData(buf, d.streamFmt[src], unsafe.Pointer(&samples[0]), C.ALsizei(len(samples)*2), d.streamHz[src])
	s := d.sources[src]
	C.alSourceQueueBuffers(s, 1, &buf)
	if err := openALError("queue stream buffer"); err != nil {
		C.alDeleteBuffers(1, &buf)
		return err
	}
	d.stream[src] = append(d.stream[src], buf)
	var st C.ALint
	C.alGetSourcei(s, C.AL_SOURCE_STATE, &st)
	if st != C.AL_PLAYING {
		C.alSourcePlay(s) // first chunk, or restart after an underrun
	}
	return nil
}

func (d *openALDevice) StreamQueued(src int) int {
	d.reapStream(src)
	return len(d.stream[src])
}

func (d *openALDevice) Busy(src int) bool {
	var st C.ALint
	C.alGetSourcei(d.sources[src], C.AL_SOURCE_STATE, &st)
	return st == C.AL_PLAYING || st == C.AL_PAUSED
}

func (d *openALDevice) SetPosition(src int, pos [3]float32) {
	C.alSource3f(d.sources[src], C.AL_POSITION, C.ALfloat(pos[0]), C.ALfloat(pos[1]), C.ALfloat(pos[2]))
}

func (d *openALDevice) SetGain(src int, g float32) {
	C.alSourcef(d.sources[src], C.AL_GAIN, C.ALfloat(g))
}
