package vfs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCaseInsensitiveAndBackslashResolution(t *testing.T) {
	install := t.TempDir()
	writeFile(t, filepath.Join(install, "Resource", "pal_std.res"), []byte("PAL"))
	writeFile(t, filepath.Join(install, "Resource", "STD.SET"), []byte("STD"))
	writeFile(t, filepath.Join(install, "map", "scenario1", "S1L1.SMO"), []byte("MESH"))

	v, err := OpenDir(install)
	if err != nil {
		t.Fatalf("OpenDir: %v", err)
	}

	cases := []struct {
		query string
		want  string
	}{
		{`RESOURCE\PAL_STD.RES`, "PAL"},
		{`resource/pal_std.res`, "PAL"},
		{`\Resource\STD.set`, "STD"},
		{`MAP\SCENARIO1\s1l1.smo`, "MESH"},
	}
	for _, tc := range cases {
		got, err := v.ReadFile(tc.query)
		if err != nil {
			t.Fatalf("ReadFile(%q): %v", tc.query, err)
		}
		if string(got) != tc.want {
			t.Fatalf("ReadFile(%q) = %q, want %q", tc.query, got, tc.want)
		}
	}

	if !v.Exists(`resource\std.set`) {
		t.Fatalf("Exists returned false for existing file")
	}
	if v.Exists(`resource\does_not_exist.res`) {
		t.Fatalf("Exists returned true for missing file")
	}

	// Verify Glob matches extensions case-insensitively.
	resFiles := v.Glob(".res", ".set")
	if len(resFiles) != 2 {
		t.Fatalf("Glob(.res, .set) = %d entries (%+v), want 2", len(resFiles), resFiles)
	}
}

func TestDeterministicCaseCollisionTieBreak(t *testing.T) {
	install := t.TempDir()
	// Create two files differing only by case (Linux case-sensitive FS).
	pUpper := filepath.Join(install, "Resource", "Alpha.res")
	pLower := filepath.Join(install, "Resource", "alpha.res")
	writeFile(t, pUpper, []byte("UPPER"))
	writeFile(t, pLower, []byte("LOWER"))

	// If running on a case-insensitive filesystem, both writes hit one file; skip tie-break assertion.
	entries, err := os.ReadDir(filepath.Join(install, "Resource"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) < 2 {
		t.Skip("host filesystem is case-insensitive")
	}

	v, err := OpenDir(install)
	if err != nil {
		t.Fatal(err)
	}
	// ASCII 'A' (0x41) < 'a' (0x61), so "Resource/Alpha.res" wins deterministically.
	got, err := v.ReadFile("resource/ALPHA.RES")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "UPPER" {
		t.Fatalf("tie-break chose %q, want UPPER (lexicographically smaller path)", got)
	}
}

func TestWin1252Filenames(t *testing.T) {
	install := t.TempDir()
	// UTF-8 filename on disk, queried via either UTF-8 or raw Windows-1252 bytes.
	writeFile(t, filepath.Join(install, "Text", "Orléans.txt"), []byte("OK"))

	v, err := OpenDir(install)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := v.ReadFile("TEXT\\ORLÉANS.TXT"); err != nil || string(got) != "OK" {
		t.Fatalf("UTF-8 query failed: got=%q err=%v", got, err)
	}
	// Windows-1252 byte 0xE9 = 'é'
	win1252Query := "text\\orl\xe9ans.txt"
	if got, err := v.ReadFile(win1252Query); err != nil || string(got) != "OK" {
		t.Fatalf("Windows-1252 query failed: got=%q err=%v", got, err)
	}
}

func TestOverlaysPrecedenceAndTraversalRejected(t *testing.T) {
	install := t.TempDir()
	media := t.TempDir()
	override := t.TempDir()

	writeFile(t, filepath.Join(install, "Resource", "GAMEPLAY.RES"), []byte("INSTALL"))
	writeFile(t, filepath.Join(install, "music", "theme.wma"), []byte("WMA"))
	writeFile(t, filepath.Join(media, "music", "theme.ogg"), []byte("OGG"))
	writeFile(t, filepath.Join(override, "Resource", "GAMEPLAY.RES"), []byte("OVERRIDE"))

	v, err := New(Options{
		InstallDir:    install,
		MediaCacheDir: media,
		OverrideDir:   override,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Override beats install.
	if b, err := v.ReadFile("resource/gameplay.res"); err != nil || string(b) != "OVERRIDE" {
		t.Fatalf("override failed: %q err=%v", b, err)
	}
	if e, ok := v.Resolve("resource/gameplay.res"); !ok || e.Layer != LayerOverride {
		t.Fatalf("Resolve layer = %v, want LayerOverride", e.Layer)
	}

	// Media cache resolves converted music.
	if b, err := v.ReadFile("MUSIC\\THEME.OGG"); err != nil || string(b) != "OGG" {
		t.Fatalf("media cache failed: %q err=%v", b, err)
	}
	if e, ok := v.Resolve("music/theme.ogg"); !ok || e.Layer != LayerMediaCache {
		t.Fatalf("Resolve layer = %v, want LayerMediaCache", e.Layer)
	}

	// Path traversal must fail with fs.ErrNotExist.
	for _, bad := range []string{"../etc/passwd", `resource\..\..\secret`, "..", ""} {
		_, err := v.Open(bad)
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Open(%q) err = %v, want fs.ErrNotExist", bad, err)
		}
	}
}

func TestDefaultUserDirsXDG(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "cfg"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, "cache"))

	dirs, err := DefaultUserDirs()
	if err != nil {
		t.Fatalf("DefaultUserDirs: %v", err)
	}
	if err := dirs.Ensure(); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	for _, p := range []string{dirs.ConfigDir, dirs.SaveDir, dirs.MediaCacheDir, dirs.CacheDir} {
		st, err := os.Stat(p)
		if err != nil || !st.IsDir() {
			t.Fatalf("expected dir %q to exist (err=%v)", p, err)
		}
	}
}
