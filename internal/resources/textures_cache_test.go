package resources

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	imgfmt "joanofarc/internal/format/image"
	"joanofarc/internal/resources/vfs"
)

func writeSyntheticBMP(t *testing.T, p string, r, g, b byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := imgfmt.MarshalBMP24(2, 2, []byte{
		r, g, b, 255, r, g, b, 255,
		r, g, b, 255, r, g, b, 255,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTextureQualitySearchOrderAndMasks(t *testing.T) {
	root := t.TempDir()
	// Put distinct colors in TEXTUREL (red), TEXTURE (green), TEXTUREH (blue).
	writeSyntheticBMP(t, filepath.Join(root, "TEXTUREL", "wall.bmp"), 255, 0, 0)
	writeSyntheticBMP(t, filepath.Join(root, "TEXTURE", "wall.bmp"), 0, 255, 0)
	writeSyntheticBMP(t, filepath.Join(root, "TEXTUREH", "wall.bmp"), 0, 0, 255)
	// Put a #M mask and a 20-byte truncated mesh texture name target.
	writeSyntheticBMP(t, filepath.Join(root, "int8x6", "icon.bmp"), 10, 20, 30)
	writeSyntheticBMP(t, filepath.Join(root, "int8x6", "icon#M.bmp"), 200, 200, 200)
	writeSyntheticBMP(t, filepath.Join(root, "TEXTURE", "EnglishCamp3Wall01.bmp"), 1, 2, 3)

	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		quality TextureQuality
		wantRGB [3]byte
	}{
		{QualityLow, [3]byte{255, 0, 0}},
		{QualityMedium, [3]byte{0, 255, 0}},
		{QualityHigh, [3]byte{0, 0, 255}},
	}
	for _, tc := range cases {
		loader := NewTextureLoader(fsys, tc.quality)
		tex, _, err := loader.Load("wall") // bare name without extension
		if err != nil {
			t.Fatalf("quality %d Load(wall): %v", tc.quality, err)
		}
		got := [3]byte{tex.Mips[0].Data[0], tex.Mips[0].Data[1], tex.Mips[0].Data[2]}
		if got != tc.wantRGB {
			t.Errorf("quality %d got RGB %v, want %v", tc.quality, got, tc.wantRGB)
		}
	}

	// Verify #M mask resolution and 20-byte truncated extension fallback ("...Wall01.b").
	loader := NewTextureLoader(fsys, QualityMedium)
	if maskPath, ok := loader.ResolveMaskPath("icon.bmp"); !ok || maskPath != "int8x6/icon#M.bmp" {
		t.Errorf("ResolveMaskPath(icon.bmp) = (%q, %v), want int8x6/icon#M.bmp", maskPath, ok)
	}
	if p, ok := loader.ResolvePath("EnglishCamp3Wall01.b"); !ok || p != "TEXTURE/EnglishCamp3Wall01.bmp" {
		t.Errorf("ResolvePath(truncated .b) = (%q, %v)", p, ok)
	}
}

func TestCacheAndTwoWorkerStreamer(t *testing.T) {
	cache := NewCache()
	streamer := NewStreamer(0, cache)
	defer streamer.Close()

	if streamer.Workers() != DefaultStreamWorkers {
		t.Fatalf("Workers() = %d, want %d", streamer.Workers(), DefaultStreamWorkers)
	}

	var calls atomic.Int32
	ch1, err := streamer.Submit("asset:a", func() (any, error) {
		calls.Add(1)
		time.Sleep(10 * time.Millisecond)
		return "A", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ch2, err := streamer.Submit("asset:b", func() (any, error) {
		calls.Add(1)
		return "B", nil
	})
	if err != nil {
		t.Fatal(err)
	}

	r1 := <-ch1
	r2 := <-ch2
	if r1.Err != nil || r1.Value != "A" || r2.Err != nil || r2.Value != "B" {
		t.Fatalf("unexpected stream results: %+v, %+v", r1, r2)
	}

	// Tick-boundary PollReady drains both completed items.
	ready := streamer.PollReady()
	if len(ready) != 2 {
		t.Fatalf("PollReady() len = %d, want 2", len(ready))
	}

	// Subsequent submit for cached key hits cache without re-running loader.
	ch3, err := streamer.Submit("asset:a", func() (any, error) {
		calls.Add(1)
		return "SHOULD_NOT_RUN", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	r3 := <-ch3
	if r3.Value != "A" || calls.Load() != 2 {
		t.Fatalf("cache hit failed: r3=%+v calls=%d", r3, calls.Load())
	}

	streamer.Close()
	if _, err := streamer.Submit("after-close", func() (any, error) { return nil, nil }); err != ErrStreamerClosed {
		t.Fatalf("Submit after Close err = %v, want ErrStreamerClosed", err)
	}
}

func TestMediaManifestFreshness(t *testing.T) {
	cacheDir := t.TempDir()
	srcFile := filepath.Join(t.TempDir(), "theme.wma")
	if err := os.WriteFile(srcFile, []byte("fake wma bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	size, sha, err := FingerprintFile(srcFile)
	if err != nil {
		t.Fatal(err)
	}

	outRel, kind, ok := ConvertedRelPath(`music\theme.wma`)
	if !ok || outRel != "music/theme.ogg" || kind != "audio" {
		t.Fatalf("ConvertedRelPath = (%q, %q, %v)", outRel, kind, ok)
	}

	m := NewMediaManifest()
	m.Entries["music/theme.wma"] = MediaEntry{
		SourceRelPath: "music/theme.wma",
		SourceSize:    size,
		SourceSHA256:  sha,
		OutputRelPath: outRel,
		Kind:          kind,
		Verified:      true,
	}
	if err := SaveMediaManifest(cacheDir, m); err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadMediaManifest(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	// Not fresh until output file exists on disk.
	if loaded.IsFresh(cacheDir, "music/theme.wma", size, sha) {
		t.Fatalf("expected IsFresh=false when output file is missing")
	}

	outPath := filepath.Join(cacheDir, filepath.FromSlash(outRel))
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outPath, []byte("ogg data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !loaded.IsFresh(cacheDir, "MUSIC\\THEME.WMA", size, sha) {
		t.Fatalf("expected IsFresh=true when hash, size, and output file match")
	}
	if loaded.IsFresh(cacheDir, "music/theme.wma", size+1, sha) {
		t.Fatalf("expected IsFresh=false when source size changed")
	}
}
