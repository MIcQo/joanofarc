//go:build linux && cgo

package platform

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdint.h>
#include <stddef.h>
#include <stdlib.h>

// PulseAudio Simple API (loaded dynamically from libpulse-simple.so.0).
#define JOA_PA_STREAM_PLAYBACK 1
#define JOA_PA_SAMPLE_S16LE    3

typedef struct {
	int      format;
	uint32_t rate;
	uint8_t  channels;
} joa_pa_sample_spec;

typedef struct {
	uint32_t maxlength;
	uint32_t tlength;
	uint32_t prebuf;
	uint32_t minreq;
	uint32_t fragsize;
} joa_pa_buffer_attr;

typedef void* (*joa_pa_simple_new_fn)(const char*, const char*, int, const char*, const char*, const joa_pa_sample_spec*, const void*, const joa_pa_buffer_attr*, int*);
typedef int   (*joa_pa_simple_write_fn)(void*, const void*, size_t, int*);
typedef int   (*joa_pa_simple_drain_fn)(void*, int*);
typedef void  (*joa_pa_simple_free_fn)(void*);

// ALSA PCM API (loaded dynamically from libasound.so.2).
#define JOA_SND_PCM_STREAM_PLAYBACK       0
#define JOA_SND_PCM_FORMAT_S16_LE         2
#define JOA_SND_PCM_ACCESS_RW_INTERLEAVED 3

typedef int  (*joa_snd_pcm_open_fn)(void**, const char*, int, int);
typedef int  (*joa_snd_pcm_set_params_fn)(void*, int, int, unsigned int, unsigned int, int, unsigned int);
typedef long (*joa_snd_pcm_writei_fn)(void*, const void*, unsigned long);
typedef int  (*joa_snd_pcm_recover_fn)(void*, int, int);
typedef int  (*joa_snd_pcm_drain_fn)(void*);
typedef int  (*joa_snd_pcm_drop_fn)(void*);
typedef int  (*joa_snd_pcm_close_fn)(void*);

typedef struct {
	int   kind; // 1 = pulse, 2 = alsa
	void *lib;
	void *handle;

	// PulseAudio function pointers
	joa_pa_simple_write_fn pa_write;
	joa_pa_simple_drain_fn pa_drain;
	joa_pa_simple_free_fn  pa_free;

	// ALSA function pointers
	joa_snd_pcm_writei_fn  alsa_writei;
	joa_snd_pcm_recover_fn alsa_recover;
	joa_snd_pcm_drain_fn   alsa_drain;
	joa_snd_pcm_drop_fn    alsa_drop;
	joa_snd_pcm_close_fn   alsa_close;
} joa_linux_audio;

static int joa_linux_open_pulse(joa_linux_audio *a, uint32_t rate) {
	void *lib = dlopen("libpulse-simple.so.0", RTLD_LAZY | RTLD_LOCAL);
	if (!lib) {
		lib = dlopen("libpulse-simple.so", RTLD_LAZY | RTLD_LOCAL);
	}
	if (!lib) {
		return -1;
	}
	joa_pa_simple_new_fn   fn_new   = (joa_pa_simple_new_fn)dlsym(lib, "pa_simple_new");
	joa_pa_simple_write_fn fn_write = (joa_pa_simple_write_fn)dlsym(lib, "pa_simple_write");
	joa_pa_simple_drain_fn fn_drain = (joa_pa_simple_drain_fn)dlsym(lib, "pa_simple_drain");
	joa_pa_simple_free_fn  fn_free  = (joa_pa_simple_free_fn)dlsym(lib, "pa_simple_free");
	if (!fn_new || !fn_write || !fn_drain || !fn_free) {
		dlclose(lib);
		return -2;
	}
	joa_pa_sample_spec ss;
	ss.format = JOA_PA_SAMPLE_S16LE;
	ss.rate = rate;
	ss.channels = 2;

	joa_pa_buffer_attr attr;
	attr.maxlength = (uint32_t)-1;
	attr.tlength   = (rate * 4) / 20; // ~50 ms target buffer
	attr.prebuf    = (uint32_t)-1;
	attr.minreq    = (uint32_t)-1;
	attr.fragsize  = (uint32_t)-1;

	int pa_err = 0;
	void *h = fn_new(NULL, "Joan of Arc", JOA_PA_STREAM_PLAYBACK, NULL, "Game Audio", &ss, NULL, &attr, &pa_err);
	if (!h) {
		dlclose(lib);
		return pa_err ? pa_err : -3;
	}
	a->kind = 1;
	a->lib = lib;
	a->handle = h;
	a->pa_write = fn_write;
	a->pa_drain = fn_drain;
	a->pa_free = fn_free;
	return 0;
}

static int joa_linux_open_alsa(joa_linux_audio *a, uint32_t rate) {
	void *lib = dlopen("libasound.so.2", RTLD_LAZY | RTLD_LOCAL);
	if (!lib) {
		lib = dlopen("libasound.so", RTLD_LAZY | RTLD_LOCAL);
	}
	if (!lib) {
		return -1;
	}
	joa_snd_pcm_open_fn       fn_open    = (joa_snd_pcm_open_fn)dlsym(lib, "snd_pcm_open");
	joa_snd_pcm_set_params_fn fn_params  = (joa_snd_pcm_set_params_fn)dlsym(lib, "snd_pcm_set_params");
	joa_snd_pcm_writei_fn     fn_writei  = (joa_snd_pcm_writei_fn)dlsym(lib, "snd_pcm_writei");
	joa_snd_pcm_recover_fn    fn_recover = (joa_snd_pcm_recover_fn)dlsym(lib, "snd_pcm_recover");
	joa_snd_pcm_drain_fn      fn_drain   = (joa_snd_pcm_drain_fn)dlsym(lib, "snd_pcm_drain");
	joa_snd_pcm_drop_fn       fn_drop    = (joa_snd_pcm_drop_fn)dlsym(lib, "snd_pcm_drop");
	joa_snd_pcm_close_fn      fn_close   = (joa_snd_pcm_close_fn)dlsym(lib, "snd_pcm_close");
	if (!fn_open || !fn_params || !fn_writei || !fn_recover || !fn_drain || !fn_drop || !fn_close) {
		dlclose(lib);
		return -2;
	}
	void *h = NULL;
	int err = fn_open(&h, "default", JOA_SND_PCM_STREAM_PLAYBACK, 0);
	if (err < 0 || !h) {
		dlclose(lib);
		return err ? err : -3;
	}
	err = fn_params(h, JOA_SND_PCM_FORMAT_S16_LE, JOA_SND_PCM_ACCESS_RW_INTERLEAVED, 2, rate, 1, 50000);
	if (err < 0) {
		fn_close(h);
		dlclose(lib);
		return err;
	}
	a->kind = 2;
	a->lib = lib;
	a->handle = h;
	a->alsa_writei = fn_writei;
	a->alsa_recover = fn_recover;
	a->alsa_drain = fn_drain;
	a->alsa_drop = fn_drop;
	a->alsa_close = fn_close;
	return 0;
}

static joa_linux_audio* joa_linux_audio_open(uint32_t rate, int *pulse_err, int *alsa_err) {
	joa_linux_audio *a = (joa_linux_audio*)calloc(1, sizeof(joa_linux_audio));
	if (!a) {
		return NULL;
	}
	*pulse_err = joa_linux_open_pulse(a, rate);
	if (*pulse_err == 0) {
		return a;
	}
	*alsa_err = joa_linux_open_alsa(a, rate);
	if (*alsa_err == 0) {
		return a;
	}
	free(a);
	return NULL;
}

static int joa_linux_audio_write(joa_linux_audio *a, const int16_t *samples, size_t frames) {
	if (!a || !a->handle || frames == 0) {
		return 0;
	}
	if (a->kind == 1) {
		int err = 0;
		if (a->pa_write(a->handle, samples, frames * 4, &err) < 0) {
			return err ? err : -1;
		}
		return 0;
	}
	if (a->kind == 2) {
		const uint8_t *p = (const uint8_t*)samples;
		size_t rem = frames;
		while (rem > 0) {
			long n = a->alsa_writei(a->handle, p, (unsigned long)rem);
			if (n < 0) {
				int r = a->alsa_recover(a->handle, (int)n, 1);
				if (r < 0) {
					return r;
				}
				continue;
			}
			p += (size_t)n * 4;
			rem -= (size_t)n;
		}
		return 0;
	}
	return -1;
}

static void joa_linux_audio_drain(joa_linux_audio *a) {
	if (!a || !a->handle) {
		return;
	}
	if (a->kind == 1) {
		int err = 0;
		a->pa_drain(a->handle, &err);
	} else if (a->kind == 2) {
		a->alsa_drain(a->handle);
	}
}

static void joa_linux_audio_close(joa_linux_audio *a) {
	if (!a) {
		return;
	}
	if (a->handle) {
		if (a->kind == 1) {
			a->pa_free(a->handle);
		} else if (a->kind == 2) {
			a->alsa_drop(a->handle);
			a->alsa_close(a->handle);
		}
		a->handle = NULL;
	}
	if (a->lib) {
		dlclose(a->lib);
		a->lib = NULL;
	}
	free(a);
}
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"
)

var errLinuxSinkClosed = errors.New("audio: Linux output sink closed")

type linuxSink struct {
	mu     sync.Mutex
	closed atomic.Bool
	rate   uint32
	dev    *C.joa_linux_audio
}

func openLinuxSink(rate uint32) (*linuxSink, error) {
	if rate == 0 {
		rate = softOutputRate
	}
	var pulseErr, alsaErr C.int
	dev := C.joa_linux_audio_open(C.uint32_t(rate), &pulseErr, &alsaErr)
	if dev == nil {
		return nil, fmt.Errorf("audio: could not open Linux audio output (PulseAudio err=%d, ALSA err=%d)", int(pulseErr), int(alsaErr))
	}
	return &linuxSink{rate: rate, dev: dev}, nil
}

func (s *linuxSink) SampleRate() uint32 { return s.rate }

func (s *linuxSink) Write(samples []int16) error {
	if len(samples) < 2 {
		return nil
	}
	if s.closed.Load() {
		return errLinuxSinkClosed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed.Load() || s.dev == nil {
		return errLinuxSinkClosed
	}
	frames := C.size_t(len(samples) / 2)
	if rc := C.joa_linux_audio_write(s.dev, (*C.int16_t)(unsafe.Pointer(&samples[0])), frames); rc != 0 {
		return fmt.Errorf("audio: Linux audio write failed (%d)", int(rc))
	}
	return nil
}

func (s *linuxSink) Drain(ctx context.Context) {
	if s.closed.Load() || ctx.Err() != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed.Load() || s.dev == nil {
		return
	}
	C.joa_linux_audio_drain(s.dev)
}

func (s *linuxSink) Close() error {
	if !s.closed.CompareAndSwap(false, true) {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dev != nil {
		C.joa_linux_audio_close(s.dev)
		s.dev = nil
	}
	return nil
}

// OpenOpenALDevice opens the direct Linux audio output device (PulseAudio /
// PipeWire or ALSA via runtime dlopen) backed by the cross-platform 2D/3D
// software mixer.
func OpenOpenALDevice() (Device, error) {
	sink, err := openLinuxSink(softOutputRate)
	if err != nil {
		return nil, err
	}
	return newSoftDevice(sink), nil
}

func playPCM(ctx context.Context, samples []int16, channels int, rate uint32) error {
	sink, err := openLinuxSink(softOutputRate)
	if err != nil {
		return err
	}
	return playPCMViaSink(ctx, sink, samples, channels, rate)
}
