// Package mapmarker parses the stage ".MAP" minimap marker files
// (MAP\<scenario>\<zone>.MAP) [C: docs/ghidra/i2-map-rts-ui.md sec 1,
// FUN_0071BF10 in minires.cpp].
//
// Layout: u32 count, then count records of equal stride (164 bytes, or 162
// without the two trailing flag bytes). The stride is derived as
// (len-4)/count like the original files require; all integers are
// little-endian i32.
//
//	+0   u16 0x40 + char name[64]   script handle
//	+66  u16 0x08 + char icon[8]    MAPICON sprite / MODEL\<icon>.SMO
//	+76  i32 type                   0 fixed, 1 follow named unit, 2 follow hero
//	+80  u16 0x40 + char label[64]  unit handle for type 1
//	+146 i32 x, +150 i32 y          world coordinates (zone origin not added here)
//	+154 i32 v                      world height Z hint (NOT a radius)
//	+158 i32 w                      runtime heading; the file value is ignored
//	+162 u8 flag0, u8 flag1         flag0 != 0 = pulsing; absent at stride 162
package mapmarker

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// Record strides.
const (
	StrideFull  = 164
	StrideShort = 162
)

// Marker types.
const (
	TypeFixed      = 0
	TypeFollow     = 1
	TypeFollowHero = 2
)

// Marker is one parsed record.
type Marker struct {
	Name, Icon, Label string
	Type              int32
	X, Y, V, W        int32
	// Flags are the raw trailing bytes (flag0 = pulsing); HasFlags is false for
	// stride-162 files.
	Flags    [2]byte
	HasFlags bool
}

// Pulsing reports flag0 != 0.
func (m Marker) Pulsing() bool { return m.HasFlags && m.Flags[0] != 0 }

// File is a parsed .MAP file.
type File struct {
	Stride  int
	Markers []Marker
}

func cstr(b []byte) string {
	if i := strings.IndexByte(string(b), 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

// Parse decodes a .MAP file. A count of 0 needs only the 4-byte header.
func Parse(data []byte) (*File, error) {
	if len(data) < 4 {
		return nil, fmt.Errorf("mapmarker: %d bytes, need a 4-byte count", len(data))
	}
	count := int(binary.LittleEndian.Uint32(data))
	f := &File{}
	if count == 0 {
		return f, nil
	}
	if count < 0 || count > len(data) {
		return nil, fmt.Errorf("mapmarker: implausible count %d for %d bytes", count, len(data))
	}
	body := len(data) - 4
	if body%count != 0 {
		return nil, fmt.Errorf("mapmarker: body %d bytes is not a multiple of count %d", body, count)
	}
	f.Stride = body / count
	if f.Stride != StrideFull && f.Stride != StrideShort {
		return nil, fmt.Errorf("mapmarker: unexpected stride %d (want %d or %d)", f.Stride, StrideFull, StrideShort)
	}
	i32 := func(r []byte, off int) int32 { return int32(binary.LittleEndian.Uint32(r[off:])) }
	// A length prefix (u16) larger than the field capacity is a corrupt record.
	field := func(r []byte, off, capacity int) (string, error) {
		if n := int(binary.LittleEndian.Uint16(r[off:])); n != capacity {
			return "", fmt.Errorf("length prefix %d at +%d, want %d", n, off, capacity)
		}
		return cstr(r[off+2 : off+2+capacity]), nil
	}
	for k := 0; k < count; k++ {
		r := data[4+k*f.Stride : 4+(k+1)*f.Stride]
		var m Marker
		var err error
		if m.Name, err = field(r, 0, 64); err != nil {
			return nil, fmt.Errorf("mapmarker: record %d name: %w", k, err)
		}
		if m.Icon, err = field(r, 66, 8); err != nil {
			return nil, fmt.Errorf("mapmarker: record %d icon: %w", k, err)
		}
		m.Type = i32(r, 76)
		if m.Label, err = field(r, 80, 64); err != nil {
			return nil, fmt.Errorf("mapmarker: record %d label: %w", k, err)
		}
		m.X, m.Y, m.V, m.W = i32(r, 146), i32(r, 150), i32(r, 154), i32(r, 158)
		if f.Stride == StrideFull {
			m.Flags = [2]byte{r[162], r[163]}
			m.HasFlags = true
		}
		f.Markers = append(f.Markers, m)
	}
	return f, nil
}

// Enabled tracks the script-controlled visibility of markers; every marker is
// enabled after load (set_minimap_icon_display_enable, ids 0x17A/0x17B).
type Enabled map[string]bool

// NewEnabled returns all markers of f enabled.
func NewEnabled(f *File) Enabled {
	e := Enabled{}
	for _, m := range f.Markers {
		e[strings.ToLower(m.Name)] = true
	}
	return e
}

// Set is set_minimap_icon_display_enable: case-insensitive name match; it
// reports whether any marker matched.
func (e Enabled) Set(name string, on bool) bool {
	k := strings.ToLower(name)
	if _, ok := e[k]; !ok {
		return false
	}
	e[k] = on
	return true
}

// Get reports a marker's enabled state (false for unknown names).
func (e Enabled) Get(name string) bool { return e[strings.ToLower(name)] }
