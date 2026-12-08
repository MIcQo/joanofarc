package font

import (
	"testing"

	"joaspikes/internal/testdata"
)

func TestFin(t *testing.T) {
	files := testdata.Glob(t, ".fin")
	for _, p := range files {
		if _, err := Parse(testdata.Read(t, p)); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	t.Logf("%d .fin files parsed", len(files))
}
