package res

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMarshalRoundTrip(t *testing.T) {
	for _, kind := range []Kind{RES13, RES38} {
		t.Run(kind.String(), func(t *testing.T) {
			in := []RawEntry{
				{Name: "FIRST", Payload: []byte("hello world")},
				{Name: "EMPTY", Payload: nil},
				{Name: "THIRD", Payload: []byte{0x01, 0x02, 0x03, 0x04}},
			}
			raw, err := Marshal(kind, in)
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}

			c, err := Detect(raw)
			if err != nil {
				t.Fatalf("Detect: %v", err)
			}
			if c.Kind != kind {
				t.Fatalf("Detect kind = %v, want %v", c.Kind, kind)
			}
			if len(c.Entries) != len(in) {
				t.Fatalf("len(Entries) = %d, want %d", len(c.Entries), len(in))
			}

			for i, want := range in {
				got, ok, err := c.Entry(want.Name)
				if err != nil || !ok {
					t.Fatalf("Entry(%q): ok=%v err=%v", want.Name, ok, err)
				}
				if !bytes.Equal(got, want.Payload) {
					t.Fatalf("entry %d (%s): got %x, want %x", i, want.Name, got, want.Payload)
				}

				gotFold, ok, err := c.EntryFold(strings.ToLower(want.Name))
				if err != nil || !ok || !bytes.Equal(gotFold, want.Payload) {
					t.Fatalf("EntryFold(%q) failed: ok=%v err=%v", want.Name, ok, err)
				}
			}

			// Verify OpenReaderAt matches in-memory Parse.
			rc, err := OpenReaderAt(bytes.NewReader(raw), int64(len(raw)))
			if err != nil {
				t.Fatalf("OpenReaderAt: %v", err)
			}
			if rc.Kind != kind {
				t.Fatalf("OpenReaderAt kind = %v, want %v", rc.Kind, kind)
			}
			for _, want := range in {
				sr, ok := rc.EntryReader(want.Name)
				if !ok {
					t.Fatalf("EntryReader(%q) missing", want.Name)
				}
				got, err := io.ReadAll(sr)
				if err != nil {
					t.Fatalf("ReadAll(%q): %v", want.Name, err)
				}
				if !bytes.Equal(got, want.Payload) {
					t.Fatalf("SectionReader(%q) = %x, want %x", want.Name, got, want.Payload)
				}
			}
		})
	}
}

func TestTruncatedNeverPanics(t *testing.T) {
	for _, kind := range []Kind{RES13, RES38} {
		raw, err := Marshal(kind, []RawEntry{
			{Name: "A", Payload: []byte("abc")},
			{Name: "B", Payload: []byte("defgh")},
		})
		if err != nil {
			t.Fatal(err)
		}
		for n := 0; n < len(raw); n++ {
			if _, err := Parse(raw[:n], kind); err == nil {
				t.Fatalf("%v prefix len %d unexpectedly parsed", kind, n)
			}
			if _, err := OpenReaderAtKind(bytes.NewReader(raw[:n]), int64(n), kind); err == nil {
				t.Fatalf("%v ReaderAt prefix len %d unexpectedly parsed", kind, n)
			}
		}
	}
}

func FuzzDetect(f *testing.F) {
	for _, kind := range []Kind{RES13, RES38} {
		if raw, err := Marshal(kind, []RawEntry{{Name: "X", Payload: []byte("1234")}}); err == nil {
			f.Add(raw)
		}
	}
	f.Add([]byte{})
	f.Add([]byte{0xFF, 0xFF, 0xFF, 0xFF})
	f.Fuzz(func(t *testing.T, data []byte) {
		c, err := Detect(data)
		if err != nil {
			return
		}
		for _, e := range c.Entries {
			if _, err := c.Payload(e); err != nil {
				t.Fatalf("valid container failed Payload(%q): %v", e.Name, err)
			}
		}
	})
}

// TestAllContainers carries over the T1 all-files invariant suite from the
// retired res spike (docs/04-file-formats.md §2, docs/09-testing-strategy.md §3.1).
// Skips when JOA_DATA_DIR is not set.
func TestAllContainers(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set; skipping T1 data test")
	}

	notContainer := map[string]bool{
		"cursor.res":   true,
		"i_cursor.res": true,
		"pal_std.res":  true,
		"help.res":     true,
	}

	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			n := strings.ToLower(d.Name())
			if p != root && (n == "src" || n == "re") && filepath.Dir(p) == root {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(p))
		if ext == ".res" || ext == ".set" {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	var n13, n38, other int
	for _, p := range files {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		base := strings.ToLower(filepath.Base(p))
		if len(b) == 0 {
			continue // anim_am2.res / ANIM_AM3.RES ship empty
		}
		c, err := Detect(b)
		switch {
		case err == nil && c.Kind == RES13:
			n13++
		case err == nil && c.Kind == RES38:
			n38++
			for _, e := range c.Entries {
				pl, err := c.Payload(e)
				if err != nil {
					t.Errorf("%s/%s: payload error: %v", base, e.Name, err)
					continue
				}
				if len(pl) >= 4 && !(bytes.HasPrefix(pl, []byte("RIFF")) || pl[0] >= 0x20) {
					t.Errorf("%s/%s: unexpected payload prefix % x", base, e.Name, pl[:4])
				}
			}
		default:
			other++
			if !notContainer[base] && !strings.HasSuffix(base, "ex.res") {
				t.Errorf("%s: not a container: %v", p, err)
			}
		}
	}
	t.Logf("RES13=%d RES38=%d non-container=%d", n13, n38, other)
	if n13 != 3 {
		t.Errorf("expected 3 RES13 files (STD.SET, INTERFAC.SET, GAMEPLAY.RES), got %d", n13)
	}
}

func TestLookupUpperAndASCIIFold(t *testing.T) {
	c := newContainer(RES13, []Entry{{Name: "HITMACEMAN5"}, {Name: "ÉA"}})
	if _, ok := c.LookupUpper("HitMaceMan5"); !ok {
		t.Fatal("upper-cased key must match")
	}
	if _, ok := c.Lookup("HitMaceMan5"); ok {
		t.Fatal("exact lookup must be case-sensitive")
	}
	if _, ok := c.LookupFold("éa"); ok {
		t.Fatal("Unicode folding must not apply")
	}
	if _, ok := c.LookupFold("hitmaceman5"); !ok {
		t.Fatal("ASCII fold failed")
	}
}
