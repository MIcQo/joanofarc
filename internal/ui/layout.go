package ui

import "joanofarc/internal/rendering"

// Rect is an integer rectangle in canvas pixels (X2/Y2 exclusive).
type Rect struct{ X, Y, W, H int }

// Contains reports whether the point lies inside the rectangle.
func (r Rect) Contains(x, y float32) bool {
	return x >= float32(r.X) && y >= float32(r.Y) && x < float32(r.X+r.W) && y < float32(r.Y+r.H)
}

// Layout is the virtual canvas every original UI position is written in. The
// original lays out against W = DAT_00A4885C and H = DAT_00A48860, which are
// fixed to 1024x768 (device creation allows no other size, S11 §7); most
// coordinates are written relative to W/H and so are the functions below.
// The GL back end scales the canvas to the window (rendering.VirtualViewport),
// WindowToCanvas inverts that for the mouse.
type Layout struct{ W, H int }

// Default is the only resolution the original ships.
var Default = Layout{W: rendering.VirtualWidth, H: rendering.VirtualHeight}

// Center800 is the origin of the centred 800x600 modal panels ((W-800)/2,
// (H-600)/2) = (112, 84) at 1024x768 [C, g8 Q4.9].
func (l Layout) Center800() (x, y int) { return (l.W - 800) / 2, (l.H - 600) / 2 }

// MissionShift is the vertical offset the options and save/load pages apply
// when the game mode is 9 (in mission): every y moves up 48 px (local_c =
// -0x30). The objective menu (0x721A60 and its pages, debrief 0x72A620) has
// no shift: its y are absolute [C, FACTS ui partials].
const MissionShift = -48

// WindowToCanvas converts window pixel coordinates to canvas coordinates for
// the viewport the renderer uses (letterboxed unless widescreen). ok is false
// when the point lies in the letterbox bars.
func (l Layout) WindowToCanvas(px, py float32, winW, winH int, widescreen bool) (x, y float32, ok bool) {
	vp := rendering.VirtualViewport(winW, winH, widescreen)
	if vp.W <= 0 || vp.H <= 0 {
		return 0, 0, false
	}
	x = (px - float32(vp.X)) * float32(l.W) / float32(vp.W)
	y = (py - float32(vp.Y)) * float32(l.H) / float32(vp.H)
	return x, y, x >= 0 && y >= 0 && x < float32(l.W) && y < float32(l.H)
}

// CanvasToWindow is the inverse of WindowToCanvas.
func (l Layout) CanvasToWindow(x, y float32, winW, winH int, widescreen bool) (px, py float32) {
	vp := rendering.VirtualViewport(winW, winH, widescreen)
	return float32(vp.X) + x*float32(vp.W)/float32(l.W), float32(vp.Y) + y*float32(vp.H)/float32(l.H)
}
