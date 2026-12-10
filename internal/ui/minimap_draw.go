package ui

import (
	"fmt"
	"image/color"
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
	panel := Rect{l.W - int(minimap.PanelRightIn), int(minimap.PanelTop), int(minimap.PanelSize), int(minimap.PanelSize)}

	// World window per zoom level: tile extent = world size / tile grid of
	// that zoom (0x71B6A0 fills minires +0x21/+0x25 for zoom 0 and +0x29/+0x2D
	// for zoom 1).
	rows, cols := tileGrid(a, table, m.Zoom)
	if rows > 0 && cols > 0 && m.WorldW > 0 && m.WorldH > 0 {
		// idiv truncates: ex = ftol(+0x54)/maxCol, ey = ftol(+0x58)/maxRow [C].
		ex, ey := float32(int(m.WorldW)/cols), float32(int(m.WorldH)/rows)
		view := minimap.NewView(m.HeroX, m.HeroY, ex, ey)
		// Background tile (z<n>b) fills the panel first [H: tiled from the panel origin].
		if bg, ok := a.Sprite(table, fmt.Sprintf("z%db", m.Zoom)); ok {
			for y := 0; y < panel.H; y += bg.Height {
				for x := 0; x < panel.W; x += bg.Width {
					out.SpriteClip(LayerHUD, table, fmt.Sprintf("z%db", m.Zoom), panel.X+x, panel.Y+y, panel)
				}
			}
		}
		for r := 1; r <= rows; r++ {
			for c := 1; c <= cols; c++ {
				name := tileName(m.Zoom, r, c)
				if _, ok := a.Sprite(table, name); !ok {
					continue
				}
				// Tile world rect: x0 = ex*(c-1), top y = ey*(rows-(r-1)) (0x71B6A0);
				// one tile spans ex world units = 199 panel px, and the shipped tile
				// images are 200x200, so the blit is 1:1 [C i9 Q2].
				tx := float32(panel.X) + minimap.PanelSize*(ex*float32(c-1)-view.X0)/ex
				ty := float32(panel.Y) + minimap.PanelSize*(view.YTop-ey*float32(rows-(r-1)))/ey
				out.SpriteClip(LayerHUD, table, name, int(tx+0.5), int(ty+0.5), panel)
			}
		}
		out.Append(markers(a, l, m, view))
	}
	out.Sprite(LayerHUD, TableMapIcon, "FRAME", l.W-minimapFrameInX, minimapFrameY)
	return out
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
