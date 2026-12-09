package mapmarker

import (
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func rec(name, icon string, typ, x, y, v int32, flags bool) []byte {
	b := make([]byte, 0, 164)
	put16 := func(v uint16) { b = binary.LittleEndian.AppendUint16(b, v) }
	put32 := func(v int32) { b = binary.LittleEndian.AppendUint32(b, uint32(v)) }
	str := func(s string, n int) {
		put16(uint16(n))
		p := make([]byte, n)
		copy(p, s)
		b = append(b, p...)
	}
	str(name, 64)
	str(icon, 8)
	put32(typ)
	str("", 64)
	put32(x)
	put32(y)
	put32(v)
	put32(0)
	if flags {
		b = append(b, 1, 0)
	}
	return b
}

func TestParseSynthetic(t *testing.T) {
	d := binary.LittleEndian.AppendUint32(nil, 2)
	d = append(d, rec("fcampS1L1", "fcamp", 0, 8116, 726, 2000, true)...)
	d = append(d, rec("ecampS1L1", "e_camp", 0, 12000, 14000, 170, true)...)
	f, err := Parse(d)
	if err != nil {
		t.Fatal(err)
	}
	if f.Stride != 164 || len(f.Markers) != 2 {
		t.Fatalf("%+v", f)
	}
	m := f.Markers[0]
	if m.Name != "fcampS1L1" || m.Icon != "fcamp" || m.X != 8116 || m.Y != 726 || m.V != 2000 || !m.Pulsing() || m.Flags != [2]byte{1, 0} {
		t.Fatalf("%+v", m)
	}
	e := NewEnabled(f)
	if !e.Get("ECAMPS1L1") || !e.Set("ecampS1L1", false) || e.Get("ecampS1l1") || e.Set("nope", true) {
		t.Fatal("enable")
	}
	// Stride 162: no flags.
	d = binary.LittleEndian.AppendUint32(nil, 1)
	d = append(d, rec("e_camp", "e_camp", 0, 7413, 3505, 700, false)...)
	f, err = Parse(d)
	if err != nil || f.Stride != 162 || f.Markers[0].HasFlags || f.Markers[0].Pulsing() {
		t.Fatalf("%v %+v", err, f)
	}
	if _, err := Parse(binary.LittleEndian.AppendUint32(nil, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(append(binary.LittleEndian.AppendUint32(nil, 1), make([]byte, 100)...)); err == nil {
		t.Fatal("bad stride must fail")
	}
}

// TestParseRealMaps parses all 37 shipped files.
func TestParseRealMaps(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	n, markers := 0, 0
	err := filepath.WalkDir(filepath.Join(root, "map"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(p), ".map") {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		f, err := Parse(data)
		if err != nil {
			t.Errorf("%s: %v", p, err)
			return nil
		}
		n++
		markers += len(f.Markers)
		for _, m := range f.Markers {
			if m.Name == "" || m.Icon == "" || m.X < 0 || m.X > 16384 || m.Y < 0 || m.Y > 16384 {
				t.Errorf("%s: odd marker %+v", p, m)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != 37 {
		t.Errorf("parsed %d .map files, want 37", n)
	}
	t.Logf("%d files, %d markers", n, markers)
}
