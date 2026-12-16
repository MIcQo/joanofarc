package world

import (
	"math"
	"strconv"
	"strings"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/resources"
)

// Dynamic grass (dyngrass.cpp, docs/ghidra/i39 2.1, tick 0x464740, patch
// generation 0x465A20, merge 0x466560). The field covers the camera's
// surroundings with 192-unit patches (3 x 3 terrain cells of 64). A patch
// takes the majority texture of its 9 cells and scatters the DYNGRASS.RES
// models of that texture; every random number comes from the gameplay RNG
// (0xA45FA8, the port's Sim stream), so grass generation and the wind gusts
// advance the same sequence as combat and AI, in the original order:
//
//   - patches every 3 cells for gx in [ceil(floor((cx-R)/64)/3)*3,
//     floor(floor((cx+R)/64)/3)*3], x outer, y inner, ascending;
//   - a kept patch moves to the new list unchanged; a missing one is built
//     while the per-tick budget lasts (1, or trunc((R/192*2+2)^2) while the
//     list holds fewer than 2 patches); the rest is destroyed;
//   - per model line (file order): rand(100) < b, n = max(1, a*density/100)
//     instances, each drawing its rotation (tilt first, then yaw), then
//     x = rand(192), y = rand(192), before any rejection;
//   - wind on the scaled clock, dt = min(ms*0.001, 0.05) s, one gust
//     random draw set per tick.
//
// Coordinates are world units; the terrain origin (+0x44/+0x48) converts them
// to cells. The render side draws each instance with the two-bone sway
// weight SwayWeight and displaces bone 1 by Wind().

// Grass constants (0x9D0748 64.0, 0x9D0754 192.0, 0x9CF9C4 100.0).
const (
	GrassCell        = 64
	GrassPatchCells  = 3
	GrassPatchSize   = GrassCell * GrassPatchCells // 192
	GrassNearAlpha   = 100                         // full alpha inside this distance
	GrassMaxVerts    = 0xCCB                       // merge limits of 0x466560
	GrassMaxIndices  = 0x3332
	grassMinRadius   = 100
	grassDegToRad    = 0.017453292519943295
	grassDegToRadF32 = float32(0.017453292) // 0x9CF884
)

// GrassModelDef is one DYNGRASS.RES model line (0x487F70, 14 bytes): a =
// instances per patch at density 100, b = percent chance per patch, c = yaw
// (radians, negative = random), d = tilt (radians, 0 = none).
type GrassModelDef struct {
	Path string
	A, B int
	C, D float32
}

// GrassInstance is one placed model.
type GrassInstance struct {
	Model string
	// Pos is the world position (z already lowered by 10 on medium slopes).
	Pos [3]float32
	// Yaw and Tilt are the rotation 0x60BF40(yaw, tilt, 0) in radians: about
	// Z, then about the yawed local Y axis [C i55 Q5].
	Yaw, Tilt float32
}

// GrassPatch is one 192-unit patch (record 0x66 bytes).
type GrassPatch struct {
	GX, GY int // cell coordinates of the patch corner (multiples of 3)
	// X0, Y0 are the world corner (gx*64, gy*64).
	X0, Y0 float32
	// Instances is the merged content (nil: empty patch, no actor).
	Instances []GrassInstance
	// Texture is the voted terrain texture index (-1: no vote / no record).
	Texture int
	Verts   int
	Indices int
	// Visible, Alpha and Translucent are the per-tick distance fade
	// (plane flag +0x104 = Translucent).
	Visible     bool
	Alpha       uint8
	Translucent bool
}

// HasActor reports whether the patch built geometry (patch +0x28 != 0).
func (p *GrassPatch) HasActor() bool { return len(p.Instances) > 0 }

// GrassField is the dyngrass object (0x4641A0).
type GrassField struct {
	GRI *resources.GRI
	// OriginX/OriginY are the terrain origin in world units (+0x44/+0x48).
	OriginX, OriginY int32
	// StageType is DAT_00A58FA7 (record "<texture>_M<stage type>").
	StageType int
	// Enabled is CONFIG +0x9F; Radius R = max(CONFIG +0xA0, 100); Density is
	// CONFIG +0xA4.
	Enabled bool
	Radius  float32
	Density int
	// RNG is the gameplay generator (0xA45FA8).
	RNG *rng.LCG
	// Resolve reports whether a model loads (item type != 0); nil = all do.
	// A model that does not resolve skips its rand(100) draw.
	Resolve func(path string) bool
	// ModelSize returns a model's vertex and index counts for the merge
	// limits; nil = no limit.
	ModelSize func(path string) (verts, indices int)

	defs    map[string][]GrassModelDef // lower-cased record code
	patches []*GrassPatch
	spare   []*GrassPatch // the previous tick's patch array, reused by Tick
	built   int           // patches generated so far (tests)

	w, v, g [3]float32 // wind offset +0x1A9, velocity +0x1B5, gust +0x1C1
	t       float32    // gust timer +0x1CD
}

// NewGrassField builds the field. defs are the DYNGRASS.RES records; the
// model line fields "path : a : b : c : d" are read from GrassModel (Count =
// a, Percent = b, A = c degrees, B = d degrees).
func NewGrassField(g *resources.GRI, defs []resources.GrassDef, r *rng.LCG) *GrassField {
	f := &GrassField{GRI: g, RNG: r, Radius: 800, Density: 100, defs: map[string][]GrassModelDef{}}
	f.w = [3]float32{10, 0, 0}
	for _, d := range defs {
		var ms []GrassModelDef
		for _, m := range d.Models {
			ms = append(ms, GrassModelDef{Path: m.Path, A: m.Count, B: m.Percent,
				C: float32(float64(m.A) * grassDegToRad), D: float32(float64(m.B) * grassDegToRad)})
		}
		f.defs[strings.ToLower(strings.TrimSpace(d.Code))] = ms
	}
	return f
}

// SetRadius applies the grass-distance option: R = max(v, 100).
func (f *GrassField) SetRadius(v float32) { f.Radius = max(v, grassMinRadius) }

// SetEnabled is 0x464600: turning grass off destroys every patch.
func (f *GrassField) SetEnabled(on bool) {
	f.Enabled = on
	if !on {
		f.patches = nil
	}
}

// Patches returns the live patches in list order.
func (f *GrassField) Patches() []*GrassPatch { return f.patches }

// Built returns how many patches were generated so far.
func (f *GrassField) Built() int { return f.built }

// Wind returns the wind offset W (bone 1 translation of every patch).
func (f *GrassField) Wind() [3]float32 { return f.w }

// SwayWeight is the bone-0 weight 1 - k*(z/H)^2 of a vertex at model height z
// in a model of top height H (H = max(1, highest vertex z)): k = 0 from H 80
// up, (80-H)/40 from 40 to 80, H/40 below 40 (0x9CFC38 80.0, 0x9CFF38 40.0).
// The vertex moves by (1 - weight) * Wind().
func SwayWeight(z, h float32) float32 {
	h = max(h, 1)
	var k float32
	switch {
	case h >= 80:
		k = 0
	case h >= 40:
		k = (80 - h) / 40
	case h >= 0:
		k = h / 40
	}
	r := z / h
	return 1 - float32(k*r*r)
}

// randf is 0x5906F0: (b - a) * (r / 32767.0) + a.
func randf(g *rng.LCG, a, b float32) float32 {
	r := float64(g.Next15())
	return float32((float64(b)-float64(a))*(r/32767.0) + float64(a))
}

func (f *GrassField) rand(n uint32) int { return int(f.RNG.Range(n)) }

// gridLo/gridHi are the patch range bounds: ceil / floor of floor(c/64)/3,
// times 3.
func gridLo(c float32) int {
	return int(math.Ceil(math.Floor(float64(c/GrassCell))/3)) * 3
}

func gridHi(c float32) int {
	return int(math.Floor(math.Floor(float64(c/GrassCell))/3)) * 3
}

// Tick is 0x464740 for camera (cx, cy, cz) (world) and dtMs of scaled game
// time. It does nothing while disabled or without a terrain.
func (f *GrassField) Tick(cx, cy, cz float32, dtMs int) {
	if !f.Enabled || f.GRI == nil || f.RNG == nil {
		return
	}
	R := f.Radius
	x0, y0 := gridLo(cx-R), gridLo(cy-R)
	x1, y1 := gridHi(cx+R), gridHi(cy+R)
	budget := 1
	if len(f.patches) < 2 {
		q := float64(R)/GrassPatchSize*2 + 2
		budget = int(q * q)
	}
	next := f.spare[:0]
	for gx := x0; gx <= x1; gx += 3 {
		for gy := y0; gy <= y1; gy += 3 {
			if i := f.find(gx, gy); i >= 0 {
				next = append(next, f.patches[i])
				f.patches = append(f.patches[:i], f.patches[i+1:]...)
				continue
			}
			if budget <= 0 {
				continue
			}
			budget--
			p := &GrassPatch{GX: gx, GY: gy, X0: float32(gx * GrassCell), Y0: float32(gy * GrassCell), Texture: -1}
			f.generate(p)
			f.built++
			next = append(next, p)
		}
	}
	old := f.patches
	clear(old[:cap(old)]) // dropped patches are not kept alive
	f.patches, f.spare = next, old[:0]
	f.wind(dtMs)
	for _, p := range f.patches {
		if !p.HasActor() {
			continue
		}
		mx, my := p.X0+GrassPatchSize/2, p.Y0+GrassPatchSize/2
		d := float32(math.Sqrt(float64(float32((cy-my)*(cy-my)) + float32((cx-mx)*(cx-mx)))))
		switch {
		case d > R:
			p.Visible, p.Alpha, p.Translucent = false, 0, false
		case d > GrassNearAlpha:
			a := int(float32((d-GrassNearAlpha)/(R-GrassNearAlpha)*-128.0) + 255.0) // 0x9D074C -128.0
			p.Visible, p.Alpha, p.Translucent = true, uint8(max(0, min(255, a))), true
		default:
			p.Visible, p.Alpha, p.Translucent = true, 255, false
		}
	}
}

func (f *GrassField) find(gx, gy int) int {
	for i, p := range f.patches {
		if p.GX == gx && p.GY == gy {
			return i
		}
	}
	return -1
}

// terrainOverlaps is 0x429090 for the patch box: a terrain is found when the
// box overlaps the terrain rectangle [H: the scene terrain lookup is reduced to
// the stage's own grid].
func (f *GrassField) terrainOverlaps(p *GrassPatch) bool {
	ox, oy := float32(f.OriginX), float32(f.OriginY)
	w, h := float32(f.GRI.W*GrassCell), float32(f.GRI.H*GrassCell)
	return p.X0+GrassPatchSize >= ox && p.X0 <= ox+w && p.Y0+GrassPatchSize >= oy && p.Y0 <= oy+h
}

// cDiv64 is the C integer division by 64 (truncation toward zero) of the
// compiled (v + (v >> 31 & 63)) >> 6.
func cDiv64(v int) int {
	if v < 0 {
		v += 63
	}
	return v >> 6
}

// record finds the grass record of a texture: "<texture>_M<stage type>",
// else "<texture>" (0x488210, 0x488190; case-insensitive).
func (f *GrassField) record(tex string) ([]GrassModelDef, bool) {
	t := strings.ToLower(strings.TrimSpace(tex))
	if ms, ok := f.defs[t+"_m"+strconv.Itoa(f.StageType)]; ok {
		return ms, true
	}
	ms, ok := f.defs[t]
	return ms, ok
}

// ModelsFor returns the model lines a terrain texture uses on this stage
// type (nil when it has no record).
func (f *GrassField) ModelsFor(tex string) []GrassModelDef {
	ms, _ := f.record(tex)
	return ms
}

// grassTexture reproduces the terrain texture table read by the patch vote.
// Both layer indices are one-based little-endian shorts. A tie favors base.
func grassTexture(g *resources.GRI, x, y int) int {
	i := g.Index(x, y)
	second := int(g.Planes[13][i]) | int(g.Planes[14][i])<<8
	if second != 0 {
		sum := int(g.BlendWeight(x, y)) + int(g.BlendWeight(x+1, y)) + int(g.BlendWeight(x, y+1)) + int(g.BlendWeight(x+1, y+1))
		if sum < 2*255 {
			return second - 1
		}
	}
	return (int(g.Planes[11][i]) | int(g.Planes[12][i])<<8) - 1
}

// generate is 0x465A20.
func (f *GrassField) generate(p *GrassPatch) {
	g := f.GRI
	if !f.terrainOverlaps(p) {
		return
	}
	ci0 := cDiv64(p.GX*GrassCell - int(f.OriginX))
	cj0 := cDiv64(p.GY*GrassCell - int(f.OriginY))
	// Texture vote over the 3 x 3 cells clipped to the terrain (the original
	// clips only the upper bound [H: negative cells skipped]).
	counts := make([]int, len(g.Textures))
	cells := 0
	for i := 0; i < 3; i++ {
		x := ci0 + i
		if x >= g.W || x < 0 {
			continue
		}
		for j := 0; j < 3; j++ {
			y := cj0 + j
			if y >= g.H || y < 0 {
				continue
			}
			if t := grassTexture(g, x, y); t >= 0 && t < len(counts) {
				counts[t]++
			}
			cells++
		}
	}
	best, bestN := 0, 0
	for i, n := range counts {
		if bestN < n {
			best, bestN = i, n
		}
	}
	if bestN < cells/2 || best >= len(g.Textures) {
		return
	}
	models, ok := f.record(g.Textures[best][0])
	if !ok {
		return
	}
	p.Texture = best
	const cw, ch = float32(GrassCell), float32(GrassCell)
	limX, limY := cw*0.4, ch*0.4 // 0x9CFBB8
	midX := cw * 0.3             // 0x9CFC4C
	for _, m := range models {
		if f.Resolve != nil && !f.Resolve(m.Path) {
			continue // item type 0: no draw
		}
		if f.rand(100) >= m.B {
			continue
		}
		n := max(1, m.A*f.Density/100)
		for k := 0; k < n; k++ {
			var yaw, tilt float32
			switch {
			case m.C >= 0 && m.D == 0:
				yaw = float32(float32(f.rand(10)-20)*grassDegToRadF32) + m.C
			case m.C >= 0:
				tilt = float32(float32(f.rand(5)-10)*grassDegToRadF32) + m.D
				yaw = float32(float32(f.rand(10)-20)*grassDegToRadF32) + m.C
			case m.D == 0:
				yaw = float32(float64(f.rand(32)) * 6.2831855 / 32) // table 0xA38790
			default:
				tilt = float32(float32(f.rand(5)-10)*grassDegToRadF32) + m.D
				yaw = float32(f.rand(360)) * grassDegToRadF32
			}
			x := float32(f.rand(GrassPatchSize)) + p.X0
			y := float32(f.rand(GrassPatchSize)) + p.Y0
			u := (x - float32(f.OriginX)) / cw
			v := (y - float32(f.OriginY)) / ch
			ci, cj := int(int32(u)), int(int32(v))
			if ci > g.W || cj > g.H {
				continue
			}
			z := griTriangle(g, u, v, (ci+cj)&1 == 0)
			sx, sy := griSlope(g, u, v)
			if !(fabs32(sx) < limX && fabs32(sy) < limY) {
				continue
			}
			if midX <= fabs32(sx) || limY <= fabs32(sy) {
				z -= 10 // 0x9CFC20
			}
			f.merge(p, GrassInstance{Model: m.Path, Pos: [3]float32{x, y, z}, Yaw: yaw, Tilt: tilt})
		}
	}
}

// merge is 0x466560's limit check: an instance that would take the patch
// over 0xCCB vertices or 0x3332 indices is dropped [H: tested before the
// append].
func (f *GrassField) merge(p *GrassPatch, in GrassInstance) {
	if f.ModelSize != nil {
		v, i := f.ModelSize(in.Model)
		if p.Verts+v > GrassMaxVerts || p.Indices+i > GrassMaxIndices {
			return
		}
		p.Verts += v
		p.Indices += i
	}
	p.Instances = append(p.Instances, in)
}

func fabs32(v float32) float32 { return float32(math.Abs(float64(v))) }

// griTriangle is the triangulated terrain height 0x4C7B70 over the .gri
// vertex heights (cell index clamped, fraction not; see world.gridTriangle).
func griTriangle(g *resources.GRI, fx, fy float32, even bool) float32 {
	w, h := g.W, g.H
	if w < 1 || h < 1 {
		return 0
	}
	ix := min(max(int(int32(fx)), 0), w-1)
	iy := min(max(int(int32(fy)), 0), h-1)
	u := float64(fx - float32(ix))
	v := float64(fy - float32(iy))
	h00 := float64(g.Height(ix, iy))
	h10 := float64(g.Height(ix+1, iy))
	h01 := float64(g.Height(ix, iy+1))
	h11 := float64(g.Height(ix+1, iy+1))
	var z float64
	if !even {
		if u+v > 1 {
			z = (1-u)*(h01-h11) + (1-v)*(h10-h11) + h11
		} else {
			z = (h01-h00)*v + (h10-h00)*u + h00
		}
	} else {
		if v-u > 0 {
			z = (h11-h01)*u + (1-v)*(h00-h01) + h01
		} else {
			z = (h11-h10)*v + (1-u)*(h00-h10) + h10
		}
	}
	return float32(z)
}

// grassCubic evaluates a Hermite segment and its derivative in cell units.
func grassCubic(a, b, da, db, t float64) (float64, float64) {
	c := 3*(b-a) - 2*da - db
	d := da + db - 2*(b-a)
	return ((d*t+c)*t+da)*t + a, (3*d*t+2*c)*t + da
}

// grassAxis samples a cell and its two neighbors. The endpoint derivatives
// use centered differences inside the grid and three points at its edges.
func grassAxis(i, n int, t float64, sample func(int) float64) (float64, float64) {
	a, b := sample(i), sample(i+1)
	da, db := b-a, b-a
	if n > 1 {
		if i == 0 {
			da = (4*b - sample(2) - 3*a) / 2
		} else {
			da = (b - sample(i-1)) / 2
		}
		if i+1 == n {
			db = (sample(n-2) - 4*a + 3*b) / 2
		} else {
			db = (sample(i+2) - a) / 2
		}
	}
	return grassCubic(a, b, da, db, t)
}

// griSlope evaluates the bicubic gradient used for grass rejection.
// Interpolating the X derivatives along Y also applies the mixed derivative.
func griSlope(g *resources.GRI, fx, fy float32) (sx, sy float32) {
	if g.W < 1 || g.H < 1 {
		return 0, 0
	}
	ix, iy := min(max(int(fx), 0), g.W-1), min(max(int(fy), 0), g.H-1)
	u, v := float64(fx)-float64(ix), float64(fy)-float64(iy)
	var heights, slopes [4]float64
	for y := max(0, iy-1); y <= min(g.H, iy+2); y++ {
		heights[y-iy+1], slopes[y-iy+1] = grassAxis(ix, g.W, u, func(x int) float64 { return float64(g.Height(x, y)) })
	}
	dx, _ := grassAxis(iy, g.H, v, func(y int) float64 { return slopes[y-iy+1] })
	_, dy := grassAxis(iy, g.H, v, func(y int) float64 { return heights[y-iy+1] })
	return float32(dx), float32(dy)
}

// wind integrates the wind state (0x464740 second half).
func (f *GrassField) wind(dtMs int) {
	dt := float32(float64(dtMs) * 0.001)
	if dt > 0.05 {
		dt = 0.05
	}
	for i := range f.w {
		f.w[i] += float32(f.v[i] * dt)
	}
	if l2 := float32(f.w[0]*f.w[0]) + float32(f.w[1]*f.w[1]) + float32(f.w[2]*f.w[2]); l2 > 100 {
		l := float32(math.Sqrt(float64(l2)))
		for i := range f.w {
			f.w[i] = f.w[i] / l * 10
		}
	}
	var acc [3]float32
	for i := range acc {
		acc[i] = float32(f.w[i]*-4.38) + float32(f.v[i]*-0.15) // 0xC08C28F6, 0xBE19999A
	}
	if f.t <= 0 {
		if f.t >= -10 {
			f.t -= float32(randf(f.RNG, 0, dt+0.001) * 5.0)
		} else {
			strong := f.rand(10) < 3
			var mag float32
			if strong {
				mag = randf(f.RNG, 20, 30)
			} else {
				mag = randf(f.RNG, 15, 25)
			}
			ang := float64(randf(f.RNG, 0, 6.2831855))
			f.g = [3]float32{float32(math.Cos(ang)) * mag, float32(math.Sin(ang)) * mag, 0}
			if strong {
				f.t = randf(f.RNG, 5, 10)
			} else {
				f.t = randf(f.RNG, 10, 15)
			}
		}
	} else {
		step := dt
		if f.t <= dt {
			step, f.t = f.t, 0
		} else {
			f.t -= dt
		}
		if dt > 0 {
			for i := range acc {
				acc[i] += float32(f.g[i] * (step / dt))
			}
		}
	}
	for i := range f.v {
		f.v[i] += float32(acc[i] * dt)
	}
}
