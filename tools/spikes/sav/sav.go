// Package sav is the Phase 3 round-trip spike for retail saves
// (ADR-003 (c); src/docs/subsystems/S12-save-load.md).
//
// Save files are written by the engine's File class in "record mode":
//
//	write_rec(p,n)  : u16 n (0 if n >= 65536) + n bytes
//	put_short/char  : 2 raw bytes, put_long: 4 raw bytes (no prefix)
//	write_block(p,w,h): u16 w,u16 h (or 0,0,u32 w,u32 h) + w*h bytes
//
// Because raw puts are interleaved with framed records, a save can only be
// tokenised with the per-section schema. Sections whose schema is not yet
// documented are kept as opaque byte spans so round-trip stays byte-exact.
package sav

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// Marker is the framed 4-byte record (value 0x2FACEBEE) written before each
// body section and once after the last one.
var Marker = []byte{0x04, 0x00, 0xEE, 0xEB, 0xAC, 0x2F}

// HeaderRecSizes are the 11 framed header records written by 0x478CC0:
// "RSav", game/file id, 2 FILETIMEs, 2 bytes, 2 u32s, 128-byte save name, u32, byte.
var HeaderRecSizes = []int{4, 4, 8, 8, 1, 1, 4, 4, 128, 4, 1}

// SectionWriters lists the writer function for each of the 20 body sections (doc S12 §3).
var SectionWriters = [20]uint32{0x476890, 0x476C40, 0x4854C0, 0x484780, 0x483B10, 0x483130, 0x47FA50,
	0x47FE80, 0x480C00, 0x481FB0, 0x482B50, 0x482EA0, 0x47D7A0, 0x4838E0, 0x4857C0, 0x485AB0,
	0x4843D0, 0x485D30, 0x485E70, 0x486110}

// FixedSections maps a 1-based section number to its exact sequence of framed
// record sizes (sections that contain no raw puts and no variable parts).
var FixedSections = map[int][]int{
	1:  {0x50},
	2:  {4, 2, 1, 4},
	5:  {4},
	15: {0x126E, 0x28},
	16: {4, 4, 4, 4, 4, 4, 4, 4, 0x18C, 0x194, 0x194},
	17: {1, 1, 4, 4, 0x28, 0x28, 2, 0x50, 0xA0},
}

// ArraySection describes a section written with the DynArrayB idiom (S12 §3.2):
// put_long(size); per recno 1..size: put_short(0) | put_short(1) + element;
// then put_long(emptyCount) [+ rec(emptyCount*8)].
// Element: one framed record of RecSize bytes, followed by ExtraRaw raw bytes.
type ArraySection struct {
	RecSize, ExtraRaw int
	Plain             bool // plain DynArray: put_long(size) + size elements, no slot flags, no free-list
}

// ArraySections are the array sections whose element writer is a single fixed
// record (Phase 4): 6 news_array (0x4830B0), 8 place_array (0x47FC80: rec + put_short),
// 12 throw_item_array (0x482DC0).
var ArraySections = map[int]ArraySection{
	6:  {RecSize: 0x52, Plain: true},
	8:  {RecSize: 0x1F6, ExtraRaw: 2},
	12: {RecSize: 0x6C},
}

// ArrayStats reports what an array section contained.
type ArrayStats struct{ Slots, Live, Empty int }

func parseArray(raw []byte, a ArraySection) (ArrayStats, error) {
	var st ArrayStats
	if len(raw) < 4 {
		return st, fmt.Errorf("short array section")
	}
	st.Slots = int(int32(binary.LittleEndian.Uint32(raw)))
	p := 4
	if a.Plain {
		for i := 0; i < st.Slots; i++ {
			_, np, err := readRec(raw, p, a.RecSize)
			if err != nil {
				return st, fmt.Errorf("element %d: %w", i+1, err)
			}
			p = np + a.ExtraRaw
			st.Live++
		}
		if p != len(raw) {
			return st, fmt.Errorf("plain array consumed %d of %d bytes", p, len(raw))
		}
		return st, nil
	}
	for i := 0; i < st.Slots; i++ {
		if p+2 > len(raw) {
			return st, fmt.Errorf("slot %d: eof", i+1)
		}
		flag := binary.LittleEndian.Uint16(raw[p:])
		p += 2
		switch flag {
		case 0:
			continue
		case 1:
			st.Live++
			_, np, err := readRec(raw, p, a.RecSize)
			if err != nil {
				return st, fmt.Errorf("slot %d: %w", i+1, err)
			}
			p = np + a.ExtraRaw
		default:
			return st, fmt.Errorf("slot %d: flag %d", i+1, flag)
		}
	}
	if p+4 > len(raw) {
		return st, fmt.Errorf("eof before free-list")
	}
	st.Empty = int(int32(binary.LittleEndian.Uint32(raw[p:])))
	p += 4
	if st.Empty > 0 {
		if _, np, err := readRec(raw, p, st.Empty*8); err != nil {
			return st, fmt.Errorf("free-list: %w", err)
		} else {
			p = np
		}
	}
	if p != len(raw) {
		return st, fmt.Errorf("array consumed %d of %d bytes", p, len(raw))
	}
	return st, nil
}

// Section is one body section. Recs is set when the section was tokenised
// with a fixed schema; Raw always holds the exact bytes.
type Section struct {
	Raw        []byte
	Recs       [][]byte
	Array      *ArrayStats    // set when the section was validated as a fixed-element array
	Units      *UnitStats     // set for section 13 (unit_array), fully schema-validated
	Nations    *NationStats   // set for section 7 (nation_array)
	Items      *ItemStats     // set for section 10 (item_array)
	Facilities *FacilityStats // set for section 9 (facility_array)
}

// File is a tokenised save.
type File struct {
	Header   [][]byte // payloads of the 11 header records
	Sections []Section
	SaveName string
}

func readRec(b []byte, p, want int) ([]byte, int, error) {
	if p+2 > len(b) {
		return nil, p, fmt.Errorf("eof reading record length at %d", p)
	}
	n := int(binary.LittleEndian.Uint16(b[p:]))
	if want >= 0x10000 {
		if n != 0 {
			return nil, p, fmt.Errorf("record at %d: large record must have length 0, got %d", p, n)
		}
		n = want
	} else if n != want {
		return nil, p, fmt.Errorf("record at %d: length %d, schema expects %d", p, n, want)
	}
	if p+2+n > len(b) {
		return nil, p, fmt.Errorf("record at %d overruns file", p)
	}
	return b[p+2 : p+2+n], p + 2 + n, nil
}

func writeRec(w *bytes.Buffer, payload []byte) {
	n := len(payload)
	if n >= 0x10000 {
		n = 0
	}
	_ = binary.Write(w, binary.LittleEndian, uint16(n))
	w.Write(payload)
}

// Parse tokenises a retail .SAV.
func Parse(b []byte) (*File, error) {
	f := &File{}
	p := 0
	for i, sz := range HeaderRecSizes {
		rec, np, err := readRec(b, p, sz)
		if err != nil {
			return nil, fmt.Errorf("header record %d: %w", i, err)
		}
		f.Header = append(f.Header, rec)
		p = np
	}
	if string(f.Header[0]) != "RSav" {
		return nil, fmt.Errorf("bad magic %q", f.Header[0])
	}
	// Fixed-width field: a name that fills all 128 bytes has no NUL (doc 04 §1).
	f.SaveName = string(f.Header[8])
	if i := bytes.IndexByte(f.Header[8], 0); i >= 0 {
		f.SaveName = string(f.Header[8][:i])
	}
	// Split the body at markers. The body must start with a marker and end with one.
	var starts []int
	for q := p; q <= len(b)-len(Marker); {
		i := bytes.Index(b[q:], Marker)
		if i < 0 {
			break
		}
		starts = append(starts, q+i)
		q += i + len(Marker)
	}
	if len(starts) != 21 || starts[0] != p || starts[20] != len(b)-len(Marker) {
		return nil, fmt.Errorf("expected 21 markers (20 sections + end) starting at %d and ending at EOF; got %d", p, len(starts))
	}
	for s := 0; s < 20; s++ {
		raw := b[starts[s]+len(Marker) : starts[s+1]]
		sec := Section{Raw: raw}
		if sizes, ok := FixedSections[s+1]; ok {
			q := 0
			for _, sz := range sizes {
				rec, nq, err := readRec(raw, q, sz)
				if err != nil {
					return nil, fmt.Errorf("section %d: %w", s+1, err)
				}
				sec.Recs = append(sec.Recs, rec)
				q = nq
			}
			if q != len(raw) {
				return nil, fmt.Errorf("section %d: schema consumed %d of %d bytes", s+1, q, len(raw))
			}
		}
		if s+1 == 7 {
			ns, err := ParseNations(raw)
			if err != nil {
				return nil, fmt.Errorf("section 7 (nations): %w", err)
			}
			sec.Nations = ns
		}
		if s+1 == 9 {
			fs, err := ParseFacilities(raw)
			if err != nil {
				return nil, fmt.Errorf("section 9 (facilities): %w", err)
			}
			sec.Facilities = fs
		}
		if s+1 == 10 {
			is, err := ParseItems(raw, nil)
			if err != nil {
				return nil, fmt.Errorf("section 10 (items): %w", err)
			}
			sec.Items = is
		}
		if s+1 == 13 {
			us, err := ParseUnits(raw)
			if err != nil {
				return nil, fmt.Errorf("section 13 (units): %w", err)
			}
			sec.Units = us
		}
		if a, ok := ArraySections[s+1]; ok {
			st, err := parseArray(raw, a)
			if err != nil {
				return nil, fmt.Errorf("section %d (array): %w", s+1, err)
			}
			sec.Array = &st
		}
		f.Sections = append(f.Sections, sec)
	}
	return f, nil
}

// Marshal re-serialises the file. Tokenised sections are rebuilt from their
// records; opaque sections are copied.
func (f *File) Marshal() []byte {
	var w bytes.Buffer
	for _, r := range f.Header {
		writeRec(&w, r)
	}
	for _, s := range f.Sections {
		w.Write(Marker)
		if s.Recs != nil {
			for _, r := range s.Recs {
				writeRec(&w, r)
			}
		} else {
			w.Write(s.Raw)
		}
	}
	w.Write(Marker)
	return w.Bytes()
}

// ---- Player.dat (written WITHOUT record mode: no length prefixes) ----

// Profile holds the part of Player.dat whose layout is fully known in Phase 3.
type Profile struct {
	Head  []byte   // 0x48-byte profile struct (contains stale heap pointers; keep verbatim)
	Name  []byte   // 0x20-byte player name
	Codes [][]byte // count × 0x20-byte character codes (e.g. "JOAN_OF_ARC")
	Rest  []byte   // character records etc. (schema: S12 §5, Phase 4)
}

func ParseProfile(b []byte) (*Profile, error) {
	if len(b) < 0x48+0x20+4 {
		return nil, fmt.Errorf("short Player.dat")
	}
	pr := &Profile{Head: b[:0x48], Name: b[0x48:0x68]}
	n := int(int32(binary.LittleEndian.Uint32(b[0x68:])))
	p := 0x6C
	if n < 0 || p+n*0x20 > len(b) {
		return nil, fmt.Errorf("bad character count %d", n)
	}
	for i := 0; i < n; i++ {
		pr.Codes = append(pr.Codes, b[p:p+0x20])
		p += 0x20
	}
	pr.Rest = b[p:]
	return pr, nil
}

func (pr *Profile) Marshal() []byte {
	var w bytes.Buffer
	w.Write(pr.Head)
	w.Write(pr.Name)
	_ = binary.Write(&w, binary.LittleEndian, int32(len(pr.Codes)))
	for _, c := range pr.Codes {
		w.Write(c)
	}
	w.Write(pr.Rest)
	return w.Bytes()
}

// ConfigSize is the only size CONFIG.DAT may have; the game ignores the file
// otherwise (check at 0x45AAF0 compares GetFileSize with 0xB05).
const ConfigSize = 0xB05
