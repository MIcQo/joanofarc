// Package testdata locates the user's own game files for spike tests.
// Files are only ever opened read-only.
package testdata

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Root returns $JOA_DATA_DIR or skips the test.
func Root(t *testing.T) string {
	t.Helper()
	d := os.Getenv("JOA_DATA_DIR")
	if d == "" {
		t.Skip("JOA_DATA_DIR not set; skipping test against original game files")
	}
	return d
}

// Glob walks the game directory (excluding our own src/ tree) and returns
// files whose extension matches one of exts, case-insensitively.
func Glob(t *testing.T, exts ...string) []string {
	t.Helper()
	root := Root(t)
	want := map[string]bool{}
	for _, e := range exts {
		want[strings.ToLower(e)] = true
	}
	var out []string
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
		if want[strings.ToLower(filepath.Ext(p))] {
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Read reads a file (read-only).
func Read(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
