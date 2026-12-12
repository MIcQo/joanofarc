package rendering

import (
	"encoding/binary"
	"math"
	"testing"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// meshRecorder keeps the vertex bytes of every created mesh.
type meshRecorder struct {
	*platform.NullRenderDevice
	verts map[platform.MeshID][]byte
}

func (m *meshRecorder) CreateMesh(verts []byte, l platform.VertexLayout, idx []uint32, dyn bool) platform.MeshID {
	id := m.NullRenderDevice.CreateMesh(verts, l, idx, dyn)
	m.verts[id] = append([]byte(nil), verts...)
	return id
}

// TestBuildTerrainMatchesPLNLayout checks the terrain vertex and texture
// rules read from the shipped S1L1.PLN (16-cell sectors) and S3L1_1.PLN
// (32-cell sectors) against their .gri (every triangle and vertex agrees):
// planes 11/13/9 are 1-based table indices, the diffuse alpha is
// 255 - plane 4, uv0 = (S/4 - ly/4, S/4 - lx/4) and uv1 = (lx/S, 1 - ly/S)
// inside each S x S-cell sector.
func TestBuildTerrainMatchesPLNLayout(t *testing.T) {
	t.Run("side16", func(t *testing.T) { checkTerrainLayout(t, 16) })
	t.Run("side32", func(t *testing.T) { checkTerrainLayout(t, 32) })
}

// checkTerrainLayout builds a 2x2-sector grid of the given sector side.
func checkTerrainLayout(t *testing.T, side int) {
	w, h := 2*side, 2*side
	n := (w + 1) * (h + 1)
	g := &resources.GRI{W: w, H: h, Sectors: 4,
		SectorNames: []string{"scene_sector_1", "scene_sector_2", "scene_sector_3", "scene_sector_4"},
		Textures:    [][2]string{{"grassA", "grassA"}, {"rockB", "rockB"}},
	}
	for k := range g.Planes {
		g.Planes[k] = make([]byte, n)
	}
	for x := 0; x <= w; x++ {
		for y := 0; y <= h; y++ {
			i := g.Index(x, y)
			if x < w && y < h {
				g.Planes[0][i] = 1
			}
			g.Planes[4][i] = byte((x*7 + y*13) % 256)
			g.Planes[9][i] = byte(min(x, w-1)/side + 2*(min(y, h-1)/side) + 1)
			g.Planes[11][i] = 1
			if x >= side {
				g.Planes[13][i] = 2
			}
		}
	}
	dev := &meshRecorder{NullRenderDevice: platform.NewNullRenderDevice(), verts: map[platform.MeshID][]byte{}}
	ids := map[string]platform.TextureID{}
	terr := BuildTerrain(dev, g, func(name string, sector bool) platform.TextureID {
		if _, ok := ids[name]; !ok {
			ids[name] = platform.TextureID(len(ids) + 1)
		}
		return ids[name]
	})
	if len(terr.Batches) != 4 {
		t.Fatalf("batches = %d, want 4 (one per sector)", len(terr.Batches))
	}
	for _, b := range terr.Batches {
		if b.BaseTexID != ids["grassA"] {
			t.Fatalf("sector %d: base texture must be Textures[p11-1] = grassA", b.SectorNum)
		}
		wantSec := platform.TextureID(0)
		if b.SecTexIdx == 2 {
			wantSec = ids["rockB"]
		}
		if b.SecTexID != wantSec {
			t.Fatalf("sector %d: second texture %d, want %d", b.SectorNum, b.SecTexID, wantSec)
		}
		if want := ids[g.SectorNames[b.SectorNum-1]]; b.SectorMap != want || want == 0 {
			t.Fatalf("sector %d: colour map must be SectorNames[p9-1]", b.SectorNum)
		}
		fs := float32(side)
		ox, oy := float32(int(b.SectorNum-1)%2*side), float32(int(b.SectorNum-1)/2*side)
		vb := dev.verts[b.Mesh]
		f := func(off int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(vb[off:])) }
		for v := 0; v*56 < len(vb); v++ {
			o := v * 56
			gx, gy := f(o)/64, f(o+4)/64
			lx, ly := gx-ox, gy-oy
			if lx < 0 || lx > fs || ly < 0 || ly > fs {
				t.Fatalf("sector %d: vertex (%v,%v) outside the sector", b.SectorNum, gx, gy)
			}
			alpha := float32(255-int(g.BlendWeight(int(gx), int(gy)))) / 255
			got := [5]float32{f(o + 24), f(o + 28), f(o + 44), f(o + 48), f(o + 52)}
			want := [5]float32{(fs - ly) / 4, (fs - lx) / 4, alpha, lx / fs, 1 - ly/fs}
			for i := range got {
				if math.Abs(float64(got[i]-want[i])) > 1e-6 {
					t.Fatalf("sector %d vertex (%v,%v): uv0/alpha/uv1 = %v, want %v", b.SectorNum, gx, gy, got, want)
				}
			}
		}
	}
}
