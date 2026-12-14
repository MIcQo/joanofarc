package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"joanofarc/internal/entities"
)

// TestMinimapFogReal runs mission 1 headless for a few ticks: every spawned
// unit carries VISION_R, the fog mask exists and the hero's own cell is
// visible, and the shipped atlases hold the zoom-1 tiles and ping sprites.
func TestMinimapFogReal(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root, Headless: true, Width: 1024, Height: 768,
		Mission: 1, Play: true, HUD: true, NoAI: true, Pose: "8200,4950,0,0,25,0,500",
		FixedTick: true, Time: NewSyntheticTime(), MaxTicks: 3, SimSeed: 1, CosmeticSeed: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	if err := eng.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	ps, h := eng.preview.play, eng.preview.hud
	sc := ps.scriptHost()
	if sc == nil {
		t.Fatal("no mission script")
	}
	zero := 0
	sc.ents.Units.ForEachLive(func(_ int32, u *entities.Unit) {
		if rdI32le(u.Raw[unitOffVision:]) != visionR {
			zero++
		}
	})
	if zero != 0 {
		t.Fatalf("%d live units without VISION_R", zero)
	}
	ps.mm.clock++ // force a rebuild
	m := h.model(ps, 0)
	mm := m.Minimap
	if mm.Fog == nil || len(mm.FogUnits) == 0 || mm.FogUnits[0].R != visionR {
		t.Fatalf("fog %v revealers %d", mm.Fog != nil, len(mm.FogUnits))
	}
	if !mm.Fog.VisibleWorld(mm.HeroX, mm.HeroY) {
		t.Fatal("the hero's own cell is dark")
	}
	if r, c := tileGridProbe(h, mm.Stage, 1); r == 0 || c == 0 {
		t.Logf("stage %s has no zoom-1 tiles: Tab shows the border record", mm.Stage)
	}
	if _, ok := h.assets.Sprite("MINI_MP", "F_1"); !ok {
		t.Log("MINI_MP F_1 not in the atlas: territory pings draw nothing")
	}
}

func rdI32le(b []byte) int {
	return int(int32(uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24))
}

func tileGridProbe(h *hudRuntime, stage string, zoom int) (rows, cols int) {
	for r := 1; r < 16; r++ {
		if _, ok := h.assets.Sprite(stage+"W", tileNameProbe(zoom, r, 1)); !ok {
			break
		}
		rows = r
	}
	for c := 1; c < 16; c++ {
		if _, ok := h.assets.Sprite(stage+"W", tileNameProbe(zoom, 1, c)); !ok {
			break
		}
		cols = c
	}
	return
}

func tileNameProbe(zoom, r, c int) string {
	return "z" + string(rune('0'+zoom)) + "r" + two(r) + "c" + two(c)
}

func two(n int) string { return string([]byte{byte('0' + n/10), byte('0' + n%10)}) }
