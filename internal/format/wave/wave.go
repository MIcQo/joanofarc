// Package wave decodes little-endian RIFF/WAVE PCM clips.
package wave

import (
	"encoding/binary"
	"fmt"
)

// PCM stores interleaved signed 16-bit samples. BitsPerSample is the precision
// of the source file before conversion.
type PCM struct {
	SampleRate    uint32
	Channels      int
	BitsPerSample int
	Samples       []int16
}

// Frames is the number of samples per channel.
func (p PCM) Frames() int {
	if p.Channels == 0 {
		return 0
	}
	return len(p.Samples) / p.Channels
}

// Parse decodes 8-bit unsigned and 16-bit signed mono or stereo PCM.
// Unknown chunks are skipped, including their RIFF alignment padding.
func Parse(b []byte) (PCM, error) {
	order := binary.LittleEndian
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return PCM{}, fmt.Errorf("wave: missing RIFF/WAVE header")
	}
	end := uint64(order.Uint32(b[4:8])) + 8
	if end < 12 || end > uint64(len(b)) {
		return PCM{}, fmt.Errorf("wave: invalid RIFF size")
	}

	var format, data []byte
	for chunks := b[12:end]; len(chunks) > 0; {
		if len(chunks) < 8 {
			return PCM{}, fmt.Errorf("wave: truncated chunk header")
		}
		id := string(chunks[:4])
		size := uint64(order.Uint32(chunks[4:8]))
		next := 8 + size + size%2
		if next > uint64(len(chunks)) {
			return PCM{}, fmt.Errorf("wave: truncated %q chunk", id)
		}
		chunk := chunks[8 : 8+size]
		switch id {
		case "fmt ":
			if format != nil {
				return PCM{}, fmt.Errorf("wave: duplicate format chunk")
			}
			format = chunk
		case "data":
			if data != nil {
				return PCM{}, fmt.Errorf("wave: duplicate data chunk")
			}
			data = chunk
		}
		chunks = chunks[next:]
	}
	if len(format) < 16 || data == nil {
		return PCM{}, fmt.Errorf("wave: missing or incomplete format or data chunk")
	}
	if tag := order.Uint16(format[:2]); tag != 1 {
		return PCM{}, fmt.Errorf("wave: unsupported format tag %d", tag)
	}

	channels := int(order.Uint16(format[2:4]))
	rate := order.Uint32(format[4:8])
	bits := int(order.Uint16(format[14:16]))
	if (channels != 1 && channels != 2) || rate == 0 || (bits != 8 && bits != 16) {
		return PCM{}, fmt.Errorf("wave: unsupported PCM with %d channels, %d Hz and %d bits", channels, rate, bits)
	}

	bytesPerSample := bits / 8
	frameSize := channels * bytesPerSample
	if len(data)%frameSize != 0 || int(order.Uint16(format[12:14])) != frameSize ||
		uint64(order.Uint32(format[8:12])) != uint64(rate)*uint64(frameSize) {
		return PCM{}, fmt.Errorf("wave: invalid PCM frame alignment or byte rate")
	}

	pcm := PCM{SampleRate: rate, Channels: channels, BitsPerSample: bits}
	pcm.Samples = make([]int16, len(data)/bytesPerSample)
	for i := range pcm.Samples {
		if bits == 8 {
			pcm.Samples[i] = (int16(data[i]) - 128) << 8
		} else {
			pcm.Samples[i] = int16(order.Uint16(data[i*2:]))
		}
	}
	return pcm, nil
}
