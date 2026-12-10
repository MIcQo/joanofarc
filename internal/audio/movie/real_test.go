package movie

import (
	"os"
	"testing"
	"time"

	"joanofarc/internal/resources/vfs"
)

// TestRealMovies decodes a few seconds of the user's converted startup movies
// when JOA_DATA_DIR and the media cache are present (skipped otherwise).
func TestRealMovies(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	dirs, err := vfs.DefaultUserDirs()
	if root == "" || err != nil {
		t.Skip("JOA_DATA_DIR not set")
	}
	v, err := vfs.New(vfs.Options{InstallDir: root, MediaCacheDir: dirs.MediaCacheDir})
	if err != nil {
		t.Skip(err)
	}
	for _, name := range []string{`MOVIE\ENLIGHT.WMV`, `MOVIE\INTRO.WMV`} {
		p, err := OpenOriginal(v, name)
		if err != nil {
			t.Skipf("%s not converted (run joa-import): %v", name, err)
		}
		w, h := p.Size()
		rate, ch := p.AudioFormat()
		t.Logf("%s: %dx%d %.2f fps, duration %v, audio %d Hz x %d", name, w, h, p.Framerate(), p.Duration(), rate, ch)
		start := time.Now()
		var samples int
		for i := 0; i < 300; i++ { // 3 s of game time
			p.Update(10)
			samples += len(p.TakeAudio())
		}
		if p.Frames() == 0 || p.Frame() == nil {
			t.Fatalf("%s: no frame decoded", name)
		}
		t.Logf("%s: %d frames, %d audio samples in 3 s, decode wall %v", name, p.Frames(), samples, time.Since(start))
		p.Close()
	}
}
