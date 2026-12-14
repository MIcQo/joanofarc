package ui

import (
	"strings"
	"testing"
)

// 0x732C70: SCR_FHBG on the objectives page; a hovered row whose record links
// a territory adds the state badge at (460,308) and the territory picture at
// (399,491).
func TestBriefHoverPlace(t *testing.T) {
	m := &BriefModel{Tab: TabObjectives, Selected: -1, Objectives: []Objective{
		{Text: "Take the bridge", State: ObjDone, Gold: 100, Place: true, PlacePic: "s1_2"},
		{Text: "Hold", State: ObjFailed, Place: true},
		{Text: "No link", State: ObjPending},
	}}
	s := BuildBrief(newFake(), Default, m).String()
	if !strings.Contains(s, "OBJMENU/SCR_FHBG @390,482") || strings.Contains(s, "fc_") {
		t.Fatalf("no hover: SCR_FHBG only:\n%s", s)
	}
	m.Hover = "row0"
	s = BuildBrief(newFake(), Default, m).String()
	if !strings.Contains(s, "OBJMENU/fc_pass @460,308") || !strings.Contains(s, "OBJMENU/s1_2 @399,491") {
		t.Fatalf("hover row 0:\n%s", s)
	}
	m.Hover = "row1"
	s = BuildBrief(newFake(), Default, m).String()
	if !strings.Contains(s, "OBJMENU/fc_fail @460,308") || strings.Contains(s, "@399,491") {
		t.Fatalf("hover row 1 (no picture):\n%s", s)
	}
	m.Hover = "row2"
	if s = BuildBrief(newFake(), Default, m).String(); strings.Contains(s, "fc_") {
		t.Fatalf("hover row 2 (no link):\n%s", s)
	}
	m.Tab = TabBackground
	if s = BuildBrief(newFake(), Default, m).String(); strings.Contains(s, "SCR_FHBG") {
		t.Fatal("SCR_FHBG only on the objectives page")
	}
}
