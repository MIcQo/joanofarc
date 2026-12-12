package minimap

import "math"

// Tile transform of 0x7141A0 [C: docs/ghidra/i10-messages-levelup.md Q7 steps
// 1-5; the neighbour tables: NeighbourBlit, read from 0x7141A0 l.168-766]. The map image is drawn as up to 9 tile
// sprites, each cropped to the window around the hero (u4..u6 = 200 tile
// pixels, the 199-px panel clips the last column) and rotated by r*90 degrees counter-clockwise (set_minimap_rotation).

// Window is the hero window in the pixel space of one tile (u4..u7, inclusive).
type Window struct{ U4, U5, U6, U7 int }

// TileWindow is steps 3-4: the hero at integer (hx, hy) inside the tile whose
// world rectangle is x0..x1 (left, right) and yBot..yTop; tw/th the sprite size.
// cx = (i16)ftol(tw*(hx-x0)/(x1-x0)), cy = (i16)ftol(th*(yTop-hy)/(yTop-yBot)),
// u4 = cx-100, u5 = cy-100, u6 = cx+99, u7 = cy+99.
func TileWindow(hx, hy, x0, x1, yTop, yBot, tw, th int) Window {
	cx := int(int16(math.Trunc(float64(tw) * float64(hx-x0) / float64(x1-x0))))
	cy := int(int16(math.Trunc(float64(th) * float64(yTop-hy) / float64(yTop-yBot))))
	return Window{U4: cx - 100, U5: cy - 100, U6: cx + 99, U7: cy + 99}
}

// Shift moves the window by (dx, dy) tile pixels.
func (w Window) Shift(dx, dy int) Window {
	return Window{w.U4 + dx, w.U5 + dy, w.U6 + dx, w.U7 + dy}
}

// Crop is step 5: the source rectangle inclusive of a tile of size tw x th.
// ok is false when the window misses the tile.
func (w Window) Crop(tw, th int) (sx0, sy0, sx1, sy1 int, ok bool) {
	sx0, sy0 = max(w.U4, 0), max(w.U5, 0)
	sx1, sy1 = min(w.U6, tw-1), min(w.U7, th-1)
	return sx0, sy0, sx1, sy1, sx0 <= sx1 && sy0 <= sy1
}

// Dest is the destination top-left of the cropped tile for rotation r (0..3)
// and panel left edge left = W-211 (top is 10), the tables of step 5 for the
// hero's own tile (0x7141A0 l.102-162). Neighbours use NeighbourBlit.
func (w Window) Dest(r, left int) (x, y int) {
	u4, u5 := w.U4, w.U5
	switch ((r % 4) + 4) % 4 {
	case 1:
		x, y = left-min(u5, 0), 10
		if u4 >= 0 {
			y = u4 + 10
		}
	case 2:
		x, y = left, 10
		if u4 >= 0 {
			x = left + u4
		}
		if u5 >= 0 {
			y = u5 + 10
		}
	case 3:
		x, y = left, 10
		if u5 >= 0 {
			x = left + u5
		}
		if u4 < 0 {
			y = 10 - u4
		}
	default:
		x, y = left-min(u4, 0), 10-min(u5, 0)
	}
	return x, y
}

// Neighbour is one of the up to 8 extra tiles drawn when the window leaves the
// hero's tile.
type Neighbour struct{ DCol, DRow int }

// NeighbourTable lists the neighbours in the order the original tests them:
// left, up, down, right, then up-left, up-right, down-left, down-right
// [C i24 s3, 0x7141A0 l.218-703].
var NeighbourTable = [8]Neighbour{
	{-1, 0}, {0, -1}, {0, 1}, {1, 0},
	{-1, -1}, {1, -1}, {-1, 1}, {1, 1},
}

// Needed reports whether the window leaves the tile on the side(s) of n.
func (w Window) Needed(n Neighbour, tw, th int) bool {
	if n.DCol < 0 && w.U4 >= 0 || n.DCol > 0 && w.U6 <= tw-1 {
		return false
	}
	if n.DRow < 0 && w.U5 >= 0 || n.DRow > 0 && w.U7 <= th-1 {
		return false
	}
	return true
}

// TurnCW is the clockwise quarter-turn count of a sprite draw for the
// counter-clockwise map rotation r.
func TurnCW(r int) int { return (4 - ((r%4)+4)%4) % 4 }

// NeighbourGate is the draw condition of neighbour n in 0x7141A0: the window
// leaves the tile on the side(s) of n. The right/down tests compare u6/u7
// with the size of the sprite last looked up (lw, lh: the hero tile's, then
// that of every neighbour found so far, l.225/305/384/464/544/597/653: the
// original reuses one local), the left/up tests only the sign of u4/u5.
func (w Window) NeighbourGate(n Neighbour, lw, lh int) bool {
	if n.DCol < 0 && w.U4 >= 0 || n.DCol > 0 && w.U6 < lw {
		return false
	}
	if n.DRow < 0 && w.U5 >= 0 || n.DRow > 0 && w.U7 < lh {
		return false
	}
	return true
}

// NeighbourBlit is one neighbour block of 0x7141A0 (l.218-766): the
// destination top-left for rotation r and the inclusive source rectangle in
// the neighbour sprite (nw x nh). left = W-211. The window is the hero's
// (u4..u7 in the hero tile's pixels). A left/up neighbour is cropped from
// nw+u4 / nh+u5 to its last pixel; a right/down one from 0 to u6-nw / u7-nh
// (the neighbour's own size, not clamped); the other axis keeps the hero
// crop clamped to the neighbour. The destinations transcribe the switch on
// +0x2B & 3 of each block: left/up offsets hard-code 200 (W-11+u, u+210),
// right/down offsets use the neighbour's size (+0x34 / +0x36). bx/by are
// the hero tile's r0 base (left - min(u4,0), 10 - min(u5,0)).
func (w Window) NeighbourBlit(n Neighbour, r, left, nw, nh int) (x, y, sx0, sy0, sx1, sy1 int) {
	a, b := w.U4, w.U5
	bx, by := left-min(a, 0), 10-min(b, 0)
	pos := func(v, base int) int { // v < 0 ? base : base + v
		if v < 0 {
			return base
		}
		return base + v
	}
	sx0, sx1 = max(a, 0), min(w.U6, nw-1)
	sy0, sy1 = max(b, 0), min(w.U7, nh-1)
	switch {
	case n.DCol < 0:
		sx0, sx1 = nw+a, nw-1
	case n.DCol > 0:
		sx0, sx1 = 0, w.U6-nw
	}
	switch {
	case n.DRow < 0:
		sy0, sy1 = nh+b, nh-1
	case n.DRow > 0:
		sy0, sy1 = 0, w.U7-nh
	}
	rot := ((r % 4) + 4) % 4
	switch [2]int{n.DCol, n.DRow} {
	case [2]int{-1, 0}: // left, l.236-266
		switch rot {
		case 0:
			x, y = left, by
		case 1:
			x, y = left-min(b, 0), a+210
		case 2:
			x, y = left+200+a, pos(b, 10)
		default:
			x, y = pos(b, left), 10
		}
	case [2]int{0, -1}: // up, l.316-346
		switch rot {
		case 0:
			x, y = bx, 10
		case 1:
			x, y = left, pos(a, 10)
		case 2:
			x, y = pos(a, left), b+210
		default:
			x, y = left+200+b, 10-min(a, 0)
		}
	case [2]int{0, 1}: // down, l.395-425
		switch rot {
		case 0:
			x, y = bx, by+nh-b
		case 1:
			x, y = left+nh-b, pos(a, 10)
		case 2:
			x, y = pos(a, left), 10
		default:
			x, y = left, 10-min(a, 0)
		}
	case [2]int{1, 0}: // right, l.475-505
		switch rot {
		case 0:
			x, y = bx+nw-a, by
		case 1:
			x, y = left-min(b, 0), 10
		case 2:
			x, y = left, pos(b, 10)
		default:
			x, y = pos(b, left), nw+10-a
		}
	case [2]int{-1, -1}: // up-left, l.555-570
		switch rot {
		case 0:
			x, y = left, 10
		case 1:
			x, y = left, a+210
		case 2:
			x, y = left+200+a, b+210
		default:
			x, y = left+200+b, 10
		}
	case [2]int{1, -1}: // up-right, l.608-626
		switch rot {
		case 0:
			x, y = bx+nw-a, 10
		case 1:
			x, y = left, 10
		case 2:
			x, y = left, b+210
		default:
			x, y = left+200+b, 210-a
		}
	case [2]int{-1, 1}: // down-left, l.664-682
		switch rot {
		case 0:
			x, y = left, by+nh-b
		case 1:
			x, y = left+nh-b, a+210
		case 2:
			x, y = left+200+a, 10
		default:
			x, y = left, 10
		}
	default: // down-right, l.721-740
		switch rot {
		case 0:
			x, y = bx+nw-a, by+nh-b
		case 1:
			x, y = left+nh-b, 10
		case 2:
			x, y = left, 10
		default:
			x, y = left, 10+nw-a
		}
	}
	return
}
