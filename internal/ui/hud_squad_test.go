package ui

import (
	"strings"
	"testing"
)

// CMBASE and the CMORAL pips follow the squad (0x6F9B60: team +2 > 0), for
// the controlled hero too; the pips are floor(mean morale * 6 / 100).
func TestHUDSquadBaseAndPips(t *testing.T) {
	a := newFake()
	for _, n := range []string{"CMBASE", "CMORAL", "CPTOP", "HR_FRAME"} {
		a.add(TableMainGame, n, 10, 10, 0, 0)
	}
	build := func(s HeroSlot) string {
		return BuildHUD(a, Default, &HUDModel{Show: true, Slots: []HeroSlot{s}}).String()
	}
	if s := build(HeroSlot{Active: true, Morale: 90}); strings.Contains(s, "CMBASE") || strings.Contains(s, "CMORAL") {
		t.Fatalf("no squad, no base:\n%s", s)
	}
	s := build(HeroSlot{Active: true, Controlled: true, Squad: 2, Morale: 50})
	if strings.Count(s, "CMBASE") != 1 || strings.Count(s, "CMORAL") != 3 {
		t.Fatalf("controlled hero with a squad: one base, 3 pips:\n%s", s)
	}
	box := func(l *DrawList, text string) int {
		n := 0
		for _, c := range l.Cmds {
			if c.Kind == CmdText && c.Font == FontHUDGold && c.Text == text {
				n++
			}
		}
		return n
	}
	// The count box tests count != 0 (0x6FC9B2), the base count > 0
	// (0x6FBE9A): a negative count byte is boxed without a base.
	neg := BuildHUD(a, Default, &HUDModel{Show: true, Slots: []HeroSlot{{Active: true, Squad: -1, Morale: 90}}})
	if box(neg, "-1") != 1 || strings.Contains(neg.String(), "CMBASE") {
		t.Fatalf("negative count: box, no base:\n%s", neg.String())
	}
	if l := BuildHUD(a, Default, &HUDModel{Show: true, Slots: []HeroSlot{{Active: true, Squad: 3}}}); box(l, "3") != 1 {
		t.Fatalf("count box missing:\n%s", l.String())
	}
	// SquadClass (0x6FFC40) selects nothing in the strip draw.
	p, q := HeroSlot{Active: true, Squad: 2, Morale: 50}, HeroSlot{Active: true, Squad: 2, Morale: 50, SquadClass: 7}
	if build(p) != build(q) {
		t.Fatal("SquadClass changed the strip")
	}
}
