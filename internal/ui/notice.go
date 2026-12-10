package ui

import "image/color"

// Notice is the placeholder drawn for modal interfaces whose screens are not
// extracted yet (ingame menu, mission brief, letter, buy): the world is dimmed
// and the interface's own title and the "CONTINUE" caption (VICT 5) are shown
// centred. It stands in for the real panels [H].
const noticeLayer = 6

var noticeDim = color.NRGBA{0, 0, 0, 150}

// BuildNotice dims the canvas and centres title above hint (either may be "").
func BuildNotice(l Layout, title, hint string) *DrawList {
	out := &DrawList{}
	out.Rect(noticeLayer, 0, 0, l.W, l.H, noticeDim)
	if title != "" {
		out.TextBoxEx(noticeLayer, FontDialog, title, 0, l.H/2-40, l.W, AlignCenter, White, 0, 0)
	}
	if hint != "" {
		out.TextBoxEx(noticeLayer, FontDialog, hint, 0, l.H/2+8, l.W, AlignCenter, White, 0, 0)
	}
	return out
}
