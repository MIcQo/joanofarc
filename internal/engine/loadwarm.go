package engine

import (
	"errors"
	"time"

	"joanofarc/internal/audio"
	"joanofarc/internal/rendering"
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

// loadSteps lists the mode 12 phase 5 work for the pending request.
func (fe *frontEnd) loadSteps() []loadStep {
	e := fe.e
	return []loadStep{
		{"mission", 55, fe.stepMission},
		{"save", 65, fe.stepApplySave},
		{"gpu", 80, e.warmGPU},
		{"savedata", 90, e.warmSaveData},
		{"audio", 100, e.warmAudio},
	}
}

// loadNow runs every step back to back (tests and the blocking callers).
func (fe *frontEnd) loadNow() error {
	for _, s := range fe.loadSteps() {
		if err := fe.runStep(s); err != nil {
			return err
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
	pv.refreshActors()
	if pv.hud != nil && pv.play != nil && pv.mission != nil {
		pv.hud.draw(pv.play, pv.mission.script, 0) // dt 0: queues the HUD batch only
	}
	cam := rendering.NewCamera(pv.pose, fbW, fbH)
	return pv.stage.Scene.PrewarmFrame(cam, fbW, fbH, pv.minute, pv.weather, e.Rules)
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

func (fe *frontEnd) stepMission() error {
	e := fe.e
	if e.FS == nil {
		return errors.New("front end: no game data directory")
	}
	e.closePreview() // a previous mission (restart) is gone before the new one is built
	if err := e.attachMission(fe.missionOptions(), false); err != nil {
		e.closePreview()
		return err
	}
	fe.cur = fe.loadMission
	return nil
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
