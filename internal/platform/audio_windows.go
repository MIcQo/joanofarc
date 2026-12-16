//go:build windows

package platform

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

const (
	winmmWaveMapper    = ^uintptr(0)
	winmmWaveFormatPCM = 1
	winmmCallbackEvent = 0x00050000
	winmmWhdrDone      = 0x00000001
	winmmWhdrPrepared  = 0x00000002
	winmmWhdrInQueue   = 0x00000010
	winmmWaitObject0   = 0x00000000
	winmmBufferCount   = 4
)

var (
	modWinmm                = syscall.NewLazyDLL("winmm.dll")
	procWaveOutOpen         = modWinmm.NewProc("waveOutOpen")
	procWaveOutClose        = modWinmm.NewProc("waveOutClose")
	procWaveOutPrepareHdr   = modWinmm.NewProc("waveOutPrepareHeader")
	procWaveOutUnprepareHdr = modWinmm.NewProc("waveOutUnprepareHeader")
	procWaveOutWrite        = modWinmm.NewProc("waveOutWrite")
	procWaveOutReset        = modWinmm.NewProc("waveOutReset")

	modKernel32                = syscall.NewLazyDLL("kernel32.dll")
	procCreateEventW           = modKernel32.NewProc("CreateEventW")
	procSetEvent               = modKernel32.NewProc("SetEvent")
	procWaitForMultipleObjects = modKernel32.NewProc("WaitForMultipleObjects")
	errAudioSinkClosed         = errors.New("audio: output sink closed")
)

type waveFormatEx struct {
	FormatTag      uint16
	Channels       uint16
	SamplesPerSec  uint32
	AvgBytesPerSec uint32
	BlockAlign     uint16
	BitsPerSample  uint16
	Size           uint16
}

type waveHdr struct {
	Data          uintptr
	BufferLength  uint32
	BytesRecorded uint32
	User          uintptr
	Flags         uint32
	Loops         uint32
	Next          uintptr
	Reserved      uintptr
}

type winmmSlot struct {
	hdr waveHdr
	buf []byte
}

type winmmSink struct {
	mu         sync.Mutex
	closed     atomic.Bool
	rate       uint32
	handle     uintptr
	waveEvent  syscall.Handle
	closeEvent syscall.Handle
	slots      []*winmmSlot
}

func openWinMMSink(rate uint32) (*winmmSink, error) {
	if rate == 0 {
		rate = softOutputRate
	}
	// Auto-reset event signaled by WinMM whenever a buffer completes.
	we, _, err := procCreateEventW.Call(0, 0, 0, 0)
	if we == 0 {
		return nil, fmt.Errorf("audio: CreateEventW (wave) failed: %w", err)
	}
	// Manual-reset event signaled by Close to wake any blocked Write/Drain.
	ce, _, err := procCreateEventW.Call(0, 1, 0, 0)
	if ce == 0 {
		_ = syscall.CloseHandle(syscall.Handle(we))
		return nil, fmt.Errorf("audio: CreateEventW (close) failed: %w", err)
	}

	const channels = 2
	const bitsPerSample = 16
	blockAlign := uint16(channels * (bitsPerSample / 8))
	wf := waveFormatEx{
		FormatTag:      winmmWaveFormatPCM,
		Channels:       channels,
		SamplesPerSec:  rate,
		AvgBytesPerSec: rate * uint32(blockAlign),
		BlockAlign:     blockAlign,
		BitsPerSample:  bitsPerSample,
		Size:           0,
	}

	var handle uintptr
	r, _, _ := procWaveOutOpen.Call(
		uintptr(unsafe.Pointer(&handle)),
		winmmWaveMapper,
		uintptr(unsafe.Pointer(&wf)),
		we,
		0,
		winmmCallbackEvent,
	)
	if r != 0 {
		_ = syscall.CloseHandle(syscall.Handle(we))
		_ = syscall.CloseHandle(syscall.Handle(ce))
		return nil, fmt.Errorf("audio: waveOutOpen failed (mmresult=%d)", r)
	}

	bufBytes := softChunkFrames * int(blockAlign)
	s := &winmmSink{
		rate:       rate,
		handle:     handle,
		waveEvent:  syscall.Handle(we),
		closeEvent: syscall.Handle(ce),
		slots:      make([]*winmmSlot, winmmBufferCount),
	}
	for i := range s.slots {
		sl := &winmmSlot{buf: make([]byte, bufBytes)}
		sl.hdr.Data = uintptr(unsafe.Pointer(&sl.buf[0]))
		sl.hdr.BufferLength = uint32(len(sl.buf))
		r, _, _ := procWaveOutPrepareHdr.Call(
			s.handle,
			uintptr(unsafe.Pointer(&sl.hdr)),
			unsafe.Sizeof(sl.hdr),
		)
		if r != 0 {
			s.slots = s.slots[:i]
			_ = s.Close()
			return nil, fmt.Errorf("audio: waveOutPrepareHeader failed (mmresult=%d)", r)
		}
		// Mark initially available for Write.
		sl.hdr.Flags |= winmmWhdrDone
		s.slots[i] = sl
	}
	return s, nil
}

func (s *winmmSink) SampleRate() uint32 { return s.rate }

func (s *winmmSink) findFreeSlot() *winmmSlot {
	for _, sl := range s.slots {
		flags := atomic.LoadUint32(&sl.hdr.Flags)
		if (flags&winmmWhdrInQueue) == 0 && (flags&winmmWhdrDone) != 0 {
			return sl
		}
	}
	return nil
}

func (s *winmmSink) waitEvent() bool {
	handles := [2]syscall.Handle{s.closeEvent, s.waveEvent}
	r, _, _ := procWaitForMultipleObjects.Call(
		2,
		uintptr(unsafe.Pointer(&handles[0])),
		0,
		50, // 50 ms bounded wait so shutdown is always prompt
	)
	runtime.KeepAlive(&handles)
	return r != winmmWaitObject0
}

func (s *winmmSink) Write(samples []int16) error {
	if len(samples) == 0 {
		return nil
	}
	totalBytes := len(samples) * 2
	offset := 0
	for offset < totalBytes {
		if s.closed.Load() {
			return errAudioSinkClosed
		}
		var sl *winmmSlot
		for {
			if s.closed.Load() {
				return errAudioSinkClosed
			}
			sl = s.findFreeSlot()
			if sl != nil {
				break
			}
			if !s.waitEvent() {
				return errAudioSinkClosed
			}
		}

		n := totalBytes - offset
		if n > len(sl.buf) {
			n = len(sl.buf)
		}
		sampleStart := offset / 2
		sampleCount := n / 2
		for i := 0; i < sampleCount; i++ {
			binary.LittleEndian.PutUint16(sl.buf[i*2:], uint16(samples[sampleStart+i]))
		}

		s.mu.Lock()
		if s.closed.Load() || s.handle == 0 {
			s.mu.Unlock()
			return errAudioSinkClosed
		}
		sl.hdr.BufferLength = uint32(n)
		sl.hdr.Flags &^= winmmWhdrDone
		r, _, _ := procWaveOutWrite.Call(
			s.handle,
			uintptr(unsafe.Pointer(&sl.hdr)),
			unsafe.Sizeof(sl.hdr),
		)
		s.mu.Unlock()
		runtime.KeepAlive(sl)
		if r != 0 {
			return fmt.Errorf("audio: waveOutWrite failed (mmresult=%d)", r)
		}
		offset += n
	}
	return nil
}

func (s *winmmSink) Drain(ctx context.Context) {
	for {
		if s.closed.Load() || ctx.Err() != nil {
			return
		}
		busy := false
		for _, sl := range s.slots {
			flags := atomic.LoadUint32(&sl.hdr.Flags)
			if (flags&winmmWhdrInQueue) != 0 || (flags&winmmWhdrDone) == 0 {
				busy = true
				break
			}
		}
		if !busy {
			return
		}
		if !s.waitEvent() {
			return
		}
	}
}

func (s *winmmSink) Close() error {
	if !s.closed.CompareAndSwap(false, true) {
		return nil
	}
	if s.closeEvent != 0 {
		_, _, _ = procSetEvent.Call(uintptr(s.closeEvent))
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.handle != 0 {
		_, _, _ = procWaveOutReset.Call(s.handle)
		for _, sl := range s.slots {
			if sl != nil && (sl.hdr.Flags&winmmWhdrPrepared) != 0 {
				_, _, _ = procWaveOutUnprepareHdr.Call(
					s.handle,
					uintptr(unsafe.Pointer(&sl.hdr)),
					unsafe.Sizeof(sl.hdr),
				)
			}
		}
		_, _, _ = procWaveOutClose.Call(s.handle)
		s.handle = 0
	}
	if s.waveEvent != 0 {
		_ = syscall.CloseHandle(s.waveEvent)
		s.waveEvent = 0
	}
	if s.closeEvent != 0 {
		_ = syscall.CloseHandle(s.closeEvent)
		s.closeEvent = 0
	}
	return nil
}

// OpenOpenALDevice opens the direct Windows WinMM audio output device backed
// by the cross-platform 2D/3D software mixer.
func OpenOpenALDevice() (Device, error) {
	sink, err := openWinMMSink(softOutputRate)
	if err != nil {
		return nil, err
	}
	return newSoftDevice(sink), nil
}

func playPCM(ctx context.Context, samples []int16, channels int, rate uint32) error {
	sink, err := openWinMMSink(softOutputRate)
	if err != nil {
		return err
	}
	return playPCMViaSink(ctx, sink, samples, channels, rate)
}
