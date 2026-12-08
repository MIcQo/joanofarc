package font

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"joaspikes/internal/testdata"
)

// Phase 5: glyph record = {yOffset, x1, y1, x2, y2, width = x2-x1+1, height = y2-y1+1};
// the rectangle addresses the same-named DDS atlas in int8x6\.
func TestGlyphFields(t *testing.T) {
	root := testdata.Root(t)
	tot, bad, oob := 0, 0, 0
	for _, p := range testdata.Glob(t, ".fin") {
		f, err := Parse(testdata.Read(t, p))
		if err != nil {
			t.Fatal(err)
		}
		w, h := 0, 0
		dds := filepath.Join(root, "int8x6", strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))+".dds")
		if b, err := os.ReadFile(dds); err == nil && len(b) >= 20 {
			h, w = int(binary.LittleEndian.Uint32(b[12:])), int(binary.LittleEndian.Uint32(b[16:]))
		}
		for _, g := range f.Glyphs {
			if g[1] == 0 && g[3] == 0 {
				continue // empty glyph (e.g. space): advance only
			}
			tot++
			if g[5] != g[3]-g[1]+1 || g[6] != g[4]-g[2]+1 {
				bad++
			}
			if w > 0 && (g[3] >= w || g[4] >= h) {
				oob++
			}
		}
	}
	t.Logf("%d glyphs: %d violate width/height rule, %d outside their atlas", tot, bad, oob)
	if bad != 0 || oob > 1 {
		t.Errorf("glyph rule failed (known: 1 glyph outside its atlas)")
	}
}
