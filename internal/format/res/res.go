// Package res implements byte-exact parsing and marshalling for the RES13 and
// RES38 resource-index containers documented in docs/04-file-formats.md §2.
//
// RES13 ("set" containers: STD.SET, INTERFAC.SET, GAMEPLAY.RES):
//
//	u16 count
//	struct { char name[9]; u32 offset; } entry[count + 1]
//	payload bytes...
//
// RES38 ("resource bank" containers: item.res, unit.res, WAVE.RES, ...):
//
//	u32 count
//	struct { char name[34]; u32 offset; } entry[count + 1]
//	payload bytes...
package res

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
)

const docSection = "doc 04 §2"

// FormatError reports a structural or invariant violation in a RES container.
type FormatError struct {
	File       string
	Offset     int64
	DocSection string
	Msg        string
}

func (e *FormatError) Error() string {
	if e.File != "" {
		return fmt.Sprintf("res (%s) %s at offset %d: %s", e.DocSection, e.File, e.Offset, e.Msg)
	}
	return fmt.Sprintf("res (%s) at offset %d: %s", e.DocSection, e.Offset, e.Msg)
}

func formatErr(offset int64, format string, args ...any) error {
	return &FormatError{
		Offset:     offset,
		DocSection: docSection,
		Msg:        fmt.Sprintf(format, args...),
	}
}

// Kind identifies the container index layout.
type Kind int

const (
	// RES13 uses a u16 entry count and 9-byte NUL-terminated names (13 bytes/entry).
	RES13 Kind = iota
	// RES38 uses a u32 entry count and 34-byte NUL-terminated names (38 bytes/entry).
	RES38
)

// String returns the canonical container kind name.
func (k Kind) String() string {
	switch k {
	case RES13:
		return "RES13"
	case RES38:
		return "RES38"
	default:
		return fmt.Sprintf("Kind(%d)", int(k))
	}
}

func (k Kind) layout() (countSize, nameSize int, ok bool) {
	switch k {
	case RES13:
		return 2, 9, true
	case RES38:
		return 4, 34, true
	default:
		return 0, 0, false
	}
}

// Entry describes one named payload span inside a container.
type Entry struct {
	Name       string
	Start, End uint32 // payload byte range [Start, End)
}

// Size returns the payload length in bytes.
func (e Entry) Size() uint32 {
	return e.End - e.Start
}

// Container is an indexed RES13 or RES38 archive backed by either an in-memory
// byte slice or an io.ReaderAt (for zero-copy access to large banks).
type Container struct {
	Kind    Kind
	Entries []Entry

	byExact map[string]int
	byFold  map[string]int
	data    []byte
	ra      io.ReaderAt
	size    int64
}

// Parse decodes the index of a RES13 or RES38 container from b and validates
// all invariants: non-zero count, entry[0].offset == end of index,
// non-decreasing offsets, and sentinel entry[count].offset == len(b).
func Parse(b []byte, k Kind) (*Container, error) {
	entries, err := parseIndexBytes(b, k)
	if err != nil {
		return nil, err
	}
	c := newContainer(k, entries)
	c.data = b
	c.size = int64(len(b))
	return c, nil
}

// Detect tries RES38 first and falls back to RES13.
func Detect(b []byte) (*Container, error) {
	if c, err := Parse(b, RES38); err == nil {
		return c, nil
	}
	return Parse(b, RES13)
}

// OpenReaderAt detects and indexes a container over r without reading payloads
// into memory (S04 §7). Payloads can be read with EntryReader or ReadEntry.
func OpenReaderAt(r io.ReaderAt, size int64) (*Container, error) {
	if c, err := OpenReaderAtKind(r, size, RES38); err == nil {
		return c, nil
	}
	return OpenReaderAtKind(r, size, RES13)
}

// OpenReaderAtKind indexes a container of the specified Kind over r.
func OpenReaderAtKind(r io.ReaderAt, size int64, k Kind) (*Container, error) {
	cs, ns, ok := k.layout()
	if !ok {
		return nil, formatErr(0, "unknown container kind %d", k)
	}
	stride := ns + 4
	if size < int64(cs) {
		return nil, formatErr(0, "short file: size %d < %d", size, cs)
	}
	var hdr [4]byte
	if _, err := r.ReadAt(hdr[:cs], 0); err != nil {
		return nil, formatErr(0, "read count: %v", err)
	}
	var n uint64
	if cs == 2 {
		n = uint64(binary.LittleEndian.Uint16(hdr[:2]))
	} else {
		n = uint64(binary.LittleEndian.Uint32(hdr[:4]))
	}
	if n == 0 {
		return nil, formatErr(0, "bad count 0")
	}
	// Check overflow and bounds before allocating the index buffer.
	maxEntries := uint64(size-int64(cs)) / uint64(stride)
	if n+1 > maxEntries {
		return nil, formatErr(0, "bad count %d for size %d", n, size)
	}
	idxEnd := int64(cs) + int64(stride)*int64(n+1)
	idxBuf := make([]byte, idxEnd)
	if _, err := r.ReadAt(idxBuf, 0); err != nil {
		return nil, formatErr(0, "read index: %v", err)
	}
	entries, err := parseIndexSlice(idxBuf, size, k, int(n), cs, ns, stride, idxEnd)
	if err != nil {
		return nil, err
	}
	c := newContainer(k, entries)
	c.ra = r
	c.size = size
	return c, nil
}

func parseIndexBytes(b []byte, k Kind) ([]Entry, error) {
	cs, ns, ok := k.layout()
	if !ok {
		return nil, formatErr(0, "unknown container kind %d", k)
	}
	stride := ns + 4
	size := int64(len(b))
	if size < int64(cs) {
		return nil, formatErr(0, "short file: size %d < %d", size, cs)
	}
	var n uint64
	if cs == 2 {
		n = uint64(binary.LittleEndian.Uint16(b[:2]))
	} else {
		n = uint64(binary.LittleEndian.Uint32(b[:4]))
	}
	if n == 0 {
		return nil, formatErr(0, "bad count 0")
	}
	maxEntries := uint64(size-int64(cs)) / uint64(stride)
	if n+1 > maxEntries {
		return nil, formatErr(0, "bad count %d for size %d", n, size)
	}
	idxEnd := int64(cs) + int64(stride)*int64(n+1)
	return parseIndexSlice(b[:idxEnd], size, k, int(n), cs, ns, stride, idxEnd)
}

func parseIndexSlice(idx []byte, totalSize int64, _ Kind, n, cs, ns, stride int, idxEnd int64) ([]Entry, error) {
	off := func(i int) uint32 {
		return binary.LittleEndian.Uint32(idx[cs+stride*i+ns:])
	}
	if int64(off(0)) != idxEnd {
		return nil, formatErr(int64(cs+ns), "first offset %d != index end %d", off(0), idxEnd)
	}
	if int64(off(n)) != totalSize {
		return nil, formatErr(int64(cs+stride*n+ns), "sentinel offset %d != file size %d", off(n), totalSize)
	}
	es := make([]Entry, n)
	for i := 0; i < n; i++ {
		s, e := off(i), off(i+1)
		if e < s {
			return nil, formatErr(int64(cs+stride*i+ns), "entry %d: offsets decrease (%d > %d)", i, s, e)
		}
		raw := idx[cs+stride*i : cs+stride*i+ns]
		if j := bytes.IndexByte(raw, 0); j >= 0 {
			raw = raw[:j]
		}
		es[i] = Entry{Name: string(raw), Start: s, End: e}
	}
	return es, nil
}

func newContainer(k Kind, entries []Entry) *Container {
	byExact := make(map[string]int, len(entries))
	byFold := make(map[string]int, len(entries))
	for i, e := range entries {
		if _, exists := byExact[e.Name]; !exists {
			byExact[e.Name] = i
		}
		low := asciiLower(e.Name)
		if _, exists := byFold[low]; !exists {
			byFold[low] = i
		}
	}
	return &Container{
		Kind:    k,
		Entries: entries,
		byExact: byExact,
		byFold:  byFold,
	}
}

// Lookup finds an entry by exact name.
func (c *Container) Lookup(name string) (Entry, bool) {
	idx, ok := c.byExact[name]
	if !ok {
		return Entry{}, false
	}
	return c.Entries[idx], true
}

// LookupFold finds an entry by ASCII case-insensitive name.
func (c *Container) LookupFold(name string) (Entry, bool) {
	idx, ok := c.byFold[asciiLower(name)]
	if !ok {
		return Entry{}, false
	}
	return c.Entries[idx], true
}

// Payload returns the raw payload bytes for entry e. For in-memory containers
// this is a zero-copy subslice; for io.ReaderAt containers it allocates and reads.
func (c *Container) Payload(e Entry) ([]byte, error) {
	if c.data != nil {
		if int64(e.End) > int64(len(c.data)) || e.Start > e.End {
			return nil, formatErr(int64(e.Start), "entry %q range [%d,%d) out of bounds", e.Name, e.Start, e.End)
		}
		return c.data[e.Start:e.End], nil
	}
	if c.ra == nil {
		return nil, formatErr(0, "container has no backing storage")
	}
	buf := make([]byte, e.Size())
	if len(buf) == 0 {
		return buf, nil
	}
	if _, err := c.ra.ReadAt(buf, int64(e.Start)); err != nil {
		return nil, err
	}
	return buf, nil
}

// Entry returns the payload bytes for the named entry (exact match).
func (c *Container) Entry(name string) ([]byte, bool, error) {
	e, ok := c.Lookup(name)
	if !ok {
		return nil, false, nil
	}
	b, err := c.Payload(e)
	return b, true, err
}

// EntryFold returns the payload bytes for the named entry (case-insensitive).
func (c *Container) EntryFold(name string) ([]byte, bool, error) {
	e, ok := c.LookupFold(name)
	if !ok {
		return nil, false, nil
	}
	b, err := c.Payload(e)
	return b, true, err
}

// EntryReader returns a zero-copy io.SectionReader over the named entry's payload.
func (c *Container) EntryReader(name string) (*io.SectionReader, bool) {
	e, ok := c.Lookup(name)
	if !ok {
		return nil, false
	}
	return c.sectionReader(e), true
}

// EntryReaderFold returns a zero-copy io.SectionReader over the named entry's
// payload using case-insensitive lookup.
func (c *Container) EntryReaderFold(name string) (*io.SectionReader, bool) {
	e, ok := c.LookupFold(name)
	if !ok {
		return nil, false
	}
	return c.sectionReader(e), true
}

func (c *Container) sectionReader(e Entry) *io.SectionReader {
	if c.ra != nil {
		return io.NewSectionReader(c.ra, int64(e.Start), int64(e.Size()))
	}
	return io.NewSectionReader(bytes.NewReader(c.data), int64(e.Start), int64(e.Size()))
}

// RawEntry is an input item for Marshal.
type RawEntry struct {
	Name    string
	Payload []byte
}

// Marshal encodes entries into a RES13 or RES38 container.
func Marshal(k Kind, entries []RawEntry) ([]byte, error) {
	cs, ns, ok := k.layout()
	if !ok {
		return nil, formatErr(0, "unknown container kind %d", k)
	}
	if len(entries) == 0 {
		return nil, formatErr(0, "cannot marshal empty container")
	}
	if k == RES13 && len(entries) > 0xFFFF {
		return nil, formatErr(0, "RES13 entry count %d exceeds uint16", len(entries))
	}
	stride := ns + 4
	idxEnd := uint64(cs) + uint64(stride)*uint64(len(entries)+1)
	total := idxEnd
	for i, e := range entries {
		if len(e.Name) > ns {
			return nil, formatErr(0, "entry %d name %q length %d exceeds %d bytes", i, e.Name, len(e.Name), ns)
		}
		total += uint64(len(e.Payload))
	}
	if total > uint64(^uint32(0)) {
		return nil, formatErr(0, "container size %d exceeds uint32", total)
	}

	out := make([]byte, total)
	if cs == 2 {
		binary.LittleEndian.PutUint16(out[:2], uint16(len(entries)))
	} else {
		binary.LittleEndian.PutUint32(out[:4], uint32(len(entries)))
	}

	cur := uint32(idxEnd)
	for i, e := range entries {
		recOff := cs + stride*i
		copy(out[recOff:recOff+ns], e.Name)
		binary.LittleEndian.PutUint32(out[recOff+ns:], cur)
		copy(out[cur:], e.Payload)
		cur += uint32(len(e.Payload))
	}
	// Sentinel entry at index len(entries)
	sentOff := cs + stride*len(entries)
	binary.LittleEndian.PutUint32(out[sentOff+ns:], cur)

	return out, nil
}

// asciiLower folds only A-Z (C locale), never Unicode, like the engine's _strupr/_stricmp.
func asciiLower(s string) string {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 'A' && c <= 'Z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if b[j] >= 'A' && b[j] <= 'Z' {
					b[j] += 32
				}
			}
			return string(b)
		}
	}
	return s
}

// LookupUpper mimics the engine's resource lookup: the caller upper-cases the
// key (ASCII only) and the container compares it exactly (strcmp).
func (c *Container) LookupUpper(name string) (Entry, bool) {
	b := []byte(name)
	for i, ch := range b {
		if ch >= 'a' && ch <= 'z' {
			b[i] = ch - 32
		}
	}
	return c.Lookup(string(b))
}
