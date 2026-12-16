package engine

import (
	"io/fs"
	"log/slog"
	"os"
	"strings"

	"joanofarc/internal/animation"
	"joanofarc/internal/audio"
	"joanofarc/internal/engine/rng"
	"joanofarc/internal/physics"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/ui"
)

// AudioRuntime is the engine side of M10: it owns the mixer, the SOUND-row
// player, the music/ambience directors and the per-scenario voice bank. A nil
// *AudioRuntime is silent (headless runs, captures, missing audio device) and
// every method is nil-safe.
type AudioRuntime struct {
	Sys   *audio.System
	Music *audio.Director
	Env   *audio.EnvDirector

	Std   *resources.STDSet
	Voice *resources.VoiceBank // scenario voice RES; nil when the script has none
	Bank  *resources.SoundBank

	// InMission gates the music director (missions run under ModeMainMenu in
	// the stage preview, so the engine mode cannot say it).
	InMission bool
	Scenario  int

	// FootEnvAt returns the surface state under a stage-local position (water,
	// rain, terrain texture; 0x50DB80). Nil gives the default GROUND footstep.
	FootEnvAt func(pos [3]float32) audio.FootstepEnv
	// ShooterInfo returns the shooter's unit-type Special name and the item
	// type text of its equipped bow slot (RangedSoundGate); nil = ungated.
	ShooterInfo func(rec int) (special, bowType string)

	// Sound3D is CONFIG +0x43 (DAT_00A57FFB): projectile flight sounds are
	// only started with 3D sound on (0x5133E0, 0x4FCC00).
	Sound3D bool
	// BattleR is GAMEPLAY.RES BATTLE_R (0x472EE0 -> DAT_00A39180): the range of
	// the director's "E" search around the hero (0 = the search default 1600).
	BattleR int

	// shotVoices are the throw records' ARROW slots (+0x10), keyed by shot.
	shotVoices map[*shot]audio.Voice

	loader audio.TrackLoader
	log    *slog.Logger
	// tab is the SOUND table the system plays from (code -> row id).
	tab audio.Table
}

// audioOptions are the CONFIG.DAT audio fields (+0x3A, +0x3C, +0x41, +0x43).
type audioOptions struct {
	Music, Env, SFX int
	Sound3D         bool
	SFXOff          bool // +0x40 == 0
}

func defaultAudioOptions() audioOptions {
	return audioOptions{Music: 77, Env: 39, SFX: 100, Sound3D: true}
}

// audioOptionsFrom reads the option accessors of the CONFIG.DAT image.
func audioOptionsFrom(c *savecompat.ConfigDat) audioOptions {
	return audioOptions{Music: int(c.MusicVolume()), Env: int(c.EnvVolume()), SFX: int(c.SoundVolume()), Sound3D: c.Sound3D(), SFXOff: !c.SFXEnabled()}
}

// loadAudioOptions reads CONFIG.DAT from the install directory, falling back
// to the original defaults.
func (e *Engine) loadAudioOptions() audioOptions {
	if e.FS != nil {
		if b, err := e.FS.ReadFile("CONFIG.DAT"); err == nil {
			if c, first := savecompat.LoadConfig(b, e.cpuMHz()); !first {
				return audioOptionsFrom(c)
			}
		}
	}
	return defaultAudioOptions()
}

// initAudio opens the sound bank and the output device for interactive runs.
// Failures leave the engine silent.
func (e *Engine) initAudio(std *resources.STDSet) {
	if e.FS == nil || std == nil {
		return
	}
	bank, err := resources.OpenSoundBank(e.FS)
	if err != nil {
		e.Logger.Warn("audio disabled: sound bank unavailable", "err", err)
		return
	}
	var dev platform.Device
	if d, err := platform.OpenOpenALDevice(); err == nil {
		dev = d
	} else {
		e.Logger.Warn("audio output unavailable, sounds are silent", "err", err)
		dev = &platform.NullDevice{}
	}
	e.initAudioOn(std, bank, dev)
}

// initAudioOn builds the audio runtime on dev (tests pass a counting device).
func (e *Engine) initAudioOn(std *resources.STDSet, bank *resources.SoundBank, dev platform.Device) {
	opt := e.loadAudioOptions()
	mix := platform.NewMixer(dev, opt.Sound3D)
	e.openAudioTrace(mix)
	// Music and ambience picks draw from the gameplay generator 0xA45FA8:
	// 0x4B3940 and the 0x4E6FE0 intervals call 0x590540 (i50).
	rnd := e.RNG.Sim
	a := newAudioRuntime(mix, std, std.Music, bank, nil, rnd, e.Logger)
	a.Std, a.Bank = std, bank
	mc := newMusicCache(e.FS, mix)
	a.loader = mc.load
	a.Music = audio.NewDirector(mix, std.Music, a.loader, rnd, e.Logger)
	a.Music.SetPrefetch(mc.prefetch)
	a.Sound3D = opt.Sound3D
	a.Env = audio.NewEnvDirector(mix, std.Music, a.loader, rnd, e.Logger)
	a.Sys.SetOptions(opt.Music, opt.Env, opt.SFX)
	a.Sys.SetSFXEnabled(!opt.SFXOff)
	e.Audio = a
	if e.Modes != nil {
		e.syncAudioLoading(e.Modes.Current())
	}
	e.OnDeactivate = func() { a.Sys.SetFocus(false) }
	e.OnActivate = func() { a.Sys.SetFocus(true) }
}

// syncAudioLoading sets the sound system's mode 12 gate from the game mode:
// 0x4CF0F0 returns 0 while sys+0x3A == 12 (the loading screen).
func (e *Engine) syncAudioLoading(mode Mode) {
	if e.Audio != nil && e.Audio.Sys != nil {
		e.Audio.Sys.SetLoading(mode == ModeScenarioLoad)
	}
}

// musicCache decodes MUSIC rows from their ADR-002 .ogg conversion once and
// uploads them; a missing conversion is an error (the director stays silent).
// prefetch decodes on a goroutine (the director calls it when a fade begins);
// load collects that result, or decodes in place when none is pending. Upload
// stays on the game thread; the goroutine only reads the VFS (its index is
// immutable after construction) and decodes. Decoding 44-120 s of stereo takes 70-215 ms
// (measured on the retail tracks), which the 8000 ms fade hides.
type musicCache struct {
	fsys    *vfs.FS
	mix     *platform.Mixer
	clips   map[string]platform.ClipID
	pending map[string]chan musicDecode
}

type musicDecode struct {
	pcm *resources.PCM
	err error
}

func newMusicCache(fsys *vfs.FS, mix *platform.Mixer) *musicCache {
	return &musicCache{fsys: fsys, mix: mix, clips: map[string]platform.ClipID{}, pending: map[string]chan musicDecode{}}
}

func (c *musicCache) prefetch(r resources.MusicRow) {
	if _, ok := c.clips[r.Filename]; ok {
		return
	}
	if _, ok := c.pending[r.Filename]; ok {
		return
	}
	ch := make(chan musicDecode, 1)
	c.pending[r.Filename] = ch
	go func() {
		pcm, err := resources.DecodeMusic(c.fsys, r)
		ch <- musicDecode{pcm, err}
	}()
}

func (c *musicCache) load(r resources.MusicRow) (platform.ClipID, error) {
	if id, ok := c.clips[r.Filename]; ok {
		return id, nil
	}
	var d musicDecode
	if ch, ok := c.pending[r.Filename]; ok {
		d = <-ch
	} else {
		d.pcm, d.err = resources.DecodeMusic(c.fsys, r)
	}
	// A prefetch for another row (the desired type changed during the fade)
	// is dropped so its PCM is not kept; its goroutine ends on the buffered
	// channel.
	clear(c.pending)
	if d.err != nil {
		return 0, d.err
	}
	id, err := c.mix.Upload(platform.PCMClip{Samples: d.pcm.Samples, Channels: d.pcm.Channels, Rate: d.pcm.SampleRate})
	if err != nil {
		return 0, err
	}
	c.clips[r.Filename] = id
	return id, nil
}

// newAudioRuntime assembles the runtime over mix (tests pass a fake device).
func newAudioRuntime(mix *platform.Mixer, tab audio.Table, rows []resources.MusicRow, bank audio.PCMSource, load audio.TrackLoader, rnd *rng.LCG, log *slog.Logger) *AudioRuntime {
	if load == nil {
		load = func(resources.MusicRow) (platform.ClipID, error) { return 0, fs.ErrNotExist }
	}
	return &AudioRuntime{
		Sys:    audio.New(audio.Config{Mixer: mix, Table: tab, Bank: bank, Log: log}),
		Music:  audio.NewDirector(mix, rows, load, rnd, log),
		Env:    audio.NewEnvDirector(mix, rows, load, rnd, log),
		loader: load, log: log, tab: tab,
		Sound3D: true, // CONFIG.DAT default (+0x43 = 1)
	}
}

// footEnv is the terrain state for footstep names at pos (i19 Q1.18).
func (a *AudioRuntime) footEnv(pos [3]float32) audio.FootstepEnv {
	if a == nil || a.FootEnvAt == nil {
		return audio.FootstepEnv{}
	}
	return a.FootEnvAt(pos)
}

// actionSounds posts the SOUND/SOUND2 columns of a unit's action row at the
// unit position (0x50DB80 via 0x501190 on action start). footstepsOnly posts
// just the SOUND_TIME == -1 columns (per-frame locomotion).
func (a *AudioRuntime) actionSounds(rec int, pos [3]float32, act *animation.Action, footstepsOnly bool) {
	if a == nil || act == nil {
		return
	}
	for i, s := range [...]struct {
		code  string
		delay int
	}{{act.Row.Sound1, act.Row.SoundTime1}, {act.Row.Sound2, act.Row.SoundTime2}} {
		if footstepsOnly && s.delay != -1 {
			continue
		}
		as := audio.ActionSound{Unit: int16(rec), Pos: pos, Code: s.code, DelayMs: s.delay, Env: a.footEnv(pos)}
		// 0x33/0x38 are the SHTOUT / SHTOUTH movements [C: 0x415820 l.279-306; name to id].
		if mv := strings.ToUpper(strings.TrimSpace(act.Row.Movement)); (mv == "SHTOUT" || mv == "SHTOUTH") && a.ShooterInfo != nil {
			special, bow := a.ShooterInfo(rec)
			as.Gated, as.Pass = true, audio.RangedSoundGate(special, bow, i == 1)
		}
		a.Sys.PostActionSound(as)
	}
}

// playCodeAt plays a SOUND_CODE at a stage-local position (0x494810 / 0x4950A0).
func (a *AudioRuntime) playCodeAt(code string, pos [3]float32) {
	if a != nil && a.Sys != nil {
		a.Sys.PlayCodeAt(code, pos)
	}
}

// playCode plays a 2D UI / cue sound by SOUND_CODE (menu slides, ending cues).
func (a *AudioRuntime) playCode(code string) {
	if a != nil && a.Sys != nil {
		a.Sys.PlayCode(code)
	}
}

// codePlaying is 0x473140: the SOUND_CODE's sound id (0 = unknown) is held
// by one of the 12 SFX slots that is not stopped [C i42 2]. PlayCode stores
// the row id as the slot's sound id.
func (a *AudioRuntime) codePlaying(code string) bool {
	if a == nil || a.Sys == nil || a.tab == nil {
		return false
	}
	row, ok := a.tab.SoundByCode(code)
	if !ok || row.ID == 0 {
		return false
	}
	for slot := 1; slot <= platform.SFXSlots; slot++ {
		if a.Sys.VoicePlaying(audio.Voice{Slot: slot, ID: row.ID}) {
			return true
		}
	}
	return false
}

// stopCode is 0x4CECD0 on the SOUND_CODE's sound id: the first of the 12 SFX
// slots that holds the id and is not stopped is stopped; id 0 does nothing.
func (a *AudioRuntime) stopCode(code string) {
	if a == nil || a.Sys == nil || a.tab == nil {
		return
	}
	row, ok := a.tab.SoundByCode(code)
	if !ok || row.ID == 0 {
		return
	}
	for slot := 1; slot <= platform.SFXSlots; slot++ {
		if v := (audio.Voice{Slot: slot, ID: row.ID}); a.Sys.VoicePlaying(v) {
			a.Sys.StopVoice(v)
			return
		}
	}
}

// Advance steps the sound system (event queue, slot reaping) by dtMs.
func (a *AudioRuntime) Advance(dtMs int) {
	if a == nil {
		return
	}
	a.Sys.Advance(dtMs)
}

// Update is the per-frame audio step for a play session: the listener follows
// the camera, the music and ambience directors read the situation, and the
// event queue advances by dtMs.
func (a *AudioRuntime) Update(dtMs int, cam audioCamera, sit audio.Situation, env audio.EnvSituation) {
	if a == nil {
		return
	}
	a.Sys.SetCamera(cam.Target, cam.Dist, cam.Yaw, cam.Pitch)
	sit.Enabled = a.InMission || sit.Menu
	a.Music.Update(dtMs, sit)
	env.Active = a.InMission
	a.Env.Update(dtMs, env)
	a.Sys.Advance(dtMs)
}

// audioCamera is the 10-dword camera block fields the listener reads (0x5A0110).
type audioCamera struct {
	Target     [3]float32
	Dist       float32
	Yaw, Pitch float32 // radians
}

// Close stops all sound and releases the device and the banks.
func (a *AudioRuntime) Close() {
	if a == nil {
		return
	}
	if a.Voice != nil {
		a.Voice.Close()
		a.Voice = nil
	}
	a.Sys.Close()
	if a.Bank != nil {
		a.Bank.Close()
		a.Bank = nil
	}
}

// gameOverMusic switches the director to the game over track (type 6) at once;
// the world is paused behind the game over screen, so the per-frame update no
// longer runs.
func (a *AudioRuntime) gameOverMusic(scenario int) {
	if a == nil {
		return
	}
	a.Music.Update(0, audio.Situation{Enabled: a.InMission, Outcome: 2, Scenario: scenario})
	a.Sys.Advance(0)
}

// ensureAudio opens the audio runtime for an interactive run that has none yet
// (the front end: the original's sound system is up before the menu, which
// plays the menu track and the UI cues). Headless runs and captures stay
// silent.
func (e *Engine) ensureAudio() {
	if e.Audio != nil || e.FS == nil {
		return
	}
	if e.fe != nil && (e.fe.base.Headless || e.fe.base.CaptureOut != "") {
		return
	}
	// Engines built without Boot (tests) have no base options: a headless
	// window never opens the output device.
	if _, headless := e.Window.(*platform.HeadlessWindow); headless || e.Window == nil {
		return
	}
	if std, err := resources.LoadSTDSet(e.FS); err == nil {
		e.initAudio(std)
	}
}

// menuTick is the director step of the front-end modes (0x4E6FE0 in game
// modes 0, 1, 3 and 15): the menu track (type 3) plays, the three ambience
// channels stop (0x5861A0), and the sound system advances so finished UI cue
// slots are reaped.
func (a *AudioRuntime) menuTick(dtMs int) {
	if a == nil {
		return
	}
	a.InMission = false
	a.Music.Update(dtMs, audio.Situation{Enabled: true, Menu: true})
	a.Env.Update(dtMs, audio.EnvSituation{})
	a.Sys.Advance(dtMs)
}

// leaveMission is the audio side of closing a mission: music and ambience
// stop once (game mode 12 stops the director, 0x4E6FE0) and every projectile
// loop still held by a throw record is released.
func (a *AudioRuntime) leaveMission() {
	if a == nil {
		return
	}
	a.InMission = false
	a.Music.Update(0, audio.Situation{})
	a.Env.Update(0, audio.EnvSituation{})
	a.stopShotSounds()
}

// startShotSound is the family-0 launch play of 0x5133E0: with 3D sound on,
// "ARROW" (a looping row) starts at the launch point in a free slot (no
// stealing) and its handle is kept with the shot.
func (a *AudioRuntime) startShotSound(sh *shot, pos [3]float32) {
	if a == nil || !a.Sound3D || sh == nil {
		return
	}
	if v, ok := a.Sys.StartProjectileSound("ARROW", pos); ok {
		if a.shotVoices == nil {
			a.shotVoices = map[*shot]audio.Voice{}
		}
		a.shotVoices[sh] = v
	}
}

// syncShotSounds runs once per tick after the projectile step. Families 1
// (PROJ) and 2 (EXPL) retry "ARROW" while they hold no slot and move their
// slot with the projectile (0x4FCC00); family 0 keeps its launch position.
// A shot that is gone or dead releases its slot (0x4551F0 -> 0x4CEA40), so a
// volley holds at most one slot per arrow in flight and none after impact.
func (a *AudioRuntime) syncShotSounds(shots []*shot) {
	if a == nil {
		return
	}
	live := make(map[*shot]bool, len(shots))
	for _, sh := range shots {
		if sh == nil || sh.dead || sh.noBody {
			continue // restored record: only the launch 0x5133E0 starts the voice (0x494810)
		}
		live[sh] = true
		if sh.fam != physics.FamPROJ && sh.fam != physics.FamEXPL {
			continue
		}
		if v, ok := a.shotVoices[sh]; ok {
			a.Sys.MoveProjectileSound(v, sh.pr.Pos)
		} else {
			a.startShotSound(sh, sh.pr.Pos)
		}
	}
	for sh, v := range a.shotVoices {
		if !live[sh] {
			a.Sys.StopProjectileSound(v)
			delete(a.shotVoices, sh)
		}
	}
}

// stopShotSounds releases every projectile slot.
func (a *AudioRuntime) stopShotSounds() {
	if a == nil {
		return
	}
	for sh, v := range a.shotVoices {
		a.Sys.StopProjectileSound(v)
		delete(a.shotVoices, sh)
	}
}

// ShotVoices is the number of projectile slots held (tests).
func (a *AudioRuntime) ShotVoices() int {
	if a == nil {
		return 0
	}
	return len(a.shotVoices)
}

// optionPageCues are the cues of the options page switcher 0x73CC00 and the
// main-page handler 0x73D830: opening a sub page from the main page plays
// IF_SETTING_BUTTON_CLICK; every switch plays BUTTON_SLIDE_MANY from the
// leaving page (the main page itself and the leave helpers 0x74C2E0, 0x7420E0,
// 0x7480E0, 0x7433D0, 0x748830); closing (target 6) plays it once more.
func (a *AudioRuntime) optionPageCues(prev, next int, closed bool) {
	if a == nil || (prev == next && !closed) {
		return
	}
	if prev == ui.OptMain && next != ui.OptMain && !closed {
		a.playCode("IF_SETTING_BUTTON_CLICK")
	}
	a.playCode("BUTTON_SLIDE_MANY")
	if closed {
		a.playCode("BUTTON_SLIDE_MANY")
	}
}

// openAudioTrace attaches the -audio-trace timeline writer to mix: every
// start and stop of a source with the game clock, sound row, source type and
// distance gain (platform.AudioTracer; compared by joa-tools audiotrace).
func (e *Engine) openAudioTrace(mix *platform.Mixer) {
	if e.audioTracePath == "" {
		return
	}
	e.closeAudioTrace()
	f, err := os.Create(e.audioTracePath)
	if err != nil {
		e.Logger.Warn("audio trace disabled", "err", err)
		return
	}
	e.audioTraceFile = f
	e.audioTrace = platform.NewAudioTracer(f, func() int64 { return e.Clock.GameTimeMS })
	mix.SetTrace(e.audioTrace)
}

func (e *Engine) closeAudioTrace() {
	if e.audioTraceFile == nil {
		return
	}
	if err := e.audioTrace.Flush(); err != nil {
		e.Logger.Warn("audio trace", "err", err)
	}
	e.audioTraceFile.Close()
	e.audioTrace, e.audioTraceFile = nil, nil
}
