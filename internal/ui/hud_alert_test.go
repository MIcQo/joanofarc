package ui

import (
	"strings"
	"testing"
)

// The hero-strip hit alert draws DICON + DSWORD<n> at (B-780+W, H-140) and
// CHIT<n> / MHIT<n> for n 1..3 [C i58 Q3].
func TestHUDHitAlertSprites(t *testing.T) {
	a := newFake()
	for _, n := range []string{"DICON", "DSWORD2", "DSWORD5", "CHIT2", "MHIT2", "CPTOP", "HR_FRAME"} {
		a.add(TableMainGame, n, 40, 40, 0, 0)
	}
	mk := func(alert int, icon bool) string {
		m := &HUDModel{Show: true, Slots: []HeroSlot{{Active: true, Squad: 3, Alert: alert, AlertIcon: icon}}}
		return BuildHUD(a, Default, m).String()
	}
	s := mk(2, true)
	for _, want := range []string{"DICON", "DSWORD2", "CHIT2", "MHIT2"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %s:\n%s", want, s)
		}
	}
	s = mk(5, false)
	if !strings.Contains(s, "DSWORD5") || strings.Contains(s, "DICON") || strings.Contains(s, "CHIT") {
		t.Fatalf("frame 5 without icon:\n%s", s)
	}
	if s = mk(0, false); strings.Contains(s, "DSWORD") {
		t.Fatalf("no alert drawn expected:\n%s", s)
	}
}
