// Package res parses the two resource-index containers documented in
// src/docs/04-file-formats.md §2 (RES13 and RES38).
package res

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// Entry is one named payload inside a container.
type Entry struct {
	Name       string
	Start, End uint32 // payload byte range [Start, End)
}

// Kind identifies the container layout.
type Kind int

const (
	RES13 Kind = iota // u16 count; entries {char name[9]; u32 offset}
	RES38             // u32 count; entries {char name[34]; u32 offset}
)

func (k Kind) layout() (countSize, nameSize int) {
	if k == RES13 {
		return 2, 9
	}
	return 4, 34
}

// Parse reads the index. There are count+1 offsets; the last one is a
// sentinel equal to the file size. Offsets are non-decreasing and the first
// offset equals the end of the index.
func Parse(b []byte, k Kind) ([]Entry, error) {
	cs, ns := k.layout()
	stride := ns + 4
	if len(b) < cs {
		return nil, errors.New("short file")
	}
	var n int
	if cs == 2 {
		n = int(binary.LittleEndian.Uint16(b))
	} else {
		n = int(binary.LittleEndian.Uint32(b))
	}
	idxEnd := cs + stride*(n+1)
	if n <= 0 || idxEnd > len(b) {
		return nil, fmt.Errorf("bad count %d", n)
	}
	off := func(i int) uint32 { return binary.LittleEndian.Uint32(b[cs+stride*i+ns:]) }
	if int(off(0)) != idxEnd {
		return nil, fmt.Errorf("first offset %d != index end %d", off(0), idxEnd)
	}
	if int(off(n)) != len(b) {
		return nil, fmt.Errorf("sentinel %d != file size %d", off(n), len(b))
	}
	es := make([]Entry, n)
	for i := 0; i < n; i++ {
		s, e := off(i), off(i+1)
		if e < s {
			return nil, fmt.Errorf("entry %d: offsets decrease", i)
		}
		raw := b[cs+stride*i : cs+stride*i+ns]
		if j := bytes.IndexByte(raw, 0); j >= 0 {
			raw = raw[:j]
		}
		es[i] = Entry{Name: string(raw), Start: s, End: e}
	}
	return es, nil
}

// Detect tries RES38 then RES13.
func Detect(b []byte) (Kind, []Entry, error) {
	if es, err := Parse(b, RES38); err == nil {
		return RES38, es, nil
	}
	es, err := Parse(b, RES13)
	return RES13, es, err
}
