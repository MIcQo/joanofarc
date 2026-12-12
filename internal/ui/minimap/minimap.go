// Package minimap holds the pure minimap marker placement [C: docs/ghidra/
// i2-map-rts-ui.md sec 1.5, 0x714040 / FUN_0070FA70 / 0x716010]. The window
// extents (minires+0x21.. = ftol(world size)/tile counts per zoom, i9 Q2, world
// size = .wor CreateGrid X/Y << 11) are computed by the caller and passed in.
// Rotation r=1 turns the map 90 deg counter-clockwise (east up), r=3 clockwise.
package minimap

import "math"

// Panel constants: 199x199 panel at (W-211, 10), clip W-211..W-11, 10..210.
const (
	PanelSize    float32 = 199
	PanelTop     float32 = 10
	PanelRightIn float32 = 211 // panel x = W - 211
	ClipRightIn  float32 = 11  // clip right = W - 11
	ClipBottom   float32 = 210
)

// round is FUN_00590740(x, 0, 0): round half away from zero.
func round(x float32) float32 { return float32(math.Round(float64(x))) }

// View is the per-frame window centred on the controlled hero.
type View struct {
	X0, YTop float32 // round(hx - ex/2), round(hy + ey/2)
	Ex, Ey   float32 // world units covered horizontally / vertically
}

// NewView is 0x714040: centre (hx, hy), extents (ex, ey) of the current zoom.
func NewView(hx, hy, ex, ey float32) View {
	return View{X0: round(hx - ex/2), YTop: round(hy + ey/2), Ex: ex, Ey: ey}
}

// Place maps a world point to screen pixels for a screen of width screenW and
// rotation rot (set_minimap_rotation, taken mod 4). The marker height v is
// ignored (the 2-D transform discards it).
func (v View) Place(x, y float32, screenW float32, rot int) (sx, sy float32) {
	fx := round(x) - v.X0
	fy := v.YTop - round(y)
	lx := PanelSize * fx / v.Ex
	ly := PanelSize * fy / v.Ey
	left := screenW - PanelRightIn
	switch ((rot % 4) + 4) % 4 {
	case 1:
		return left + ly, PanelTop + 200 - lx
	case 2:
		return screenW - ClipRightIn - lx, ClipBottom - ly
	case 3:
		return left + 199.5 - ly, PanelTop + lx
	}
	return left + lx, PanelTop + ly
}

// Inside reports whether the circle (sx, sy, radius) lies fully inside the
// clip rect; only then is the icon drawn.
func Inside(sx, sy, radius, screenW float32) bool {
	return sx-radius >= screenW-PanelRightIn && sx+radius <= screenW-ClipRightIn &&
		sy-radius >= PanelTop && sy+radius <= ClipBottom
}

// Radius is the cull radius +0x9B: spriteW/2 - 3 for a fixed marker (type 0),
// else sqrt(w^2 + h^2)/2 of the sprite.
func Radius(markerType int32, spriteW, spriteH float32) float32 {
	if markerType == 0 {
		return spriteW/2 - 3
	}
	return float32(math.Hypot(float64(spriteW), float64(spriteH))) / 2
}

// PulseAlpha steps a pulsing icon (flag0) by dtMs: phase = (phase +
// dt*512/1000) % 512, alpha = phase <= 256 ? phase : -phase (as a byte: the
// triangle wave 0..255..0 with a 1 s period).
func PulseAlpha(phase *int, dtMs int) uint8 {
	*phase = (*phase + dtMs*512/1000) % 512
	if *phase <= 256 {
		return uint8(min(*phase, 255))
	}
	return uint8(-*phase)
}

// PingMaskSize is the minimap object's +0xA / +0xC size the ping centre is
// scaled with [H: read as the 200-texel mask size; the rotation and the clip
// of 0x71A3B0 use 200].
const PingMaskSize float32 = 200

// PingCentre is the ping centre of 0x71A3B0 in panel space (0..199) [C: i52,
// dis 0x71A437-0x71A571, jump table 0x71A9E4]: x = (px - X0) * k, y = (YTop -
// py) * k with k = 200 / extent and px, py the ping's integer position, then
// turned by the rotation & 3 and truncated (ftol): r0 (x, y); r1 (y, 200-x);
// r2 (-x, -y), an original quirk that puts the pings off the panel; r3
// (200-y, x).
func PingCentre(v View, px, py int32, rot int) (cx, cy int32) {
	x := (float32(px) - v.X0) * (PingMaskSize / v.Ex)
	y := (v.YTop - float32(py)) * (PingMaskSize / v.Ey)
	switch rot & 3 {
	case 1:
		return int32(y), int32(200 - x)
	case 2:
		return int32(-x), int32(-y)
	case 3:
		return int32(200 - y), int32(x)
	}
	return int32(x), int32(y)
}

// PingSprite is the sprite rectangle of 0x71A3B0 (dis 0x71A700-0x71A7B0):
// x0 = ftol(cx - w*s*0.5), x1 = ftol(x0 + w*s) (y alike); ok is false when it
// lies outside the 200-texel panel (x0 >= 200, x1 < 0, y0 >= 200, y1 < 0).
func PingSprite(cx, cy int32, w, h int, s float32) (x0, y0, x1, y1 int32, ok bool) {
	x0 = int32(float32(cx) - float32(w)*s*0.5)
	y0 = int32(float32(cy) - float32(h)*s*0.5)
	x1 = int32(float32(x0) + float32(w)*s)
	y1 = int32(float32(y0) + float32(h)*s)
	return x0, y0, x1, y1, !(x0 >= 200 || x1 < 0 || y0 >= 200 || y1 < 0)
}
