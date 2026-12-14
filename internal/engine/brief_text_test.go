package engine

import (
	"strings"
	"testing"

	"joanofarc/internal/platform"
	"joanofarc/internal/ui"
)

// TestBriefTextPage: objective menu page 1 (0x7246F0) shows the step's
// SCRIPT\SCENARIO\<ObjectiveFileName>.OBJ text and names the mission's brief
// voice; without the file the text is OBJMENU row 15 and BACK returns to the
// hub (0x724BF0 stops the voice).
func TestBriefTextPage(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 1)
	sc := ps.mp.script
	h.pages.Current = ui.PageBrief
	h.sc.page = ui.PageBrief
	h.sc.brief = h.briefModel(sc.State(), false)
	h.briefOpen()
	if !h.openBriefPage(1, sc) {
		t.Fatal("page 1")
	}
	if got := h.sc.brief.Background; !strings.HasPrefix(got, "Convinced that she is on a higher mission") {
		t.Fatalf("page text %.60q", got)
	}
	if v := h.briefVoice(); v != "MISSION_BRIEF_1" {
		t.Fatalf("voice %q", v)
	}
	if ps.audio != nil && ps.audio.tab != nil {
		if _, ok := ps.audio.tab.SoundByCode("MISSION_BRIEF_1"); !ok {
			t.Fatal("MISSION_BRIEF_1 is not a sound code")
		}
	}
	if !strings.Contains(ui.BuildBrief(h.assets, ui.Default, h.sc.brief).String(), "Convinced that she") {
		t.Fatal("page does not draw the objective text")
	}
	h.briefInput(keys(), ui.BriefBack, true, false, sc)
	if h.sc.nav.page != 0 {
		t.Fatalf("BACK left page %d", h.sc.nav.page)
	}
	// Missing file: the "None" row, no voice started.
	step := *ps.mp.world.Step
	step.ObjectiveFileName = "no_such_file"
	ps.mp.world.Step = &step
	h.openBriefPage(1, sc)
	if none := h.assets.String("OBJMENU", 15); none == "" || h.sc.brief.Background != none {
		t.Fatalf("fallback text %q, want %q", h.sc.brief.Background, none)
	}
	ps.mp.world.Mission = 9
	if v := h.briefVoice(); v != "" {
		t.Fatalf("mission 9 voice %q", v)
	}
	h.briefInput(keys(), "", false, true, sc) // Esc: 0x724BF0 with no voice
}

// TestBriefTownshipsPage: hub row 3 opens the townships page (0x738B50): one
// row per territory in recno order, Esc returns to the hub.
func TestBriefTownshipsPage(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 1)
	sc := ps.mp.script
	h.pages.Current = ui.PageBrief
	h.sc.page = ui.PageBrief
	h.sc.brief = h.briefModel(sc.State(), false)
	h.briefOpen()
	if !h.openBriefPage(3, sc) || h.sc.nav.page != 3 {
		t.Fatal("page 3")
	}
	towns := h.sc.nav.towns.Towns
	defs := territoryOrderOf(ps.mp.world.Territories)
	if len(towns) == 0 || len(towns) != len(defs) || towns[0].Name != defs[0].Name {
		t.Fatalf("%d rows for %d territories", len(towns), len(defs))
	}
	h.briefDraw()
	s := ui.BuildTownships(h.assets, h.sc.nav.towns).String()
	if !strings.Contains(s, "box_bg @31,217") || !strings.Contains(s, towns[0].Name) {
		t.Fatalf("first row:\n%s", s)
	}
	found := false
	for _, b := range h.briefButtons() {
		found = found || b.ID == ui.BriefBack
	}
	if !found {
		t.Fatal("no BACK on the townships page")
	}
	h.briefInput(keys(), "town0", false, false, sc)
	if h.sc.nav.towns.Hover != "town0" {
		t.Fatal("hover")
	}
	h.briefInput(keys(), "", false, true, sc)
	if h.sc.nav.page != 0 {
		t.Fatalf("Esc left page %d", h.sc.nav.page)
	}
}

// TestBriefTextScroll: the page 1 arrows (0x724210): press sets the pressed
// state, release inside is the click (one line), and a held arrow repeats
// every 100 ms of real time, the same number of lines at 2 ms and 33 ms
// frames.
func TestBriefTextScroll(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 1)
	sc := ps.mp.script
	open := func() {
		h.pages.Current = ui.PageBrief
		h.sc.page = ui.PageBrief
		h.sc.brief = h.briefModel(sc.State(), false)
		h.briefOpen()
		if !h.openBriefPage(1, sc) {
			t.Fatal("page 1")
		}
		// A long text, so the down gate stays open during the test.
		h.sc.brief.Background = strings.Repeat("line\n", 60)
	}
	open()
	m := h.sc.brief
	if !m.TextPage || m.TextScroll != ui.BriefTextTop {
		t.Fatalf("open: page %v first line %d", m.TextPage, m.TextScroll)
	}
	// Press and release on the down arrow: one line on the release.
	h.briefTextInput(true, ui.BriefTextDown, true)
	if m.TextScroll != ui.BriefTextTop || !m.Pressed {
		t.Fatal("the press alone does not scroll")
	}
	h.briefTextInput(false, ui.BriefTextDown, false)
	if m.TextScroll != ui.BriefTextTop+1 || m.Pressed {
		t.Fatalf("release: first line %d", m.TextScroll)
	}
	// Released outside the arrow: no click.
	h.briefTextInput(true, ui.BriefTextDown, true)
	h.briefTextInput(false, "", false)
	if m.TextScroll != ui.BriefTextTop+1 {
		t.Fatal("release outside scrolled")
	}

	hold := func(dt, total int) int {
		open()
		m := h.sc.brief
		h.briefTextInput(true, ui.BriefTextDown, true)
		h.sc.hover = ui.BriefTextDown
		for e := 0; e < total; e += dt {
			h.briefTextAdvance(int64(dt))
		}
		return m.TextScroll - ui.BriefTextTop
	}
	a, b := hold(2, 1320), hold(33, 1320)
	if a != 13 || b != 13 {
		t.Fatalf("held 1320 ms: %d lines at 2 ms, %d at 33 ms, want 13", a, b)
	}
	// The cursor off the arrow stops the repeat.
	open()
	h.briefTextInput(true, ui.BriefTextDown, true)
	h.sc.hover = ""
	h.briefTextAdvance(500)
	if h.sc.brief.TextScroll != ui.BriefTextTop {
		t.Fatal("repeat with the cursor off the arrow")
	}
	// Leaving the page resets it (0x724BF0).
	h.sc.hover = ui.BriefBack
	h.briefInput(keys(), ui.BriefBack, true, false, sc)
	if h.sc.brief.TextPage || h.sc.nav.textHeld != "" {
		t.Fatal("page state kept after BACK")
	}
}

// TestBriefPageKeyStopsVoice: a page key pressed on the text page closes the
// brief through 0x722950 -> 0x721A60(6) (0x720CA0 l.160), whose leave step is
// the voice stop 0x724BF0; the same for the siege preview of page 9.
func TestBriefPageKeyStopsVoice(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 1)
	sc := ps.mp.script
	open := func() {
		h.pages.Current = ui.PageBrief
		h.sc.page = ui.PageBrief
		h.sc.brief = h.briefModel(sc.State(), false)
		h.briefOpen()
		if !h.openBriefPage(1, sc) || !h.sc.brief.TextPage {
			t.Fatal("page 1")
		}
	}
	open()
	h.input(platform.InputSnapshot{}, sc, ps)
	if h.pages.Current != ui.PageBrief || !h.sc.brief.TextPage {
		t.Fatal("an idle frame left the text page")
	}
	in := platform.InputSnapshot{KeysPressed: map[platform.Key]bool{platform.KeyM: true}, KeysDown: map[platform.Key]bool{platform.KeyM: true}}
	h.input(in, sc, ps)
	if h.pages.Current != ui.PageLog {
		t.Fatalf("the message log key left page %v open", h.pages.Current)
	}
	if h.sc.brief.TextPage {
		t.Fatal("the page key did not run the leave step of the text page (0x724BF0)")
	}
}
