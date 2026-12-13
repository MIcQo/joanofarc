package engine

import (
	"errors"
	"time"

	"joanofarc/internal/audio"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/ui"
)

// First-frame warm-up. The original does all of its asset work inside the
// mode 12 loading phases so the mission is shown at once when loading ends.
// The Go mission build is lazy in a few places (shader permutations, UI and
// prop texture uploads on first draw, the auto-save's stage/object tables,
// music decoding); the steps below run them while the loading screen is
// still up. Each step runs in its own frame so the screen keeps drawing and
// the window keeps pumping between them.

// loadStep is one unit of loading work; pct is the progress bar value (0..100)
// shown once it is done.
type loadStep struct {
	name string
	pct  int
	run  func() error
}

// missionPhaseCount is the number of attachMission phases (loading steps).
const missionPhaseCount = 5

// Split sizes of the audio prewarm (rows per loading step) [H: sized so a
// step stays well under 100 ms with the WAV bank on disk].
const (
	sfxWarmSteps   = 24 // the sound bank is decoded in this many steps
	envWarmPerStep = 1  // ambience one-shot oggs per step
	envWarmSteps   = 12
	voiceWarmSteps = 2
)

// loadSteps lists the mode 12 phase 5 work for the pending request.
func (fe *frontEnd) loadSteps() []loadStep {
	e := fe.e
	var phases []missionPhase
	steps := make([]loadStep, 0, 24)
	pcts := [missionPhaseCount]int{12, 25, 36, 46, 52}
	for i := 0; i < missionPhaseCount; i++ {
		i := i
		steps = append(steps, loadStep{"mission", pcts[i], func() error {
			if i == 0 {
				var err error
				if phases, err = fe.buildMissionPhases(); err != nil {
					return err
				}
			}
			if i < len(phases) {
				return phases[i].run()
			}
			return nil
		}})
	}
	steps = append(steps, loadStep{"save", 55, fe.stepApplySave})
	for i := 0; i < sfxWarmSteps; i++ {
		i := i
		steps = append(steps, loadStep{"sfx", 57 + i/2, func() error { return e.warmSFX(i, sfxWarmSteps) }})
	}
	for i := 0; i < envWarmSteps; i++ {
		i := i
		steps = append(steps, loadStep{"env", 69 + i/3, func() error { return e.warmEnvOneShots(i) }})
	}
	for i := 0; i < voiceWarmSteps; i++ {
		i := i
		steps = append(steps, loadStep{"voice", 73 + 2*i, func() error { return e.warmVoices(i, voiceWarmSteps) }})
	}
	steps = append(steps,
		loadStep{"gpu", 82, e.warmGPU},
		loadStep{"savedata", 91, e.warmSaveData},
		loadStep{"audio", 100, e.warmAudio},
	)
	// The bar value after step i is the loader's 0x75F3C0 formula with the
	// step counter at i+2 (steps are 1-based and the value is read once the
	// step is done); the hand-set values above are only placeholders.
	for i := range steps {
		steps[i].pct = ui.LoadProgress(0, len(steps), i+2, 0, 0)
	}
	return steps
}

// warmSFX decodes and uploads slice part of the SOUND table (every row: the
// first footstep, hit, guard cry or voice-over must not read the bank).
func (e *Engine) warmSFX(part, parts int) error {
	if e.Audio == nil || e.Audio.Std == nil {
		return nil
	}
	rows := e.Audio.Std.Sound
	lo, hi := len(rows)*part/parts, len(rows)*(part+1)/parts
	e.Audio.Sys.Prewarm(rows[lo:hi])
	return nil
}

// warmEnvOneShots loads the ambience one-shot rows the scenario can pick.
func (e *Engine) warmEnvOneShots(part int) error {
	pv := e.preview
	if e.Audio == nil || pv == nil || pv.play == nil {
		return nil
	}
	e.Audio.Env.PrefetchOneShots(pv.play.scenario, part*envWarmPerStep, envWarmPerStep)
	return nil
}

// warmVoices decodes slice part of the scenario voice bank.
func (e *Engine) warmVoices(part, parts int) error {
	if e.Audio == nil || e.Audio.Voice == nil {
		return nil
	}
	vb := e.Audio.Voice
	n := vb.Len()
	for i := n * part / parts; i < n*(part+1)/parts; i++ {
		id := resources.VoiceIDBase + i
		if e.Audio.Sys.VoiceCached(id) {
			continue
		}
		if pcm, err := vb.Decode(id); err == nil {
			e.Audio.Sys.CacheVoice(id, pcm)
		}
	}
	return nil
}

// runStep runs one step with a debug timing line.
func (fe *frontEnd) runStep(s loadStep) error {
	t0 := time.Now()
	err := s.run()
	fe.e.Logger.Debug("load step", "step", s.name, "ms", time.Since(t0).Milliseconds(), "err", err)
	return err
}

// warmGPU renders the mission's first frame offscreen: shader compiles, UI
// atlas and prop texture uploads, dynamic mesh buffers.
func (e *Engine) warmGPU() error {
	pv := e.preview
	if pv == nil || pv.stage == nil || e.Window == nil || e.Window.RenderDevice() == nil {
		return nil
	}
	fbW, fbH := e.Window.FramebufferSize()
	if pv.play != nil {
		pv.play.fbW, pv.play.fbH = fbW, fbH
	}
	_ = e.prewarmWeaponModels() // weapon/shield models (weaponwarm.go)
	pv.refreshActors()
	if pv.hud != nil && pv.play != nil && pv.mission != nil {
		pv.hud.draw(pv.play, pv.mission.script, 0) // dt 0: queues the HUD batch only
	}
	cam := rendering.NewCamera(pv.pose, fbW, fbH)
	if err := pv.stage.Scene.PrewarmFrame(cam, fbW, fbH, pv.renderMinute(), pv.weather, e.Rules); err != nil {
		return err
	}
	// The 512x256 save preview target always exists in the original (doc 06
	// render-to-texture); rendering it once here creates it before the
	// mission-start auto-save writes its picture (save_preview.go).
	if !e.Config.DevFlags.NoSavePreviewPict {
		if _, err := savePreviewFor(e, pv)(); err != nil {
			e.Logger.Debug("save preview target not created", "err", err)
		}
	}
	return nil
}

// warmSaveData builds what the mission-start auto-save reads (object type
// table, STD.SET, stage objects: hundreds of small files) so the first game
// frame does not.
func (e *Engine) warmSaveData() error {
	pv := e.preview
	if pv == nil || pv.hud == nil || pv.mission == nil || pv.mission.script == nil {
		return nil
	}
	if s := pv.hud.saveSess(pv.mission.script, pv.play); s != nil {
		s.freshEntities()
	}
	return nil
}

// warmAudio decodes the opening music and ambience tracks [H: the opening
// track is the Normal one, or Church when the hero starts in a church].
func (e *Engine) warmAudio() error {
	pv := e.preview
	if e.Audio == nil || pv == nil || pv.play == nil {
		return nil
	}
	typ := audio.TrackNormal
	if church, _ := pv.play.heroPlaceAudio(); church {
		typ = audio.TrackChurch
	}
	e.Audio.Music.Prefetch(typ, pv.play.scenario)
	e.Audio.Env.Prefetch(pv.minute, pv.play.raining())
	return nil
}

// buildMissionPhases drops the previous mission and returns the phases of the
// pending one; a failing phase leaves a half-built mission that is closed.
func (fe *frontEnd) buildMissionPhases() ([]missionPhase, error) {
	e := fe.e
	if e.FS == nil {
		return nil, errors.New("front end: no game data directory")
	}
	e.closePreview() // a previous mission (restart) is gone before the new one is built
	phases, err := e.attachMissionPhases(fe.missionOptions(), false)
	if err != nil {
		return nil, err
	}
	if len(phases) == 0 {
		fe.cur = fe.loadMission
	}
	for i := range phases {
		run := phases[i].run
		last := i == len(phases)-1
		phases[i].run = func() error {
			if err := run(); err != nil {
				e.closePreview()
				return err
			}
			if last {
				fe.cur = fe.loadMission
			}
			return nil
		}
	}
	return phases, nil
}

func (fe *frontEnd) stepApplySave() error {
	sf := fe.loadSave
	if sf == nil {
		return nil
	}
	fe.loadSave = nil
	if err := fe.applySave(sf); err != nil {
		// The mission stays freshly started; a refused save is reported.
		fe.e.Logger.Warn("front end: the save could not be applied, starting the mission fresh", "err", err)
	}
	return nil
}
