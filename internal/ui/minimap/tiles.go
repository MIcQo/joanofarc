package minimap

import "math"

// Tile transform of 0x7141A0 [C: docs/ghidra/i10-messages-levelup.md Q7 steps
// 1-5; the neighbour tables are [H]]. The map image is drawn as up to 9 tile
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

// Shift moves the window into the pixel space of a neighbouring tile: dc/dr are
// the column/row offsets (-1 left/up, +1 right/down); size is the pixel size
// that separates the two tiles (the neighbour's own width/height on the
// left/up side, the current tile's on the right/down side) [H].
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
// and panel left edge left = W-211 (top is 10), the tables of step 5. They are
// verified for the hero's own tile; neighbours reuse them with the shifted
// window [H].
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
// [C i24 s3]. The three unknown diagonal x-bases (up-right r1, down-right r2/r3)
// follow the generic shifted-window rule [H].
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
