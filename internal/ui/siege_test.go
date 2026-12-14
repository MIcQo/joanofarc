package ui

import (
	"math"
	"strings"
	"testing"
)

func siegeFake() *fakeAssets {
	a := newFake().add(TableObjMenu, "cann", 104, 104, 0, 0)
	a.strs["OBJMENU/67"] = "1 crew"
	a.strs["OBJMENU/68"] = "%1d crew"
	a.strs["OBJMENU/71"] = "cannon note"
	return a
}

// 0x738E30 / 0x73B770 / 0x739540: rows only for available types, at the
// 0x9DF5A4 x table, the selected one opaque and the others at 0.4; the panel
// only with a selection.
func TestSiegeRowsAndPanel(t *testing.T) {
	a := siegeFake()
	m := NewSiege([6]bool{false, true, false, true})
	bs := SiegeButtons(a, m)
	if len(bs) != 2 || bs[0].ID != "siege1" || bs[0].Rect != (Rect{255, 0x218, 104, 104}) || SiegeRowOf(bs[1].ID) != 3 {
		t.Fatalf("buttons %+v", bs)
	}
	s := BuildSiege(a, m).String()
	if strings.Contains(s, "fancybar") || !strings.Contains(s, "OBJMENU/cros @260,541") || !strings.Contains(s, "DEBRIEF/sm_f @255,536") {
		t.Fatalf("no selection:\n%s", s)
	}
	m.Sel, m.Hover = 3, "siege3"
	m.Stat = SiegeStat{Name: "Cannon", Dexterity: 21, Defense: 75, RunSpeed: 3, Crew: 2}
	l := BuildSiege(a, m)
	s = l.String()
	for _, want := range []string{"DEBRIEF/frame @444,180", `"CANNON"`, "DEBRIEF/sm_fh @523,536", `"2 crew"`, `"cannon note"`} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q:\n%s", want, s)
		}
	}
	count := func(n string) int { return strings.Count(s, "OBJMENU/"+n+" ") }
	// dex 21 in steps of 5: 1, 6, 11, 16, 21; defense capped at 5; run 3; 2 crew icons.
	if count("att_r") != 5 || count("att_y") != 5 || count("att_b") != 3 || count("linf") != 2 {
		t.Fatalf("pips r%d y%d b%d crew%d", count("att_r"), count("att_y"), count("att_b"), count("linf"))
	}
	for _, c := range l.Cmds {
		if c.Sprite == "cros" && c.Color.A != 102 || c.Sprite == "cann" && c.Color.A != 255 {
			t.Fatalf("row alpha %s %d", c.Sprite, c.Color.A)
		}
	}
	m.Stat.RangeWeapon, m.Stat.Dexterity = 7, 60 // with a ranged weapon: steps of 20
	if s = BuildSiege(a, m).String(); strings.Count(s, "OBJMENU/att_r ") != 3 {
		t.Fatal("ranged dexterity pips")
	}
}

// 0x73B040 turns one degree per 50 ms of accumulated real time whatever the
// frame length (below 50 ms).
func TestSiegeSpinFrameLength(t *testing.T) {
	deg := func(step int) float64 {
		yaw, acc := float32(0), 0
		for t := 0; t < 9000; t += step {
			yaw, acc = SiegeSpin(yaw, acc, step)
		}
		return float64(yaw) / 0.017453292
	}
	a, b := deg(2), deg(33)
	if math.Abs(a-180) > 1.01 || math.Abs(a-b) > 1.01 {
		t.Fatalf("2 ms %.2f deg, 33 ms %.2f deg", a, b)
	}
	if y, _ := SiegeSpin(359.5*0.017453292, 49, 1); y/0.017453292 > 1 {
		t.Fatalf("wrap: %v", y/0.017453292)
	}
}
