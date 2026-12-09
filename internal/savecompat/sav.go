package savecompat

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"time"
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

// SAVHeader holds the 11 framed header records of a .SAV file. It is the
// save-slot descriptor object serialized by 0x478CC0 (g6 Q3.9). The loader
// only checks Magic; every other field is display info (Flags bit 0x80 makes
// 0x477D80 reject the save).
type SAVHeader struct {
	Magic         [4]byte   // "RSav" (0x76615352), the only loader check
	Flags         byte      // slot+2; written 0
	PathPrefix    [3]byte   // slot+3..5 = first 3 chars of the path ("SAV" of "SAVE\...")
	SaveTimeUTC   uint64    // slot+0x108, Windows FILETIME (UTC)
	SaveTimeLocal uint64    // slot+0x110, FILETIME (local)
	GameMode      byte      // slot+0x118 = sys+0x3A (9 = in-mission play)
	SysByte3B     byte      // slot+0x119 = sys+0x3B (0x0C in all samples, no consumer)
	DayNumber     uint32    // slot+0x19F = game-date object +8 (0x00223A26 = 1429-04-29)
	TimeOfDayMin  float32   // slot+0x1A3 = game-date object +0xC
	SaveNameRaw   [128]byte // slot+0x11A, NUL-padded Windows-1252
	MissionNumber uint32    // slot+0x19A
	AutoSaveFlag  byte      // slot+0x19E (see names.go)
}

// SaveName returns the trimmed save display name decoded from Windows-1252.
func (h *SAVHeader) SaveName() string {
	raw := h.SaveNameRaw[:]
	if i := bytes.IndexByte(raw, 0); i >= 0 {
		raw = raw[:i]
	}
	return DecodeCP1252(raw)
}

// SetSaveName encodes name as Windows-1252 into SaveNameRaw (zero-filling the
// rest; truncated to 127 bytes so a NUL always terminates it).
func (h *SAVHeader) SetSaveName(name string) {
	clear(h.SaveNameRaw[:])
	enc := EncodeCP1252(name)
	if len(enc) > len(h.SaveNameRaw)-1 {
		enc = enc[:len(h.SaveNameRaw)-1]
	}
	copy(h.SaveNameRaw[:], enc)
}

// NewHeader builds a deterministic header for a fresh save: magic, flags 0,
// path prefix "SAV", game mode 9, sys+0x3B = 0x0C, save time from now.
func NewHeader(now time.Time, local *time.Location, name string, mission uint32, autoFlag byte) SAVHeader {
	h := SAVHeader{
		Magic:         [4]byte{'R', 'S', 'a', 'v'},
		PathPrefix:    [3]byte{'S', 'A', 'V'},
		GameMode:      9,
		SysByte3B:     0x0C,
		MissionNumber: mission,
		AutoSaveFlag:  autoFlag,
	}
	h.SaveTimeUTC = FileTimeFromTime(now.UTC())
	if local == nil {
		local = time.Local
	}
	_, off := now.In(local).Zone()
	h.SaveTimeLocal = FileTimeFromTime(now.UTC().Add(time.Duration(off) * time.Second))
	h.SetSaveName(name)
	return h
}

// SyncFromDate fills DayNumber and TimeOfDayMin from section 1's 0x50 date
// record (+8 and +0xC) so header and body agree.
func (h *SAVHeader) SyncFromDate(sec1 []byte) {
	if len(sec1) >= 0x10 {
		h.DayNumber = le32(sec1, 8)
		h.TimeOfDayMin = math.Float32frombits(le32(sec1, 0xC))
	}
}

// filetimeEpochDelta is the 100 ns tick count between 1601-01-01 and 1970-01-01.
const filetimeEpochDelta = 116444736000000000

// FileTimeFromTime converts t to a Windows FILETIME.
func FileTimeFromTime(t time.Time) uint64 {
	return uint64(t.UnixNano()/100) + filetimeEpochDelta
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

	News      *NewsSnapshot           // section 6
	Places    *PlaceArraySnapshot     // section 8
	Throws    *ThrowItemArraySnapshot // section 12
	World     *WorldArraySnapshot     // section 3
	Battle    *BattleSnapshot         // section 4
	Modify    *ModifyArraySnapshot    // section 11
	Profiles  *ProfileArraySnapshot   // section 14
	Territory *TerritorySnapshot      // section 18
	Triggers  *TriggerSnapshot        // section 19
	Messages  *MessageLogSnapshot     // section 20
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
	hdr.Flags = recs[1][0]
	copy(hdr.PathPrefix[:], recs[1][1:])
	hdr.SaveTimeUTC = binary.LittleEndian.Uint64(recs[2])
	hdr.SaveTimeLocal = binary.LittleEndian.Uint64(recs[3])
	hdr.GameMode = recs[4][0]
	hdr.SysByte3B = recs[5][0]
	hdr.DayNumber = binary.LittleEndian.Uint32(recs[6])
	hdr.TimeOfDayMin = math.Float32frombits(binary.LittleEndian.Uint32(recs[7]))
	copy(hdr.SaveNameRaw[:], recs[8])
	hdr.MissionNumber = binary.LittleEndian.Uint32(recs[9])
	hdr.AutoSaveFlag = recs[10][0]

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
		case 3:
			v, err := ParseWorldSection(rawCopy)
			if err != nil {
				return nil, fmt.Errorf("savecompat: section 3 (world): %w", err)
			}
			sec.World = v
		case 4:
			v, err := ParseBattleSection(rawCopy, opts.UnitKLookup)
			if err != nil {
				return nil, fmt.Errorf("savecompat: section 4 (battle): %w", err)
			}
			sec.Battle = v
		case 6:
			v, err := ParseNewsSection(rawCopy)
			if err != nil {
				return nil, fmt.Errorf("savecompat: section 6 (news): %w", err)
			}
			sec.News = v
		case 8:
			v, err := ParsePlaceSection(rawCopy)
			if err != nil {
				return nil, fmt.Errorf("savecompat: section 8 (places): %w", err)
			}
			sec.Places = v
		case 12:
			v, err := ParseThrowItemSection(rawCopy)
			if err != nil {
				return nil, fmt.Errorf("savecompat: section 12 (throw items): %w", err)
			}
			sec.Throws = v
		case 11:
			v, err := ParseModifySection(rawCopy)
			if err != nil {
				return nil, fmt.Errorf("savecompat: section 11 (modify items): %w", err)
			}
			sec.Modify = v
		case 14:
			v, err := ParseProfileSection(rawCopy)
			if err != nil {
				return nil, fmt.Errorf("savecompat: section 14 (profiles): %w", err)
			}
			sec.Profiles = v
		case 18:
			v, err := ParseTerritorySection(rawCopy)
			if err != nil {
				return nil, fmt.Errorf("savecompat: section 18 (territories): %w", err)
			}
			sec.Territory = v
		case 19:
			v, err := ParseTriggerSection(rawCopy)
			if err != nil {
				return nil, fmt.Errorf("savecompat: section 19 (triggers): %w", err)
			}
			sec.Triggers = v
		case 20:
			v, err := ParseMessageSection(rawCopy)
			if err != nil {
				return nil, fmt.Errorf("savecompat: section 20 (messages): %w", err)
			}
			sec.Messages = v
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
	w.WriteRec(append([]byte{sf.Header.Flags}, sf.Header.PathPrefix[:]...))
	var u64 [8]byte
	binary.LittleEndian.PutUint64(u64[:], sf.Header.SaveTimeUTC)
	w.WriteRec(u64[:])
	binary.LittleEndian.PutUint64(u64[:], sf.Header.SaveTimeLocal)
	w.WriteRec(u64[:])
	w.WriteRec([]byte{sf.Header.GameMode})
	w.WriteRec([]byte{sf.Header.SysByte3B})
	var u32 [4]byte
	binary.LittleEndian.PutUint32(u32[:], sf.Header.DayNumber)
	w.WriteRec(u32[:])
	binary.LittleEndian.PutUint32(u32[:], math.Float32bits(sf.Header.TimeOfDayMin))
	w.WriteRec(u32[:])
	w.WriteRec(sf.Header.SaveNameRaw[:])
	binary.LittleEndian.PutUint32(u32[:], sf.Header.MissionNumber)
	w.WriteRec(u32[:])
	w.WriteRec([]byte{sf.Header.AutoSaveFlag})

	for i := 0; i < SAVSectionCount; i++ {
		w.WriteRaw(MarkerBytes)
		sec := sf.Sections[i]
		var typed func() ([]byte, error)
		switch {
		case sec.World != nil:
			typed = func() ([]byte, error) { return MarshalWorldSection(sec.World) }
		case sec.Battle != nil:
			typed = func() ([]byte, error) { return MarshalBattleSection(sec.Battle) }
		case sec.News != nil:
			typed = func() ([]byte, error) { return MarshalNewsSection(sec.News) }
		case sec.Places != nil:
			typed = func() ([]byte, error) { return MarshalPlaceSection(sec.Places) }
		case sec.Throws != nil:
			typed = func() ([]byte, error) { return MarshalThrowItemSection(sec.Throws) }
		case sec.Modify != nil:
			typed = func() ([]byte, error) { return MarshalModifySection(sec.Modify) }
		case sec.Profiles != nil:
			typed = func() ([]byte, error) { return MarshalProfileSection(sec.Profiles) }
		case sec.Territory != nil:
			typed = func() ([]byte, error) { return MarshalTerritorySection(sec.Territory) }
		case sec.Triggers != nil:
			typed = func() ([]byte, error) { return MarshalTriggerSection(sec.Triggers) }
		case sec.Messages != nil:
			typed = func() ([]byte, error) { return MarshalMessageSection(sec.Messages) }
		}
		if typed != nil {
			b, err := typed()
			if err != nil {
				return nil, fmt.Errorf("savecompat: marshal section %d: %w", i+1, err)
			}
			w.WriteRaw(b)
			continue
		}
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
