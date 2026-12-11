package engine

import (
	"io/fs"
	"log/slog"
	"strings"

	"joanofarc/internal/animation"
	"joanofarc/internal/audio"
	"joanofarc/internal/engine/rng"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/savecompat"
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

	loader audio.TrackLoader
	log    *slog.Logger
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
			if c, first := savecompat.LoadConfig(b, 0); !first {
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
	// Music and ambience picks use their own stream so they never shift the
	// simulation or cosmetic sequences [H].
	rnd := rng.New(e.RNG.Cosmetic.Seed() ^ 0x4D555349)
	a := newAudioRuntime(mix, std, std.Music, bank, nil, rnd, e.Logger)
	a.Std, a.Bank = std, bank
	a.loader = musicLoader(e.FS, mix, e.Logger)
	a.Music = audio.NewDirector(mix, std.Music, a.loader, rnd, e.Logger)
	a.Env = audio.NewEnvDirector(mix, std.Music, a.loader, rnd, e.Logger)
	a.Sys.SetOptions(opt.Music, opt.Env, opt.SFX)
	a.Sys.SetSFXEnabled(!opt.SFXOff)
	e.Audio = a
	e.OnDeactivate = func() { a.Sys.SetFocus(false) }
	e.OnActivate = func() { a.Sys.SetFocus(true) }
}

// musicLoader decodes a MUSIC row from its ADR-002 .ogg conversion once and
// uploads it; a missing conversion is an error (the director stays silent).
func musicLoader(fsys *vfs.FS, mix *platform.Mixer, log *slog.Logger) audio.TrackLoader {
	clips := map[string]platform.ClipID{}
	return func(r resources.MusicRow) (platform.ClipID, error) {
		if id, ok := clips[r.Filename]; ok {
			return id, nil
		}
		pcm, err := resources.DecodeMusic(fsys, r)
		if err != nil {
			return 0, err
		}
		id, err := mix.Upload(platform.PCMClip{Samples: pcm.Samples, Channels: pcm.Channels, Rate: pcm.SampleRate})
		if err != nil {
			return 0, err
		}
		clips[r.Filename] = id
		return id, nil
	}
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
		loader: load, log: log,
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
		// 0x33/0x38 are the SHTOUT / SHTOUTH movements [H: name to id].
		if mv := strings.ToUpper(strings.TrimSpace(act.Row.Movement)); (mv == "SHTOUT" || mv == "SHTOUTH") && a.ShooterInfo != nil {
			special, bow := a.ShooterInfo(rec)
			as.Gated, as.Pass = true, audio.RangedSoundGate(special, bow, i == 1)
		}
		a.Sys.PostActionSound(as)
	}
}

// playCodeAt plays a SOUND_CODE at a stage-local position (0x4950A0).
func (a *AudioRuntime) playCodeAt(code string, pos [3]float32) {
	if a != nil {
		a.Sys.PlayCodeAt(code, pos)
	}
}

// playCode plays a 2D UI / cue sound by SOUND_CODE (menu slides, ending cues).
func (a *AudioRuntime) playCode(code string) {
	if a != nil && a.Sys != nil {
		a.Sys.PlayCode(code)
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
