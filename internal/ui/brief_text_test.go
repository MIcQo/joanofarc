package ui

import (
	"strings"
	"testing"
)

// TestBriefTextPage: page 1 layout (0x7240F0) and scroll gates (0x724210).
func TestBriefTextPage(t *testing.T) {
	a := newFake().add(TableCommon2, "aw_u_ot", 68, 20, 0, 0).add(TableCommon2, "aw_d_ot", 68, 20, 0, 0)
	var sb strings.Builder
	for i := 0; i < 14; i++ {
		sb.WriteString("line" + string(rune('a'+i)))
		if i < 13 {
			sb.WriteString("\n")
		}
	}
	m := &BriefModel{Tab: TabBackground, Selected: -1, TextPage: true, TextScroll: BriefTextTop, Background: sb.String()}
	f, _ := a.Font(FontScreenBody)
	step := lineStep(f, 2)

	s := BuildBrief(a, Default, m).String()
	if strings.Contains(s, "txt_fv") {
		t.Fatalf("page 1 has no TXT_FV frame:\n%s", s)
	}
	if !strings.Contains(s, "OBJMENU/mask @0,0") {
		t.Fatalf("no mask:\n%s", s)
	}
	// First line -4: the text starts 5 line steps below the box top.
	if want := `"linea" font=` + FontScreenBody + " @262," + itoa(210+5*step); !strings.Contains(s, want) {
		t.Fatalf("missing %s:\n%s", want, s)
	}
	if strings.Contains(s, "aw_u") || !strings.Contains(s, "aw_d_ot @478,609") {
		t.Fatalf("at the top: only the down arrow (14 lines > 10 - 4):\n%s", s)
	}
	if BriefTextStep(a, m, -1) {
		t.Fatal("up at -4")
	}
	// Down until first line == lines - 10 = 4.
	n := 0
	for BriefTextStep(a, m, 1) {
		n++
	}
	if m.TextScroll != 4 || n != 8 {
		t.Fatalf("scroll %d after %d steps", m.TextScroll, n)
	}
	s = BuildBrief(a, Default, m).String()
	// First line 4 skips three lines: "lined" at the box top.
	if strings.Contains(s, `"linec"`) || !strings.Contains(s, `"lined" font=`+FontScreenBody+" @262,210") {
		t.Fatalf("first line 4:\n%s", s)
	}
	if !strings.Contains(s, "aw_u_ot @478,192") || strings.Contains(s, "aw_d") {
		t.Fatalf("at the end: only the up arrow:\n%s", s)
	}
	ids := map[string]bool{}
	for _, b := range BriefButtons(a, m) {
		ids[b.ID] = true
	}
	if !ids[BriefBack] || !ids[BriefTextUp] || ids[BriefTextDown] {
		t.Fatalf("buttons %v", ids)
	}
	// No line may end below the box bottom 610.
	for _, c := range BuildBrief(a, Default, m).Cmds {
		if c.Kind == CmdText && c.X == 262 && c.Y-1+f.LineHeight() > 610 {
			t.Fatalf("line %q at y %d leaves the box", c.Text, c.Y)
		}
	}
}
