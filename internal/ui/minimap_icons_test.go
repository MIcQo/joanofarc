package ui

import "testing"

func iconCmds(l *DrawList) []Cmd {
	var out []Cmd
	for _, c := range l.Cmds {
		if c.Kind == CmdSprite && c.Table == TableMapIcon && c.Sprite != "FRAME" {
			out = append(out, c)
		}
	}
	return out
}

// TestMinimapUnitIcons: 0x70FBE0 draws the hero / !capt icons over !outbox
// with h = 8 and !ENEMY / !siege alone with h = 7, at (round(s) - h), part
// w/2-h-1 .. w/2+h-1, clipped at the panel's right edge (W - 11).
func TestMinimapUnitIcons(t *testing.T) {
	a, m := fogModel()
	for _, n := range []string{"!outbox", "!joan_H", "!ENEMY"} {
		a.add(TableMapIcon, n, 24, 24, 0, 0)
	}
	m.Units = []MinimapUnit{{X: 1000, Y: 1000, Kind: MinimapUnitHero, Icon: "!joan_H"}}
	got := iconCmds(BuildMinimap(a, Default, m))
	w := Default.W
	// sx = W-211 + 99.5 -> W-111 (half away); sy = 10 + 99.5 -> 110.
	want := Cmd{X: w - 111 - 8, Y: 110 - 8, SrcX: 3, SrcY: 3, CropW: 16, CropH: 16}
	if len(got) != 2 || got[0].Sprite != "!outbox" || got[1].Sprite != "!joan_H" {
		t.Fatalf("hero icon cmds %+v", got)
	}
	for _, c := range got {
		if c.X != want.X || c.Y != want.Y || c.SrcX != want.SrcX || c.SrcY != want.SrcY || c.CropW != want.CropW || c.CropH != want.CropH || c.Layer != LayerHUD {
			t.Fatalf("hero icon %+v", c)
		}
	}
	// At the right edge (lx = 199): fx = W-12, fx-h = W-19 for !ENEMY, so
	// u1 = u0 + (W-11) - (W-19) = 4 + 8.
	m.Units = []MinimapUnit{{X: 2000, Y: 1000, Kind: MinimapUnitEnemy, Icon: "!ENEMY"}}
	got = iconCmds(BuildMinimap(a, Default, m))
	if len(got) != 1 || got[0].X != w-19 || got[0].SrcX != 4 || got[0].CropW != 8 || got[0].CropH != 14 {
		t.Fatalf("clipped enemy icon %+v", got)
	}
	// Past the left edge (fx - h < W - 211): nothing.
	m.Units = []MinimapUnit{{X: 10, Y: 1000, Kind: MinimapUnitEnemy, Icon: "!ENEMY"}}
	if got = iconCmds(BuildMinimap(a, Default, m)); len(got) != 0 {
		t.Fatalf("left edge icon drawn %+v", got)
	}
}
