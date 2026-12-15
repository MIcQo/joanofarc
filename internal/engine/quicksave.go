package engine

import (
	"errors"
	"strings"
	"time"

	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/ui"
)

// Quick save / quick load (F5 / F6, DEFAULTK ids 0x35 / 0x36 in the mission
// key handler 0x42E1A0, dis 0x42E2B0-0x42E5EB). Both keys work only with no
// menu open. The file is SAVE\Mission-QuickSave.SAV ("Mission" 0x9CFB90 +
// "-QuickSave" 0x9CFB80 + ".SAV" 0x9CFB78), its description is CHARMOVE|4
// (0x4DE600) and its auto flag (slot +0x19E) is 0.

// quickSaveFile is the fixed quick-save file name.
const quickSaveFile = "Mission-QuickSave.SAV"

// quickSaveDescRow is the CHARMOVE string row of the description.
const quickSaveDescRow = 4

// quickSlot is the slot lookup 0x477640 for the quick-save file: the index of
// the listed save with that name, -1 when there is none.
func (b *saveDirBackend) quickSlot() int {
	for i, f := range b.files {
		if strings.EqualFold(f, quickSaveFile) {
			return i
		}
	}
	return -1
}

// QuickSave writes the running mission to the quick-save file: over the slot
// 0x477640 found, else as a new slot; the list is then sorted again
// (0x477B10, done by write's refresh).
func (b *saveDirBackend) QuickSave(desc string) error {
	if b.host == nil || b.dir == "" {
		return errSaveUnsupported
	}
	data, err := b.host.SaveBytes(time.Now(), desc, false)
	if err != nil {
		return err
	}
	return b.write(quickSaveFile, data)
}

// quickBackend opens the save directory bound to the running mission.
func (h *hudRuntime) quickBackend(sc *missionScript, ps *playSession) (*saveDirBackend, error) {
	ss := h.saveSess(sc, ps)
	if ss == nil || h.e.Config.SaveDir == "" {
		return nil, errSaveUnsupported
	}
	b := newSaveDirBackend(h.e.Config.SaveDir, h.e.saveKLookup())
	b.host = ss
	b.OnLoaded = func() {
		h.autoSaveDone = true
		clear(h.seenDialog)
		clear(h.seenAttn)
	}
	return b, nil
}

// quickKeys consumes the quick save / quick load actions of this frame's
// poll. The caller has already checked that no page or modal is open.
func (h *hudRuntime) quickKeys(f *input.Frame, sc *missionScript, ps *playSession) {
	switch {
	case f.IsPressed(input.ActQuickSave):
		b, err := h.quickBackend(sc, ps)
		if err == nil {
			err = b.QuickSave(h.assets.String("CHARMOVE", quickSaveDescRow))
		}
		if err != nil {
			h.log.Warn("quick save skipped", "err", err)
			return
		}
		h.qs.Start(h.assets, ui.QuickModeSave) // 0x6E4360(0)
	case f.IsPressed(input.ActQuickLoad):
		b, err := h.quickBackend(sc, ps)
		if err != nil || b.quickSlot() < 0 {
			return // no quick save: the key is consumed and nothing opens
		}
		h.qs.Start(h.assets, ui.QuickModeLoad) // 0x6E4360(1): popup, world paused
	}
}

// quickPopupInput is the popup input 0x6E3890 (generic popup 0x6D5120): OK or
// Enter confirms, Cancel or Esc closes. It reports that the popup owned the
// frame.
func (h *hudRuntime) quickPopupInput(in platform.InputSnapshot, click bool) bool {
	p := h.qs.Popup
	if p == nil {
		return false
	}
	id := ""
	if x, y, ok := h.canvasMouse(in); ok {
		id, _ = ui.HitButton(ui.PopupButtons(h.assets, ui.Default, p), x, y)
	}
	p.Hover = id
	switch {
	case in.IsKeyPressed(platform.KeyEnter) || (click && id == ui.PopupOK):
		h.qs.Confirm(true)
	case in.IsKeyPressed(platform.KeyEscape) || (click && id == ui.PopupCancel):
		h.qs.Confirm(false)
	}
	return true
}

// quickAdvance runs the strip state machine 0x6E3A90 on the real dt and
// performs the load when it asks for it (0x41EA60 on the stored slot).
func (h *hudRuntime) quickAdvance(realDtMs int64, sc *missionScript) {
	clearSMS, load := h.qs.Advance(int(realDtMs))
	if clearSMS {
		h.sms.Clear() // 0x6E5E00
	}
	if !load {
		return
	}
	b, err := h.quickBackend(sc, h.ps)
	if err == nil {
		if i := b.quickSlot(); i >= 0 {
			err = b.Load(i)
		} else {
			err = errors.New("the quick save is gone")
		}
	}
	if err != nil {
		h.log.Warn("quick load failed", "err", err)
	}
}
