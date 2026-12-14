package ui

import (
	"strings"
	"testing"
)

func TestKillPanel(t *testing.T) {
	a := newFake()
	for _, c := range []struct {
		s    KillSlot
		want string
	}{
		{KillSlot{Type: KillCitizens, Cur: 3, Target: 20}, "3/20"},
		{KillSlot{Type: KillGold, Cur: 1234, Target: 5000}, "1234/5000"}, // mode 4: no thousands separator
		{KillSlot{Type: KillSaved, Cur: -2, Target: 5}, "(2)/5"},
		{KillSlot{Type: KillTimer, Cur: 61_999, Target: 300}, "3:59"}, // 300 - 61 = 239 s
		{KillSlot{Type: KillTimer, Cur: 0, Target: 65}, "1:5"},        // "%d:%d": no zero padding
		{KillSlot{Type: KillTimer, Cur: 0, Target: 3700}, "1:40"},     // % 3600
	} {
		if got := KillText(c.s); got != c.want {
			t.Errorf("KillText(%+v) = %q, want %q", c.s, got, c.want)
		}
	}
	m := &KillPanel{}
	if s := BuildKillPanel(a, Default, m).String(); s != "" {
		t.Errorf("closed panel drew:\n%s", s)
	}
	// Slot 2 alone sits in slot 1's place.
	m.Slots[1] = KillSlot{Open: true, Type: KillHouses, Cur: 1, Target: 4}
	s := BuildKillPanel(a, Default, m).String()
	if !strings.Contains(s, "KILL/panel @428,8") || !strings.Contains(s, "KILL/hicon @428,8") || !strings.Contains(s, `"1/4"`) || strings.Contains(s, "@428,51") {
		t.Errorf("slot 2 alone:\n%s", s)
	}
	// Both: slot 1 at y 8 (text box 12..36), slot 2 at y 51 (55..79).
	m.Slots[0] = KillSlot{Open: true, Type: KillFemaleCitizens, Cur: 0, Target: 9}
	l := BuildKillPanel(a, Default, m)
	s = l.String()
	for _, want := range []string{"KILL/ficon @428,8", "KILL/panel @428,51", "KILL/hicon @428,51", FontKillCounter} {
		if !strings.Contains(s, want) {
			t.Errorf("both slots: missing %q in\n%s", want, s)
		}
	}
	var boxes [][4]int
	for _, c := range l.Cmds {
		if c.Text != "" {
			if c.Layer != 6 || c.Color != KillTextColor {
				t.Errorf("text cmd layer %d colour %v", c.Layer, c.Color)
			}
			boxes = append(boxes, [4]int{c.X, c.Y, c.X + c.BoxW - 1, c.Y + c.VBoxH - 1})
		}
	}
	if len(boxes) != 2 || boxes[0] != [4]int{500, 12, 592, 36} || boxes[1] != [4]int{500, 55, 592, 79} {
		t.Errorf("text boxes: %v", boxes)
	}
	m.Cut = true
	if s := BuildKillPanel(a, Default, m).String(); s != "" {
		t.Errorf("panel drawn in a cut scene:\n%s", s)
	}
}

// TestRealKillPanel resolves the panel's sprites and font on the shipped data.
func TestRealKillPanel(t *testing.T) {
	a := realAssets(t)
	m := &KillPanel{}
	for typ := KillCitizens; typ <= KillGold; typ++ {
		m.Slots[0] = KillSlot{Open: true, Type: typ, Cur: 2, Target: 10}
		m.Slots[1] = KillSlot{Open: true, Type: KillGold - typ, Cur: 1, Target: 3}
		checkResolved(t, a, BuildKillPanel(a, Default, m))
	}
}

// TestRealQuickSave resolves the quick save strips and texts on the shipped data.
func TestRealQuickSave(t *testing.T) {
	a := realAssets(t)
	var q QuickSave
	q.Start(a, QuickModeSave)
	for i := 0; i < 400 && q.state != 3; i++ {
		q.Advance(5)
	}
	l := BuildQuickSave(a, Default, &q)
	checkResolved(t, a, l)
	if !strings.Contains(l.String(), "Quick Saving Completed.") {
		t.Errorf("save strip:\n%s", l.String())
	}
	q.Start(a, QuickModeLoad)
	checkResolved(t, a, BuildQuickSave(a, Default, &q))
	q.Confirm(true)
	for i := 0; i < 400 && q.state < 2; i++ {
		q.Advance(5)
	}
	l = BuildQuickSave(a, Default, &q)
	checkResolved(t, a, l)
	if !strings.Contains(l.String(), "Quick Loading...") {
		t.Errorf("load strip:\n%s", l.String())
	}
}
