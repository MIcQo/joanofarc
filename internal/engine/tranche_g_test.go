package engine

import (
	"bytes"
	"testing"
	"time"

	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/world"
)

// footEnvAt combines the three 0x50DB80 inputs at one position: the stage
// water list (strictly below the region z), the rain flag 0x41BF10(1) and the
// base texture of the grid cell; Suffix gives WATER before WET before the
// terrain (i19 Q1.18, i7 section 4).
func TestFootEnvAtCombinesWaterRainTerrain(t *testing.T) {
	g := &resources.GRI{W: 2, H: 2, Textures: [][2]string{{"Grass_01", ""}}}
	for i := range g.Planes {
		g.Planes[i] = make([]byte, 9)
	}
	g.Planes[11][g.Index(0, 0)] = 1
	st := &resources.Stage{WaterRegions: []resources.WaterRegion{{X: 10, Y: 10, Z: 5, Width: 20, Length: 20}}}
	ps := &playSession{
		pv: &stagePreview{stage: &rendering.StaticStage{GRI: g, Stage: st}},
		mp: &missionPreview{env: &world.Environment{}},
	}
	if e := ps.footEnvAt([3]float32{10, 10, 4}); !e.Water || e.Raining || e.Suffix() != "WATER" {
		t.Fatalf("below water: %+v", e)
	}
	if e := ps.footEnvAt([3]float32{10, 10, 5}); e.Water || e.Terrain != "Grass_01" || e.Suffix() != "GRASS" {
		t.Fatalf("at the surface (strict): %+v", e)
	}
	ps.mp.env.Weather.Kind = world.Rain
	if e := ps.footEnvAt([3]float32{10, 10, 5}); !e.Raining || e.Suffix() != "WET" {
		t.Fatalf("rain: %+v", e)
	}
	if e := ps.footEnvAt([3]float32{10, 10, 4}); e.Suffix() != "WATER" {
		t.Fatalf("water before rain: %+v", e)
	}
	ps.mp.env.Weather.Kind = world.Snow
	if e := ps.footEnvAt([3]float32{90, 90, 100}); e.Raining || e.Water || e.Suffix() != "GROUND" {
		t.Fatalf("snow weather is not rain, cell without texture: %+v", e)
	}
}

// TestSaveSysSectionPauseState: section 2 of a fresh save matches the retail
// bytes apart from the game clock: the first-frame auto-save is written
// running (speed 1, saved 1, running 1, Mission1-AutoSave.SAV) and a save from
// the pausing save menu paused (speed 0, saved 1, running 0, joan0000.SAV).
func TestSaveSysSectionPauseState(t *testing.T) {
	fsys, root := saveTestFS(t)
	for _, c := range []struct {
		file   string
		paused bool
	}{{"Mission1-AutoSave.SAV", false}, {"joan0000.SAV", true}} {
		ret := retailSave(t, root, c.file).Sections[1].FixedRecs
		s := bringUp(t, fsys, 1)
		if c.paused {
			s.m.driver.Paused = func() bool { return true }
		}
		out, err := s.SaveBytes(time.Unix(1_700_000_000, 0), "x", !c.paused)
		if err != nil {
			t.Fatal(err)
		}
		sf, err := savecompat.ParseSAV(out, savecompat.ParseOptions{})
		if err != nil {
			t.Fatal(err)
		}
		got := sf.Sections[1].FixedRecs
		if len(got) != len(ret) {
			t.Fatalf("%s: %d records, retail %d", c.file, len(got), len(ret))
		}
		for i := 0; i < 3; i++ { // record 3 is the game clock (ms since start)
			if !bytes.Equal(got[i], ret[i]) {
				t.Errorf("%s: section 2 record %d = % x, retail % x", c.file, i, got[i], ret[i])
			}
		}
	}
}

// TestFreshSaveExactSections pins the sections of a fresh mission 1 save that
// are byte-identical to the retail first-frame auto-save (5 ending progress,
// 6 and 14) so a regression shows.
func TestFreshSaveExactSections(t *testing.T) {
	fsys, root := saveTestFS(t)
	ret := retailSave(t, root, "Mission1-AutoSave.SAV")
	out, err := bringUp(t, fsys, 1).SaveBytes(time.Unix(1_700_000_000, 0), "Mission 1 Auto Save", true)
	if err != nil {
		t.Fatal(err)
	}
	back, err := savecompat.ParseSAV(out, savecompat.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{5, 6, 14} {
		if !bytes.Equal(back.Sections[n-1].Raw, ret.Sections[n-1].Raw) {
			t.Errorf("section %d no longer byte-identical to the retail auto-save", n)
		}
	}
}
