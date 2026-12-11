package engine

import (
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/resources"
)

// textureQuality is the CONFIG.DAT texture detail (+0x92, folder search order
// of 0x608E10) as the loaders' quality. Without a front end (no config store)
// it keeps the old fixed High.
func (e *Engine) textureQuality() resources.TextureQuality {
	if e == nil || e.fe == nil {
		return resources.QualityHigh
	}
	return resources.TextureQuality(e.configDat().TextureDetail())
}

// sfxEnabled is the SFX master switch (+0x40): off stops every SFX play call
// (0x59EBD0, 0x59E400, 0x59E460).
func (e *Engine) sfxEnabled() bool {
	if e == nil || e.fe == nil {
		return true
	}
	return e.configDat().SFXEnabled()
}

// applyAudioConfig re-reads the options page values (volumes and the SFX
// master switch) into the running sound system.
func (e *Engine) applyAudioConfig() {
	if e == nil || e.Audio == nil || e.Audio.Sys == nil || e.fe == nil {
		return
	}
	o := audioOptionsFrom(e.configDat())
	e.Audio.Sys.SetOptions(o.Music, o.Env, o.SFX)
	e.Audio.Sys.SetSFXEnabled(!o.SFXOff)
}

// choiceRed is the tint branch of 0x63B830: a dialog entry whose +0x335 is 0
// is drawn red (255,0,0). The speech entry made by 0x63CDC0 always has
// +0x335 = 1 (its constant local_37), so the speech text is never red; only a
// choice entry (0x63D250, +0x335 = the flag after the choice text of
// add_choice_dialog) can be. Go draws no choice lines yet, so nothing calls
// this; ui.DialogModel.Red is available for them.
func choiceRed(d *gscript.Dialog, i int) bool {
	return d != nil && i >= 0 && i < len(d.ChoiceFlags) && !d.ChoiceFlags[i]
}
