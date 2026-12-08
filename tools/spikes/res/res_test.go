package res

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"joaspikes/internal/testdata"
)

// Every non-empty .res/.set file that is a container must satisfy the index
// invariants. Text-only .res files (dialogue *EX.res, help.res) and the small
// binary ones (CURSOR/I_CURSOR/pal_std) are expected NOT to be containers.
func TestAllContainers(t *testing.T) {
	notContainer := map[string]bool{"cursor.res": true, "i_cursor.res": true, "pal_std.res": true, "help.res": true}
	var n13, n38, other int
	for _, p := range testdata.Glob(t, ".res", ".set") {
		b := testdata.Read(t, p)
		base := strings.ToLower(filepath.Base(p))
		if len(b) == 0 {
			continue // anim_am2.res / ANIM_AM3.RES ship empty
		}
		k, es, err := Detect(b)
		switch {
		case err == nil && k == RES13:
			n13++
		case err == nil && k == RES38:
			n38++
			for _, e := range es { // payload kinds seen: text "VERSION"/"Version", "Create…", '"' scripts, RIFF WAVE
				pl := b[e.Start:e.End]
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
