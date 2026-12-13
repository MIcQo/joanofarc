package engine

import (
	"errors"
	"image"

	"joanofarc/internal/audio/movie"
	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
)

// Mode 14 (logo / intro movies) [C ui-flow-audit 1.2; 0x6D61D0 enter, 0x6D6230
// exit, 0x6D6370 update, 0x6D5AE0 render, 0x6D6130 skip]:
//
//	state 1  MOVIE\ENLIGHT.WMV (skipped when the file is missing)
//	state 2  black + TREVOR logo at (256,320), alpha 0..255 over 2000 ms, held
//	         4001 ms on the game clock (drawn even when no movie played)
//	state 3  MOVIE\INTRO.WMV
//	state 4  setter(1): mode 1 -> mode 3
//
// The WMV files are not decodable here (ADR-002): the movie played is the
// joa-import conversion MOVIE/<name>.mpg resolved through the VFS (override >
// media cache). A missing conversion falls through like the original's
// FindFirstFile miss: the state advances and one notice points to joa-import.
const (
	movieMusicVolume = 0x4D // 0x59B150(0x4D) while a movie plays
	logoHoldMS       = 4001 // DAT_00A500B2 - +0xB < 0xFA1
	logoRampMS       = 2000 // alpha = min(255, dt*255/2000)
	logoX, logoY     = 0x100, 0x140
	movieLayer       = 10 // 0x6332B0 layer; the 2D batch draws in queue order
	movieNameLogo    = "TREVOR"
)

// movieFiles are the files read by state 1 and state 3 (the original's table
// also holds an unused TREVOR.WMV slot between them, so its index is state-1).
var movieFiles = [...]string{`MOVIE\ENLIGHT.WMV`, `MOVIE\INTRO.WMV`}

// moviesMode is the mode 14 handler.
type moviesMode struct {
	e *Engine

	state int   // +8
	stamp int64 // +0xB, game-clock ms

	player *movie.Player
	sink   *movieSink

	// GPU side, created on first use.
	// scene holds the 2D batch, state and shader caches; its FlushUI maps
	// the frame through the CONFIG gamma ramp (ramp).
	scene    *rendering.Scene
	ramp     rendering.GammaRamp
	video    *rendering.StreamTexture
	logo     platform.TextureID
	logoW    int
	logoH    int
	gotFrame bool

	prevMouse bool
	prevOwns  bool // Engine.UIOwnsEscape before this mode took it
	notified  map[string]bool
}

// movieSink is the audio side: the mixer the movie sound streams through and
// the volumes to put back.
type movieSink struct {
	mix       *platform.Mixer
	own       bool // the sink opened the device and closes it on exit
	prevMusic int
}

// skipMovies reports whether mode 14 leaves at once (tests, no game data).
func (e *Engine) skipMovies() bool {
	return e.SkipMovies || e.FS == nil
}

func (e *Engine) registerMovieModes() {
	m := &moviesMode{e: e, notified: map[string]bool{}}
	e.Modes.Register(ModeMovies, m)
	// Mode 1 has no enter, exit or render handler; its one input pass
	// requests mode 3 [C 0x47B7C0], so it lasts exactly one frame.
	e.Modes.Register(ModeReturnToMenu, ModeFuncs{
		OnRender: func(w platform.Window) { w.Clear(0, 0, 0, 1) },
		OnInput:  func(platform.InputSnapshot) { e.Modes.Request(ModeMainMenu) },
	})
}

func (m *moviesMode) Enter(Mode) {
	e := m.e
	if e.skipMovies() {
		e.Logger.Info("mode 14 (movies): skipped")
		e.Modes.Request(ModeMainMenu)
		m.state = 4
		return
	}
	m.state, m.stamp, m.gotFrame = 0, e.Clock.GameTimeMS, false
	m.prevMouse = false
	m.sink = nil
	// Any key skips, Esc included: it must not quit the engine meanwhile.
	m.prevOwns, e.UIOwnsEscape = e.UIOwnsEscape, true
	m.loadLogo()
}

func (m *moviesMode) Exit(Mode) {
	e := m.e
	m.stopMovie()
	m.releaseGPU()
	if m.sink != nil {
		m.sink.release()
		m.sink = nil
	}
	if !e.skipMovies() {
		e.UIOwnsEscape = m.prevOwns
	}
}

// loadLogo is 0x6D62A0: the static texture "TREVOR" (int8x6\trevor.dds).
// The original resolves it through the run-time texture catalogue (0x6051C0,
// search paths 0x605540); the only TREVOR asset shipped is the loose
// int8x6\trevor.dds [S i57 row 29].
func (m *moviesMode) loadLogo() {
	e := m.e
	m.logo, m.logoW, m.logoH = 0, 0, 0
	dev := e.Window.RenderDevice()
	if dev == nil {
		return
	}
	tex, _, err := resources.NewTextureLoader(e.FS, resources.QualityHigh).Load(movieNameLogo, "INT8X6")
	if err != nil {
		e.Logger.Warn("mode 14: logo texture unavailable", "err", err)
		return
	}
	rgba, err := tex.RGBA()
	if err != nil {
		e.Logger.Warn("mode 14: logo texture undecodable", "err", err)
		return
	}
	m.ensureBatch(dev)
	w, h := rgba.Bounds().Dx(), rgba.Bounds().Dy()
	m.logo = dev.CreateTexture2D(platform.TextureUpload{
		Width: w, Height: h, Format: platform.TexRGBA8, ClampToEdge: true,
		Mips: []platform.TextureMip{{Width: w, Height: h, Data: packedPix(rgba)}},
	})
	m.logoW, m.logoH = w, h
}

func packedPix(img *image.RGBA) []byte {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if img.Stride == w*4 {
		return img.Pix[:w*h*4]
	}
	out := make([]byte, 0, w*h*4)
	for y := 0; y < h; y++ {
		out = append(out, img.Pix[y*img.Stride:y*img.Stride+w*4]...)
	}
	return out
}

func (m *moviesMode) ensureBatch(dev platform.RenderDevice) {
	if m.scene == nil {
		m.scene = rendering.NewScene(dev)
	}
}

func (m *moviesMode) releaseGPU() {
	dev := m.e.Window.RenderDevice()
	if m.video != nil {
		m.video.Close()
		m.video = nil
	}
	if dev != nil && m.logo != 0 {
		dev.DeleteTexture(m.logo)
	}
	m.logo = 0
	if m.scene != nil {
		m.scene.Close()
	}
	m.scene = nil
}

// Input is 0x6D6130: any key, or a mouse button, stops the current movie and
// advances the state (the logo state is passed straight through).
func (m *moviesMode) Input(in platform.InputSnapshot) {
	if m.e.skipMovies() || m.state < 1 || m.state >= 4 {
		return
	}
	mouse := false
	for _, down := range in.MouseDown {
		mouse = mouse || down
	}
	pressed := false
	for _, down := range in.KeysPressed {
		pressed = pressed || down
	}
	if pressed || (mouse && !m.prevMouse) {
		m.skip()
	}
	m.prevMouse = mouse
}

func (m *moviesMode) skip() {
	now := m.e.Clock.GameTimeMS
	m.stopMovie()
	switch m.state {
	case 1: // 0x6D6130: state++, and a new state 2 is bumped to 3 (the TREVOR card is skipped too)
		m.state, m.stamp = 3, now
	case 2:
		m.state = 3
	case 3:
		m.state = 4
	}
	m.advance(now)
}

func (m *moviesMode) Update(dtMS int64, _ platform.InputSnapshot) {
	if m.e.skipMovies() {
		return
	}
	now := m.e.Clock.GameTimeMS
	if m.player != nil {
		dt := dtMS
		if m.e.OriginalLoop {
			dt = m.e.Clock.ScaledDeltaMS // the game clock drives the decoder
		}
		if m.player.Update(dt) {
			m.uploadFrame()
		}
		m.pumpAudio()
		if m.player.Done() { // status 3/4 of 0x685A80: stop, state++, stamp
			m.stopMovie()
			m.state++
			m.stamp = now
		}
	}
	m.advance(now)
}

// advance is the while (state < 4) loop of 0x6D6370.
func (m *moviesMode) advance(now int64) {
	for m.state < 4 {
		switch m.state {
		case 0:
			m.state = 1
		case 1, 3:
			if m.player != nil {
				return // playing
			}
			if m.startMovie(movieFiles[m.state/2]) {
				return
			}
			m.stamp = now // missing: falls through
			m.state++
		case 2:
			if now-m.stamp < logoHoldMS {
				return
			}
			m.state = 3
		}
	}
	m.e.Modes.Request(ModeReturnToMenu)
}

// startMovie is 0x684650 for one table entry; false when the file is not there.
func (m *moviesMode) startMovie(orig string) bool {
	e := m.e
	p, err := movie.OpenOriginal(e.FS, orig)
	if err != nil {
		m.notifyMissing(orig, err)
		return false
	}
	m.player = p
	m.gotFrame = false
	if p.HasAudio() {
		m.openSink(p)
	}
	return true
}

func (m *moviesMode) notifyMissing(orig string, err error) {
	if m.notified[orig] {
		return
	}
	m.notified[orig] = true
	e := m.e
	if errors.Is(err, movie.ErrNotFound) {
		if e.FS != nil && e.FS.Exists(orig) {
			e.Logger.Info("movie not played: no converted copy in the media cache; run joa-import to convert MOVIE\\*.WMV", "movie", orig, "media_cache", e.FS.MediaCacheDir())
		} else {
			e.Logger.Info("movie not in the install, skipped", "movie", orig)
		}
		return
	}
	e.Logger.Warn("movie not played: cannot decode converted copy (re-run joa-import)", "movie", orig, "err", err)
}

// movieAudioMixer returns the mixer the movie sound plays through and whether
// this call opened its device.
func (e *Engine) movieAudioMixer() (*platform.Mixer, bool) {
	if e.Audio != nil && e.Audio.Sys != nil {
		return e.Audio.Sys.Mixer(), false
	}
	open := e.OpenMovieAudio
	if open == nil {
		open = platform.OpenOpenALDevice
	}
	dev, err := open()
	if err != nil || dev == nil {
		e.Logger.Warn("movie audio output unavailable, playing silent", "err", err)
		dev = &platform.NullDevice{}
	}
	opt := e.loadAudioOptions()
	mix := platform.NewMixer(dev, opt.Sound3D)
	mix.SetVolumes(opt.Music, opt.Env, opt.SFX)
	return mix, true
}

// openSink opens the stream and forces the music volume to 0x4D.
func (m *moviesMode) openSink(p *movie.Player) {
	if m.sink == nil {
		mix, own := m.e.movieAudioMixer()
		music, _, _ := mix.Volumes()
		m.sink = &movieSink{mix: mix, own: own, prevMusic: music}
	}
	if m.sink.prevMusic == 0 {
		// i15 Q3: the movie audio only starts while the music source is on
		// (volume != 0); the 77 gain is never forced over a muted setting.
		return
	}
	rate, ch := p.AudioFormat()
	mix := m.sink.mix
	_, env, sfx := mix.Volumes()
	mix.SetVolumes(movieMusicVolume, env, sfx)
	mix.StopMusic()
	mix.PlayStream(ch, uint32(rate))
}

func (m *moviesMode) pumpAudio() {
	if m.sink == nil || m.player == nil {
		return
	}
	s := m.player.TakeAudio()
	if m.sink.prevMusic == 0 {
		s = nil // muted: the samples are dropped
	}
	if len(s) > 0 {
		if err := m.sink.mix.QueueStream(s); err != nil {
			m.e.Logger.Warn("movie audio queue failed", "err", err)
		}
	}
	m.sink.mix.Update()
}

// release ends the stream and puts the configured music volume back (0x6D6230
// restores DAT_00A57FF2).
func (s *movieSink) release() {
	s.mix.StopStream()
	_, env, sfx := s.mix.Volumes()
	s.mix.SetVolumes(s.prevMusic, env, sfx)
	if s.own {
		s.mix.Close()
	}
}

// stopMovie is 0x686160.
func (m *moviesMode) stopMovie() {
	if m.player != nil {
		m.player.Close()
		m.player = nil
	}
	m.gotFrame = false
	// The next movie may have another size (ENLIGHT vs INTRO): a kept texture
	// would silently drop its larger/smaller frames (only a flicker of the
	// stale black/old picture).
	if m.video != nil {
		m.video.Close()
		m.video = nil
	}
	if m.sink != nil {
		m.sink.mix.StopStream()
	}
}

func (m *moviesMode) uploadFrame() {
	dev := m.e.Window.RenderDevice()
	f := m.player.Frame()
	if dev == nil || f == nil {
		return
	}
	w, h := m.player.Size()
	if vw, vh := 0, 0; m.video != nil {
		if vw, vh = m.video.Size(); vw != w || vh != h {
			m.video.Close()
			m.video = nil
		}
	}
	if m.video == nil {
		m.video = rendering.NewStreamTexture(dev, w, h)
	}
	if m.video != nil {
		m.video.Update(packedPix(f))
		// A texture upload may rebind unit 0 behind the cache's back (the
		// black-video bug on the GL device): forget the cached bindings.
		if m.scene != nil {
			m.scene.State.Reset()
		}
		m.gotFrame = true
	}
}

// Render is 0x6D5AE0: black; the centered movie frame while one plays; the
// fading TREVOR logo in state 2. The frame goes through the CONFIG gamma
// ramp: 0x6D5AE0 draws with the UI primitives 0x6332B0 / 0x632A70 on the
// D3D device whose SetGammaRamp (0x602CD0) maps every presented frame, and
// no movie path resets the ramp (0x602CD0 callers, i49) [C].
func (m *moviesMode) Render(w platform.Window) {
	w.Clear(0, 0, 0, 1)
	dev := w.RenderDevice()
	if dev == nil || m.e.skipMovies() {
		return
	}
	m.ensureBatch(dev)
	batch := m.scene.UI2D
	switch m.state {
	case 1, 3:
		if m.player != nil && m.video != nil && m.gotFrame {
			vw, vh := m.player.Size()
			x, y, dw, dh := rendering.FitRect(float32(vw), float32(vh), rendering.VirtualWidth, rendering.VirtualHeight)
			batch.DrawQuad(x, y, dw, dh, 0, 0, 1, 1, [4]float32{1, 1, 1, 1}, m.video.ID())
		}
	case 2:
		if m.logo != 0 {
			a := float32(logoAlpha(m.e.Clock.GameTimeMS-m.stamp)) / 255
			batch.DrawQuad(logoX, logoY, float32(m.logoW), float32(m.logoH), 0, 0, 1, 1, [4]float32{1, 1, 1, a}, m.logo)
		}
	}
	fw, fh := w.FramebufferSize()
	b, ct, g := m.e.configDat().Gamma()
	m.ramp = rendering.ConfigGammaRamp(b, ct, g)
	m.scene.Ramp = &m.ramp
	if _, err := m.scene.FlushUI(fw, fh, m.e.Rules.WidescreenUI); err != nil {
		m.e.Logger.Warn("mode 14 render failed", "err", err)
	}
}

// logoAlpha is min(255, (now - t0) * 255 / 2000).
func logoAlpha(elapsedMS int64) int {
	if elapsedMS <= 0 {
		return 0
	}
	if elapsedMS >= logoRampMS {
		return 255
	}
	return int(elapsedMS * 255 / logoRampMS)
}
