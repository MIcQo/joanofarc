package engine

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"joanofarc/internal/rendering"
)

// savePreviewFor renders the save preview of a play session's view: 0x4731E0
// switches to the 512x256 render target, renders the current view (0x614760)
// and copies it out as a 24-bit picture (doc 06 render-to-texture, S12
// 3.2a). The camera, light minute and weather are those of the live frame.
func savePreviewFor(e *Engine, pv *stagePreview) func() ([]byte, error) {
	return func() ([]byte, error) {
		if pv == nil || pv.stage == nil || pv.stage.Scene == nil {
			return nil, errors.New("engine: no scene for the save preview")
		}
		pv.refreshActors()
		cam := rendering.NewCamera(pv.pose, rendering.SavePreviewWidth, rendering.SavePreviewHeight)
		pv.syncWeather()
		// The gamma ramp (SetGammaRamp 0x602CD0) is a display state: it does
		// not reach the render-target copy, so the preview renders without it
		// (which also keeps the window-sized ramp target from being resized).
		sc := pv.stage.Scene
		ramp := sc.Ramp
		sc.Ramp = nil
		defer func() { sc.Ramp = ramp }()
		return sc.RenderSavePreviewBMP(cam, pv.renderMinute(), pv.weather, e.Rules)
	}
}

// previewHost is a save host that renders the save preview picture.
type previewHost interface {
	SavePreview() (bmp []byte, ok bool, err error)
}

// writePreview is 0x4731E0 after the .SAV write (0x65BED0): the current view
// as a 512x256 24-bit picture named by 0x473550, the save path with its
// extension cut at the last '.' and ".BMP" appended. The host renders none
// with no_save_preview_pict.sys; a failed picture leaves the save in place.
func (b *saveDirBackend) writePreview(name string) {
	ph, ok := b.host.(previewHost)
	if !ok {
		return
	}
	bmp, ok, err := ph.SavePreview()
	if !ok || err != nil {
		return
	}
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		name = name[:i]
	}
	_ = os.WriteFile(filepath.Join(b.dir, name+".BMP"), bmp, 0o644)
}
