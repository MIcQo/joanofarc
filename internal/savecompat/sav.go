package savecompat

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
)

// MarkerValue is the 32-bit section separator written as a 4-byte framed record
// (04 00 EE EB AC 2F) before each of the 20 body sections and once at EOF (S12 §3).
const MarkerValue uint32 = 0x2FACEBEE

// MarkerBytes is the exact 6-byte framed marker record on disk.
var MarkerBytes = []byte{0x04, 0x00, 0xEE, 0xEB, 0xAC, 0x2F}

// SAVSectionCount is the fixed number of body sections in every .SAV file.
const SAVSectionCount = 20

// HeaderRecSizes lists the exact payload sizes of the 11 framed header records
// (total 0xBD = 189 bytes, writer 0x478CC0; S12 §3).
var HeaderRecSizes = [11]int{4, 4, 8, 8, 1, 1, 4, 4, 128, 4, 1}

// FixedSectionRecSizes maps 1-based section numbers whose layout is a fixed
// sequence of framed records to their exact sizes (S12 §3.1).
var FixedSectionRecSizes = map[int][]int{
	1:  {0x50},
	2:  {4, 2, 1, 4},
	5:  {4},
	15: {0x126E, 0x28},
	16: {4, 4, 4, 4, 4, 4, 4, 4, 0x18C, 0x194, 0x194},
	17: {1, 1, 4, 4, 0x28, 0x28, 2, 0x50, 0xA0},
}

// SAVHeader holds the 11 framed header records of a .SAV file (S12 §3).
type SAVHeader struct {
	Magic         [4]byte   // "RSav"
	FileType      [4]byte   // "\x00SAV"
	SaveTimeUTC   uint64    // Windows FILETIME (UTC)
	SaveTimeLocal uint64    // Windows FILETIME (local)
	ModeByte1     byte      // 9 in observed samples
	ModeByte2     byte      // 12 in observed samples
	BuildStamp    uint32    // 0x00223A26 in observed samples
	InGameTimeMin float32   // in-game time of day in minutes
	SaveNameRaw   [128]byte // fixed-width NUL-padded save name (may omit NUL if full)
	MissionNumber uint32
	TrailingFlag  byte
}

// SaveName returns the trimmed save display name from SaveNameRaw.
func (h *SAVHeader) SaveName() string {
	raw := h.SaveNameRaw[:]
	if i := bytes.IndexByte(raw, 0); i >= 0 {
		raw = raw[:i]
	}
	return string(raw)
}

// SetSaveName copies name into SaveNameRaw (zero-filling any remaining bytes).
func (h *SAVHeader) SetSaveName(name string) {
	clear(h.SaveNameRaw[:])
	copy(h.SaveNameRaw[:], name)
}

// ParseOptions customizes entity-section parsing without peeking heuristics
// (S12 §3.5). Zero value uses the documented default tables.
type ParseOptions struct {
	// FacilityWriters maps section-9 facility class IDs to their writer kind.
	// Nil uses DefaultFacilityWriters.
	FacilityWriters map[uint16]FacilityWriterKind
	// ItemExtraSizes maps section-10 item class IDs to their extra record size
	// (-1 = base only). Nil uses DefaultItemExtraSizes.
	ItemExtraSizes map[uint16]int
	// UnitKLookup returns K (the number of 2*K raw longs in section 13) for
	// a given 0x432-byte unit record. Nil defaults to 0 (matching all shipped saves).
	UnitKLookup func(unitRec []byte) int
}

// Section holds one of the 20 .SAV body sections.
// When a typed DTO field (Nations, Facilities, Items, Units, or FixedRecs) is
// populated, MarshalSAV serializes directly from the DTO rather than Raw.
type Section struct {
	Number     int // 1..20
	Raw        []byte
	FixedRecs  [][]byte
	Nations    *NationArraySnapshot   // section 7
	Facilities *FacilityArraySnapshot // section 9
	Items      *ItemArraySnapshot     // section 10
	Units      *UnitArraySnapshot     // section 13
}

// SAVFile is a parsed .SAV container with its 11-record header and 20 sections.
type SAVFile struct {
	Header   SAVHeader
	Sections [SAVSectionCount]Section
}

// ParseSAV parses a retail .SAV file into SAVHeader, the 20 body sections,
// fixed-section records (1, 2, 5, 15, 16, 17), and typed entity snapshot DTOs
// for sections 7 (nations), 9 (facilities), 10 (items), and 13 (units).
func ParseSAV(b []byte, opts ParseOptions) (*SAVFile, error) {
	r := NewReader(b, true)
	var hdr SAVHeader
	recs := make([][]byte, 11)
	for i, sz := range HeaderRecSizes {
		rec, err := r.ReadRec(sz)
		if err != nil {
			return nil, fmt.Errorf("savecompat: header record %d: %w", i, err)
		}
		recs[i] = rec
	}
	copy(hdr.Magic[:], recs[0])
	if string(hdr.Magic[:]) != "RSav" {
		return nil, fmt.Errorf("savecompat: bad magic %q (want \"RSav\")", hdr.Magic[:])
	}
	copy(hdr.FileType[:], recs[1])
	hdr.SaveTimeUTC = binary.LittleEndian.Uint64(recs[2])
	hdr.SaveTimeLocal = binary.LittleEndian.Uint64(recs[3])
	hdr.ModeByte1 = recs[4][0]
	hdr.ModeByte2 = recs[5][0]
	hdr.BuildStamp = binary.LittleEndian.Uint32(recs[6])
	hdr.InGameTimeMin = math.Float32frombits(binary.LittleEndian.Uint32(recs[7]))
	copy(hdr.SaveNameRaw[:], recs[8])
	hdr.MissionNumber = binary.LittleEndian.Uint32(recs[9])
	hdr.TrailingFlag = recs[10][0]

	bodyStart := r.Offset()
	var starts []int
	for q := bodyStart; q <= len(b)-len(MarkerBytes); {
		i := bytes.Index(b[q:], MarkerBytes)
		if i < 0 {
			break
		}
		starts = append(starts, q+i)
		q += i + len(MarkerBytes)
	}
	if len(starts) != SAVSectionCount+1 || starts[0] != bodyStart || starts[SAVSectionCount] != len(b)-len(MarkerBytes) {
		return nil, fmt.Errorf("savecompat: expected %d markers starting at %d and ending at EOF, found %d",
			SAVSectionCount+1, bodyStart, len(starts))
	}

	sf := &SAVFile{Header: hdr}
	for s := 0; s < SAVSectionCount; s++ {
		secNum := s + 1
		rawSpan := b[starts[s]+len(MarkerBytes) : starts[s+1]]
		rawCopy := make([]byte, len(rawSpan))
		copy(rawCopy, rawSpan)
		sec := Section{Number: secNum, Raw: rawCopy}

		if sizes, ok := FixedSectionRecSizes[secNum]; ok {
			sr := NewReader(rawCopy, true)
			sec.FixedRecs = make([][]byte, 0, len(sizes))
			for _, sz := range sizes {
				rec, err := sr.ReadRec(sz)
				if err != nil {
					return nil, fmt.Errorf("savecompat: section %d: %w", secNum, err)
				}
				sec.FixedRecs = append(sec.FixedRecs, rec)
			}
			if sr.Remaining() != 0 {
				return nil, fmt.Errorf("savecompat: section %d left %d trailing bytes", secNum, sr.Remaining())
			}
		}

		switch secNum {
		case 7:
			ns, err := ParseNationSection(rawCopy)
			if err != nil {
				return nil, fmt.Errorf("savecompat: section 7 (nations): %w", err)
			}
			sec.Nations = ns
		case 9:
			fs, err := ParseFacilitySection(rawCopy, opts.FacilityWriters)
			if err != nil {
				return nil, fmt.Errorf("savecompat: section 9 (facilities): %w", err)
			}
			sec.Facilities = fs
		case 10:
			is, err := ParseItemSection(rawCopy, opts.ItemExtraSizes)
			if err != nil {
				return nil, fmt.Errorf("savecompat: section 10 (items): %w", err)
			}
			sec.Items = is
		case 13:
			us, err := ParseUnitSection(rawCopy, opts.UnitKLookup)
			if err != nil {
				return nil, fmt.Errorf("savecompat: section 13 (units): %w", err)
			}
			sec.Units = us
		}

		sf.Sections[s] = sec
	}
	return sf, nil
}

// MarshalSAV serializes sf back into a byte-exact .SAV file.
// Sections with typed DTOs (7 Nations, 9 Facilities, 10 Items, 13 Units, and
// fixed sections 1/2/5/15/16/17) are encoded directly from their DTO structs;
// opaque sections fall back to Raw.
func MarshalSAV(sf *SAVFile) ([]byte, error) {
	w := NewWriter(true)

	// 11 framed header records (0xBD bytes total).
	w.WriteRec(sf.Header.Magic[:])
	w.WriteRec(sf.Header.FileType[:])
	var u64 [8]byte
	binary.LittleEndian.PutUint64(u64[:], sf.Header.SaveTimeUTC)
	w.WriteRec(u64[:])
	binary.LittleEndian.PutUint64(u64[:], sf.Header.SaveTimeLocal)
	w.WriteRec(u64[:])
	w.WriteRec([]byte{sf.Header.ModeByte1})
	w.WriteRec([]byte{sf.Header.ModeByte2})
	var u32 [4]byte
	binary.LittleEndian.PutUint32(u32[:], sf.Header.BuildStamp)
	w.WriteRec(u32[:])
	binary.LittleEndian.PutUint32(u32[:], math.Float32bits(sf.Header.InGameTimeMin))
	w.WriteRec(u32[:])
	w.WriteRec(sf.Header.SaveNameRaw[:])
	binary.LittleEndian.PutUint32(u32[:], sf.Header.MissionNumber)
	w.WriteRec(u32[:])
	w.WriteRec([]byte{sf.Header.TrailingFlag})

	for i := 0; i < SAVSectionCount; i++ {
		w.WriteRaw(MarkerBytes)
		sec := sf.Sections[i]
		switch {
		case sec.Nations != nil:
			b, err := MarshalNationSection(sec.Nations)
			if err != nil {
				return nil, fmt.Errorf("savecompat: marshal section 7 (nations): %w", err)
			}
			w.WriteRaw(b)
		case sec.Facilities != nil:
			b, err := MarshalFacilitySection(sec.Facilities)
			if err != nil {
				return nil, fmt.Errorf("savecompat: marshal section 9 (facilities): %w", err)
			}
			w.WriteRaw(b)
		case sec.Items != nil:
			b, err := MarshalItemSection(sec.Items)
			if err != nil {
				return nil, fmt.Errorf("savecompat: marshal section 10 (items): %w", err)
			}
			w.WriteRaw(b)
		case sec.Units != nil:
			b, err := MarshalUnitSection(sec.Units)
			if err != nil {
				return nil, fmt.Errorf("savecompat: marshal section 13 (units): %w", err)
			}
			w.WriteRaw(b)
		case sec.FixedRecs != nil:
			for _, rec := range sec.FixedRecs {
				w.WriteRec(rec)
			}
		default:
			w.WriteRaw(sec.Raw)
		}
	}
	w.WriteRaw(MarkerBytes)
	return w.Bytes(), nil
}
