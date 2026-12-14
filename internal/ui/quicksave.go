package ui

import "image/color"

// Quick save / quick load interface (class 0x6E33E0..0x6E4650, global object
// 0xA5D408) [C: ctor 0x6E33E0, opener 0x6E4360, input 0x6E3890, update
// 0x6E3A90, draw 0x6E39A0, close 0x6E44B0; dis 0x6E3A90-0x6E4190]. F5 saves
// first and then plays the "saved" strip; F6 asks with the generic popup
// (QSAVE|1), then plays the "loading" strip, loads behind it and cross-fades
// to the "loaded" strip. Everything runs on the real frame dt (DAT_00A500B6):
// the load mode holds the world paused until the load itself.

// Modes of +0x45D.
const (
	QuickModeSave = 0
	QuickModeLoad = 1
)

// Geometry and motion [C: ctor rows (-220,516) / (-248,516); 0x61E020 and
// 0x61F1B0 arguments in 0x6E3A90].
const (
	quickY          = 516
	quickSaveX      = -220 // qs_bar and its text park here
	quickLoadX      = -248 // ql_bar / qlc_bar and their texts
	quickInSpeed    = 700.0
	quickSaveAccel  = -1000.0
	quickLoadAccel  = -880.0
	quickOutAccel   = 1600.0
	quickSaveFade   = 1.2 // alpha per second
	quickLoadFade   = 1.3
	quickOutFade    = 1.5
	quickSwapOut    = 0.8 // "loading" strip fades out
	quickSwapIn     = 0.6 // "loaded" strip fades in
	quickSaveTextAt = -176.0
	quickSaveBarOut = -44.0
	quickLoadTextAt = -198.4
	quickLoadBarOut = -49.6
	quickHoldMs     = 1300 // 0x514
	quickLoadWaitMs = 500  // before the load
	quickSwapWaitMs = 100  // after the load
	quickPopupWidth = 456  // 0x6D50E0(456, -1)

	// Sprites of table QSAVE and the QSAVE text rows of the three strips.
	SpriteQuickSaveBar   = "qs_bar"
	SpriteQuickLoadBar   = "ql_bar"
	SpriteQuickLoadedBar = "qlc_bar"
	quickStrSaved        = 4 // 0x4DCD70
	quickStrLoading      = 5 // 0x4DCDA0
	quickStrLoaded       = 6 // 0x4DCDD0
	quickStrConfirm      = 1 // 0x4DCCE0
)

// QuickSave is the interface object.
type QuickSave struct {
	Open bool // +0x45E
	Mode int  // +0x45D
	// Popup is the quick-load confirmation while it is shown (+0x458).
	Popup *Popup

	state int // +0x452
	timer int // +0x454, real ms

	// Widgets: the save strip (+0xBF sprite, +0x8 text), the "loading" strip
	// (+0x22D, +0x176) and the "loaded" strip (+0x39B, +0x2E4).
	saveBar, saveText     Tween
	loadBar, loadText     Tween
	loadedBar, loadedText Tween
}

// Start is the opener 0x6E4360(mode): the widgets go back to their parked
// places (0x6E44B0 left them there), the state and timer are cleared, and
// mode 1 shows the confirmation popup: no title, body QSAVE|1, OK and Cancel.
// The caller pauses the world for mode 1.
func (q *QuickSave) Start(a Assets, mode int) {
	*q = QuickSave{Open: true, Mode: mode}
	q.saveBar = Tween{X: quickSaveX, Y: quickY}
	q.saveText = q.saveBar
	q.loadBar = Tween{X: quickLoadX, Y: quickY}
	q.loadText, q.loadedBar, q.loadedText = q.loadBar, q.loadBar, q.loadBar
	if mode == QuickModeLoad {
		q.Popup = &Popup{Flags: 3, Body: a.String("QSAVE", quickStrConfirm), W: quickPopupWidth, Layer: 1}
	}
}

// Confirm is the popup result of 0x6E3890: OK (1) hides the popup and lets
// the strip run; Cancel (2) closes the interface (the caller unpauses).
func (q *QuickSave) Confirm(ok bool) {
	q.Popup = nil
	if !ok {
		q.close()
	}
}

// Pausing reports that the interface holds the world paused: load mode from
// the opener until the load (state 2 -> 3 restores the speed).
func (q *QuickSave) Pausing() bool {
	return q.Open && q.Mode == QuickModeLoad && (q.Popup != nil || q.state < 3)
}

// close is 0x6E44B0.
func (q *QuickSave) close() { *q = QuickSave{} }

// Advance is the per-frame update 0x6E3A90 on the real dt. It returns
// clearSMS on the frame the load strip starts (0x6E5E00 empties the SMS
// queue) and load on the frame the stored slot must be loaded (0x41EA60),
// after which the caller restores the speed.
func (q *QuickSave) Advance(dtMs int) (clearSMS, load bool) {
	if !q.Open || q.Popup != nil {
		return
	}
	if q.Mode == QuickModeSave {
		if q.state == 0 {
			q.saveBar.Fade(1, quickSaveFade, false, 0)
			q.saveBar.Move(0, quickY, quickInSpeed, quickSaveAccel, false, 0)
			q.state = 1
		}
		if q.state == 1 && float64(q.saveBar.X) >= quickSaveTextAt {
			q.saveText.Fade(1, quickSaveFade, false, 0)
			q.saveText.Move(0, quickY, quickInSpeed, quickSaveAccel, false, 0)
			q.state = 2
		}
		if q.state == 2 && q.saveText.X == 0 {
			q.state, q.timer = 3, 0
		}
		if q.state == 3 {
			if q.timer < quickHoldMs {
				q.timer += dtMs
			} else {
				q.saveText.Fade(0, quickOutFade, false, 0)
				q.saveText.Move(quickSaveX, quickY, 0, quickOutAccel, false, 0)
				q.state = 4
			}
		}
		if q.state == 4 && float64(q.saveText.X) <= quickSaveBarOut {
			q.saveBar.Fade(0, quickOutFade, false, 0)
			q.saveBar.Move(quickSaveX, quickY, 0, quickOutAccel, false, 0)
			q.state = 5
		}
		if q.state == 5 && q.saveBar.X == quickSaveX {
			q.close()
			return
		}
		q.saveBar.Advance(int64(dtMs))
		q.saveText.Advance(int64(dtMs))
		return
	}
	if q.state == 0 {
		clearSMS = true
		q.loadBar.Fade(1, quickLoadFade, false, 0)
		q.loadBar.Move(0, quickY, quickInSpeed, quickLoadAccel, false, 0)
		q.loadedBar.Move(0, quickY, quickInSpeed, quickLoadAccel, false, 0)
		q.state = 1
	}
	if q.state == 1 && float64(q.loadBar.X) >= quickLoadTextAt {
		q.loadText.Fade(1, quickLoadFade, false, 0)
		q.loadText.Move(0, quickY, quickInSpeed, quickLoadAccel, false, 0)
		q.loadedText.Move(0, quickY, quickInSpeed, quickLoadAccel, false, 0)
		q.state, q.timer = 2, 0
	}
	if q.state == 2 && q.loadText.X == 0 {
		if q.timer < quickLoadWaitMs {
			q.timer += dtMs
		} else {
			q.state, q.timer = 3, 0
			load = true
		}
	}
	if q.state == 3 {
		if q.timer < quickSwapWaitMs {
			q.timer += dtMs
		} else {
			q.loadText.Fade(0, quickSwapOut, false, 0)
			q.loadBar.Fade(0, quickSwapOut, false, 0)
			q.loadedText.Fade(1, quickSwapIn, false, 0)
			q.loadedBar.Fade(1, quickSwapIn, false, 0)
			q.state, q.timer = 4, 0
		}
	}
	if q.state == 4 && q.loadedBar.Alpha == 1 {
		if q.timer < quickHoldMs {
			q.timer += dtMs
		} else {
			q.loadedText.Fade(0, quickOutFade, false, 0)
			q.loadedText.Move(quickLoadX, quickY, 0, quickOutAccel, false, 0)
			q.loadText.Move(quickLoadX, quickY, 0, quickOutAccel, false, 0)
			q.state = 5
		}
	}
	if q.state == 5 && float64(q.loadedText.X) <= quickLoadBarOut {
		q.loadedBar.Fade(0, quickOutFade, false, 0)
		q.loadedBar.Move(quickLoadX, quickY, 0, quickOutAccel, false, 0)
		q.loadBar.Move(quickLoadX, quickY, 0, quickOutAccel, false, 0)
		q.state = 6
	}
	if q.state == 6 && q.loadBar.X == quickLoadX {
		q.close()
		return
	}
	for _, w := range []*Tween{&q.loadBar, &q.loadText, &q.loadedBar, &q.loadedText} {
		w.Advance(int64(dtMs))
	}
	return
}

// BuildQuickSave is the draw 0x6E39A0: the save strip (bar, text), or in
// load mode the popup while it is shown, else the "loaded" strip under the
// "loading" strip. Texts are Goudy14(22) white with the black vertex tint.
func BuildQuickSave(a Assets, l Layout, q *QuickSave) *DrawList {
	out := &DrawList{}
	if !q.Open {
		return out
	}
	strip := func(bar, text *Tween, sprite string, row int) {
		if bar.Alpha > 0 {
			out.SpriteTint(9, TableSMS, sprite, bar.X, bar.Y, color.NRGBA{255, 255, 255, alphaByte(bar.Alpha)})
		}
		if text.Alpha > 0 {
			out.Text(9, FontSMS, a.String("QSAVE", row), text.X, text.Y, color.NRGBA{0, 0, 0, alphaByte(text.Alpha)})
		}
	}
	switch {
	case q.Mode == QuickModeSave:
		strip(&q.saveBar, &q.saveText, SpriteQuickSaveBar, quickStrSaved)
	case q.Popup != nil:
		out.Cmds = append(out.Cmds, BuildPopup(a, l, q.Popup).Cmds...)
	default:
		strip(&q.loadedBar, &q.loadedText, SpriteQuickLoadedBar, quickStrLoaded)
		strip(&q.loadBar, &q.loadText, SpriteQuickLoadBar, quickStrLoading)
	}
	return out
}
