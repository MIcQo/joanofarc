package ui

import (
	"testing"

	"joanofarc/internal/ui/minimap"
)

// A 1x1 tile grid over 2000 x 2000: ex = ey = 2000, the hero at the centre
// gives the window (0, 2000) and one mask cell = 10 world units.
func fogModel() (*fakeAssets, *MinimapModel) {
	a := newFake().add("S9L9W", "z0r01c01", 200, 200, 0, 0)
	m := &MinimapModel{Stage: "S9L9", WorldW: 2000, WorldH: 2000, HeroX: 1000, HeroY: 1000}
	return a, m
}

func countRects(l *DrawList, c func(Cmd) bool) int {
	n := 0
	for _, cmd := range l.Cmds {
		if cmd.Kind == CmdRect && c(cmd) {
			n++
		}
	}
	return n
}

func isFog(c Cmd) bool  { return c.Color == minimapFogTint }
func isGold(c Cmd) bool { return c.Color == minimapGoldTint }

func TestMinimapFogOverlay(t *testing.T) {
	a, m := fogModel()
	if n := countRects(BuildMinimap(a, Default, m), isFog); n != 0 {
		t.Fatalf("no fog mask: %d overlay rects", n)
	}
	m.FogShapes = []minimap.Shape{{Kind: 0, P: [8]int{0, 0, 2000, 2000}}}
	m.Fog = MinimapFogInto(a, m, nil)
	if n := countRects(BuildMinimap(a, Default, m), isFog); n != 0 {
		t.Fatalf("all visible: %d overlay rects", n)
	}
	m.FogShapes = nil
	m.FogUnits = []MinimapRevealer{{X: 1000, Y: 1000, R: 300}}
	m.Fog = MinimapFogInto(a, m, nil)
	l := BuildMinimap(a, Default, m)
	// Rows 70..130 hold the circle: each has a hidden run left and right of
	// it; the other 139 panel rows are one full-width run. Row 199 is not on
	// the 199-pixel panel.
	if n := countRects(l, isFog); n < 139+2*55 || n > 139+2*61 {
		t.Fatalf("overlay rects %d", n)
	}
	left := Default.W - 211
	for _, c := range l.Cmds {
		if c.Kind == CmdRect && isFog(c) && (c.X < left || c.X+c.W > left+199 || c.Y < 10 || c.Y+c.H > 10+199) {
			t.Fatalf("overlay rect outside the panel: %+v", c)
		}
	}
	// Rotation keeps the rect count.
	m.Rotation = 1
	if n2 := countRects(BuildMinimap(a, Default, m), isFog); n2 != countRects(l, isFog) {
		t.Fatalf("rotation 1: %d rects", n2)
	}
}

func TestMinimapGoldGate(t *testing.T) {
	a, m := fogModel()
	m.FogUnits = []MinimapRevealer{{X: 1000, Y: 1000, R: 300}}
	m.Fog = MinimapFogInto(a, m, nil)
	m.Gold = []MinimapPoint{{X: 1100, Y: 1000}, {X: 1600, Y: 1000}}
	l := BuildMinimap(a, Default, m)
	if n := countRects(l, isGold); n != 1 {
		t.Fatalf("gold markers %d, want only the visible one", n)
	}
	for _, c := range l.Cmds {
		if c.Kind == CmdRect && isGold(c) && (c.W != 2 || c.H != 2) {
			t.Fatalf("gold quad %+v", c)
		}
	}
	m.Fog = nil
	if n := countRects(BuildMinimap(a, Default, m), isGold); n != 2 {
		t.Fatalf("without a mask nothing is gated: %d", n)
	}
}

func TestMinimapPingSprites(t *testing.T) {
	a, m := fogModel()
	a.add("MINI_MP", "E_1", 20, 20, 0, 0).add("MINI_MP", "E_2", 20, 20, 0, 0)
	m.HeroNation, m.Clock = 1, 10125
	m.Pings = []MinimapPing{{X: 1000, Y: 1000, Owner: 2, Settlement: 2, Stamp: 10000}}
	l := BuildMinimap(a, Default, m)
	n := 0
	for _, c := range l.Cmds {
		if c.Kind == CmdSprite && c.Table == tableMiniMP {
			n++
			if c.DstW != 20 || c.Clip.W == 0 {
				t.Fatalf("ping sprite %+v", c)
			}
		}
	}
	if n != 2 {
		t.Fatalf("step 1 shows rings 1 and 2: %d sprites", n)
	}
}

// Unit markers (0x70FBE0) draw a 2x2 quad per unit inside the window with a
// visible fog cell, in every mode.
func TestMinimapUnitMarkers(t *testing.T) {
	a, m := fogModel()
	m.Units = []MinimapUnit{{X: 1100, Y: 1000, Kind: MinimapUnitRed}, {X: 900, Y: 1000, Kind: MinimapUnitGreen},
		{X: 1000, Y: 900, Kind: MinimapUnitWhite}, {X: 5000, Y: 5000, Kind: MinimapUnitRed}}
	isRed := func(c Cmd) bool { return c.Color == minimapRedTint && c.W == 2 && c.H == 2 }
	if n := countRects(BuildMinimap(a, Default, m), isRed); n != 1 {
		t.Fatalf("red markers = %d (the far unit is outside the window)", n)
	}
	m.FogShapes = nil
	m.Fog = MinimapFogInto(a, m, nil)
	if n := countRects(BuildMinimap(a, Default, m), func(c Cmd) bool { return c.Color == minimapRedTint }); n != 0 {
		t.Fatalf("hidden fog cell must gate the marker, got %d", n)
	}
}
