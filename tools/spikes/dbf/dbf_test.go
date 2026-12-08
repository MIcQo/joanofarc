package dbf

import (
	"path/filepath"
	"testing"

	"joaspikes/internal/testdata"
	"joaspikes/res"
)

// displayColumns hold human-readable text and may legitimately contain
// Windows-1252 bytes. EVERY other column of every table (both sets) is treated
// as an identifier / path / number and must be pure ASCII (doc 02 §9.2, R3.e).
var displayColumns = map[string]bool{
	"NAME": true, "ADJECTIVE": true, "DES": true, "DESC": true,
	"KEY_ACTION": true, "STRING": true,
}

func TestSetTables(t *testing.T) {
	root := testdata.Root(t)
	tails := map[int]int{}
	checkedCols, nonASCII := 0, 0
	for _, name := range []string{"Resource/STD.SET", "Resource/INTERFAC.SET"} {
		b := testdata.Read(t, filepath.Join(root, name))
		es, err := res.Parse(b, res.RES13)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, e := range es {
			payload := b[e.Start:e.End]
			tb, err := Parse(payload)
			if err != nil {
				t.Errorf("%s/%s: %v", name, e.Name, err)
				continue
			}
			if tb.Version != 3 {
				t.Errorf("%s/%s: version %d", name, e.Name, tb.Version)
			}
			if tl := tb.Tail(payload); tl != 0 && !(tl == 1 && payload[len(payload)-1] == 0x1A) {
				t.Errorf("%s/%s: %d unexpected trailing bytes", name, e.Name, tl)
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
							t.Errorf("non-ASCII byte 0x%02X in non-display column %s/%s.%s value %q", v[j], name, e.Name, f.Name, v)
						}
					}
				}
			}
		}
		t.Logf("%s: %d tables OK", name, len(es))
	}
	t.Logf("tail bytes per table (0 = none, 1 = 0x1A EOF marker): %v; non-display columns checked: %d; non-ASCII bytes: %d", tails, checkedCols, nonASCII)
}

// CURSOR.RES is a bare dBase table (not inside a container).
func TestCursorRes(t *testing.T) {
	b := testdata.Read(t, filepath.Join(testdata.Root(t), "Resource/CURSOR.RES"))
	tb, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("CURSOR.RES fields=%v rows=%d", tb.Fields, len(tb.Rows))
}

// Truncated inputs must return errors, never panic.
func TestTruncated(t *testing.T) {
	b := testdata.Read(t, filepath.Join(testdata.Root(t), "Resource/CURSOR.RES"))
	for n := 0; n < len(b); n++ {
		_, _ = Parse(b[:n])
	}
}
