package movie

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"joanofarc/internal/resources/vfs"
)

// testdata/tiny.mpg: 64x48, 25 fps, 1 s of testsrc video + a 440 Hz stereo
// MP2 track, produced with the exact joa-import flags:
//
//	ffmpeg -f lavfi -i testsrc=size=64x48:rate=25:duration=1 \
//	  -f lavfi -i sine=frequency=440:sample_rate=44100:duration=1 \
//	  -f mpeg -c:v mpeg1video -pix_fmt yuv420p -bf 0 -q:v 3 \
//	  -c:a mp2 -b:a 192k -ar 44100 -ac 2 tiny.mpg
const fixture = "testdata/tiny.mpg"

func openFixture(t *testing.T) *Player {
	t.Helper()
	f, err := os.Open(fixture)
	if err != nil {
		t.Skipf("fixture %s missing (regenerate with the ffmpeg command in player_test.go): %v", fixture, err)
	}
	p, err := Open(f)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPlayerDecodesFixture(t *testing.T) {
	p := openFixture(t)
	defer p.Close()
	if w, h := p.Size(); w != 64 || h != 48 {
		t.Fatalf("size = %dx%d, want 64x48", w, h)
	}
	if !p.HasAudio() {
		t.Fatal("fixture should carry audio")
	}
	if rate, ch := p.AudioFormat(); rate != 44100 || ch != 2 {
		t.Fatalf("audio = %d Hz x %d, want 44100 x 2", rate, ch)
	}
	if p.Frame() != nil || p.Done() {
		t.Fatal("no frame and not done before the first Update")
	}

	var audio []int16
	newFrames := 0
	for i := 0; i < 400 && !p.Done(); i++ { // 400 x 10 ms, far beyond 1 s
		if p.Update(10) {
			newFrames++
			if f := p.Frame(); f == nil || f.Bounds().Dx() != 64 || f.Bounds().Dy() != 48 {
				t.Fatalf("frame %d bad: %v", newFrames, f)
			}
		}
		audio = append(audio, p.TakeAudio()...)
	}
	if !p.Done() {
		t.Fatal("movie never ended")
	}
	if newFrames < 20 || newFrames > 30 {
		t.Fatalf("decoded %d frames, want about 25", newFrames)
	}
	if got := len(audio) / 2; got < 40000 || got > 48000 {
		t.Fatalf("decoded %d audio frames, want about 44100", got)
	}
	var peak int16
	for _, s := range audio {
		if s > peak {
			peak = s
		}
	}
	if peak < 1000 {
		t.Fatalf("audio peak %d: expected the 440 Hz tone", peak)
	}
	// Frame content: testsrc is not black.
	lit := 0
	for i := 0; i < len(p.Frame().Pix); i += 4 {
		if p.Frame().Pix[i]|p.Frame().Pix[i+1]|p.Frame().Pix[i+2] != 0 {
			lit++
		}
	}
	if lit == 0 {
		t.Fatal("last frame is all black")
	}
	if p.Update(10) {
		t.Fatal("Update after the end must be a no-op")
	}
}

// The clock drives playback: a short slice of game time yields only the frames
// due by then, never more.
func TestPlayerFollowsClock(t *testing.T) {
	p := openFixture(t)
	defer p.Close()
	for i := 0; i < 20; i++ { // 200 ms -> about 5 frames at 25 fps
		p.Update(10)
	}
	if n := p.Frames(); n < 3 || n > 8 {
		t.Fatalf("after 200 ms: %d frames", n)
	}
	if p.Done() {
		t.Fatal("must not be done after 200 ms")
	}
}

func TestOpenRejectsGarbage(t *testing.T) {
	f, err := os.Open("player_test.go")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(f); err == nil {
		t.Fatal("a Go source file is not an MPEG stream")
	}
}

func TestLocateThroughVFS(t *testing.T) {
	install := t.TempDir()
	cache := t.TempDir()
	if err := os.MkdirAll(filepath.Join(install, "MOVIE"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(install, "MOVIE", "ENLIGHT.WMV"), []byte("wmv"), 0o644)
	if err := os.MkdirAll(filepath.Join(cache, "movie"), 0o755); err != nil {
		t.Fatal(err)
	}
	fx, err := os.ReadFile(fixture)
	if err != nil {
		t.Skip("fixture missing")
	}
	os.WriteFile(filepath.Join(cache, "movie", "enlight.mpg"), fx, 0o644)

	v, err := vfs.New(vfs.Options{InstallDir: install, MediaCacheDir: cache})
	if err != nil {
		t.Fatal(err)
	}
	e, ok := Locate(v, `MOVIE\ENLIGHT.WMV`)
	if !ok || e.Layer != vfs.LayerMediaCache {
		t.Fatalf("Locate = %+v %v, want media-cache hit", e, ok)
	}
	if _, ok := Locate(v, `MOVIE\INTRO.WMV`); ok {
		t.Fatal("INTRO has no converted file")
	}
	p, err := OpenOriginal(v, `MOVIE\ENLIGHT.WMV`)
	if err != nil {
		t.Fatal(err)
	}
	p.Close()
	p.Close() // idempotent
	if _, err := OpenOriginal(v, `MOVIE\INTRO.WMV`); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing movie error = %v, want ErrNotFound", err)
	}
	// Without a media cache the install's .wmv is not playable.
	v2, _ := vfs.New(vfs.Options{InstallDir: install})
	if _, ok := Locate(v2, `MOVIE\ENLIGHT.WMV`); ok {
		t.Fatal("install-only VFS must not resolve a converted movie")
	}
}
