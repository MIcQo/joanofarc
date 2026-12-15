package minimap

// Click is the geometry of the RTS minimap click [C: dq / dis 0x717650,
// 0x717700, 0x717240].
type Click struct {
	ScreenW int // DAT_00A4885C
	// W, H are minimap +0xA / +0xC: the sprite size of the tile record
	// 0x71B3B0(zoom, 1, 1), read by the loader 0x715D50.
	W, H int
	// Ex0, Ey0 are minires +0x21 / +0x25, the zoom-0 tile extents: both
	// 0x717700 and 0x717240 read these two fields at every zoom level.
	Ex0, Ey0 int
	// View is the window origin +0x1D / +0x21 of the current zoom (0x714040).
	View View
	Rot  int // +0x2B
}

// Hit is 0x717650: the cursor lies in (W-211, 10) .. (W-211+w, 10+h), both
// ends inclusive (0x593980).
func (c Click) Hit(cx, cy int) bool {
	left := c.ScreenW - int(PanelRightIn)
	return cx >= left && cy >= int(PanelTop) && cx <= left+c.W && cy <= int(PanelTop)+c.H
}

// World maps the cursor to the world point of 0x717700 / 0x717240: the panel
// offset turned back by the rotation +0x2B (the C remainder of 4), scaled
// with integer divisions (imul, cltd, idiv) and added to the window origin.
// ok is false for a rotation outside 0..3 (the switch has no such case and
// the original then reads unset locals) and for a zero window size.
func (c Click) World(cx, cy int) (x, y float32, ok bool) {
	if c.W == 0 || c.H == 0 {
		return 0, 0, false
	}
	left := c.ScreenW - int(PanelRightIn) // W - 0xD3
	right := c.ScreenW - 11               // W - 0xB
	var lx, ly int
	switch c.Rot {
	case 0:
		lx, ly = cx-left, cy-10
	case 1:
		lx, ly = 0xD2-cy, cx-left
	case 2:
		lx, ly = right-cx, 0xD2-cy
	case 3:
		lx, ly = cy-10, right-cx
	default:
		return 0, 0, false
	}
	return float32(lx*c.Ex0/c.W) + c.View.X0, c.View.YTop - float32(ly*c.Ey0/c.H), true
}

// TileHolds is the rectangle test of the tile lookup 0x71B520 for the record
// of row r, column c (1-based) of a grid with rows rows whose tiles cover
// (ex, ey) world units, as 0x71B6A0 fills it: x in [ex*(c-1), ex*c-1] and y
// in [ey*(rows-r)-1, ey*(rows-r+1)], the two "-1" ends clamped at 0.
func TileHolds(px, py, r, c, rows, ex, ey int) bool {
	x0, x1 := ex*(c-1), max(ex*c-1, 0)
	yTop, yBot := ey*(rows-(r-1)), max(ey*(rows-r)-1, 0)
	return x0 <= px && px <= x1 && py <= yTop && yBot <= py
}

// Local is 0x70FA70: the world point in the window frame, x = round(x) - X0
// and y = YTop - round(y) (round = 0x590740; the height is ignored).
func (v View) Local(x, y float32) (lx, ly float32) {
	return round(x) - v.X0, v.YTop - round(y)
}

// WindowHolds is the window tail of 0x717910: the point's Local lies in
// 0..ex0 x 0..ey0, both ends inclusive, with ex0 / ey0 the zoom-0 extents
// minires +0x21 / +0x25 (read as int, compared as float).
func (v View) WindowHolds(x, y float32, ex0, ey0 int) bool {
	lx, ly := v.Local(x, y)
	return lx <= float32(ex0) && ly <= float32(ey0) && lx >= 0 && ly >= 0
}
