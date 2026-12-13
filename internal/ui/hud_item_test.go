package ui

import "testing"

// i62 Q2.3: the item bar width is the truncated float quotient times 78.0,
// 1 for a non-zero snapshot with width <= 1, unclamped above the maximum.
func TestItemBarWidth(t *testing.T) {
	cases := []struct {
		shown, max int32
		want       int
	}{
		{100, 100, 78}, {50, 100, 39}, {1, 1000, 1}, {0, 100, 0},
		{200, 100, 156}, {7, 0, 1}, {0, 0, 0},
	}
	for _, c := range cases {
		if got := ItemBarWidth(c.shown, c.max); got != c.want {
			t.Errorf("ItemBarWidth(%d,%d) = %d want %d", c.shown, c.max, got, c.want)
		}
	}
}

func TestItemIcon(t *testing.T) {
	want := map[int]string{1: "TOWER", 2: "WALL", 3: "GATE", 4: "WOODGATE", 5: "DOOR", 6: "TRUNK", 0: "", 7: ""}
	for k, v := range want {
		if ItemIcon(k) != v {
			t.Errorf("kind %d = %q want %q", k, ItemIcon(k), v)
		}
	}
}

// The item panel draws EHPBAR (67,114) cropped to w x 8, EHPTIP, SBASE and the
// icon, and no text; a zero width draws neither bar nor tip.
func TestBuildHUDItemPanel(t *testing.T) {
	a := newFake().add(TableTarget, "EHPBAR", 94, 8, 0, 0).add(TableTarget, "EHPTIP", 6, 8, 0, 0).
		add(TableTarget, "SBASE", 176, 60, 0, 0).add(TableTarget, "TRUNK", 64, 68, 0, 0)
	m := &HUDModel{Show: true, Target: &TargetInfo{Item: true, Building: true, Icon: "TRUNK", ItemW: 30, Name: "x"}}
	d := BuildHUD(a, Default, m)
	var names []string
	for _, c := range d.Cmds {
		if c.Kind == CmdText && c.Font == FontTarget {
			t.Fatal("item panel must draw no name text")
		}
		if c.Layer == LayerHUD && c.Kind == CmdSprite && (c.Sprite == "EHPBAR" || c.Sprite == "EHPTIP" || c.Sprite == "SBASE" || c.Sprite == "TRUNK") {
			names = append(names, c.Sprite)
			switch c.Sprite {
			case "EHPBAR":
				if c.X != 67 || c.Y != 114 || c.CropW != 30 || c.CropH != 8 {
					t.Fatalf("EHPBAR %+v", c)
				}
			case "EHPTIP":
				if c.X != 97 || c.Y != 114 {
					t.Fatalf("EHPTIP %+v", c)
				}
			case "SBASE":
				if c.X != 0 || c.Y != 80 {
					t.Fatalf("SBASE %+v", c)
				}
			case "TRUNK":
				if c.X != 8 || c.Y != 60 {
					t.Fatalf("TRUNK %+v", c)
				}
			}
		}
	}
	if len(names) != 4 || names[0] != "EHPBAR" || names[3] != "TRUNK" {
		t.Fatalf("order %v", names)
	}
	m.Target.ItemW = 0
	for _, c := range BuildHUD(a, Default, m).Cmds {
		if c.Sprite == "EHPBAR" || c.Sprite == "EHPTIP" {
			t.Fatal("zero width draws no bar")
		}
	}
}

// Name labels use the verdana outline font with the hostile / friendly colour.
func TestBuildHUDNameLabels(t *testing.T) {
	m := &HUDModel{Show: true, Names: []NameLabel{{Text: "A (3)", X: 500, Y: 300, Hostile: true}, {Text: "B (1)", X: 100, Y: 100}}}
	d := BuildHUD(newFake(), Default, m)
	var got []Cmd
	for _, c := range d.Cmds {
		if c.Kind == CmdText && c.Font == FontNameLabel {
			got = append(got, c)
		}
	}
	if len(got) != 2 || got[0].Color != NameHostile || got[1].Color != NameFriendly || got[0].Text != "A (3)" {
		t.Fatalf("labels %+v", got)
	}
}
