//go:build darwin && cgo

package platform

/*
#cgo CFLAGS: -Wno-deprecated-declarations
#cgo LDFLAGS: -framework OpenAL
#include <OpenAL/al.h>
#include <OpenAL/alc.h>
*/
import "C"

import (
	"context"
	"fmt"
	"runtime"
	"time"
	"unsafe"
)

// A single OpenAL context is current at a time for the process.
var playbackSlot = make(chan struct{}, 1)

func playPCM(ctx context.Context, samples []int16, channels int, rate uint32) error {
	select {
	case playbackSlot <- struct{}{}:
		defer func() { <-playbackSlot }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	device := C.alcOpenDevice(nil)
	if device == nil {
		return fmt.Errorf("audio: OpenAL could not open the default output device")
	}
	defer C.alcCloseDevice(device)
	alContext := C.alcCreateContext(device, nil)
	if alContext == nil {
		return fmt.Errorf("audio: OpenAL could not create a context (0x%x)", int(C.alcGetError(device)))
	}
	defer C.alcDestroyContext(alContext)
	previous := C.alcGetCurrentContext()
	if C.alcMakeContextCurrent(alContext) == C.ALC_FALSE {
		return fmt.Errorf("audio: OpenAL could not activate the context (0x%x)", int(C.alcGetError(device)))
	}
	defer C.alcMakeContextCurrent(previous)

	var buffer C.ALuint
	C.alGenBuffers(1, &buffer)
	if err := openALError("allocate buffer"); err != nil {
		return err
	}
	defer C.alDeleteBuffers(1, &buffer)
	format := C.ALenum(C.AL_FORMAT_MONO16)
	if channels == 2 {
		format = C.AL_FORMAT_STEREO16
	}
	C.alBufferData(buffer, format, unsafe.Pointer(&samples[0]), C.ALsizei(len(samples)*2), C.ALsizei(rate))
	if err := openALError("upload samples"); err != nil {
		return err
	}

	var source C.ALuint
	C.alGenSources(1, &source)
	if err := openALError("allocate source"); err != nil {
		return err
	}
	defer C.alDeleteSources(1, &source)
	C.alSourcei(source, C.AL_BUFFER, C.ALint(buffer))
	C.alSourcePlay(source)
	if err := openALError("start playback"); err != nil {
		return err
	}

	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		var state C.ALint
		C.alGetSourcei(source, C.AL_SOURCE_STATE, &state)
		if err := openALError("query playback"); err != nil {
			return err
		}
		if state == C.AL_STOPPED {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func openALError(action string) error {
	if code := C.alGetError(); code != C.AL_NO_ERROR {
		return fmt.Errorf("audio: OpenAL could not %s (0x%x)", action, int(code))
	}
	return nil
}
