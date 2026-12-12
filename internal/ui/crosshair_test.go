package ui

import "testing"

func TestCrosshairFramesAndTint(t *testing.T) {
	want := map[int]int{1: 1, 2: 1, 3: 2, 4: 3, 5: 4, 6: 5, 7: 5, 8: 4, 9: 3, 10: 2, 11: 1, 12: 1}
	for f, n := range want {
		if got := CrosshairIcon(f); got != n {
			t.Fatalf("frame %d: icon %d want %d", f, got, n)
		}
	}
	if CrosshairTexture(6, true) != "ArcherIconLocked5" || CrosshairTexture(3, false) != "ArcherIcon2" {
		t.Fatal("texture names")
	}
	l := Layout{W: 1024, H: 768}
	if len(BuildCrosshair(nil, l, CrosshairModel{}).Cmds) != 0 {
		t.Fatal("hidden crosshair drew")
	}
	c := BuildCrosshair(nil, l, CrosshairModel{Show: true, Frame: 1, Locked: true}).Cmds[0]
	if c.X != 497 || c.Y != 369 || c.Layer != CrosshairLayer || c.Color != CrosshairLocked || c.Kind != CmdImage {
		t.Fatalf("cmd %+v", c)
	}
	if c := BuildCrosshair(nil, l, CrosshairModel{Show: true, NoAmmo: true, Locked: true}).Cmds[0]; c.Color != CrosshairNoAmmo {
		t.Fatal("no-ammo tint wins")
	}
	if c := BuildCrosshair(nil, l, CrosshairModel{Show: true}).Cmds[0]; c.Color != CrosshairFree {
		t.Fatal("free tint")
	}
}

// Every crosshair texture loads from int8x6 and the command takes its size.
func TestRealCrosshairTextures(t *testing.T) {
	a := realAssets(t)
	for f := 1; f <= 12; f++ {
		for _, locked := range []bool{false, true} {
			name := CrosshairTexture(f, locked)
			img, err := a.Atlas(name)
			if err != nil || img == nil {
				t.Fatalf("%s: %v", name, err)
			}
			c := BuildCrosshair(a, Layout{W: 1024, H: 768}, CrosshairModel{Show: true, Frame: f, Locked: locked}).Cmds[0]
			if c.W != img.Bounds().Dx() || c.H != img.Bounds().Dy() || c.W == 0 {
				t.Fatalf("%s: cmd %dx%d image %v", name, c.W, c.H, img.Bounds())
			}
		}
	}
}
