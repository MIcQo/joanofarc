package resources

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"path"
	"strings"

	"github.com/jfreymuth/oggvorbis"

	"joanofarc/internal/resources/vfs"
)

// MusicSourcePath is the original path of a MUSIC row's FILENAME
// (0x59AE60: "MUSIC\\" + FILENAME).
func MusicSourcePath(r MusicRow) string { return "music/" + r.Filename }

// DecodeMusic decodes a MUSIC row from the ADR-002 conversion of the original
// .wma (music/<stem>.ogg, found through the VFS media-cache layer). The
// original streams WMA through queued AL buffers; this port decodes the whole
// track once (deviation, ADR-002). A missing conversion returns an error that
// wraps fs.ErrNotExist so callers can stay silent.
func DecodeMusic(fsys *vfs.FS, r MusicRow) (*PCM, error) {
	rel, _, ok := ConvertedRelPath(MusicSourcePath(r))
	if !ok {
		if strings.EqualFold(path.Ext(r.Filename), ".ogg") {
			rel = MusicSourcePath(r)
		} else {
			return nil, fmt.Errorf("resources: music %q has no known conversion", r.Filename)
		}
	}
	b, err := fsys.ReadFile(rel)
	if err != nil {
		return nil, err
	}
	return decodeOgg(bytes.NewReader(b))
}

func decodeOgg(in io.Reader) (*PCM, error) {
	rd, err := oggvorbis.NewReader(in)
	if err != nil {
		return nil, fmt.Errorf("resources: open ogg: %w", err)
	}
	ch := rd.Channels()
	if ch != 1 && ch != 2 {
		return nil, fmt.Errorf("resources: ogg has %d channels", ch)
	}
	pcm := &PCM{SampleRate: uint32(rd.SampleRate()), Channels: ch, BitsPerSample: 16}
	buf := make([]float32, 4096*ch)
	for {
		n, err := rd.Read(buf)
		for _, f := range buf[:n] {
			v := math.Round(float64(f) * 32767)
			pcm.Samples = append(pcm.Samples, int16(max(-32768, min(32767, v))))
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("resources: decode ogg: %w", err)
		}
	}
	return pcm, nil
}
