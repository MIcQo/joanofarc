package engine

import (
	"image/color"
	"time"

	"joanofarc/internal/platform"
	"joanofarc/internal/ui"
)

// Debug overlay of the mission render 0x4D48F0 [C: dq/dis 0x4D48F0,
// 0x52F930, 0x58AB10, 0x58ACE0, 0x45E7F0]:
//
//   - With super_cheat_mode.sys present (0x590B80 tests the file on every
//     press), Home (0x4700) without Shift or Ctrl toggles the cheat byte
//     DAT_00A5BA61 (0x52F930 l.449); with it set '=' (0x3D) toggles the
//     overlay DAT_00A3A2AC (l.238).
//   - Mode 9 draws, font testfont (0xA5D140), layer 10, white: "Frame Rate"
//     (300,20) and its value (400,20); "Frame Time:" (500,20), (600,20);
//     "Far clip:" (300,40), (400,40); "Speed:" (500,40), (600,40); "Init /
//     Free Video Memory:" (300,60/80), (450,60/80); "Polygons Count:"
//     (300,100), (450,100). Floats go through 0x58FE20(v, 1) (ui.FormatFloat),
//     the polygon count through 0x58FCA0(v, 1) (ui.FormatInt).
//   - Frame rate is the limiter's float at +0x40 (0xA51698): every frame
//     0x58AB10 checks whether more than 999 ms passed since the window start
//     and then stores frames / elapsed * 1000 (fildll, fidivl, fmuls 1000.0,
//     fstps) and restarts the window; 0x58ACE0 counts the frame at the end
//     of the iteration. Frame time is the frame's QueryPerformanceCounter
//     delta in ms (0x45E7F0: delta * 1000 / frequency).
//   - Far clip is DAT_00A48CD4, speed sys+0x44, polygons the triangles of
//     the frame (DAT_00A526BF, "Triangle per frame").
//
// The video memory lines read Direct3D's texture memory counters, which
// OpenGL does not expose; the port leaves those two lines out.

// overlayState is the cheat byte, the overlay toggle and the measured values.
type overlayState struct {
	cheat bool // DAT_00A5BA61
	on    bool // DAT_00A3A2AC

	fps       float32 // limiter +0x40
	frames    int64   // limiter +0x3C
	clockNS   int64   // the limiter's time base (sum of frame lengths)
	winStart  int64   // limiter +0x38, ms
	frameMS   float64 // 0x45E7F0
	triPrev   uint64
	triFrame  uint64
	triLoaded bool
}

// loopFrame is the per-iteration limiter work: 0x58AB10 at the frame start
// (frame-rate window) and 0x58ACE0 at its end (frame count).
func (d *devState) loopFrame(dt time.Duration) {
	o := &d.ov
	o.clockNS += int64(dt)
	now := o.clockNS / int64(time.Millisecond)
	if uint64(now-o.winStart) > 999 {
		o.fps = float32(float64(o.frames) / float64(int32(now-o.winStart)) * 1000)
		o.winStart, o.frames = now, 0
	}
	o.frameMS = float64(dt) / float64(time.Millisecond)
	o.frames++
}

// key is the cheat and overlay toggle part of 0x52F930 for one key code.
func (o *overlayState) key(e *Engine, code int, in platform.InputSnapshot) {
	if o.cheat && code == keyCodeEquals {
		o.on = !o.on
	}
	mods := in.KeysDown[platform.KeyLeftShift] || in.KeysDown[platform.KeyRightShift] ||
		in.KeysDown[platform.KeyLeftControl] || in.KeysDown[platform.KeyRightControl]
	if code == keyCodeHome && e.DevFlags.SuperCheatMode && !mods {
		o.cheat = !o.cheat
	}
}

// countTriangles takes the frame's triangle count from the render device.
func (o *overlayState) countTriangles(w platform.Window) {
	tc, ok := w.RenderDevice().(platform.TriangleCounter)
	if !ok {
		return
	}
	n := tc.TrianglesDrawn()
	if o.triLoaded {
		o.triFrame = n - o.triPrev
	}
	o.triPrev, o.triLoaded = n, true
}

// overlayLine is one label or value of the overlay.
type overlayLine struct {
	x, y int
	text string
}

const overlayFont = "testfont" // 0xA5D140

// lines builds the mode 9 overlay; nil when it is off.
func (o *overlayState) lines(farClip, speed float32) []overlayLine {
	if !o.on {
		return nil
	}
	return []overlayLine{
		{300, 20, "Frame Rate"}, {400, 20, ui.FormatFloat(float64(o.fps), 1)},
		{500, 20, "Frame Time:"}, {600, 20, ui.FormatFloat(o.frameMS, 1)},
		{300, 40, "Far clip:"}, {400, 40, ui.FormatFloat(float64(farClip), 1)},
		{500, 40, "Speed:"}, {600, 40, ui.FormatFloat(float64(speed), 1)},
		{300, 100, "Polygons Count:"}, {450, 100, ui.FormatInt(int(o.triFrame), 1)},
	}
}

// drawDev draws the debug overlay and the console prompt over the mission
// (0x4D48F0: the prompt 0x45B9D0 and, in mode 9, the overlay).
func (h *hudRuntime) drawDev() {
	e := h.e
	d := &e.dev
	d.ov.countTriangles(e.Window)
	var l ui.DrawList
	white := color.NRGBA{255, 255, 255, 255}
	far := float32(0)
	if e.preview != nil && e.preview.stage != nil && e.preview.stage.Scene != nil && e.preview.stage.Scene.Fog != nil {
		far = e.preview.stage.Scene.Fog.Far // the camera far plane 0x5634E0 keeps
	}
	for _, ln := range d.ov.lines(far, e.Clock.TimeScale) {
		l.Text(10, overlayFont, ln.text, ln.x, ln.y, white)
	}
	d.promptDraw(&l, h.assets)
	if len(l.Cmds) > 0 {
		h.renderer.Draw(&l)
	}
}

// Prompt geometry of 0x46F3A0 -> 0x45B590(0, 0, screen width, 2 lines):
// box (0,0)-(W, 5 + 2*35), colour 0x5A000000; at most lines-1 history
// entries are printed as "> " + entry from (10, 5) every 35 px, then "> "
// and the field (0x45B9D0), layer 1.
const (
	promptLines  = 2
	promptStepY  = 0x23
	promptX      = 10
	promptTopY   = 5
	promptPrefix = "> "
)

func (d *devState) promptDraw(l *ui.DrawList, a ui.Assets) {
	if !d.open {
		return
	}
	w := ui.Default.W
	l.Rect(1, 0, 0, w, promptTopY+promptLines*promptStepY, color.NRGBA{0, 0, 0, 0x5A})
	white := color.NRGBA{255, 255, 255, 255}
	y := promptTopY
	n := min(promptLines-1, len(d.history))
	for i := n; i > 0; i-- {
		l.Text(1, overlayFont, promptPrefix+d.history[len(d.history)-i], promptX, y, white)
		y += promptStepY
	}
	l.Text(1, overlayFont, promptPrefix, promptX, y, white)
	px := promptX
	if a != nil {
		if f, err := a.Font(overlayFont); err == nil && f != nil {
			px += ui.MeasureText(f, promptPrefix)
		}
	}
	l.Text(1, overlayFont, string(d.line), px, y, white)
}
