package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"joanofarc/internal/platform"
)

// TestPlayHUDHeadless runs a headless -play -hud session on the real data: the
// HUD atlases are uploaded once, a frame queues HUD quads, and Close frees the
// textures again.
func TestPlayHUDHeadless(t *testing.T) {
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
	if eng.preview.hud == nil {
		t.Fatal("HUD not created")
	}
	dev := eng.Window.(*platform.HeadlessWindow).NullDevice()
	before := len(dev.Textures)
	if err := eng.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(dev.Textures) <= before {
		t.Fatal("HUD uploaded no atlas textures")
	}
	if len(eng.preview.hud.renderer.Missing) != 0 {
		t.Fatalf("HUD used unresolved resources: %v", eng.preview.hud.renderer.Missing)
	}
	m := eng.preview.hud.model(eng.preview.play, 0)
	if m.Player.MaxHP <= 0 || m.Player.HP <= 0 || len(m.Minimap.Markers) < 2 {
		t.Fatalf("model not filled from the hero: %+v minimap markers=%d", m.Player, len(m.Minimap.Markers))
	}
	eng.preview.hud.close()
	if len(dev.Textures) != before {
		t.Fatalf("HUD textures leaked: %d -> %d", before, len(dev.Textures))
	}
}
