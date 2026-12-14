package ui

import (
	"fmt"
	"image/color"
	"math"
	"slices"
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
	// Heading is +0x97 in degrees: the live body heading (+0x1A / (pi/180),
	// 0 = world +X, counter-clockwise) of the followed unit for types 1 and 2,
	// the file value w for type 0 (0 in every shipped .MAP).
	Heading float32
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

	// Fog is the vision mask of this frame (ui.MinimapFog over FogUnits and
	// FogShapes); nil draws no overlay and gates nothing [C i30d G1].
	Fog       *minimap.Fog
	FogUnits  []MinimapRevealer
	FogShapes []minimap.Shape
	// Gold are the S7_GOLDBAR / s7_goldbag item positions (0x71ABA0).
	Gold []MinimapPoint
	// Units are the non-hero unit markers of 0x70FBE0 (every mode).
	Units []MinimapUnit
	// Pings are the territory pings of 0x71A3B0; Clock is the game clock and
	// HeroNation the controlled hero's nation (F_ / E_ / N_ prefix).
	Pings      []MinimapPing
	Clock      int64
	HeroNation int
}

// MinimapRevealer is a unit that reveals the fog: rounded position and sight
// radius +0x3C1 (VISION_R 2000 by default).
type MinimapRevealer struct {
	X, Y float32
	R    int
}

// MinimapUnitKind selects the marker colour of 0x70FBE0.
type MinimapUnitKind int

const (
	MinimapUnitRed   MinimapUnitKind = iota // hostile (DAT_00A6A5A8)
	MinimapUnitEnemy                        // hostile, tier 4: the !ENEMY marker
	MinimapUnitWhite                        // hostile class 8 engine without crew (DAT_00A6A5A0)
	MinimapUnitGreen                        // allied, relation status 4 (DAT_00A6A59C)
	MinimapUnitBlue                         // own nation, tier < 3 (DAT_00A6A5B4)
	MinimapUnitModel                        // own nation: the !capt / !siege icon
	MinimapUnitHero                         // own nation named hero: the !joan_H ... !rich_M icon
)

// MinimapUnit is a unit marker position in the minimap frame. Icon, when
// set, is the MAPICON sprite 0x70FBE0 draws for the unit instead of a quad
// (!ENEMY, !siege, !capt and the named-hero icons; minimapUnitIcon).
type MinimapUnit struct {
	X, Y float32
	Kind MinimapUnitKind
	Icon string
}

// Minimap unit icons of 0x70FBE0 [C: dis 0x7100CF-0x7103FD (!ENEMY),
// 0x71066D (!joan, the hero blocks up to 0x71231C), 0x7126F0 (!capt),
// 0x712C21 (!siege)]: the half size h is 8.0 for the named heroes and !capt
// (both drawn over the !outbox frame first) and 7.0 for !ENEMY and !siege.
const (
	minimapIconOutbox = "!outbox"
	minimapIconEnemy  = "!ENEMY"
	minimapIconSiege  = "!siege"
	minimapIconCapt   = "!capt"
)

// minimapIconHalf returns the half size h of a unit icon and whether the
// !outbox frame goes under it.
func minimapIconHalf(icon string) (float32, bool) {
	if strings.EqualFold(icon, minimapIconEnemy) || strings.EqualFold(icon, minimapIconSiege) {
		return 7, false
	}
	return 8, true
}

// MinimapPoint is a world position.
type MinimapPoint struct{ X, Y float32 }

// MinimapPing is one intruded territory: centre (+0x28/+0x2C), owner +0x38,
// settlement scale byte +0x25 and the intrusion stamp +0xDC.
type MinimapPing struct {
	X, Y       float32
	Owner      int
	Settlement int
	Stamp      int64
}

// Minimap fog / marker constants [C].
var (
	minimapFogTint  = color.NRGBA{0, 0, 0, 0x80}     // texel 0x80000000 where hidden
	minimapGoldTint = color.NRGBA{255, 255, 0, 0xCC} // DAT_00A6A5A4
	// Unit marker tints: the constants written by 0x70DF10 (green), 0x70DF70
	// (red), 0x70E090 / 0x70DFD0 (white) and 0x70DEB0 (blue) [C], alpha 0xCC.
	minimapRedTint   = color.NRGBA{255, 0, 0, 0xCC}
	minimapGreenTint = color.NRGBA{0, 255, 0, 0xCC}
	minimapWhiteTint = color.NRGBA{255, 255, 255, 0xCC}
	minimapBlueTint  = color.NRGBA{0, 0, 255, 0xCC}
)

const tableMiniMP = "MINI_MP" // ping ring atlas F_/E_/N_ 1..3

// minimapWindow returns the current zoom's integer window extents and view.
func minimapWindow(a Assets, m *MinimapModel) (view minimap.View, ex, ey int, ok bool) {
	rows, cols := tileGrid(a, m.Stage+"W", m.Zoom)
	if rows <= 0 || cols <= 0 || m.WorldW <= 0 || m.WorldH <= 0 {
		return view, 0, 0, false
	}
	ex, ey = int(m.WorldW)/cols, int(m.WorldH)/rows
	return minimap.NewView(m.HeroX, m.HeroY, float32(ex), float32(ey)), ex, ey, true
}

// MinimapFogInto is MinimapFog rebuilt into f (nil allocates a new mask).
func MinimapFogInto(a Assets, m *MinimapModel, f *minimap.Fog) *minimap.Fog {
	view, ex, ey, ok := minimapWindow(a, m)
	if !ok {
		return nil
	}
	if f == nil {
		f = &minimap.Fog{}
	}
	f.Reset(view, ex, ey, minimap.FogN, minimap.FogN)
	for _, u := range m.FogUnits {
		f.RevealUnit(u.X, u.Y, u.R)
	}
	for _, s := range m.FogShapes {
		f.Reveal(s)
	}
	return f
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
// first, then static ones, as 0x716010(1) / 0x716010(0)), the gold markers,
// the territory pings, the fog overlay (0x70E500) and then the frame.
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
		out.Append(minimapGold(l, m, view))
		out.Append(minimapUnits(a, l, m, view))
		out.Append(minimapPings(a, l, m, view, ex))
		appendMinimapFogOverlay(out, l, m)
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
	if hr == 0 {
		// 0x71B520 returns the border record z<n>b when no tile holds the hero,
		// and that record replaces the hero tile [C: i37 sec 11.3]. Its world
		// rect is zero (0x71B6A0 memsets the records and fills the rect only
		// for tiles), so the transform divides by integer 0 and __ftol gives
		// 0x80000000, low 16 bits 0: cx = cy = 0 and the window is
		// (-100, -100, 99, 99). The border's top-left 100x100 block lands at
		// the panel centre, and the neighbours follow the tile path [C i57 D6].
		name = border
	}
	tw, th, ok := size(name)
	if !ok {
		return out
	}
	win := minimap.Window{U4: -100, U5: -100, U6: 99, U7: 99}
	if hr != 0 {
		win = minimap.TileWindow(hx, hy, x0, x1, yTop, yBot, tw, th)
	}
	blit(name, win, win, tw, th)
	// lw, lh: the sprite last looked up; 0x7141A0 keeps it in one local that
	// every found neighbour overwrites, and the right/down gates read it.
	lw, lh := tw, th
	for _, n := range minimap.NeighbourTable {
		if !win.NeighbourGate(n, lw, lh) {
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
		lw, lh = ntw, nth
		x, y, sx0, sy0, sx1, sy1 := win.NeighbourBlit(n, rot, left, ntw, nth)
		if sx0 > sx1 || sy0 > sy1 {
			continue
		}
		out.Cmds = append(out.Cmds, Cmd{Kind: CmdSprite, Layer: LayerHUD, Table: table, Sprite: nn, X: x, Y: y,
			SrcX: sx0, SrcY: sy0, CropW: sx1 - sx0 + 1, CropH: sy1 - sy0 + 1, Turn: turn, Clip: panel, Color: White})
	}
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
			// Icons are centred on the point [S]. Pulsing (flag +0xA0) icons are
			// plain upright sprites with the pulse alpha; the others are the
			// prebuilt quads of 0x716010, turned by MarkerTurn.
			if pulse {
				out.SpriteTint(LayerHUD+1, TableMapIcon, mk.Icon, int(sx)-row.Width/2, int(sy)-row.Height/2,
					color.NRGBA{255, 255, 255, m.PulseAlpha})
				continue
			}
			out.SpriteDeg(LayerHUD+1, TableMapIcon, mk.Icon, int(sx)-row.Width/2, int(sy)-row.Height/2, White,
				MarkerTurn(mk.Type, mk.Heading, m.Rotation))
		}
	}
	return out
}

// MarkerTurn is the on-screen clockwise turn (whole degrees) of a non-pulsing
// minimap marker. 0x716010 passes 0x6349B0 the angle (-w - 180) deg - r*90 deg
// for type 2 (the "Cursor" record that follows the controlled hero) and
// (-w - 270) deg for the others, w = +0x97, r = minimap rotation. Fixed icons
// (w = 0) are upright, so the quad's own turn is angle + 270 clockwise: the
// cursor arrow (drawn pointing up) turns 90 - w - 90r, which points it along
// the heading (w = 0 east -> right, w = 90 north -> up at r = 0) and turns it
// with the map; the other markers turn -w and ignore the map rotation [S:
// sign and zero fixed by the upright fixed icons and the arrow art].
func MarkerTurn(typ int32, w float32, rot int) int {
	t := -float64(w)
	if typ == 2 {
		t += 90 - 90*float64(((rot%4)+4)%4)
	}
	return normDeg(int(math.Round(t)))
}

// minimapGold is 0x71ABA0: a 2x2 quad (px -/+ 1) in (255,255,0,0xCC), layer
// 10, for a point inside the window whose fog cell is visible; the position
// uses the marker rotation cases. Without a fog mask nothing is gated.
func minimapGold(l Layout, m *MinimapModel, view minimap.View) *DrawList {
	out := &DrawList{}
	for _, g := range m.Gold {
		if m.Fog != nil && !m.Fog.VisibleWorld(g.X, g.Y) {
			continue
		}
		sx, sy := view.Place(g.X, g.Y, float32(l.W), m.Rotation)
		if !minimap.Inside(sx, sy, 0, float32(l.W)) {
			continue
		}
		out.Rect(LayerHUD+1, int(sx-1), int(sy-1), 2, 2, minimapGoldTint)
	}
	return out
}

// minimapPings is 0x71A3B0 for every active ping: the visible rings of the
// 1125 ms cycle, sprite prefix by owner, scaled by settlement and zoom,
// centred on the territory and clipped to the panel, layer 8, white. The
// centre is turned with the minimap rotation (minimap.PingCentre, 0x71A3B0
// [C: i52]). exZoom1 falls back to the current extent when the model knows no
// zoom-1 grid (scale factor 1); the original always has minires +0x29 [C: dis
// 0x71A48C-0x71A4D3, i52], so the fallback only covers missing data.
func minimapPings(a Assets, l Layout, m *MinimapModel, view minimap.View, ex float32) *DrawList {
	out := &DrawList{}
	left, top := l.W-int(minimap.PanelRightIn), int(minimap.PanelTop)
	panel := Rect{left, top, 200, 200} // source clipped to 0..199 (0x71A3B0)
	ex1 := ex
	if rows, cols := tileGrid(a, m.Stage+"W", 1); rows > 0 && cols > 0 {
		ex1 = float32(int(m.WorldW) / cols)
	}
	for _, p := range m.Pings {
		rings := minimap.PingRings(m.Clock, p.Stamp)
		if len(rings) == 0 {
			continue
		}
		sc := minimap.PingScale(p.Settlement, ex1, ex)
		cx, cy := minimap.PingCentre(view, int32(p.X), int32(p.Y), m.Rotation)
		for _, r := range rings {
			name := fmt.Sprintf("%s%d", minimap.PingPrefix(p.Owner, m.HeroNation), r)
			row, ok := a.Sprite(tableMiniMP, name)
			if !ok {
				continue
			}
			x0, y0, x1, y1, ok := minimap.PingSprite(cx, cy, row.Width, row.Height, sc)
			if !ok || x1 <= x0 || y1 <= y0 {
				continue
			}
			out.Cmds = append(out.Cmds, Cmd{Kind: CmdSprite, Layer: LayerHUD - 1, Table: tableMiniMP, Sprite: name,
				X: left + int(x0), Y: top + int(y0), DstW: int(x1 - x0), DstH: int(y1 - y0), Clip: panel, Color: White})
		}
	}
	return out
}

// appendMinimapFogOverlay draws the hidden cells of the mask as black alpha-0x80
// rectangles over the 199x199 panel, turned with the minimap rotation (the
// overlay quad of 0x70E500, layer 9). One run of hidden cells in a mask row
// is one rectangle. [C: 0x70E500, 0x6332B0] the 200-texel mask maps 1:1 to panel pixels (the
// quad shows texels 0..199 in 199 pixels; the last column is clipped).
// appendMinimapFogOverlay appends the rectangles to out (they are many: no
// intermediate list).
func appendMinimapFogOverlay(out *DrawList, l Layout, m *MinimapModel) {
	if m.Fog == nil {
		return
	}
	left, top := l.W-int(minimap.PanelRightIn), int(minimap.PanelTop)
	const n = int(minimap.PanelSize) // 199
	rot := ((m.Rotation % 4) + 4) % 4
	runs := 0
	m.Fog.EachHiddenRun(func(int, int, int) { runs++ })
	out.Cmds = slices.Grow(out.Cmds, runs)
	m.Fog.EachHiddenRun(func(row, c0, c1 int) {
		c1 = min(c1, n-1)
		if row >= n || c0 > c1 {
			return
		}
		w := c1 - c0 + 1
		var x, y, rw, rh int
		switch rot {
		case 0:
			x, y, rw, rh = left+c0, top+row, w, 1
		case 1: // map turned counter-clockwise: x <- row, y <- 199 - col
			x, y, rw, rh = left+row, top+n-1-c1, 1, w
		case 2:
			x, y, rw, rh = left+n-1-c1, top+n-1-row, w, 1
		case 3:
			x, y, rw, rh = left+n-1-row, top+c0, 1, w
		}
		out.Rect(LayerHUD, x, y, rw, rh, minimapFogTint)
	})
}

// minimapUnits is 0x70FBE0 for the non-hero units: inside the window and with a
// non-zero fog cell, a 2x2 quad (px -/+ 1, layer 10) in the colour of the
// unit's relation, or the unit's MAPICON icon (minimapUnitIcon).
func minimapUnits(a Assets, l Layout, m *MinimapModel, view minimap.View) *DrawList {
	out := &DrawList{}
	for _, u := range m.Units {
		if m.Fog != nil && !m.Fog.VisibleWorld(u.X, u.Y) {
			continue
		}
		sx, sy := view.Place(u.X, u.Y, float32(l.W), m.Rotation)
		if u.Icon != "" {
			if minimapInWindow(view, u.X, u.Y) {
				minimapUnitIcon(out, a, l, u.Icon, sx, sy)
			}
			continue
		}
		if !minimap.Inside(sx, sy, 0, float32(l.W)) {
			continue
		}
		tint := minimapRedTint
		switch u.Kind {
		case MinimapUnitWhite:
			tint = minimapWhiteTint
		case MinimapUnitGreen:
			tint = minimapGreenTint
		case MinimapUnitBlue:
			tint = minimapBlueTint
		}
		out.Rect(LayerHUD+1, int(sx)-1, int(sy)-1, 2, 2, tint)
	}
	return out
}

// minimapInWindow is the window test at the top of 0x70FBE0 (dis
// 0x70FC69-0x70FD23 for zoom 0, the same for zoom 1): dx = ftol(x + 0.5) -
// x0 and dy = yTop - ftol(y + 0.5) (double 0x9D3E18 = 0.5) must lie in
// [0, ex] and [0, ey].
func minimapInWindow(v minimap.View, x, y float32) bool {
	dx := float32(int32(float64(x)+0.5)) - v.X0
	dy := v.YTop - float32(int32(float64(y)+0.5))
	return !(v.Ex < dx) && !(v.Ey < dy) && !(dx < 0) && !(dy < 0)
}

// minimapUnitIcon draws a unit icon of 0x70FBE0 at the marker point (sx, sy)
// [C: dis 0x710121-0x7103FD]: f = round(s) (0x590740 half away from zero);
// nothing when fx > W-11, fy > 210, fx-h < W-211 or fy-h < 10; the sprite
// goes at (fx-h, fy-h), layer 9, white, unturned, through 0x633500 with
// the part u0 = w/2-h-1, v0 = ht/2-h-1 (w, ht the MAPICON row size, w/2
// truncated), u1 = w/2+h-1 unless 2h >= (W-11)-(fx-h), then u0+(W-11)-(fx-h),
// v1 = ht/2+h-1 unless 2h >= 210-(fy-h), then v0+210-(fy-h); 0x633500 maps
// the part u0..u1 x v0..v1 to (u1-u0) x (v1-v0) pixels. The named heroes and
// !capt draw the !outbox frame with the same part first.
func minimapUnitIcon(out *DrawList, a Assets, l Layout, icon string, sx, sy float32) {
	row, ok := a.Sprite(TableMapIcon, icon)
	if !ok {
		return
	}
	h, frame := minimapIconHalf(icon)
	fx := float32(math.Round(float64(sx)))
	fy := float32(math.Round(float64(sy)))
	right := float32(l.W - int(minimap.ClipRightIn))
	left := float32(l.W - int(minimap.PanelRightIn))
	if right < fx || minimap.ClipBottom < fy {
		return
	}
	fx, fy = fx-h, fy-h
	if left > fx || fy < minimap.PanelTop {
		return
	}
	u0 := int32(float32(row.Width/2) - h - 1)
	v0 := int32(float32(row.Height/2) - h - 1)
	var u1, v1 int32
	if 2*h < right-fx {
		u1 = int32(float32(row.Width/2) + h - 1)
	} else {
		u1 = int32(float32(int32(right)+u0) - fx)
	}
	if 2*h < minimap.ClipBottom-fy {
		v1 = int32(float32(row.Height/2) + h - 1)
	} else {
		v1 = int32(float32(v0+int32(minimap.ClipBottom)) - fy)
	}
	if u1 <= u0 || v1 <= v0 {
		return
	}
	draw := func(name string) {
		out.Cmds = append(out.Cmds, Cmd{Kind: CmdSprite, Layer: LayerHUD, Table: TableMapIcon, Sprite: name,
			X: int(fx), Y: int(fy), SrcX: int(u0), SrcY: int(v0), CropW: int(u1 - u0), CropH: int(v1 - v0), Color: White})
	}
	if frame {
		draw(minimapIconOutbox)
	}
	draw(icon)
}
