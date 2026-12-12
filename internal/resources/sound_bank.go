package resources

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"

	"joanofarc/internal/format/res"
	"joanofarc/internal/format/wave"
	"joanofarc/internal/resources/vfs"
)

// PCM is a decoded sound: interleaved signed 16-bit samples. internal/audio
// may not import internal/format, so resources hands out this alias.
type PCM = wave.PCM

// SoundBankPath is the effect bank the original loads sounds from
// (0x4D0A60 -> 0x59EF00("RESOURCE\\WAVE.RES", key, 1), i7 section 2).
const SoundBankPath = "Resource/WAVE.RES"

// VoiceIDBase is the first voice record id: voice ids are 0x4001 + the index in
// the hash-sorted voice table (0x639560, i7 section 4).
const VoiceIDBase = 0x4001

// SoundBank is one RES38 bank of PCM WAV entries read lazily from disk (no
// payload is held until Decode is called). Safe for concurrent use.
type SoundBank struct {
	f *os.File
	c *res.Container

	mu    sync.Mutex
	cache map[string]*PCM
}

// OpenSoundBank opens Resource/WAVE.RES.
func OpenSoundBank(fsys *vfs.FS) (*SoundBank, error) { return openBank(fsys, SoundBankPath) }

func openBank(fsys *vfs.FS, name string) (*SoundBank, error) {
	f, err := fsys.OpenFile(name)
	if err != nil {
		return nil, fmt.Errorf("resources: open %s: %w", name, err)
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("resources: stat %s: %w", name, err)
	}
	c, err := res.OpenReaderAt(f, st.Size())
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("resources: index %s: %w", name, err)
	}
	return &SoundBank{f: f, c: c, cache: map[string]*PCM{}}, nil
}

// Close releases the file.
func (b *SoundBank) Close() error { return b.f.Close() }

// Len is the number of entries.
func (b *SoundBank) Len() int { return len(b.c.Entries) }

// Has reports whether the bank holds key. The engine upper-cases the SOUND
// WAVE_FILE text (C-locale _strupr) and compares exactly (strcmp, g9 Q3.7),
// so the lookup folds only ASCII a-z.
func (b *SoundBank) Has(key string) bool {
	_, ok := b.c.LookupUpper(key)
	return ok
}

// Decode returns the decoded PCM of the entry named key (upper-cased
// exactly like the original). The result is cached and must not be modified.
func (b *SoundBank) Decode(key string) (*PCM, error) {
	up := asciiUpper(key)
	b.mu.Lock()
	defer b.mu.Unlock()
	if p, ok := b.cache[up]; ok {
		return p, nil
	}
	e, ok := b.c.Lookup(up)
	if !ok {
		return nil, fmt.Errorf("resources: sound %q not in bank", key)
	}
	raw, err := b.c.Payload(e)
	if err != nil {
		return nil, fmt.Errorf("resources: read sound %q: %w", key, err)
	}
	p, err := wave.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("resources: decode sound %q: %w", key, err)
	}
	b.cache[up] = &p
	return &p, nil
}

// DecodeRow is Decode for a SOUND row's WAVE_FILE.
func (b *SoundBank) DecodeRow(r SoundRow) (*PCM, error) { return b.Decode(r.WaveFile) }

// VoiceBank is a per-scenario voice RES (Resource/<name>.RES): entries are
// named by dialogue line id ("0037"). The original builds one SOUND-shaped
// record per entry with hash = atoi(name), qsorts them by that hash and gives
// them ids 0x4001+index (0x639560); set_dialog_voice resolves a line number by
// binary search (0x6391C0, i7 section 4).
type VoiceBank struct {
	bank *SoundBank
	recs []voiceRec // sorted by hash
}

type voiceRec struct {
	hash int
	name string
}

// VoiceBankPath is the RES path for a scenario voice bank name such as
// "S1L1_tactic" (0x638E60: "RESOURCE\\" + name + ".RES").
func VoiceBankPath(name string) string { return "Resource/" + name + ".RES" }

// OpenVoiceBank opens the voice RES for a script base name. A missing file is
// reported with an error satisfying os.IsNotExist semantics via vfs.
func OpenVoiceBank(fsys *vfs.FS, name string) (*VoiceBank, error) {
	b, err := openBank(fsys, VoiceBankPath(name))
	if err != nil {
		return nil, err
	}
	v := &VoiceBank{bank: b}
	for _, e := range b.c.Entries {
		v.recs = append(v.recs, voiceRec{hash: cAtoi(e.Name), name: e.Name})
	}
	// Ascending hash; equal hashes keep file order. The comparator 0x40431D
	// (0x6394B0) compares the bank name (one per bank) and then the int
	// +0x8F = atoi(entry name) (0x6394B0, 0x639560 l.68-71, i50); qsort leaves
	// duplicate names in no defined order, file order is kept here.
	sort.SliceStable(v.recs, func(i, j int) bool { return v.recs[i].hash < v.recs[j].hash })
	return v, nil
}

// Close releases the bank.
func (v *VoiceBank) Close() error { return v.bank.Close() }

// Len is the number of voice records.
func (v *VoiceBank) Len() int { return len(v.recs) }

// LineID parses a set_dialog_voice argument ("[0014N]text..."): the original
// takes atoi(arg + 1), skipping the leading '[' (0x65FD70 case 0x142).
func LineID(arg string) int {
	if arg == "" {
		return 0
	}
	return cAtoi(arg[1:])
}

// Find resolves a line number to a voice id (0x4001+index) like 0x6391C0; ok is
// false when no record has that hash.
func (v *VoiceBank) Find(line int) (int, bool) {
	i := sort.Search(len(v.recs), func(i int) bool { return v.recs[i].hash >= line })
	if i < len(v.recs) && v.recs[i].hash == line {
		return VoiceIDBase + i, true
	}
	return 0, false
}

// Decode returns the PCM of voice id (as returned by Find).
func (v *VoiceBank) Decode(id int) (*PCM, error) {
	i := id - VoiceIDBase
	if i < 0 || i >= len(v.recs) {
		return nil, fmt.Errorf("resources: voice id 0x%X out of range", id)
	}
	return v.bank.Decode(v.recs[i].name)
}

// Row is the SOUND-shaped record the original gives every voice (0x639560):
// WF_RANDMAX 1, gain 1, pitch 1..2, MIN_DIST 10000, MAX_DIST 15000, rolloff 1,
// no loop. Voices are stereo, so they play 2D.
func (v *VoiceBank) Row(id int) (SoundRow, bool) {
	i := id - VoiceIDBase
	if i < 0 || i >= len(v.recs) {
		return SoundRow{}, false
	}
	return SoundRow{
		ID: id, SoundCode: v.recs[i].name, WaveFile: v.recs[i].name, WFRandMax: 1,
		Gain: 1, MinPitch: 1, MaxPitch: 2, MinDist: 10000, MaxDist: 15000, Rolloff: 1,
	}, true
}

// ScriptBaseName returns the voice-bank name for a mission script path
// ("script/scenario/S1L1_tactic.sce" -> "S1L1_tactic").
func ScriptBaseName(scriptPath string) string {
	p := strings.ReplaceAll(scriptPath, "\\", "/")
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		p = p[i+1:]
	}
	if i := strings.IndexByte(p, '.'); i >= 0 {
		p = p[:i]
	}
	return p
}
