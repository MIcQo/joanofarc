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
}
