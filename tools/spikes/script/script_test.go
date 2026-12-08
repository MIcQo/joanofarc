package script

import (
	"bytes"
	"encoding/binary"
	"path/filepath"
	"sort"
	"testing"

	"joaspikes/internal/testdata"
)

// builtins reads the 407-entry built-in table from joan.exe (read-only):
// VA 0xA1A250, stride 60: {u32 id; char name[52]; u32 argClass}.
func builtins(t *testing.T) map[string]bool {
	b := testdata.Read(t, filepath.Join(testdata.Root(t), "joan.exe"))
	const off, n, stride = 0xA1A250 - 0x400000, 407, 60
	m := map[string]bool{}
	for i := 0; i < n; i++ {
		e := b[off+i*stride : off+(i+1)*stride]
		name := e[4:56]
		if j := bytes.IndexByte(name, 0); j >= 0 {
			name = name[:j]
		}
		m[string(name)] = true
	}
	return m
}

func TestSceScripts(t *testing.T) {
	bi := builtins(t)
	files := testdata.Glob(t, ".sce")
	agg := map[string]map[string]int{}
	waits, ifs, includes := 0, 0, 0
	for _, p := range files {
		st, err := Parse(testdata.Read(t, p))
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(p), err)
			continue
		}
		waits += st.Waits
		ifs += st.Ifs
		includes += len(st.Scripts)
		for k, m := range st.Calls {
			if agg[k] == nil {
				agg[k] = map[string]int{}
			}
			for n, c := range m {
				agg[k][n] += c
			}
		}
	}
	var unknown []string
	for k, m := range agg {
		if k == "ACTION" { // ACTION names live in a separate table (give_task, give_order, …)
			continue
		}
		for n := range m {
			if !bi[n] {
				unknown = append(unknown, k+":"+n)
			}
		}
	}
	sort.Strings(unknown)
	t.Logf("%d .sce files: FUNC %d distinct, DIALOG %d, CAMERA %d, ACTION %v; WAIT %d, if %d, SCRIPT includes %d",
		len(files), len(agg["FUNC"]), len(agg["DIALOG"]), len(agg["CAMERA"]), agg["ACTION"], waits, ifs, includes)
	if len(unknown) > 0 {
		t.Errorf("call names not in the built-in table: %v", unknown)
	}
}

type res38Entry struct {
	name       string
	start, end uint32
}

func parseRES38(t *testing.T, b []byte) []res38Entry {
	t.Helper()
	if len(b) < 4 {
		t.Fatal("short RES38")
	}
	n := int(binary.LittleEndian.Uint32(b[:4]))
	const stride = 38
	if n <= 0 || 4+stride*(n+1) > len(b) {
		t.Fatalf("bad RES38 count %d", n)
	}
	off := func(i int) uint32 { return binary.LittleEndian.Uint32(b[4+stride*i+34:]) }
	out := make([]res38Entry, n)
	for i := 0; i < n; i++ {
		raw := b[4+stride*i : 4+stride*i+34]
		if j := bytes.IndexByte(raw, 0); j >= 0 {
			raw = raw[:j]
		}
		out[i] = res38Entry{name: string(raw), start: off(i), end: off(i + 1)}
	}
	return out
}

func TestUnitAIScripts(t *testing.T) {
	b := testdata.Read(t, filepath.Join(testdata.Root(t), "script", "unit", "unitAI.res"))
	es := parseRES38(t, b)
	for _, e := range es {
		st, err := Parse(b[e.start:e.end])
		if err != nil {
			t.Errorf("unitAI.res/%s: %v", e.name, err)
			continue
		}
		if len(st.Calls) != 0 {
			t.Errorf("unitAI.res/%s: expected a stub (exit only), found calls %v", e.name, st.Calls)
		}
	}
	t.Logf("%d unitAI scripts parsed; all are stubs", len(es))
}
