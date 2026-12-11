package ui

import "image/color"

// Cut-scene wipe (cut_scene interface draw 0x6CA230) [C: i9 Q6]. The sweeping
// image is int8x6/cut_scene_texture.dds, 512 x 1024 (DXT5), drawn stretched to
// the canvas height at x = offset; right of it a solid black fill covers the
// rest of the screen. State 7 is a full-screen black quad, state 4 the plain
// alpha fade.
const (
	WipeAtlas    = "cut_scene_texture"
	WipeTexW     = 512  // texture width (+0x3C) [S: width field identity inferred from use]
	WipeTexH     = 1024 // texture height (+0x40)
	WipeLayer    = 10
	wipeBlackRGB = 0
)

// Letterbox bars [C: i10 Q6]: height = ftol(float(W*55/640) * alpha/255), black,
// layer 10, drawn while the cut-scene object is active and not in state 6.
const letterboxNum, letterboxDen = 55, 640

// LetterboxHeight is the bar height for a canvas width and bar alpha (0..255):
// 88 px at W=1024 with alpha 255.
func LetterboxHeight(w int, alpha float64) int {
	base := w * letterboxNum / letterboxDen
	return int(float32(base) * float32(alpha) / 255)
}

// DialogGateOpen is the dialog draw gate: letterbox state 2 with alpha 255.
func DialogGateOpen(state int, alpha float64) bool { return state == 2 && alpha >= 255 }

// WipeModel is the cut-scene overlay of the frame (script.CutScene.Overlay).
type WipeModel struct {
	// Bars: the cut-scene object is active; BarState/BarAlpha (0..255) are its
	// +0xF / +0xB, BarOpaque forces the bar colour alpha to 255 (states 7, 8).
	Bars      bool
	BarState  int
	BarAlpha  float64
	BarOpaque bool
	State     int  // states 6 / 8 pick the side of the black fill
	Flip      bool // +0x3E mirrored texture
	Visible   bool
	Alpha     float64 // 0..1 black alpha (state 4 fade, 1 otherwise)
	Sweep     bool    // states 6/8: the textured wipe edge at Offset
	Offset    int     // screen x of the texture's left edge (-TexW..W)
	TexW      int     // wipe texture width; 0 = WipeTexW
}

// BuildLetterbox emits the two black bars (0x6CA457..6CA4FE); they are the
// backdrop of the dialog, so a caller drawing a dialog emits them first.
func BuildLetterbox(l Layout, m WipeModel) *DrawList {
	out := &DrawList{}
	if m.Bars && m.BarState != 6 {
		if h := LetterboxHeight(l.W, m.BarAlpha); h > 1 {
			a := uint8(min(max(m.BarAlpha, 0), 255))
			if m.BarOpaque {
				a = 255
			}
			c := color.NRGBA{wipeBlackRGB, wipeBlackRGB, wipeBlackRGB, a}
			out.Rect(WipeLayer, 0, 0, l.W, h, c)
			out.Rect(WipeLayer, 0, l.H-h, l.W, h, c)
		}
	}
	return out
}

// BuildWipe emits the letterbox bars, then the black quad / sweeping wipe.
func BuildWipe(l Layout, m WipeModel) *DrawList {
	out := BuildLetterbox(l, m)
	if !m.Visible {
		return out
	}
	if !m.Sweep {
		a := uint8(min(max(m.Alpha, 0), 1)*255 + 0.5)
		out.Rect(WipeLayer, 0, 0, l.W, l.H, color.NRGBA{wipeBlackRGB, wipeBlackRGB, wipeBlackRGB, a})
		return out
	}
	texW := m.TexW
	if texW <= 0 {
		texW = WipeTexW
	}
	// Visible part of the sprite: [max(offset,0), min(offset+texW, W)).
	x0, x1 := max(m.Offset, 0), min(m.Offset+texW, l.W)
	if x1 > x0 {
		srcX := x0 - m.Offset
		if m.Flip { // the mirrored image's visible part is the opposite source range (i10 Q6)
			srcX = texW - (x1 - m.Offset)
		}
		out.Image(WipeLayer, WipeAtlas, srcX, 0, x1-x0, WipeTexH, x0, 0, x1-x0, l.H)
		if m.Flip {
			out.Cmds[len(out.Cmds)-1].Flip = true
		}
	}
	black := color.NRGBA{0, 0, 0, 255}
	if m.State == 8 {
		// State 8 fills the side the sweep has not reached: (0,0)-(offset-1).
		if bx := min(m.Offset, l.W); bx > 0 {
			out.Rect(WipeLayer, 0, 0, bx, l.H, black)
		}
	} else if bx := max(m.Offset+texW, 0); bx < l.W {
		// State 6: from the sprite's right edge to the canvas edge.
		out.Rect(WipeLayer, bx, 0, l.W-bx, l.H, black)
	}
	return out
}
