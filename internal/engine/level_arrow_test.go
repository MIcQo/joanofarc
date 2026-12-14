package engine

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/ui"
)

// TestLevelArrowHUD checks the level-up arrow on the real data: GAMEPLAY
// LEVELARR / LEVSTEP load, a level-up flags the unit, the strip animates the
// arrow in LEVSTEP frames, the flag expires after LEVELARR ms and unspent
// points keep the full arrow.
func TestLevelArrowHUD(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root, Headless: true, Width: 1024, Height: 768,
		Mission: 1, Play: true, HUD: true, NoAI: true,
		FixedTick: true, Time: NewSyntheticTime(), MaxTicks: 3, SimSeed: 1, CosmeticSeed: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	if err := eng.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	h, ps, sc := eng.preview.hud, eng.preview.play, eng.preview.mission.script
	gp := h.card.gameplay(h)
	if gp == nil || gp.LevelArr != 5000 || gp.LevStep != 300 {
		t.Fatalf("GAMEPLAY LEVELARR / LEVSTEP: %+v", gp)
	}
	hero, _ := sc.ents.Units.Get(ps.recno)
	setPoints := func(v uint16) {
		binary.LittleEndian.PutUint16(hero.Raw[entities.UnitOffXPPoints:], v)
		binary.LittleEndian.PutUint16(hero.Raw[entities.UnitOffComboPoints:], 0)
	}
	arrows := func() uint8 {
		for _, s := range h.strip(ps) {
			if s.Controlled {
				return s.Arrows
			}
		}
		t.Fatal("the hero is not on the strip")
		return 0
	}
	setPoints(0)
	hero.Raw[unitOffLevelFlag] = 0
	if a := arrows(); a != 0 {
		t.Fatalf("no flag, no points: arrows %03b", a)
	}
	setPoints(2)
	if a := arrows(); a != 7 {
		t.Fatalf("unspent points: arrows %03b, want 111", a)
	}
	if s := ui.BuildHUD(h.assets, ui.Default, h.model(ps, 0)).String(); !strings.Contains(s, "ARROW1") || !strings.Contains(s, "ARROW3") {
		t.Fatal("the HUD did not draw the arrow sprites")
	}
	if len(h.renderer.Missing) != 0 {
		t.Fatalf("unresolved: %v", h.renderer.Missing)
	}
	setPoints(0)

	// A level-up through the script hook flags the unit at the game clock.
	t0 := eng.Clock.GameTimeMS
	sc.OnLevelUp(int(ps.recno), 1)
	if hero.Raw[unitOffLevelFlag] != 1 || binary.LittleEndian.Uint32(hero.Raw[unitOffLevelStamp:]) != uint32(t0) {
		t.Fatalf("level-up flag %d stamp %d (clock %d)", hero.Raw[unitOffLevelFlag], binary.LittleEndian.Uint32(hero.Raw[unitOffLevelStamp:]), t0)
	}
	setPoints(0) // the hook's level table may have granted points; test the animation alone
	for i, want := range []uint8{4, 6, 7, 0, 4} {
		eng.Clock.GameTimeMS = t0 + int64(i*300+150)
		if a := arrows(); a != want {
			t.Errorf("frame %d: arrows %03b, want %03b", i, a, want)
		}
	}
	eng.Clock.GameTimeMS = t0 + 5000
	h.levelArrowExpire(sc)
	if hero.Raw[unitOffLevelFlag] != 1 {
		t.Fatal("flag dropped at exactly LEVELARR ms")
	}
	eng.Clock.GameTimeMS = t0 + 5001
	h.levelArrowExpire(sc)
	if hero.Raw[unitOffLevelFlag] != 0 || arrows() != 0 {
		t.Fatal("flag not dropped after LEVELARR ms")
	}
}
