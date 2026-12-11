package ui

// MinimapZoom0Extents are the zoom-0 minimap window extents in world units
// (minimap info +0x21/+0x25, filled by 0x71B6A0): ftol(world size) / tile
// grid of zoom 0, integer division [C i32 3.1]. ok is false when the stage
// has no zoom-0 tiles or no world size (the minimap is off).
func MinimapZoom0Extents(a Assets, stage string, worldW, worldH float32) (ex, ey float32, ok bool) {
	rows, cols := tileGrid(a, stage+"W", 0)
	if rows <= 0 || cols <= 0 || worldW <= 0 || worldH <= 0 {
		return 0, 0, false
	}
	return float32(int(worldW) / cols), float32(int(worldH) / rows), true
}
