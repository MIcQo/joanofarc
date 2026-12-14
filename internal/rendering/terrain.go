package rendering

import (
	"encoding/binary"
	"math"
	"slices"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// TerrainVertexLayout is the interleaved 56-byte vertex layout for terrain batches:
// loc 0: vec3 pos (0..12), loc 1: vec3 normal (12..24), loc 2: vec2 uv0 (24..32),
// loc 3: vec4 color+blend (32..48), loc 4: vec2 uv1 sector map (48..56).
var TerrainVertexLayout = platform.VertexLayout{
	Stride: 56,
	Attrs: []platform.VertexAttr{
		{Location: 0, Components: 3, Offset: 0},
		{Location: 1, Components: 3, Offset: 12},
		{Location: 2, Components: 2, Offset: 24},
		{Location: 3, Components: 4, Offset: 32},
		{Location: 4, Components: 2, Offset: 48},
	},
}

// StandardVertexLayout is the interleaved 48-byte vertex layout for static meshes,
// props, billboards, grass, and water:
// loc 0: vec3 pos (0..12), loc 1: vec3 normal (12..24), loc 2: vec2 uv0 (24..32),
// loc 3: vec4 color (32..48).
var StandardVertexLayout = platform.VertexLayout{
	Stride: 48,
	Attrs: []platform.VertexAttr{
		{Location: 0, Components: 3, Offset: 0},
		{Location: 1, Components: 3, Offset: 12},
		{Location: 2, Components: 2, Offset: 24},
		{Location: 3, Components: 4, Offset: 32},
	},
}

// terrainSectorSide returns the side of a terrain scene sector in grid
// cells: the largest extent of the cells of one plane-9 sector. Shipped grids
// use 16 (256x256 cells, 256 sectors) or 32 (64 or 49 sectors; on 220x220
// grids the last row and column of sectors are 28 cells). 16 when no cell
// names a sector.
func terrainSectorSide(gri *resources.GRI) int {
	type box struct{ x0, y0, x1, y1 int }
	boxes := map[uint8]*box{}
	for x := 0; x < gri.W; x++ {
		for y := 0; y < gri.H; y++ {
			s := gri.SectorNum(x, y)
			if s == 0 || !gri.CellPresent(x, y) {
				continue
			}
			b := boxes[s]
			if b == nil {
				boxes[s] = &box{x, y, x, y}
				continue
			}
			b.x0, b.y0, b.x1, b.y1 = min(b.x0, x), min(b.y0, y), max(b.x1, x), max(b.y1, y)
		}
	}
	side := 0
	for _, b := range boxes {
		side = max(side, b.x1-b.x0+1, b.y1-b.y0+1)
	}
	if side == 0 {
		side = 16
	}
	return side
}

// TerrainBatch holds one GPU-ready terrain mesh grouped by sector and texture pair.
type TerrainBatch struct {
	SectorNum uint8
	// SectorName is the .gri name of the sector (scene_sector_N), the scene
	// sector whose point lights light the batch.
	SectorName string
	BaseTexIdx uint8
	SecTexIdx  uint8
	BaseTexID  platform.TextureID
	SecTexID   platform.TextureID
	SectorMap  platform.TextureID
	Mesh       platform.MeshID
	IndexCount int
	Min, Max   [3]float32
	// Offset moves the batch on x and y (a neighbour node's terrain drawn in
	// the scene's frame, node_offset.go); Sector, when set, is the batch's
	// scene sector (else SectorName names it).
	Offset [2]float32
	Sector *Sector
}

// Terrain holds all GPU terrain batches built from a .gri file.
type Terrain struct {
	Width   int
	Height  int
	Batches []TerrainBatch
	Min     [3]float32
	Max     [3]float32
}

// TerrainTexResolver resolves .gri texture indices and sector colour map names
// to GPU TextureIDs. Returning 0 falls back to a solid white texture.
type TerrainTexResolver func(texName string, isSectorMap bool) platform.TextureID

// BuildTerrain converts a decoded .gri grid into GPU terrain batches grouped by
// (sectorNum, baseTex, secondTex). Cells where plane 0 == 0 (holes and the last
// row/column) are skipped (doc 04 §7, S07 §2).
func BuildTerrain(dev platform.RenderDevice, gri *resources.GRI, resolve TerrainTexResolver) *Terrain {
	if gri == nil || gri.W <= 0 || gri.H <= 0 {
		return &Terrain{}
	}

	type batchKey struct {
		sector uint8
		base   uint8
		second uint8
	}
	type batchAccum struct {
		verts   []float32
		indices []uint32
		vertMap map[[3]int]uint32 // (grid index, sector origin) -> vertex
		min     [3]float32
		max     [3]float32
		hasBox  bool
	}

	// Precompute smoothed vertex normals via finite differences on .gri heights.
	gridCols := gri.W + 1
	gridRows := gri.H + 1
	normals := make([][3]float32, gridCols*gridRows)
	for x := 0; x < gridCols; x++ {
		x0 := x - 1
		if x0 < 0 {
			x0 = 0
		}
		x1 := x + 1
		if x1 >= gridCols {
			x1 = gridCols - 1
		}
		for y := 0; y < gridRows; y++ {
			y0 := y - 1
			if y0 < 0 {
				y0 = 0
			}
			y1 := y + 1
			if y1 >= gridRows {
				y1 = gridRows - 1
			}
			dzdx := float32(gri.Height(x1, y)-gri.Height(x0, y)) / (float32(x1-x0) * resources.GridCellSize)
			dzdy := float32(gri.Height(x, y1)-gri.Height(x, y0)) / (float32(y1-y0) * resources.GridCellSize)
			n := mgl32.Vec3{-dzdx, -dzdy, 1}.Normalize()
			normals[gri.Index(x, y)] = [3]float32{n[0], n[1], n[2]}
		}
	}

	accum := make(map[batchKey]*batchAccum)
	var keys []batchKey

	// addVertex emits grid vertex (gx, gy) of a cell whose scene sector of
	// side S cells starts at grid (ox, oy). Layout as in the shipped .PLN
	// caches (format 2; every triangle and vertex of S1L1.PLN, S = 16, and
	// S3L1_1.PLN, S = 32, checked against its .gri):
	//   - uv0 = (S/4 - ly/4, S/4 - lx/4) with (lx, ly) = (gx-ox, gy-oy): the
	//     base and second textures tile every 4 cells, U along y, V along -x
	//     (the cache's 28-cell edge sectors start at 7 instead of 8: the same
	//     texels under WRAP);
	//   - diffuse alpha = 255 - plane 4 (the second texture's weight in
	//     BLENDDIFFUSEALPHA, combine 0x13 stage 1);
	//   - uv1 = (lx/S, 1 - ly/S): the sector colour map spans its S x S cells
	//     edge to edge (vertex S is 1.0, not 0).
	side := terrainSectorSide(gri)
	fs := float32(side)
	addVertex := func(ba *batchAccum, gx, gy, ox, oy int) uint32 {
		gIdx := gri.Index(gx, gy)
		key := [3]int{gIdx, ox, oy}
		if vi, ok := ba.vertMap[key]; ok {
			return vi
		}
		vi := uint32(len(ba.verts) / 14)
		ba.vertMap[key] = vi

		wx := float32(gx) * resources.GridCellSize
		wy := float32(gy) * resources.GridCellSize
		wz := float32(gri.Height(gx, gy))
		n := normals[gIdx]
		rgb := gri.VertexRGB(gx, gy)
		blend := float32(255-int(gri.BlendWeight(gx, gy))) / 255.0

		lx, ly := float32(gx-ox), float32(gy-oy)
		u0 := (fs - ly) * 0.25
		v0 := (fs - lx) * 0.25
		u1 := lx / fs
		v1 := 1 - ly/fs

		ba.verts = append(ba.verts,
			wx, wy, wz,
			n[0], n[1], n[2],
			u0, v0,
			float32(rgb[0])/255.0, float32(rgb[1])/255.0, float32(rgb[2])/255.0, blend,
			u1, v1,
		)
		if !ba.hasBox {
			ba.min = [3]float32{wx, wy, wz}
			ba.max = [3]float32{wx, wy, wz}
			ba.hasBox = true
		} else {
			expandAABB(&ba.min, &ba.max, [3]float32{wx, wy, wz})
		}
		return vi
	}

	for x := 0; x < gri.W; x++ {
		for y := 0; y < gri.H; y++ {
			if !gri.CellPresent(x, y) {
				continue
			}
			k := batchKey{
				sector: gri.SectorNum(x, y),
				base:   gri.BaseTex(x, y),
				second: gri.SecondTex(x, y),
			}
			ba, ok := accum[k]
			if !ok {
				ba = &batchAccum{vertMap: make(map[[3]int]uint32)}
				accum[k] = ba
				keys = append(keys, k)
			}
			ox, oy := x/side*side, y/side*side
			v00 := addVertex(ba, x, y, ox, oy)
			v10 := addVertex(ba, x+1, y, ox, oy)
			v11 := addVertex(ba, x+1, y+1, ox, oy)
			v01 := addVertex(ba, x, y+1, ox, oy)
			ba.indices = append(ba.indices, v00, v10, v11, v00, v11, v01)
		}
	}

	terrain := &Terrain{
		Width:   gri.W,
		Height:  gri.H,
		Batches: make([]TerrainBatch, 0, len(keys)),
	}
	hasGlobal := false
	for _, k := range keys {
		ba := accum[k]
		if len(ba.indices) == 0 {
			continue
		}
		meshID := dev.CreateMesh(floatsToBytes(ba.verts), TerrainVertexLayout, ba.indices, false)

		// Planes 11, 13 and 9 are 1-based indices into the .gri texture and
		// sector-name tables, 0 = none (S1L1.PLN: all 131072 triangles' PMAT
		// layers equal Textures[p11-1], Textures[p13-1] and
		// <stage>_SectorNames[p9-1]).
		var baseTex, secTex, sectorMap platform.TextureID
		if resolve != nil {
			if k.base > 0 && int(k.base) <= len(gri.Textures) {
				name := gri.Textures[k.base-1][0]
				if name == "" {
					name = gri.Textures[k.base-1][1]
				}
				baseTex = resolve(name, false)
			}
			if k.second > 0 && int(k.second) <= len(gri.Textures) {
				name := gri.Textures[k.second-1][0]
				if name == "" {
					name = gri.Textures[k.second-1][1]
				}
				secTex = resolve(name, false)
			}
			if k.sector > 0 && int(k.sector) <= len(gri.SectorNames) && gri.SectorNames[k.sector-1] != "" {
				sectorMap = resolve(gri.SectorNames[k.sector-1], true)
			}
		}
		var sectorName string
		if k.sector > 0 && int(k.sector) <= len(gri.SectorNames) {
			sectorName = gri.SectorNames[k.sector-1]
		}

		terrain.Batches = append(terrain.Batches, TerrainBatch{
			SectorNum:  k.sector,
			SectorName: sectorName,
			BaseTexIdx: k.base,
			SecTexIdx:  k.second,
			BaseTexID:  baseTex,
			SecTexID:   secTex,
			SectorMap:  sectorMap,
			Mesh:       meshID,
			IndexCount: len(ba.indices),
			Min:        ba.min,
			Max:        ba.max,
		})
		if !hasGlobal {
			terrain.Min = ba.min
			terrain.Max = ba.max
			hasGlobal = true
		} else {
			expandAABB(&terrain.Min, &terrain.Max, ba.min)
			expandAABB(&terrain.Min, &terrain.Max, ba.max)
		}
	}
	return terrain
}

// Destroy releases GPU meshes held by the terrain.
func (t *Terrain) Destroy(dev platform.RenderDevice) {
	if t == nil {
		return
	}
	for _, b := range t.Batches {
		if b.Mesh != 0 {
			dev.DeleteMesh(b.Mesh)
		}
	}
	t.Batches = nil
}

// GrassConfig tunes dynamic grass generation from terrain planes (doc 06 §6, doc 08 M2).
type GrassConfig struct {
	CellStep    int     // sample stride in terrain cells (default 2)
	BladeWidth  float32 // grass quad width in world units (default 28)
	BladeHeight float32 // grass quad height in world units (default 24)
	MaxSlope    float32 // maximum |dz|/cell slope to place grass (default 0.65)
	FadeStart   float32 // distance where grass begins fading (default 600)
	FadeEnd     float32 // distance where grass reaches alpha 0 (default 1200)
}

// DefaultGrassConfig returns reasonable defaults for terrain grass rendering.
func DefaultGrassConfig() GrassConfig {
	return GrassConfig{
		CellStep:    2,
		BladeWidth:  28,
		BladeHeight: 24,
		MaxSlope:    0.65,
		FadeStart:   600,
		FadeEnd:     1200,
	}
}

// GrassPatch is a sector-merged batch of crossed grass billboard quads.
type GrassPatch struct {
	SectorNum  uint8
	Center     [3]float32
	Alpha      float32
	Mesh       platform.MeshID
	IndexCount int
	BladeCount int
}

// GrassSystem manages dynamic grass patches generated from terrain planes with
// distance-based alpha fade ("generate grass", "grass merge grid planes",
// "change grass alpha"; doc 06 §3, §6).
type GrassSystem struct {
	Config  GrassConfig
	Texture platform.TextureID
	Patches []GrassPatch
}

// GenerateGrassFromGRI scans solid terrain cells in gri, skips holes and steep
// slopes, merges blades per terrain sector into GPU meshes, and returns a GrassSystem.
func GenerateGrassFromGRI(dev platform.RenderDevice, gri *resources.GRI, tex platform.TextureID, cfg GrassConfig) *GrassSystem {
	if cfg.CellStep <= 0 {
		cfg.CellStep = 2
	}
	if cfg.BladeWidth <= 0 {
		cfg.BladeWidth = 28
	}
	if cfg.BladeHeight <= 0 {
		cfg.BladeHeight = 24
	}
	if cfg.MaxSlope <= 0 {
		cfg.MaxSlope = 0.65
	}
	if cfg.FadeStart <= 0 {
		cfg.FadeStart = 600
	}
	if cfg.FadeEnd <= cfg.FadeStart {
		cfg.FadeEnd = cfg.FadeStart + 600
	}

	gs := &GrassSystem{
		Config:  cfg,
		Texture: tex,
	}
	if gri == nil || gri.W <= 0 || gri.H <= 0 {
		return gs
	}

	type sectorAccum struct {
		verts   []float32
		indices []uint32
		sumPos  [3]float64
		blades  int
	}
	bySector := make(map[uint8]*sectorAccum)
	var sectorOrder []uint8

	halfW := cfg.BladeWidth * 0.5
	h := cfg.BladeHeight

	addQuad := func(sa *sectorAccum, cx, cy, cz, dx, dy float32, rgb [3]float32) {
		base := uint32(len(sa.verts) / 12)
		// 4 vertices per crossed blade quad: pos(3), normal(3), uv(2), color(4)
		sa.verts = append(sa.verts,
			cx-dx, cy-dy, cz, 0, 0, 1, 0, 1, rgb[0], rgb[1], rgb[2], 1,
			cx+dx, cy+dy, cz, 0, 0, 1, 1, 1, rgb[0], rgb[1], rgb[2], 1,
			cx+dx, cy+dy, cz+h, 0, 0, 1, 1, 0, rgb[0], rgb[1], rgb[2], 1,
			cx-dx, cy-dy, cz+h, 0, 0, 1, 0, 0, rgb[0], rgb[1], rgb[2], 1,
		)
		sa.indices = append(sa.indices, base, base+1, base+2, base, base+2, base+3)
	}

	for x := 0; x < gri.W; x += cfg.CellStep {
		for y := 0; y < gri.H; y += cfg.CellStep {
			if !gri.CellPresent(x, y) {
				continue
			}
			z00 := float32(gri.Height(x, y))
			z10 := float32(gri.Height(x+1, y))
			z01 := float32(gri.Height(x, y+1))
			z11 := float32(gri.Height(x+1, y+1))

			// Reject steep cliffs.
			maxDiff := float32(math.Max(
				math.Abs(float64(z10-z00)),
				math.Max(math.Abs(float64(z01-z00)), math.Abs(float64(z11-z00))),
			))
			if maxDiff/resources.GridCellSize > cfg.MaxSlope {
				continue
			}

			// Deterministic hash jitter inside the cell.
			hash := uint32(x*73856093) ^ uint32(y*19349663)
			fx := 0.2 + 0.6*float32(hash&0xFF)/255.0
			fy := 0.2 + 0.6*float32((hash>>8)&0xFF)/255.0
			cx := (float32(x) + fx) * resources.GridCellSize
			cy := (float32(y) + fy) * resources.GridCellSize
			cz := (z00*(1-fx)*(1-fy) + z10*fx*(1-fy) + z01*(1-fx)*fy + z11*fx*fy)

			sec := gri.SectorNum(x, y)
			sa, ok := bySector[sec]
			if !ok {
				sa = &sectorAccum{}
				bySector[sec] = sa
				sectorOrder = append(sectorOrder, sec)
			}

			c := gri.VertexRGB(x, y)
			rgb := [3]float32{
				clampF32(float32(c[0])/255.0*0.85+0.15, 0.2, 1.0),
				clampF32(float32(c[1])/255.0*0.95+0.15, 0.3, 1.0),
				clampF32(float32(c[2])/255.0*0.75+0.10, 0.15, 1.0),
			}
			angle := float64((hash>>16)&0xFF) * (math.Pi / 255.0)
			dx1, dy1 := float32(math.Cos(angle))*halfW, float32(math.Sin(angle))*halfW
			dx2, dy2 := -dy1, dx1

			addQuad(sa, cx, cy, cz, dx1, dy1, rgb)
			addQuad(sa, cx, cy, cz, dx2, dy2, rgb)
			sa.sumPos[0] += float64(cx)
			sa.sumPos[1] += float64(cy)
			sa.sumPos[2] += float64(cz)
			sa.blades++
		}
	}

	for _, sec := range sectorOrder {
		sa := bySector[sec]
		if sa.blades == 0 {
			continue
		}
		meshID := dev.CreateMesh(floatsToBytes(sa.verts), StandardVertexLayout, sa.indices, false)
		inv := 1.0 / float64(sa.blades)
		gs.Patches = append(gs.Patches, GrassPatch{
			SectorNum:  sec,
			Center:     [3]float32{float32(sa.sumPos[0] * inv), float32(sa.sumPos[1] * inv), float32(sa.sumPos[2] * inv)},
			Alpha:      1.0,
			Mesh:       meshID,
			IndexCount: len(sa.indices),
			BladeCount: sa.blades,
		})
	}
	return gs
}

// UpdateAlpha computes per-patch distance alpha fade relative to eye.
func (gs *GrassSystem) UpdateAlpha(eye mgl32.Vec3) {
	if gs == nil {
		return
	}
	span := gs.Config.FadeEnd - gs.Config.FadeStart
	if span <= 1e-3 {
		span = 1
	}
	for i := range gs.Patches {
		c := mgl32.Vec3(gs.Patches[i].Center)
		dist := c.Sub(eye).Len()
		if dist <= gs.Config.FadeStart {
			gs.Patches[i].Alpha = 1.0
		} else if dist >= gs.Config.FadeEnd {
			gs.Patches[i].Alpha = 0.0
		} else {
			gs.Patches[i].Alpha = 1.0 - (dist-gs.Config.FadeStart)/span
		}
	}
}

// Destroy releases GPU meshes held by the grass system.
func (gs *GrassSystem) Destroy(dev platform.RenderDevice) {
	if gs == nil {
		return
	}
	for _, p := range gs.Patches {
		if p.Mesh != 0 {
			dev.DeleteMesh(p.Mesh)
		}
	}
	gs.Patches = nil
}

// appendFloatBytes appends the little-endian bytes of fs to dst.
func appendFloatBytes(dst []byte, fs []float32) []byte {
	n := len(dst)
	dst = slices.Grow(dst, len(fs)*4)[:n+len(fs)*4]
	for i, f := range fs {
		binary.LittleEndian.PutUint32(dst[n+i*4:], math.Float32bits(f))
	}
	return dst
}

func floatsToBytes(fs []float32) []byte {
	out := make([]byte, len(fs)*4)
	for i, f := range fs {
		binary.LittleEndian.PutUint32(out[i*4:], math.Float32bits(f))
	}
	return out
}

func expandAABB(min, max *[3]float32, p [3]float32) {
	for i := 0; i < 3; i++ {
		if p[i] < min[i] {
			min[i] = p[i]
		}
		if p[i] > max[i] {
			max[i] = p[i]
		}
	}
}
