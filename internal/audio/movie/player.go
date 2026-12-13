// Package movie plays the ADR-002 converted intro movies: an MPEG-1 video +
// MP2 audio program stream (the `.mpg` that joa-import writes to the media
// cache for each MOVIE\*.WMV) decoded in pure Go by github.com/gen2brain/mpeg.
// A Player is clock-driven: the engine calls Update with the game-clock delta
// (the original passes elapsed ms to its decoder, 0x685A80) and reads back the
// newest RGBA frame and the audio decoded since the last call.
//
// It lives under internal/audio so the import-rules table (docs/07 section 3)
// needs no new layer: it only depends on internal/resources.
package movie

import (
	"errors"
	"fmt"
	"image"
	"io"
	"time"

	"github.com/gen2brain/mpeg"

	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

// audioLead is how far ahead of the video clock audio is decoded so the
// output queue does not run dry between frames [PORT].
const audioLead = 100 * time.Millisecond

// ErrNotFound reports that the converted movie is not in any VFS layer: the
// caller falls through exactly like the original's missing-file test.
var ErrNotFound = errors.New("movie: converted file not found")

// CachePath maps an original movie path ("MOVIE\\ENLIGHT.WMV") to its ADR-002
// converted VFS path ("MOVIE/ENLIGHT.mpg").
func CachePath(original string) (string, bool) {
	rel, kind, ok := resources.ConvertedRelPath(original)
	return rel, ok && kind == "video"
}

// Locate resolves the converted movie for an original path through the VFS
// (override > media cache > install).
func Locate(fsys *vfs.FS, original string) (vfs.Entry, bool) {
	if fsys == nil {
		return vfs.Entry{}, false
	}
	rel, ok := CachePath(original)
	if !ok {
		return vfs.Entry{}, false
	}
	return fsys.Resolve(rel)
}

// Player decodes one movie.
type Player struct {
	dec    *mpeg.MPEG
	closer io.Closer

	w, h     int
	rate     int
	channels int

	last    *mpeg.Frame // newest frame delivered by the current Update
	frame   *image.RGBA
	frames  uint64
	audio   []int16
	elapsed time.Duration
	closed  bool
}

// Open starts a movie from r (the Player closes r if it is an io.Closer).
func Open(r io.Reader) (*Player, error) {
	dec, err := mpeg.New(r)
	if err != nil {
		if c, ok := r.(io.Closer); ok {
			c.Close()
		}
		return nil, fmt.Errorf("movie: %w", err)
	}
	p := &Player{dec: dec}
	if c, ok := r.(io.Closer); ok {
		p.closer = c
	}
	p.w, p.h = dec.Width(), dec.Height()
	if p.w <= 0 || p.h <= 0 {
		p.Close()
		return nil, fmt.Errorf("movie: invalid dimensions %dx%d", p.w, p.h)
	}
	if dec.NumAudioStreams() > 0 || dec.Audio() != nil {
		p.rate, p.channels = dec.Samplerate(), dec.Channels()
	}
	dec.SetVideoCallback(func(_ *mpeg.MPEG, f *mpeg.Frame) { p.last = f })
	if p.rate > 0 && p.channels > 0 {
		dec.SetAudioFormat(mpeg.AudioS16)
		dec.SetAudioLeadTime(audioLead)
		dec.SetAudioCallback(func(_ *mpeg.MPEG, s *mpeg.Samples) { p.audio = append(p.audio, s.S16...) })
	} else {
		dec.SetAudioEnabled(false)
	}
	return p, nil
}

// OpenOriginal resolves the converted movie of an original path (for example
// "MOVIE\\ENLIGHT.WMV") through the VFS and opens it. A movie that is not
// there yields an error wrapping ErrNotFound.
func OpenOriginal(fsys *vfs.FS, original string) (*Player, error) {
	e, ok := Locate(fsys, original)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, original)
	}
	f, err := fsys.OpenFile(e.RelPath)
	if err != nil {
		return nil, fmt.Errorf("movie: %w", err)
	}
	return Open(f)
}

// Size is the frame size in pixels.
func (p *Player) Size() (w, h int) { return p.w, p.h }

// HasAudio reports whether the stream carries decodable audio.
func (p *Player) HasAudio() bool { return p.rate > 0 && p.channels > 0 }

// AudioFormat is the sample rate and channel count of TakeAudio's samples.
func (p *Player) AudioFormat() (rate, channels int) { return p.rate, p.channels }

// Framerate is the stream's nominal frame rate.
func (p *Player) Framerate() float64 { return p.dec.Framerate() }

// Duration is the stream duration, 0 when unknown.
func (p *Player) Duration() time.Duration { return p.dec.Duration() }

// Elapsed is the total time fed to Update.
func (p *Player) Elapsed() time.Duration { return p.elapsed }

// Update advances playback by dtMS (game-clock milliseconds) and decodes the
// video and audio due up to that time. It reports whether a new video frame
// arrived. After Done is true further calls are no-ops.
func (p *Player) Update(dtMS int64) bool {
	if p.closed || p.dec.HasEnded() || dtMS < 0 {
		return false
	}
	d := time.Duration(dtMS) * time.Millisecond
	p.elapsed += d
	p.last = nil
	p.dec.Decode(d)
	if p.last == nil {
		return false
	}
	// The decoder reuses one frame object: convert the newest one now.
	p.frame = p.last.RGBA()
	p.last = nil
	p.frames++
	return true
}

// Frame is the newest decoded frame as RGBA (alpha 255), nil before the first
// frame. The image is reused: it is valid until the next Update.
func (p *Player) Frame() *image.RGBA { return p.frame }

// Frames counts the video frames delivered so far.
func (p *Player) Frames() uint64 { return p.frames }

// TakeAudio returns the interleaved signed 16-bit samples decoded since the
// previous call and forgets them.
func (p *Player) TakeAudio() []int16 {
	a := p.audio
	p.audio = nil
	return a
}

// Done reports end of stream (the original's status 3 or 4, 0x685A80).
func (p *Player) Done() bool { return p.closed || p.dec.HasEnded() }

// Close releases the file. Safe to call twice.
func (p *Player) Close() {
	if p == nil || p.closed {
		return
	}
	p.closed = true
	if p.closer != nil {
		p.closer.Close()
		p.closer = nil
	}
}
