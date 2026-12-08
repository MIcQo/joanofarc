package sav

import (
	"bytes"
	"path/filepath"
	"testing"

	"joaspikes/internal/testdata"
)

func TestSavRoundTrip(t *testing.T) {
	files := testdata.Glob(t, ".sav")
	if len(files) == 0 {
		t.Skip("no .SAV files in SAVE\\")
	}
	for _, p := range files {
		b := testdata.Read(t, p)
		f, err := Parse(b)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(p), err)
			continue
		}
		out := f.Marshal()
		if !bytes.Equal(out, b) {
			t.Errorf("%s: round-trip differs (len %d vs %d)", filepath.Base(p), len(out), len(b))
		}
		typed := 0
		for i, s := range f.Sections {
			if s.Recs != nil || s.Array != nil || s.Units != nil || s.Nations != nil || s.Items != nil || s.Facilities != nil {
				typed += len(s.Raw) + len(Marker)
			}
			if s.Array != nil {
				t.Logf("  section %d: %d slots, %d live, %d free-list entries", i+1, s.Array.Slots, s.Array.Live, s.Array.Empty)
			}
		}
		t.Logf("%s: name=%q sections=%d, schema-typed bytes=%d of %d (header %d)", filepath.Base(p), f.SaveName,
			len(f.Sections), typed, len(b), 0xBD)
	}
}

func TestProfileRoundTrip(t *testing.T) {
	b := testdata.Read(t, filepath.Join(testdata.Root(t), "SAVE", "Player.dat"))
	pr, err := ParseProfile(b)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pr.Marshal(), b) {
		t.Fatal("Player.dat round-trip differs")
	}
	t.Logf("Player.dat: %d bytes, name=%q, %d character codes, %d bytes not yet typed", len(b),
		bytes.TrimRight(pr.Name, "\x00"), len(pr.Codes), len(pr.Rest))
}

func TestConfigSize(t *testing.T) {
	b := testdata.Read(t, filepath.Join(testdata.Root(t), "CONFIG.DAT"))
	if len(b) != ConfigSize {
		t.Fatalf("CONFIG.DAT is %d bytes; the game only accepts %d", len(b), ConfigSize)
	}
}

func TestUnitSection(t *testing.T) {
	for _, p := range testdata.Glob(t, ".sav") {
		f, err := Parse(testdata.Read(t, p))
		if err != nil {
			t.Fatal(err)
		}
		st, err := ParseUnits(f.Sections[12].Raw)
		if err != nil {
			t.Errorf("%s: %v (slots %d, live so far %d)", filepath.Base(p), err, st.Slots, st.Live)
			continue
		}
		t.Logf("%s: section 13 fully validated: %d slots, %d live units, 2K-run lengths K→count %v", filepath.Base(p), st.Slots, st.Live, st.K)
	}
}

func TestItemSection(t *testing.T) {
	learn := map[int]int{}
	for _, p := range testdata.Glob(t, ".sav") {
		f, err := Parse(testdata.Read(t, p))
		if err != nil {
			t.Fatal(err)
		}
		st, err := ParseItems(f.Sections[9].Raw, learn)
		if err != nil {
			t.Errorf("%s: %v (slots %d, live %d)", filepath.Base(p), err, st.Slots, st.Live)
			continue
		}
		t.Logf("%s: section 10 validated: %d slots, %d live, by class %v", filepath.Base(p), st.Slots, st.Live, st.ByClass)
	}
	for k, v := range learn {
		if ItemExtra[k] != v {
			t.Errorf("class %d: learned extra %d, ItemExtra has %d", k, v, ItemExtra[k])
		}
	}
	t.Logf("class → extra record size (−1 = base only): %v", learn)
}

func TestFacilitySection(t *testing.T) {
	for _, p := range testdata.Glob(t, ".sav") {
		f, err := Parse(testdata.Read(t, p))
		if err != nil {
			t.Fatal(err)
		}
		st := f.Sections[8].Facilities
		t.Logf("%s: section 9 validated: %d slots, %d live, by class %v", filepath.Base(p), st.Slots, st.Live, st.ByClass)
	}
	t.Logf("class → extra length (−1 = base only): %v", FacilityKinds)
}

func TestProfileFull(t *testing.T) {
	b := testdata.Read(t, filepath.Join(testdata.Root(t), "SAVE", "Player.dat"))
	st, err := ParseProfileFull(b)
	if err != nil {
		t.Fatalf("Player.dat: %v", err)
	}
	t.Logf("Player.dat %d bytes fully validated: %d characters, heroes present %v of declared %v, tail shorts %v", len(b), st.Chars, st.HeroesPer, st.Declared, st.TailShorts)
}
