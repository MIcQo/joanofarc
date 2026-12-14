package engine

import (
	"testing"

	"joanofarc/internal/ui"
)

// TestBriefScrPictures: the townships rows and the objective place pictures
// keep their ScrName picture only when its atlas is the S<n>_SCR texture of
// the mission (0x71EFC0); mission 1's world pictures are s1_* in S1_SCR, and
// the same world read as mission 6 (S6_SCR loaded) shows none.
func TestBriefScrPictures(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 1)
	sc := ps.mp.script
	open := func() {
		h.pages.Current = ui.PageBrief
		h.sc.page = ui.PageBrief
		h.sc.brief = h.briefModel(sc.State(), false)
		h.briefOpen()
		if !h.openBriefPage(3, sc) {
			t.Fatal("page 3")
		}
	}
	open()
	towns := h.sc.nav.towns.Towns
	if len(towns) == 0 {
		t.Fatal("no townships")
	}
	for _, tw := range towns {
		if tw.Pic == "" {
			t.Errorf("mission 1 %s: no picture", tw.Name)
		}
	}
	if got := h.scrPic("s1_1"); got != "s1_1" {
		t.Errorf("mission 1 place picture %q", got)
	}
	ps.mp.world.Mission = 6
	open()
	for _, tw := range h.sc.nav.towns.Towns {
		if tw.Pic != "" {
			t.Errorf("mission 6 %s: picture %q", tw.Name, tw.Pic)
		}
	}
	if got := h.scrPic("s1_1"); got != "" {
		t.Errorf("mission 6 scrPic %q", got)
	}
	for _, o := range h.sc.brief.Objectives {
		if o.PlacePic != "" {
			t.Errorf("mission 6 place picture %q", o.PlacePic)
		}
	}
}
