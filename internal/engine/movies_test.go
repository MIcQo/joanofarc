package engine

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources/vfs"
)

const movieFixture = "../audio/movie/testdata/tiny.mpg"

// movieRig is an engine over a synthetic install (MOVIE\*.WMV stubs and a
// trevor.png logo) with an optional converted-movie cache.
type movieRig struct {
	eng  *Engine
	win  *platform.HeadlessWindow
	dev  *platform.FakeDevice
	logs *bytes.Buffer
}

func newMovieRig(t *testing.T, withCache bool) *movieRig {
	t.Helper()
	install, cache := t.TempDir(), t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(install, "MOVIE"), 0o755))
	must(os.MkdirAll(filepath.Join(install, "int8x6"), 0o755))
	for _, n := range []string{"ENLIGHT.WMV", "INTRO.WMV"} {
		must(os.WriteFile(filepath.Join(install, "MOVIE", n), []byte("wmv"), 0o644))
	}
	img := image.NewNRGBA(image.Rect(0, 0, 8, 4))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	img.Set(0, 0, color.NRGBA{255, 0, 0, 255})
	var pb bytes.Buffer
	must(png.Encode(&pb, img))
	must(os.WriteFile(filepath.Join(install, "int8x6", "trevor.png"), pb.Bytes(), 0o644))
	if withCache {
		fx, err := os.ReadFile(movieFixture)
		if err != nil {
			t.Skipf("movie fixture missing: %v", err)
		}
		must(os.MkdirAll(filepath.Join(cache, "movie"), 0o755))
		for _, n := range []string{"enlight.mpg", "intro.mpg"} {
			must(os.WriteFile(filepath.Join(cache, "movie", n), fx, 0o644))
		}
	}
	fsys, err := vfs.New(vfs.Options{InstallDir: install, MediaCacheDir: cache})
	if err != nil {
		t.Fatal(err)
	}
	r := &movieRig{win: platform.NewHeadlessWindow(platform.DefaultWindowConfig()), dev: platform.NewFakeDevice(), logs: &bytes.Buffer{}}
	r.eng, err = New(Options{
		Config: DefaultConfig(), FS: fsys, Window: r.win, Logger: NewLogger(r.logs, "info"),
		SimSeed: 1, CosmeticSeed: 1,
		OpenMovieAudio: func() (platform.Device, error) { return r.dev, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *movieRig) step(ms int) { r.eng.StepFrame(time.Duration(ms) * time.Millisecond) }

func (r *movieRig) key() {
	r.win.EnqueueInput(platform.InputSnapshot{Focused: true, KeysPressed: map[platform.Key]bool{platform.KeyA: true}})
	r.step(10)
}

func (r *movieRig) mm() *moviesMode { return r.eng.Modes.Handler().(*moviesMode) }

// runUntil steps 20 ms frames until cond or limit game-ms.
func (r *movieRig) runUntil(t *testing.T, limitMS int, cond func() bool) {
	t.Helper()
	for n := 0; n < limitMS/20 && !cond(); n++ {
		r.step(20)
	}
	if !cond() {
		t.Fatalf("condition not reached in %d ms (mode %v state %d)", limitMS, r.eng.Modes.Current(), r.mm().state)
	}
}

func TestMoviesSkipFlagLeavesAtOnce(t *testing.T) {
	r := newMovieRig(t, true)
	r.eng.SkipMovies = true
	r.step(20)
	if r.eng.Modes.Current() != ModeMovies {
		t.Fatalf("frame 1 mode = %v", r.eng.Modes.Current())
	}
	r.step(20)
	if r.eng.Modes.Current() != ModeMainMenu {
		t.Fatalf("frame 2 mode = %v, want main menu", r.eng.Modes.Current())
	}
	if len(r.dev.StreamStarts) != 0 {
		t.Fatal("no movie audio when skipped")
	}
}

func TestMoviesSkipFromConfig(t *testing.T) {
	var cfg Config = DefaultConfig()
	if err := ParseTOML([]byte("[engine]\nskip_movies = true\n"), &cfg); err != nil || !cfg.SkipMovies {
		t.Fatalf("skip_movies not parsed: %v %v", cfg.SkipMovies, err)
	}
	if out := string(MarshalTOML(cfg)); !strings.Contains(out, "skip_movies = true") {
		t.Fatalf("skip_movies not written:\n%s", out)
	}
}

// Without the media cache the movies fall through, but the TREVOR card still
// takes its 4001 ms (0x6D6370 state 2), then 14 -> 1 -> 3.
func TestMoviesMissingCacheFallsThrough(t *testing.T) {
	r := newMovieRig(t, false)
	r.step(10) // enter
	if r.eng.Modes.Current() != ModeMovies {
		t.Fatal("not in mode 14")
	}
	r.step(10)
	if m := r.mm(); m.state != 2 || m.player != nil {
		t.Fatalf("after first update state=%d player=%v, want logo state", m.state, m.player)
	}
	start := r.eng.Clock.GameTimeMS
	r.runUntil(t, 5000, func() bool { return r.eng.Modes.Current() == ModeReturnToMenu })
	if held := r.eng.Clock.GameTimeMS - start; held < logoHoldMS-40 || held > logoHoldMS+80 {
		t.Fatalf("logo held %d ms, want about %d", held, logoHoldMS)
	}
	r.step(10)
	if r.eng.Modes.Current() != ModeMainMenu {
		t.Fatalf("mode 1 must hop to 3, got %v", r.eng.Modes.Current())
	}
	if n := strings.Count(r.logs.String(), "run joa-import"); n != 2 {
		t.Fatalf("want one joa-import notice per movie (2), got %d:\n%s", n, r.logs.String())
	}
	// The main menu itself owns Esc (it backs out of the sub-menu); what mode 14
	// must have released is the value the menu saw when it was entered.
	if r.eng.fe.menu.prevOwns {
		t.Fatal("UIOwnsEscape must be released")
	}
}

func TestMoviesLogoFadeRamp(t *testing.T) {
	for _, c := range []struct {
		ms   int64
		want int
	}{{-5, 0}, {0, 0}, {1000, 127}, {1999, 254}, {2000, 255}, {4001, 255}} {
		if got := logoAlpha(c.ms); got != c.want {
			t.Errorf("logoAlpha(%d) = %d, want %d", c.ms, got, c.want)
		}
	}
	r := newMovieRig(t, false)
	r.step(10)
	r.step(10)
	dev := r.win.NullDevice()
	before := dev.DrawCalls
	r.step(20)
	if dev.DrawCalls <= before {
		t.Fatal("the TREVOR logo quad is not drawn in the logo state")
	}
	if r.win.LastClear != [4]float32{0, 0, 0, 1} {
		t.Fatalf("background %v, want black", r.win.LastClear)
	}
	if r.eng.Modes.Current() == ModeMovies && r.mm().logoW != 8 {
		t.Fatalf("logo texture size %dx%d", r.mm().logoW, r.mm().logoH)
	}
	// 0x6D5AE0 draws on the device whose SetGammaRamp (0x602CD0) maps every
	// presented frame: mode 14 goes through the CONFIG ramp too.
	b, ct, g := r.eng.configDat().Gamma()
	if m := r.mm(); m.scene == nil || m.scene.Ramp == nil || *m.scene.Ramp != rendering.ConfigGammaRamp(b, ct, g) {
		t.Fatal("the movie frame is not mapped through the CONFIG gamma ramp")
	}
}

func TestMoviesPlayBothThenMenu(t *testing.T) {
	r := newMovieRig(t, true)
	r.step(10)
	r.step(10)
	m := r.mm()
	if m.state != 1 || m.player == nil {
		t.Fatalf("state=%d player=%v: ENLIGHT should be playing", m.state, m.player)
	}
	if len(r.dev.StreamStarts) != 1 || r.dev.StreamStarts[0].Src != platform.MusicSource || r.dev.StreamStarts[0].Rate != 44100 || r.dev.StreamStarts[0].Channels != 2 {
		t.Fatalf("stream start = %+v", r.dev.StreamStarts)
	}
	if g := r.dev.StreamStarts[0].Params.Gain; g < 0.76 || g > 0.78 {
		t.Fatalf("movie music gain %v, want 0.77", g)
	}
	r.runUntil(t, 3000, func() bool { return r.mm().state == 2 }) // ENLIGHT (1 s) ends
	if r.dev.StreamedSamples(platform.MusicSource) != 0 && r.mm().sink != nil {
		t.Fatal("stream must be stopped between movies")
	}
	r.runUntil(t, 5000, func() bool { return r.mm().state == 3 && r.mm().player != nil }) // logo hold, then INTRO
	if len(r.dev.StreamStarts) != 2 {
		t.Fatalf("INTRO audio stream not started: %d starts", len(r.dev.StreamStarts))
	}
	r.runUntil(t, 3000, func() bool { return r.eng.Modes.Current() == ModeReturnToMenu })
	r.step(10)
	if r.eng.Modes.Current() != ModeMainMenu {
		t.Fatalf("final mode %v", r.eng.Modes.Current())
	}
	if !r.dev.Closed {
		t.Fatal("the movie audio device must be released at the end")
	}
	if r.win.NullDevice().TextureUpdates < 40 {
		t.Fatalf("only %d video frames uploaded for two 1 s movies", r.win.NullDevice().TextureUpdates)
	}
	if len(r.win.NullDevice().Textures) != 0 { // video, logo and the batch's white pixel are released on exit
		t.Fatalf("textures leaked after mode 14: %d", len(r.win.NullDevice().Textures))
	}
}

func TestMoviesSkipInput(t *testing.T) {
	r := newMovieRig(t, true)
	r.step(10)
	r.step(10)
	if r.mm().state != 1 {
		t.Fatal("ENLIGHT not playing")
	}
	r.key() // stops ENLIGHT -> INTRO at once (0x6D6130: state 1 -> 2 -> 3, TREVOR card skipped)
	if m := r.mm(); m.state != 3 || m.player == nil {
		t.Fatalf("after key: state=%d player=%v", m.state, m.player)
	}
	if len(r.dev.StreamStarts) != 2 {
		t.Fatalf("stream starts %d", len(r.dev.StreamStarts))
	}
	r.key() // stops INTRO -> mode 1 -> 3
	if r.eng.Modes.Current() == ModeMovies && r.mm().state != 4 {
		t.Fatalf("state %d after 3rd key", r.mm().state)
	}
	r.step(10)
	r.step(10)
	if r.eng.Modes.Current() != ModeMainMenu {
		t.Fatalf("mode %v, want main menu", r.eng.Modes.Current())
	}
	if r.eng.QuitRequested {
		t.Fatal("skipping must not quit")
	}
}

func TestMoviesMouseButtonSkipsAndEscDoesNotQuit(t *testing.T) {
	r := newMovieRig(t, true)
	r.step(10)
	r.step(10)
	r.win.EnqueueInput(platform.InputSnapshot{Focused: true, KeysPressed: map[platform.Key]bool{platform.KeyEscape: true}})
	r.step(10)
	if r.eng.QuitRequested {
		t.Fatal("Esc quit the engine instead of skipping the movie")
	}
	if r.mm().state != 3 {
		t.Fatalf("Esc should skip ENLIGHT and the logo, state %d", r.mm().state)
	}
	// A held button counts once (edge).
	down := platform.InputSnapshot{Focused: true, MouseDown: map[platform.MouseButton]bool{platform.MouseLeft: true}}
	r.win.EnqueueInput(down)
	r.win.EnqueueInput(down)
	r.step(10)
	r.step(10)
	// The press skips INTRO exactly once: mode 14 ends (state 4 -> mode 1 -> 3), never beyond.
	if r.eng.Modes.Current() == ModeMovies && r.mm().state != 4 {
		t.Fatalf("mouse button should skip INTRO once, state %d", r.mm().state)
	}
}

// With a running audio runtime the movie plays through its mixer at music 77
// and the configured music volume comes back afterwards (0x59B150).
func TestMoviesMusicVolumeRestored(t *testing.T) {
	r := newMovieRig(t, true)
	mix := platform.NewMixer(r.dev, true)
	mix.SetVolumes(40, 39, 100)
	r.eng.Audio = newAudioRuntime(mix, voiceTable{}, nil, nil, nil, rng.New(1), slog.Default())
	r.step(10)
	r.step(10)
	if mu, _, _ := mix.Volumes(); mu != 0x4D {
		t.Fatalf("music volume during movie = %d, want 77", mu)
	}
	r.runUntil(t, 20000, func() bool { return r.eng.Modes.Current() == ModeMainMenu })
	if mu, _, _ := mix.Volumes(); mu != 40 {
		t.Fatalf("music volume after movies = %d, want the configured 40", mu)
	}
	if r.dev.Closed {
		t.Fatal("a shared mixer's device must stay open")
	}
	if mix.Streaming() {
		t.Fatal("stream still owns the music source")
	}
}

// With the music volume at 0 the movie audio stays off (no forced 77).
func TestMoviesMutedMusicStaysMuted(t *testing.T) {
	r := newMovieRig(t, true)
	mix := platform.NewMixer(r.dev, true)
	mix.SetVolumes(0, 39, 100)
	r.eng.Audio = newAudioRuntime(mix, voiceTable{}, nil, nil, nil, rng.New(1), slog.Default())
	r.step(10)
	r.step(10)
	if mu, _, _ := mix.Volumes(); mu != 0 || mix.Streaming() {
		t.Fatalf("music %d streaming %v: a muted game must not play movie audio", mu, mix.Streaming())
	}
}

// TestMoviesVideoFrameIsDrawnWithItsTexture: every frame draw of a playing
// movie must sample the video texture holding non-black pixels, even when the
// device unbinds unit 0 on a texture upload (the real GL device did, which left
// the cached binding stale: audio but a black picture).
func TestMoviesVideoFrameIsDrawnWithItsTexture(t *testing.T) {
	r := newMovieRig(t, true)
	nd := r.win.NullDevice()
	nd.UnbindOnUpload = true
	r.step(10)
	r.step(10)
	m := r.mm()
	if m.state != 1 || m.player == nil {
		t.Fatalf("state=%d: ENLIGHT should be playing", m.state)
	}
	for i := 0; i < 20; i++ {
		r.step(33)
	}
	if m.video == nil {
		t.Fatal("no video texture created")
	}
	vid := m.video.ID()
	nd.DrawTex = nil
	for i := 0; i < 5; i++ {
		r.step(33)
	}
	n := 0
	for _, id := range nd.DrawTex {
		if id == vid {
			n++
		}
	}
	if n < 5 {
		t.Fatalf("video texture drawn %d times in 5 frames (draw textures %v)", n, nd.DrawTex)
	}
	data := nd.Textures[vid].Mips[0].Data
	nz := false
	for i := 0; i+3 < len(data); i += 4 {
		if data[i]|data[i+1]|data[i+2] != 0 {
			nz = true
			break
		}
	}
	if !nz {
		t.Fatal("uploaded video frame is all black")
	}
}

// A texture left over from a movie of another size must not swallow the next
// movie's frames (INTRO.WMV flickered after ENLIGHT.WMV).
func TestMoviesVideoTextureFollowsMovieSize(t *testing.T) {
	r := newMovieRig(t, true)
	nd := r.win.NullDevice()
	r.step(10)
	r.step(10)
	m := r.mm()
	if m.player == nil {
		t.Fatal("no movie playing")
	}
	w, h := m.player.Size()
	m.video = rendering.NewStreamTexture(m.e.Window.RenderDevice(), w+16, h+8) // stale, other size
	m.gotFrame = false
	for i := 0; i < 10 && !m.gotFrame; i++ {
		r.step(33)
	}
	if !m.gotFrame || m.video == nil {
		t.Fatal("no frame uploaded")
	}
	if tw, th := m.video.Size(); tw != w || th != h {
		t.Fatalf("texture %dx%d, movie %dx%d", tw, th, w, h)
	}
	data := nd.Textures[m.video.ID()].Mips[0].Data
	nz := false
	for i := 0; i+3 < len(data); i += 4 {
		nz = nz || data[i]|data[i+1]|data[i+2] != 0
	}
	if !nz {
		t.Fatal("frame not uploaded")
	}
}
