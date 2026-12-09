package savecompat

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func retailSaves(t *testing.T) map[string]*SAVFile {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	files, _ := filepath.Glob(filepath.Join(root, "SAVE", "*.SAV"))
	if len(files) == 0 {
		t.Skip("no retail saves")
	}
	out := map[string]*SAVFile{}
	for _, p := range files {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		sf, err := ParseSAV(raw, ParseOptions{})
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		out[filepath.Base(p)] = sf
	}
	return out
}

func TestRetailSectionPins(t *testing.T) {
	for name, sf := range retailSaves(t) {
		h := sf.Header
		if h.Flags != 0 || string(h.PathPrefix[:]) != "SAV" || h.GameMode != 9 || h.SysByte3B != 0x0C || h.DayNumber != 0x223A26 {
			t.Errorf("%s: header %+v", name, h)
		}
		b := sf.Sections[3].Battle
		if b == nil || sf.Sections[2].World == nil || sf.Sections[10].Modify == nil || sf.Sections[13].Profiles == nil ||
			sf.Sections[17].Territory == nil || sf.Sections[18].Triggers == nil || sf.Sections[19].Messages == nil {
			t.Fatalf("%s: missing typed sections", name)
		}
		if !bytes.Equal(b.B[scenOffInB:scenOffInB+ScenarioSize], b.S[:]) {
			t.Logf("%s: S inside B differs from standalone S", name)
		}
		if len(b.Units) != 0 {
			t.Errorf("%s: section 4 units = %d, want 0", name, len(b.Units))
		}
		// Original bug: second string is the first string's bytes.
		for i := range append(b.Stages, b.Embedded) {
			e := append(b.Stages, b.Embedded)[i]
			if e.Str1 != nil && e.Str2 != nil {
				n := len(e.Str1)
				if len(e.Str2) < n {
					n = len(e.Str2)
				}
				if !bytes.Equal(e.Str1[:n], e.Str2[:n]) {
					t.Errorf("%s: stage %d Str2 does not start with Str1 (bug not reproduced)", name, i)
				}
			}
		}
		if g := sf.Sections[0].FixedRecs[0]; le32(g, 8) != sf.Header.DayNumber {
			t.Errorf("%s: header DayNumber != date record +8", name)
		}
		t.Logf("%s: stages=%d objs=%d world=%d modify=%d terr=%d trig=%d msgs=%d", name,
			len(b.Stages), len(b.Objs), len(sf.Sections[2].World.Slots), len(sf.Sections[10].Modify.Slots),
			len(sf.Sections[17].Territory.Recs), len(sf.Sections[18].Triggers.Recs), len(sf.Sections[19].Messages.Slots))
	}
}

func TestBuggyStr2(t *testing.T) {
	got := BuggyStr2("The Arrival", "Orleans!")
	want := append([]byte("The Arrival"), 0)[:9] // len(second)+1 = 9
	if !bytes.Equal(got, want) || len(got) != 9 {
		t.Fatalf("got %q", got)
	}
	got = BuggyStr2("Hi", "Longer")
	if !bytes.Equal(got, []byte{'H', 'i', 0, 0, 0, 0, 0}) {
		t.Fatalf("got %q", got)
	}
}

func TestSection4SyntheticByteExact(t *testing.T) {
	var s BattleSnapshot
	binary.LittleEndian.PutUint32(s.S[scenOffStageCnt:], 1)
	binary.LittleEndian.PutUint16(s.B[battleOffObjCnt:], 1)
	var e StageRec
	binary.LittleEndian.PutUint32(e.Rec[stageOffStr1Ptr:], 1)
	binary.LittleEndian.PutUint32(e.Rec[stageOffStr2Ptr:], 1)
	e.Str1 = []byte("Title\x00")
	e.Str2 = BuggyStr2("Title", "Subtitle!")
	s.Stages = []StageRec{e}
	var o Objective
	binary.LittleEndian.PutUint32(o.Rec[1:], 1)
	o.Str1 = []byte("Obj\x00")
	s.Objs = []Objective{o}
	s.ListA = []uint16{0x48}
	s.SyncScenario()
	raw, err := MarshalBattleSection(&s)
	if err != nil {
		t.Fatal(err)
	}
	// second string payload on disk: u16 len 10, then "Title" + zeros.
	want := append([]byte{10, 0}, append([]byte("Title"), 0, 0, 0, 0, 0)...)
	if !bytes.Contains(raw, want) {
		t.Fatal("buggy second string not found on disk")
	}
	back, err := ParseBattleSection(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw2, _ := MarshalBattleSection(back)
	if !bytes.Equal(raw, raw2) || len(back.ListA) != 1 || back.ListA[0] != 0x48 {
		t.Fatal("section 4 round-trip mismatch")
	}
}

func TestSyntheticMiscSectionsRoundTrip(t *testing.T) {
	check := func(name string, raw []byte, err error, reparse func([]byte) ([]byte, error)) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		raw2, err := reparse(raw)
		if err != nil || !bytes.Equal(raw, raw2) {
			t.Fatalf("%s: round-trip mismatch (%v)", name, err)
		}
	}
	// 3
	e := NewWorldElem(true, 2)
	w := &WorldArraySnapshot{Hdr0: 1, Hdr1: 1, Slots: []WorldSlot{
		{Live: true, Elem: e, Sub: &[WorldSubSize]byte{1}, Items: make([][WorldItemSize]byte, 2)}, {}},
		FreeList: []FreeEntry{{2, FreeListPoison}}}
	raw, err := MarshalWorldSection(w)
	check("s3", raw, err, func(b []byte) ([]byte, error) {
		v, err := ParseWorldSection(b)
		if err != nil {
			return nil, err
		}
		return MarshalWorldSection(v)
	})
	// 11
	m := &ModifyArraySnapshot{Slots: []ModifySlot{{true, 1}, {}, {true, 763}}, FreeList: []FreeEntry{{2, FreeListPoison}}}
	raw, err = MarshalModifySection(m)
	check("s11", raw, err, func(b []byte) ([]byte, error) {
		v, err := ParseModifySection(b)
		if err != nil {
			return nil, err
		}
		return MarshalModifySection(v)
	})
	// 14 with 4-byte counts
	var p Profile
	copy(p.Name[:], "Player")
	p.CharCodes = [][ProfileNameSize]byte{{'J'}}
	p.Characters = []ProfileCharacter{{Code: [ProfileNameSize]byte{'J'}, Heroes: []HeroSnapshot{{}}}}
	p.List1, p.List2, p.CommandPts = []uint16{7}, []uint16{9}, 2000
	pa := &ProfileArraySnapshot{Hdr: 1, Slots: []ProfileSlot{{Live: true, Profile: p}}}
	raw, err = MarshalProfileSection(pa)
	check("s14", raw, err, func(b []byte) ([]byte, error) {
		v, err := ParseProfileSection(b)
		if err != nil {
			return nil, err
		}
		return MarshalProfileSection(v)
	})
	if !bytes.HasSuffix(raw, []byte{0xD0, 0x07, 0, 0, 0, 0, 0, 0}) { // CP long + empty free list long
		t.Fatalf("section 14 tail not 4-byte: % x", raw[len(raw)-8:])
	}
	// 18, 19, 20
	raw, err = MarshalTerritorySection(&TerritorySnapshot{Recs: make([]Territory, 2)})
	if len(raw) != 4+2*(TerritorySize+2) {
		t.Fatalf("s18 len %d", len(raw))
	}
	check("s18", raw, err, func(b []byte) ([]byte, error) {
		v, err := ParseTerritorySection(b)
		if err != nil {
			return nil, err
		}
		return MarshalTerritorySection(v)
	})
	raw, err = MarshalTriggerSection(&TriggerSnapshot{Flag: 1, Recs: make([]Trigger, 4)})
	if len(raw) != 3+4+4*(TriggerSize+2) {
		t.Fatalf("s19 len %d", len(raw))
	}
	check("s19", raw, err, func(b []byte) ([]byte, error) {
		v, err := ParseTriggerSection(b)
		if err != nil {
			return nil, err
		}
		return MarshalTriggerSection(v)
	})
	var ms MessageSlot
	ms.Live = true
	binary.LittleEndian.PutUint16(ms.Rec[msgOffLen1:], 4)
	binary.LittleEndian.PutUint16(ms.Rec[msgOffLen2:], 2)
	ms.Text1, ms.Text2 = []byte("abcd\x00"), []byte("xy\x00")
	raw, err = MarshalMessageSection(&MessageLogSnapshot{Slots: []MessageSlot{ms, {}}, FreeList: []FreeEntry{{2, FreeListPoison}}})
	check("s20", raw, err, func(b []byte) ([]byte, error) {
		v, err := ParseMessageSection(b)
		if err != nil {
			return nil, err
		}
		return MarshalMessageSection(v)
	})
}

func TestNamesAndHeader(t *testing.T) {
	if AutoSaveFileName("", 2) != "Mission2-AutoSave.SAV" || AutoSaveDescription("", 1) != "Mission 1 Auto Save" {
		t.Fatal("autosave names")
	}
	if AutoRotationFileName(14) != "_AUTO014.SAV" || ManualSaveFileName("joan", 0) != "joan0000.SAV" {
		t.Fatal("names")
	}
	if got := NextManualSaveName("joan", func(n string) bool { return n == "joan0000.SAV" }); got != "joan0001.SAV" {
		t.Fatal(got)
	}
	h := NewHeader(time.Unix(0, 0), time.UTC, "Orléans", 1, 1)
	if h.SaveTimeUTC != filetimeEpochDelta || h.SaveNameRaw[3] != 0xE9 || h.SaveName() != "Orléans" {
		t.Fatalf("header %+v", h)
	}
	if h.GameMode != 9 || h.SysByte3B != 0x0C || h.PathPrefix != [3]byte{'S', 'A', 'V'} {
		t.Fatal("header defaults")
	}
}

func TestConfigRetailAndDefaults(t *testing.T) {
	c := DefaultConfig(3000)
	if c.ViewDistance() != 0x2001 || c.Width() != 1024 || c.ProfileName() != "Player" || c.GrassDrawDistance() != 1600 {
		t.Fatalf("defaults wrong")
	}
	if cfg, first := LoadConfig([]byte{1, 2, 3}, 3000); !first || cfg.Width() != 1024 {
		t.Fatal("size mismatch must give defaults + first run")
	}
	c.SetBindings([]KeyBinding{{B22: 1, B23: 2, U24: 3, U28: 4, U2C: 5}})
	back, first := LoadConfig(c.Marshal(), 0)
	if first || len(c.Marshal()) != 2821 || back.Bindings()[0].U2C != 5 || len(back.Bindings()) != 55 {
		t.Fatal("binding round trip")
	}
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		return
	}
	raw, err := os.ReadFile(filepath.Join(root, "CONFIG.DAT"))
	if err != nil {
		t.Skip("no CONFIG.DAT")
	}
	cfg, first := LoadConfig(raw, 0)
	if first || !bytes.Equal(cfg.Marshal(), raw) {
		t.Fatalf("retail CONFIG.DAT (%d bytes) round trip failed", len(raw))
	}
	t.Logf("CONFIG.DAT ok: %dx%d view=%d profile=%q", cfg.Width(), cfg.Height(), cfg.ViewDistance(), cfg.ProfileName())
}
