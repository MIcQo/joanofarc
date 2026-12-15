package ui

import "joanofarc/internal/ui/minimap"

// MinimapClick is the RTS minimap click test for the canvas cursor (cx, cy)
// [C: dq / dis 0x717650, 0x717700, 0x71B520, 0x71B6A0, 0x715D50]. hit is the
// rectangle test 0x717650; (x, y) is the world point both 0x717700 (order)
// and 0x717240 (camera jump) compute; tile is the tail of 0x717700: the
// truncated point lies in a tile record of the current zoom (+0x1F == 0).
// Outside every tile the original gets the border record z<n>b (+0x1F == 1)
// and refuses the point.
//
// The window size +0xA / +0xC is the sprite size of the tile (zoom, 1, 1),
// which the loader 0x715D50 samples once; every shipped tile is 200x200
// [C by data], so the current zoom's tile gives the same numbers.
func MinimapClick(a Assets, l Layout, m *MinimapModel, cx, cy int) (x, y float32, hit, tile bool) {
	if a == nil || m == nil {
		return 0, 0, false, false
	}
	table := m.Stage + "W"
	first, ok := a.Sprite(table, tileName(m.Zoom, 1, 1))
	view, _, _, vok := minimapWindow(a, m)
	rows0, cols0 := tileGrid(a, table, 0)
	if !ok || !vok || rows0 <= 0 || cols0 <= 0 {
		return 0, 0, false, false
	}
	c := minimap.Click{ScreenW: l.W, W: first.Width, H: first.Height,
		Ex0: int(m.WorldW) / cols0, Ey0: int(m.WorldH) / rows0, View: view, Rot: m.Rotation}
	if !c.Hit(cx, cy) {
		return 0, 0, false, false
	}
	x, y, ok = c.World(cx, cy)
	if !ok {
		return 0, 0, true, false
	}
	rows, cols := tileGrid(a, table, m.Zoom)
	ex, ey := int(m.WorldW)/cols, int(m.WorldH)/rows
	px, py := int(x), int(y) // __ftol
	for r := 1; r <= rows && !tile; r++ {
		for col := 1; col <= cols; col++ {
			if _, ok := a.Sprite(table, tileName(m.Zoom, r, col)); ok && minimap.TileHolds(px, py, r, col, rows, ex, ey) {
				tile = true
				break
			}
		}
	}
	return x, y, true, tile
}

// MinimapWindowHolds is the window test of 0x717910 for the world point
// (x, y): the current window of m (0x714040) holds it within the zoom-0 tile
// extents minires +0x21 / +0x25. ok is false when the stage has no map grid.
func MinimapWindowHolds(a Assets, m *MinimapModel, x, y float32) (holds, ok bool) {
	if a == nil || m == nil {
		return false, false
	}
	view, _, _, vok := minimapWindow(a, m)
	rows0, cols0 := tileGrid(a, m.Stage+"W", 0)
	if !vok || rows0 <= 0 || cols0 <= 0 {
		return false, false
	}
	return view.WindowHolds(x, y, int(m.WorldW)/cols0, int(m.WorldH)/rows0), true
}
