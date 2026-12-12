package minimap

import "math"

// Fog of war / vision mask of the minimap (docs/ghidra/i30d G1, i31 section 2).
// The minimap owns a 200x200 byte mask over the current minimap WINDOW (not
// the world): 0x70EC50 clears it and re-fills it from the revealing units,
// the owned territories and the ten script / console reveal slots whenever
// the game clock advanced past the last rebuild. There is no explored state.
// The mask gates the unit and gold markers, dims the panel (texel 0x80000000
// where hidden) and, in RTS mode, hides hostile models outside vision.

// FogN is the mask side in cells.
const FogN = 200

// Fog is the vision mask; row = window y (top down), col = window x, before
// the minimap rotation.
type Fog struct {
	cells [FogN * FogN]bool
	// Window: origin X0, top YTop (minimap +0x1D / +0x21, the View of
	// 0x714040), extents Ex, Ey (zoom extents, ints in the original) and the
	// scales kx = panelW/ex, ky = panelH/ey (panel = minimap sprite size
	// +0xA / +0xC, 200 for the shipped art).
	X0, YTop float32
	Ex, Ey   int
	Kx, Ky   float32
}

// NewFog starts a cleared mask for the window v (ex, ey the integer zoom
// extents) with a panelW x panelH minimap sprite.
func NewFog(v View, ex, ey, panelW, panelH int) *Fog {
	f := &Fog{}
	f.Reset(v, ex, ey, panelW, panelH)
	return f
}

// Reset turns f into NewFog(v, ex, ey, panelW, panelH) in place (the rebuild
// every game tick reuses the 40000-cell mask instead of allocating one).
func (f *Fog) Reset(v View, ex, ey, panelW, panelH int) {
	*f = Fog{X0: v.X0, YTop: v.YTop, Ex: ex, Ey: ey}
	if ex > 0 {
		f.Kx = float32(panelW) / float32(ex)
	}
	if ey > 0 {
		f.Ky = float32(panelH) / float32(ey)
	}
}

// Clear is the memset(mask, 0, 40000) at the start of a rebuild.
func (f *Fog) Clear() { f.cells = [FogN * FogN]bool{} }

// Cell reports a mask cell; out-of-range cells are hidden.
func (f *Fog) Cell(col, row int) bool {
	if col < 0 || row < 0 || col >= FogN || row >= FogN {
		return false
	}
	return f.cells[row*FogN+col]
}

// VisiblePx is the marker gate of 0x70FBE0 / 0x71ABA0: mask[ftol(py)*200 +
// ftol(px)] for window pixel coordinates before rotation.
func (f *Fog) VisiblePx(px, py float32) bool {
	return f.Cell(int(px), int(py))
}

// VisibleWorld maps a world point into the window (y flipped) and tests its
// cell; points outside the window are hidden (the RTS model test 0x7190B0).
func (f *Fog) VisibleWorld(x, y float32) bool {
	dx, dy := x-f.X0, f.YTop-y
	if dx < 0 || dy < 0 || dx > float32(f.Ex) || dy > float32(f.Ey) {
		return false
	}
	return f.VisiblePx(dx*f.Kx, dy*f.Ky)
}

func (f *Fog) fillRow(row, c0, c1 int) {
	if row < 0 || row >= FogN || c1 < 0 || c0 >= FogN {
		return
	}
	c0, c1 = max(c0, 0), min(c1, FogN-1)
	for c := c0; c <= c1; c++ {
		f.cells[row*FogN+c] = true
	}
}

func clampRows(r0, r1 int) (int, int) { return max(r0, 0), min(r1, FogN-1) }

// circleRows is the shared scan of the unit reveal (0x70EC50) and the circle
// shape (0x719B40): dx, dy are the centre relative to the window (world
// units, y down), r the radius in world units. The x87 sequence is kept:
// rows ftol((dy -/+ r)*ky), half width sqrt(r*r - (row/ky - dy)^2) * (kx/ky)
// in world units, columns ftol((dx -/+ h)*kx + 0.5).
func (f *Fog) circleRows(dx, dy float32, r int) {
	fr := float32(r)
	if dx-fr > float32(f.Ex) || dy-fr > float32(f.Ey) || fr+dx < 0 || fr+dy < 0 {
		return
	}
	if f.Kx == 0 || f.Ky == 0 {
		return
	}
	ratio := f.Kx / f.Ky
	r0, r1 := clampRows(int(dy*f.Ky-fr*f.Ky), int(dy*f.Ky+fr*f.Ky))
	rr := float32(r * r)
	for row := r0; row <= r1; row++ {
		t := float32(row)/f.Ky - dy
		q := rr - t*t
		if q < 0 {
			continue
		}
		h := float32(math.Sqrt(float64(q))) * ratio
		c0 := int((dx-h)*f.Kx + 0.5)
		c1 := int((dx+h)*f.Kx + 0.5)
		if c1 < 0 || c0 >= FogN {
			continue
		}
		f.fillRow(row, c0, c1)
	}
}

// RevealUnit is the unit circle of 0x70EC50: the position is rounded to int
// (ftol(x + 0.5)), made window relative and filled with the unit's sight
// radius +0x3C1 (VISION_R 2000 by default).
func (f *Fog) RevealUnit(x, y float32, r int) {
	ix, iy := float32(int32(x+0.5)), float32(int32(y+0.5))
	f.circleRows(ix-f.X0, f.YTop-iy, r)
}

// RevealCircle is 0x719B40(x, y, r) with integer world coordinates.
func (f *Fog) RevealCircle(x, y, r int) {
	f.circleRows(float32(x)-f.X0, f.YTop-float32(y), r)
}

// RevealRect is 0x719900(x1, y1, x2, y2) (x1 < x2, y1 < y2 in world space):
// columns ftol(left*kx + 0.5) .. ftol(right*kx), rows ftol(top*ky + 0.5) ..
// ftol(bottom*ky) [C: dis 0x719988-0x719A38: c0 = ftol((x1-X0)*kx + 0.5),
// c1 = ftol((x2-X0)*kx), r0 = ftol((YTop-y2)*ky + 0.5), r1 =
// ftol((YTop-y1)*ky)]. Corners are taken as given: reversed corners fail
// the gate or give an empty row (the original memsets c1-c0+1 bytes).
func (f *Fog) RevealRect(x1, y1, x2, y2 int) {
	l, r := float32(x1)-f.X0, float32(x2)-f.X0
	t, b := f.YTop-float32(y2), f.YTop-float32(y1)
	if l > float32(f.Ex) || t > float32(f.Ey) || r < 0 || b < 0 {
		return
	}
	c0, c1 := max(int(l*f.Kx+0.5), 0), min(int(r*f.Kx), FogN-1)
	r0, r1 := clampRows(int(t*f.Ky+0.5), int(b*f.Ky))
	for row := r0; row <= r1; row++ {
		f.fillRow(row, c0, c1)
	}
}

// RevealQuad is 0x719E60 (four world points) [C: 0x719E60, dis
// 0x719F90-0x71A28E, 0x9CF77C = 0.5]. Points map to mask space; the quad is
// skipped unless some x >= 0, some x < 200 and rows trunc(minY+0.5) ..
// trunc(maxY) meet 0..199. Per row r: left 0, right 199; for each edge
// i->i+1 with yi != yj and t = (r-yi)/(yj-yi) in [0,1], a rising edge
// (yi < yj) gives col = trunc(xi+(xj-xi)*t) (>= 200 skips the row, else
// left = max), any other edge col = trunc(xi+(xj-xi)*t+0.5) (< 0 skips the
// row, else right = min). The rule depends on the winding: a reversed quad
// gives right < left. The original then memsets right-left+1 bytes, which
// is 0 or negative (a negative count would crash it); the port fills
// nothing then.
func (f *Fog) RevealQuad(pts [4][2]int) {
	var px, py [4]float32
	for i, p := range pts {
		px[i] = (float32(p[0]) - f.X0) * f.Kx
		py[i] = (f.YTop - float32(p[1])) * f.Ky
	}
	minY, maxY := py[0], py[0]
	anyGE0, anyLT200 := false, false
	for i := range 4 {
		minY, maxY = min(minY, py[i]), max(maxY, py[i])
		anyGE0 = anyGE0 || px[i] >= 0
		anyLT200 = anyLT200 || px[i] < FogN
	}
	r0, r1 := int(int32(minY+0.5)), int(int32(maxY))
	if r1 < 0 || r0 >= FogN || !anyGE0 || !anyLT200 {
		return
	}
	r0, r1 = max(r0, 0), min(r1, FogN-1)
	for row := r0; row <= r1; row++ {
		left, right, hit := 0, FogN-1, false
		for i := range 4 {
			j := (i + 1) & 3
			if py[i] == py[j] {
				continue
			}
			t := (float32(row) - py[i]) / (py[j] - py[i])
			if !(t >= 0 && t <= 1) {
				continue
			}
			hit = true
			if py[i] < py[j] {
				col := int(int32(px[i] + (px[j]-px[i])*t))
				if col >= FogN {
					hit = false
					break
				}
				left = max(left, col)
			} else {
				col := int(int32(px[i] + (px[j]-px[i])*t + 0.5))
				if col < 0 {
					hit = false
					break
				}
				right = min(right, col)
			}
		}
		if hit && right >= left {
			f.fillRow(row, left, right)
		}
	}
}

// Shape is one reveal shape of a territory or a reveal slot: kind 0 rect
// (P[0..3] = x1, y1, x2, y2), 1 circle (x, y, r), 2 quad (8 coordinates).
type Shape struct {
	Kind int
	P    [8]int
}

// Reveal dispatches a shape by kind (the switch on +0x302[i] / +0x48[i]).
func (f *Fog) Reveal(s Shape) {
	switch s.Kind {
	case 0:
		f.RevealRect(s.P[0], s.P[1], s.P[2], s.P[3])
	case 1:
		f.RevealCircle(s.P[0], s.P[1], s.P[2])
	case 2:
		f.RevealQuad([4][2]int{{s.P[0], s.P[1]}, {s.P[2], s.P[3]}, {s.P[4], s.P[5]}, {s.P[6], s.P[7]}})
	}
}

// HiddenRuns lists the hidden cells of each row as [row, c0, c1] runs (the
// overlay texels 0x80000000), for drawing the dim layer as rectangles.
func (f *Fog) HiddenRuns() [][3]int {
	var out [][3]int
	f.EachHiddenRun(func(row, c0, c1 int) { out = append(out, [3]int{row, c0, c1}) })
	return out
}

// EachHiddenRun calls fn for every HiddenRuns entry, in the same order,
// without building the list.
func (f *Fog) EachHiddenRun(fn func(row, c0, c1 int)) {
	for row := 0; row < FogN; row++ {
		cells := f.cells[row*FogN : (row+1)*FogN]
		c := 0
		for c < FogN {
			if cells[c] {
				c++
				continue
			}
			s := c
			for c < FogN && !cells[c] {
				c++
			}
			fn(row, s, c-1)
		}
	}
}

// RevealSlots are the ten script / console vision areas: ids 1..10, index =
// id-1 (0x7196E0 rect, 0x719770 circle, 0x7197F0 quad, 0x7198D0 clear). Slot
// 10 is the console's enable_fog_of_war / toggle_fog_of_war full-world rect.
const RevealSlots = 10
