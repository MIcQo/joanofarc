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

// WipeModel is the cut-scene overlay of the frame (script.CutScene.Overlay).
type WipeModel struct {
	Visible bool
	Alpha   float64 // 0..1 black alpha (state 4 fade, 1 otherwise)
	Sweep   bool    // states 6/8: the textured wipe edge at Offset
	Offset  int     // screen x of the texture's left edge (-TexW..W)
	TexW    int     // wipe texture width; 0 = WipeTexW
}

// BuildWipe emits the black quad / sweeping wipe. The horizontal flip of the
// texture (+0x3E) is not modelled [H].
func BuildWipe(l Layout, m WipeModel) *DrawList {
	out := &DrawList{}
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
		out.Image(WipeLayer, WipeAtlas, x0-m.Offset, 0, x1-x0, WipeTexH, x0, 0, x1-x0, l.H)
	}
	// Black fill from the sprite's right edge to the canvas edge.
	if bx := max(m.Offset+texW, 0); bx < l.W {
		out.Rect(WipeLayer, bx, 0, l.W-bx, l.H, color.NRGBA{0, 0, 0, 255})
	}
	return out
}
