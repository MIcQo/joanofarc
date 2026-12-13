package ui

import (
	"image/color"
	"strconv"
)

// Bow range-mode crosshair 0x42A8A0 [C: docs/ghidra/i45-camera-aim.md sec 4]:
// an animated int8x6 texture (ArcherIcon1..5, ArcherIconLocked1..5 with an
// aim-assist lock) centred on the screen at (W/2-15, H/2-15), layer 10,
// tinted by the ammo and lock state.

// CrosshairLayer is the draw layer argument of 0x6332B0.
const CrosshairLayer = 10

// Crosshair tints passed through 0x42A260 (r, g, b, a) [S: byte order].
var (
	CrosshairNoAmmo = color.NRGBA{0xAA, 0, 0, 0xFF}
	CrosshairFree   = color.NRGBA{0xFF, 0xFF, 0, 0xFF}
	CrosshairLocked = color.NRGBA{0, 0xFF, 0, 0xFF}
)

// CrosshairModel is the range-mode state the crosshair shows.
type CrosshairModel struct {
	Show   bool
	Frame  int  // ctl+0xBF, 1..12 (0 or out of range resets to 1)
	Locked bool // ctl+0xBB != 0
	NoAmmo bool // no equipment, no ammo slot or an empty stack
}

// CrosshairIcon maps the frame counter to the texture index: 1,2,11,12 -> 1;
// 3,10 -> 2; 4,9 -> 3; 5,8 -> 4; 6,7 -> 5.
func CrosshairIcon(frame int) int {
	switch frame {
	case 3, 10:
		return 2
	case 4, 9:
		return 3
	case 5, 8:
		return 4
	case 6, 7:
		return 5
	}
	return 1
}

// CrosshairTexture is the int8x6 texture name of a frame.
func CrosshairTexture(frame int, locked bool) string {
	if locked {
		return "ArcherIconLocked" + strconv.Itoa(CrosshairIcon(frame))
	}
	return "ArcherIcon" + strconv.Itoa(CrosshairIcon(frame))
}

// BuildCrosshair draws the crosshair at its texture size; a texture that
// does not load is drawn 32 x 32 [PORT] so the renderer reports it missing.
func BuildCrosshair(a Assets, l Layout, m CrosshairModel) *DrawList {
	out := &DrawList{}
	if !m.Show {
		return out
	}
	name := CrosshairTexture(m.Frame, m.Locked)
	w, h := 32, 32
	if a != nil {
		if img, err := a.Atlas(name); err == nil && img != nil {
			w, h = img.Bounds().Dx(), img.Bounds().Dy()
		}
	}
	c := CrosshairFree
	switch {
	case m.NoAmmo:
		c = CrosshairNoAmmo
	case m.Locked:
		c = CrosshairLocked
	}
	out.Cmds = append(out.Cmds, Cmd{Kind: CmdImage, Layer: CrosshairLayer, Sprite: name, CropW: w, CropH: h,
		X: l.W/2 - 15, Y: l.H/2 - 15, W: w, H: h, Color: c})
	return out
}
