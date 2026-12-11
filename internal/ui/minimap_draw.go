package ui

import (
	"fmt"
	"image/color"
	"math"
	"strings"

	"joanofarc/internal/ui/minimap"
)

// MinimapMarker is one icon of a stage .MAP file after the engine resolved
// where it is: fixed markers keep their file position, type-1 markers (named
// unit) and type-2 markers (the controlled hero, the synthetic "Cursor"
// record) carry the live unit position [C: i2 sec 1].
type MinimapMarker struct {
	Name, Icon string
	Type       int32 // 0 fixed, 1 follows a unit, 2 follows the hero
	X, Y       float32
	Pulse      bool // flag0: drawn through the pulsing path
	Enabled    bool // set_minimap_icon_display_enable (default true)
}

// MinimapModel is the per-frame minimap state.
type MinimapModel struct {
	// Stage selects the tile table "<Stage>W" of INTERFAC.SET (S1L1W ...).
	Stage string
	// WorldW/WorldH are the world_array record +0x54/+0x58: the .wor file's
	// CreateGrid X/Y times 2048 (0x44E8C0, i9 Q2), e.g. 16384 for S1L1. The
	// per-tile extents are ftol(world)/tileCount (0x71B6A0).
	WorldW, WorldH float32
	Zoom           int // 0 or 1 (minires +0x21/+0x29 sets)
	HeroX, HeroY   float32
	Rotation       int // set_minimap_rotation, mod 4
	PulseAlpha     uint8
	Markers        []MinimapMarker
}

// Frame sprite (MAPICON FRAME, 216x216) at (W-215, 6) and the 199x199 panel at
// (W-211, 10) [C].
const (
	minimapFrameInX = 215
	minimapFrameY   = 6
)

// tileGrid probes the per-stage table for the tile grid of a zoom level.
func tileGrid(a Assets, table string, zoom int) (rows, cols int) {
	for r := 1; r < 16; r++ {
		if _, ok := a.Sprite(table, tileName(zoom, r, 1)); !ok {
			break
		}
		rows = r
	}
	for c := 1; c < 16; c++ {
		if _, ok := a.Sprite(table, tileName(zoom, 1, c)); !ok {
			break
		}
		cols = c
	}
	return
}

func tileName(zoom, r, c int) string { return fmt.Sprintf("z%dr%02dc%02d", zoom, r, c) }

// BuildMinimap draws the tile mosaic, then the marker icons (pulsing icons
// first, then static ones, as 0x716010(1) / 0x716010(0)), then the frame.
func BuildMinimap(a Assets, l Layout, m *MinimapModel) *DrawList {
	out := &DrawList{}
	table := m.Stage + "W"

	// World window per zoom level: tile extent = world size / tile grid of
	// that zoom (0x71B6A0 fills minires +0x21/+0x25 for zoom 0 and +0x29/+0x2D
	// for zoom 1).
	rows, cols := tileGrid(a, table, m.Zoom)
	if rows > 0 && cols > 0 && m.WorldW > 0 && m.WorldH > 0 {
		// idiv truncates: ex = ftol(+0x54)/maxCol, ey = ftol(+0x58)/maxRow [C].
		ex, ey := float32(int(m.WorldW)/cols), float32(int(m.WorldH)/rows)
		view := minimap.NewView(m.HeroX, m.HeroY, ex, ey)
		// No background tiling [C: i37 sec 11.3]: z<n>b is the border record, drawn in place
		// of a missing tile (hero tile or neighbour) by mapTiles.
		out.Append(mapTiles(a, l, m, table, rows, cols, int(ex), int(ey)))
		out.Append(markers(a, l, m, view))
	}
	out.Sprite(LayerHUD, TableMapIcon, "FRAME", l.W-minimapFrameInX, minimapFrameY)
	return out
}

// mapTiles draws the map image of 0x7141A0 [C: i10 Q7]: the hero's tile and up
// to 8 neighbours, each cropped to the 199x199 window around the hero and
// rotated by the minimap rotation. ex, ey are the tile extents in world units.
func mapTiles(a Assets, l Layout, m *MinimapModel, table string, rows, cols, ex, ey int) *DrawList {
	out := &DrawList{}
	panel := Rect{l.W - int(minimap.PanelRightIn), int(minimap.PanelTop), int(minimap.PanelSize), int(minimap.PanelSize)}
	hx, hy := int(math.Round(float64(m.HeroX))), int(math.Round(float64(m.HeroY)))
	hr, hc := 0, 0
	var x0, x1, yTop, yBot int
	for r := 1; r <= rows && hr == 0; r++ {
		for c := 1; c <= cols; c++ {
			x0, x1 = ex*(c-1), ex*c
			yTop = ey * (rows - (r - 1))
			yBot = yTop - ey
			if x0 <= hx && hx <= x1 && yBot <= hy && hy <= yTop {
				hr, hc = r, c
				break
			}
		}
	}
	border := fmt.Sprintf("z%db", m.Zoom)
	if hr == 0 {
		// 0x71B520 returns the border record z<n>b when no tile holds the hero, and
		// that one tile replaces the hero tile [C: i37 sec 11.3]. [H] the border has
		// no world extent, so it is blitted whole at the panel origin.
		if bw, bh, ok := sizeOf(a, table, border); ok {
			rot := ((m.Rotation % 4) + 4) % 4
			out.Cmds = append(out.Cmds, Cmd{Kind: CmdSprite, Layer: LayerHUD, Table: table, Sprite: border, X: panel.X, Y: panel.Y,
				SrcX: 0, SrcY: 0, CropW: min(bw, panel.W), CropH: min(bh, panel.H), Turn: minimap.TurnCW(rot), Clip: panel, Color: White})
		}
		return out
	}
	left := l.W - int(minimap.PanelRightIn)
	rot := ((m.Rotation % 4) + 4) % 4
	turn := minimap.TurnCW(rot)
	size := func(name string) (int, int, bool) {
		row, ok := a.Sprite(table, name)
		return row.Width, row.Height, ok
	}
	blit := func(name string, w, dw minimap.Window, tw, th int) {
		sx0, sy0, sx1, sy1, ok := w.Crop(tw, th)
		if !ok {
			return
		}
		x, y := dw.Dest(rot, left)
		out.Cmds = append(out.Cmds, Cmd{Kind: CmdSprite, Layer: LayerHUD, Table: table, Sprite: name, X: x, Y: y,
			SrcX: sx0, SrcY: sy0, CropW: sx1 - sx0 + 1, CropH: sy1 - sy0 + 1, Turn: turn, Clip: panel, Color: White})
	}
	name := tileName(m.Zoom, hr, hc)
	tw, th, ok := size(name)
	if !ok {
		return out
	}
	win := minimap.TileWindow(hx, hy, x0, x1, yTop, yBot, tw, th)
	blit(name, win, win, tw, th)
	for _, n := range minimap.NeighbourTable {
		if !win.Needed(n, tw, th) {
			continue
		}
		nr, nc := hr+n.DRow, hc+n.DCol
		nn := tileName(m.Zoom, nr, nc)
		ntw, nth, ok := size(nn)
		if nr < 1 || nc < 1 || nr > rows || nc > cols || !ok {
			// 0x71B3B0 falls back to the border record, which every caller draws
			// [C: i38 sec 3.3; i24 sec 3 "draws nothing" is wrong].
			nn = border
			if ntw, nth, ok = size(nn); !ok {
				continue // no border record at this zoom: lookup returns 0
			}
		}
		// The window in the neighbour's pixel space: the tile left/above uses
		// its own size, the tile right/below the current tile's [i24 sec 3, i38].
		// The original crops with the neighbour's real size on the left/up
		// side but hard-codes 200 in the destination terms [C i24 s3].
		dx, dy, ddx, ddy := 0, 0, 0, 0
		switch {
		case n.DCol < 0:
			dx, ddx = ntw, 200
		case n.DCol > 0:
			dx, ddx = -tw, -tw
		}
		switch {
		case n.DRow < 0:
			dy, ddy = nth, 200
		case n.DRow > 0:
			dy, ddy = -th, -th
		}
		if n.DCol > 0 && n.DRow < 0 && rot == 3 {
			ddx = -200 // up-right r3 y = 210-u4 hard-codes 200 [C]
		}
		blit(nn, win.Shift(dx, dy), win.Shift(ddx, ddy), ntw, nth)
	}
	return out
}

func sizeOf(a Assets, table, name string) (int, int, bool) {
	row, ok := a.Sprite(table, name)
	return row.Width, row.Height, ok
}

func markers(a Assets, l Layout, m *MinimapModel, view minimap.View) *DrawList {
	out := &DrawList{}
	sw := float32(l.W)
	for _, pulse := range []bool{true, false} {
		for _, mk := range m.Markers {
			if !mk.Enabled || mk.Pulse != pulse {
				continue
			}
			row, ok := a.Sprite(TableMapIcon, strings.TrimSpace(mk.Icon))
			if !ok {
				continue
			}
			sx, sy := view.Place(mk.X, mk.Y, sw, m.Rotation)
			if !minimap.Inside(sx, sy, minimap.Radius(mk.Type, float32(row.Width), float32(row.Height)), sw) {
				continue
			}
			tint := White
			if pulse {
				tint = color.NRGBA{255, 255, 255, m.PulseAlpha}
			}
			// Icons are centred on the point [S]. The hero marker (!joan_H/_M) is upright and does
			// not pulse [C i9 Q2]; only flag +0xA0 .map icons pulse.
			out.SpriteTint(LayerHUD+1, TableMapIcon, mk.Icon, int(sx)-row.Width/2, int(sy)-row.Height/2, tint)
		}
	}
	return out
}
