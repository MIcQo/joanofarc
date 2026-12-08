package dbf

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestMarshalParseRoundTripAndWin1252(t *testing.T) {
	in := &Table{
		Version:      3,
		Year:         2003,
		Month:        11,
		Day:          24,
		LangDrv:      0x03,
		HasEOFMarker: true,
		Fields: []Field{
			{Name: "CODE", Type: 'C', Len: 12},
			{Name: "KEY_ACTION", Type: 'C', Len: 36},
			{Name: "DAMAGE", Type: 'N', Len: 6, Decimals: 0},
			{Name: "GAIN", Type: 'N', Len: 6, Decimals: 2},
			{Name: "SOUND1", Type: 'C', Len: 10},
		},
		Rows: [][]string{
			{"JOAN", "Command the Bastard of Orléans", "42", "0.75", "SWORD1"},
			{"DEL_ROW", "Joan’s Banner", "", "1.25", ""},
		},
		Deleted: []bool{false, true},
	}

	raw, err := Marshal(in)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	got, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if got.Version != 3 || got.Year != 2003 || got.Month != 11 || got.Day != 24 || got.LangDrv != 0x03 {
		t.Fatalf("header mismatch: %+v", got)
	}
	if !got.HasEOFMarker {
		t.Fatalf("expected HasEOFMarker=true")
	}
	if tl := got.Tail(raw); tl != 1 {
		t.Fatalf("Tail = %d, want 1", tl)
	}
	if len(got.Rows) != 2 {
		t.Fatalf("len(Rows) = %d, want 2", len(got.Rows))
	}

	r0 := got.Row(0)
	if r0.Deleted() {
		t.Fatalf("row 0 unexpectedly marked deleted")
	}
	if v, ok := r0.ByName("key_action"); !ok || v != "Command the Bastard of Orléans" {
		t.Fatalf("KEY_ACTION = %q (ok=%v), want UTF-8 decoded string", v, ok)
	}
	if dmg, ok, err := r0.IntByName("DAMAGE"); err != nil || !ok || dmg != 42 {
		t.Fatalf("DAMAGE = %d (ok=%v, err=%v), want 42", dmg, ok, err)
	}
	if gain, ok, err := r0.FloatByName("GAIN"); err != nil || !ok || gain != 0.75 {
		t.Fatalf("GAIN = %v (ok=%v, err=%v), want 0.75", gain, ok, err)
	}
	// Alias lookup (action table header variants SOUND vs SOUND1, S04 §4.2).
	if snd, ok := r0.ByName("SOUND", "SOUND1"); !ok || snd != "SWORD1" {
		t.Fatalf("alias SOUND/SOUND1 = %q (ok=%v), want SWORD1", snd, ok)
	}

	r1 := got.Row(1)
	if !r1.Deleted() {
		t.Fatalf("row 1 should be deleted")
	}
	if v, ok := r1.ByName("KEY_ACTION"); !ok || v != "Joan’s Banner" {
		t.Fatalf("row 1 KEY_ACTION = %q, want right single quotation mark", v)
	}
	if dmg, ok, err := r1.IntByName("DAMAGE"); err != nil || !ok || dmg != 0 {
		t.Fatalf("empty DAMAGE = %d (ok=%v, err=%v), want 0", dmg, ok, err)
	}

	// Re-marshal must be byte-exact.
	raw2, err := Marshal(got)
	if err != nil {
		t.Fatalf("re-Marshal: %v", err)
	}
	if !bytes.Equal(raw, raw2) {
		t.Fatalf("re-Marshal output differs from original bytes")
	}
}

func TestTruncatedSyntheticNeverPanics(t *testing.T) {
	raw, err := Marshal(&Table{
		Fields: []Field{
			{Name: "A", Type: 'C', Len: 4},
			{Name: "B", Type: 'N', Len: 3},
		},
		Rows: [][]string{{"hi", "7"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < len(raw); n++ {
		if _, err := Parse(raw[:n]); err == nil {
			t.Fatalf("prefix len %d unexpectedly parsed", n)
		}
	}
}

func FuzzParse(f *testing.F) {
	if raw, err := Marshal(&Table{
		Fields: []Field{{Name: "CODE", Type: 'C', Len: 8}},
		Rows:   [][]string{{"JOAN"}},
	}); err == nil {
		f.Add(raw)
	}
	f.Add([]byte{})
	f.Add(make([]byte, 64))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = Parse(data)
	})
}

// displayColumns hold human-readable text and may legitimately contain
// Windows-1252 bytes. Every other column of every table in STD.SET and
// INTERFAC.SET must be pure ASCII (doc 02 §9.2, doc 04 §3).
var displayColumns = map[string]bool{
	"NAME": true, "ADJECTIVE": true, "DES": true, "DESC": true,
	"KEY_ACTION": true, "STRING": true,
}

// parseRES13ForTest is a minimal local helper so format/dbf tests stay
// dependency-free from format/res (doc 07 §3 leaf rule).
type res13Entry struct {
	name       string
	start, end uint32
}

func parseRES13ForTest(b []byte) ([]res13Entry, error) {
	if len(b) < 2 {
		return nil, formatErr(0, "short RES13")
	}
	n := int(binary.LittleEndian.Uint16(b[:2]))
	idxEnd := 2 + 13*(n+1)
	if n <= 0 || idxEnd > len(b) {
		return nil, formatErr(0, "bad RES13 count %d", n)
	}
	off := func(i int) uint32 { return binary.LittleEndian.Uint32(b[2+13*i+9:]) }
	out := make([]res13Entry, n)
	for i := 0; i < n; i++ {
		raw := b[2+13*i : 2+13*i+9]
		if j := bytes.IndexByte(raw, 0); j >= 0 {
			raw = raw[:j]
		}
		out[i] = res13Entry{name: string(raw), start: off(i), end: off(i + 1)}
	}
	return out, nil
}

// TestSetTables carries over the T1 all-tables invariant suite from the
// retired dbf spike. Skips when JOA_DATA_DIR is not set.
func TestSetTables(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set; skipping T1 data test")
	}

	tails := map[int]int{}
	checkedCols, nonASCII := 0, 0
	for _, name := range []string{"Resource/STD.SET", "Resource/INTERFAC.SET"} {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		es, err := parseRES13ForTest(b)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, e := range es {
			payload := b[e.start:e.end]
			tb, err := Parse(payload)
			if err != nil {
				t.Errorf("%s/%s: %v", name, e.name, err)
				continue
			}
			if tb.Version != 3 {
				t.Errorf("%s/%s: version %d", name, e.name, tb.Version)
			}
			if tl := tb.Tail(payload); tl != 0 && !(tl == 1 && payload[len(payload)-1] == 0x1A) {
				t.Errorf("%s/%s: %d unexpected trailing bytes", name, e.name, tl)
			} else {
				tails[tl]++
			}
			for i, f := range tb.Fields {
				if displayColumns[f.Name] {
					continue
				}
				checkedCols++
				for _, row := range tb.Rows {
					v := row[i]
					for j := 0; j < len(v); j++ {
						if v[j] >= 0x80 {
							nonASCII++
							t.Errorf("non-ASCII byte 0x%02X in non-display column %s/%s.%s value %q", v[j], name, e.name, f.Name, v)
						}
					}
				}
			}
		}
		t.Logf("%s: %d tables OK", name, len(es))
	}
	t.Logf("tail bytes per table: %v; non-display columns checked: %d; non-ASCII: %d", tails, checkedCols, nonASCII)
}

func TestCursorRes(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set; skipping T1 data test")
	}
	b, err := os.ReadFile(filepath.Join(root, "Resource", "CURSOR.RES"))
	if err != nil {
		t.Fatal(err)
	}
	tb, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < len(b); n++ {
		_, _ = Parse(b[:n])
	}
	t.Logf("CURSOR.RES fields=%v rows=%d", tb.Fields, len(tb.Rows))
}
