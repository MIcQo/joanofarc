package world

import (
	"math"
	"strings"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/resources"
)

// Dynamic grass (doc 06 §3: "generate grass", "grass merge grid planes",
// "change grass alpha"): item\DynGrass.res lists, per terrain texture, the
// vegetation models scattered over ground painted with it. The field fills
// 1024-unit scene sectors around the camera on demand and drops far ones.
//
// [H] semantics: a model line "path : count : percent : a : b" places count
// instances per scene sector, each kept with percent % probability, on cells
// whose base texture (.gri plane 11) is the entry's texture; a and b are not
// interpreted. Placement uses a per-sector LCG seeded from the Cosmetic seed
// and the sector index, so a sector looks the same whenever it is rebuilt and
// the result does not depend on the order sectors are visited.

// GrassSectorSize is the scene-sector edge in world units (16 cells of 64).
const GrassSectorSize = 1024

// GrassInstance is one placed vegetation model.
type GrassInstance struct {
	Model   string
	Pos     [3]float32 // stage-local
	Heading float32    // degrees
	Alpha   float32    // distance fade, 0–1
}

// GrassField generates grass for one stage's terrain.
type GrassField struct {
	GRI  *resources.GRI
	Seed uint32
	// FadeStart/FadeEnd are the distance fade band (defaults match the M2
	// blade grass: 600–1200).
	FadeStart, FadeEnd float32
	// Radius is how far from the centre sectors are kept (default 2048).
	Radius float32

	byTexture map[int][]resources.GrassModel // .gri texture index → models
	sectors   map[[2]int][]GrassInstance
}

// NewGrassField matches DynGrass entries to the .gri texture list by name
// (case-insensitive).
func NewGrassField(g *resources.GRI, defs []resources.GrassDef, seed uint32) *GrassField {
	f := &GrassField{GRI: g, Seed: seed, FadeStart: 600, FadeEnd: 1200, Radius: 2048,
		byTexture: map[int][]resources.GrassModel{}, sectors: map[[2]int][]GrassInstance{}}
	for i, tex := range g.Textures {
		for _, d := range defs {
			if strings.EqualFold(strings.TrimSpace(tex[0]), strings.TrimSpace(d.Code)) {
				f.byTexture[i] = d.Models
			}
		}
	}
	return f
}

// Textures returns how many of the stage's terrain textures carry grass.
func (f *GrassField) Textures() int { return len(f.byTexture) }

func (f *GrassField) sectorRNG(sx, sy int) *rng.LCG {
	h := f.Seed ^ uint32(sx*73856093) ^ uint32(sy*19349663)
	return rng.New(h)
}

// Sector generates (or returns the cached) instances of scene sector (sx, sy).
func (f *GrassField) Sector(sx, sy int) []GrassInstance {
	key := [2]int{sx, sy}
	if inst, ok := f.sectors[key]; ok {
		return inst
	}
	g := f.GRI
	r := f.sectorRNG(sx, sy)
	cells := GrassSectorSize / int(resources.GridCellSize)
	var out []GrassInstance
	// Per texture present in the sector, scatter its models over the cells
	// painted with it.
	type cell struct{ x, y int }
	byTex := map[int][]cell{}
	var order []int
	for cx := sx * cells; cx < (sx+1)*cells && cx < g.W; cx++ {
		for cy := sy * cells; cy < (sy+1)*cells && cy < g.H; cy++ {
			if cx < 0 || cy < 0 || !g.CellPresent(cx, cy) {
				continue
			}
			ti := int(g.BaseTex(cx, cy))
			if _, ok := f.byTexture[ti]; !ok {
				continue
			}
			if _, seen := byTex[ti]; !seen {
				order = append(order, ti)
			}
			byTex[ti] = append(byTex[ti], cell{cx, cy})
		}
	}
	for _, ti := range order {
		cs := byTex[ti]
		for _, m := range f.byTexture[ti] {
			n := m.Count * len(cs) / (cells * cells)
			for i := 0; i < n; i++ {
				c := cs[r.Range(uint32(len(cs)))]
				fx, fy := r.Float32(), r.Float32()
				heading := r.Float32() * 360
				if int(r.Range(100)) >= m.Percent {
					continue
				}
				x := (float32(c.x) + fx) * resources.GridCellSize
				y := (float32(c.y) + fy) * resources.GridCellSize
				out = append(out, GrassInstance{Model: m.Path, Pos: [3]float32{x, y, griHeight(g, x, y)}, Heading: heading})
			}
		}
	}
	f.sectors[key] = out
	return out
}

// griHeight bilinearly samples the .gri heights at stage-local (x, y).
func griHeight(g *resources.GRI, x, y float32) float32 {
	fx, fy := x/resources.GridCellSize, y/resources.GridCellSize
	ix, iy := int(fx), int(fy)
	if ix >= g.W {
		ix = g.W - 1
	}
	if iy >= g.H {
		iy = g.H - 1
	}
	u, v := fx-float32(ix), fy-float32(iy)
	h := func(a, b int) float32 { return float32(g.Height(a, b)) }
	return h(ix, iy)*(1-u)*(1-v) + h(ix+1, iy)*u*(1-v) + h(ix, iy+1)*(1-u)*v + h(ix+1, iy+1)*u*v
}

// Update keeps the sectors within Radius of centre (stage-local), drops the
// rest, refreshes alpha and returns the visible instances (alpha > 0).
func (f *GrassField) Update(cx, cy float32, out []GrassInstance) []GrassInstance {
	r := f.Radius
	sx0 := int(math.Floor(float64((cx - r) / GrassSectorSize)))
	sx1 := int(math.Floor(float64((cx + r) / GrassSectorSize)))
	sy0 := int(math.Floor(float64((cy - r) / GrassSectorSize)))
	sy1 := int(math.Floor(float64((cy + r) / GrassSectorSize)))
	for k := range f.sectors {
		if k[0] < sx0 || k[0] > sx1 || k[1] < sy0 || k[1] > sy1 {
			delete(f.sectors, k)
		}
	}
	maxS := (f.GRI.W + GrassSectorSize/int(resources.GridCellSize) - 1) / (GrassSectorSize / int(resources.GridCellSize))
	for sx := max(sx0, 0); sx <= sx1 && sx < maxS; sx++ {
		for sy := max(sy0, 0); sy <= sy1 && sy < maxS; sy++ {
			inst := f.Sector(sx, sy)
			for i := range inst {
				d := float32(math.Hypot(float64(inst[i].Pos[0]-cx), float64(inst[i].Pos[1]-cy)))
				a := float32(1)
				if d >= f.FadeEnd {
					a = 0
				} else if d > f.FadeStart {
					a = 1 - (d-f.FadeStart)/(f.FadeEnd-f.FadeStart)
				}
				inst[i].Alpha = a
				if a > 0 {
					out = append(out, inst[i])
				}
			}
		}
	}
	return out
}

// Cached returns the number of generated sectors held.
func (f *GrassField) Cached() int { return len(f.sectors) }
