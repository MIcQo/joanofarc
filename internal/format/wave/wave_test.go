package wave

import (
	"encoding/binary"
	"slices"
	"testing"
)

func TestParsePCM(t *testing.T) {
	tests := []struct {
		name        string
		channels    uint16
		bits        uint16
		data        []byte
		wantSamples []int16
		wantFrames  int
	}{
		{"unsigned mono", 1, 8, []byte{0, 128, 255}, []int16{-32768, 0, 32512}, 3},
		{"signed stereo", 2, 16, []byte{0, 128, 255, 127, 1, 0, 255, 255}, []int16{-32768, 32767, 1, -1}, 2},
		{"empty clip", 2, 16, nil, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Include an odd-sized unknown chunk to exercise RIFF padding.
			data := riff(chunk("JUNK", []byte{8}), chunk("fmt ", pcmFormat(tt.channels, tt.bits)), chunk("data", tt.data))
			pcm, err := Parse(data)
			if err != nil {
				t.Fatal(err)
			}
			if pcm.SampleRate != 8000 || pcm.Channels != int(tt.channels) || pcm.BitsPerSample != int(tt.bits) ||
				pcm.Frames() != tt.wantFrames || !slices.Equal(pcm.Samples, tt.wantSamples) {
				t.Fatalf("unexpected PCM: %+v", pcm)
			}
		})
	}
}

func TestParseInvalid(t *testing.T) {
	format := chunk("fmt ", pcmFormat(2, 16))
	data := chunk("data", []byte{0, 1, 2, 3})
	valid := riff(format, data)
	cases := map[string][]byte{
		"missing header":    []byte("WAVE"),
		"invalid RIFF size": valid[:len(valid)-1],
		"truncated header":  riff(format, data[:7]),
		"truncated chunk":   riff(format, data[:len(data)-1]),
		"missing pad":       riff(format, data, chunk("JUNK", []byte{0})[:9]),
		"missing fmt":       riff(data),
		"missing data":      riff(format),
		"partial frame":     riff(format, chunk("data", []byte{0, 1})),
		"duplicate data":    riff(format, chunk("data", nil), data),
	}
	for name, payload := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse(payload); err == nil {
				t.Fatal("invalid WAVE parsed successfully")
			}
		})
	}
}

func pcmFormat(channels, bits uint16) []byte {
	const rate = 8000
	blockAlign := channels * bits / 8
	fields := binary.LittleEndian.AppendUint16(nil, 1)
	fields = binary.LittleEndian.AppendUint16(fields, channels)
	fields = binary.LittleEndian.AppendUint32(fields, rate)
	fields = binary.LittleEndian.AppendUint32(fields, rate*uint32(blockAlign))
	fields = binary.LittleEndian.AppendUint16(fields, blockAlign)
	return binary.LittleEndian.AppendUint16(fields, bits)
}

func chunk(name string, payload []byte) []byte {
	out := binary.LittleEndian.AppendUint32([]byte(name), uint32(len(payload)))
	out = append(out, payload...)
	if len(payload)%2 != 0 {
		out = append(out, 0)
	}
	return out
}

func riff(chunks ...[]byte) []byte {
	payload := []byte("WAVE")
	for _, chunk := range chunks {
		payload = append(payload, chunk...)
	}
	return append(binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(payload))), payload...)
}
