package engine

import (
	"strings"
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/ui"
)

// TestBriefCommandersPage: hub row 4 opens the commanders page (0x728A90):
// the scenario general list is rebuilt from the live units of rank 4 and up,
// highest recno first, the rows list them by nation, a row click selects the
// commander (panel, backdrop, frame) and Esc returns to the hub.
func TestBriefCommandersPage(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 1)
	sc := ps.mp.script
	h.pages.Current = ui.PageBrief
	h.sc.page = ui.PageBrief
	h.sc.brief = h.briefModel(sc.State(), false)
	h.briefOpen()
	hero, _ := sc.ents.Units.Get(ps.recno)
	copy(hero.Raw[0x3D:], "Jeanne\x00") // set_unit_name 0x656350
	misc := &sc.State().Misc
	misc.Generals[0], misc.GeneralCount = 12345, 1 // a script entry the open replaces
	if !h.openBriefPage(ui.BriefHubPage("hub3"), sc) || h.sc.nav.page != 4 {
		t.Fatalf("page %d", h.sc.nav.page)
	}
	var want []int
	sc.ents.Units.ForEachLive(func(rec int32, u *entities.Unit) {
		if rdI32(u.Raw[:], entities.UnitOffTier) > 3 {
			want = append([]int{int(rec)}, want...)
		}
	})
	if len(want) > 31 {
		want = want[:31]
	}
	if len(want) == 0 || misc.GeneralCount != len(want) {
		t.Fatalf("general list %d, want %d", misc.GeneralCount, len(want))
	}
	for i, r := range want {
		if misc.Generals[i] != r {
			t.Fatalf("general %d = %d, want %d", i, misc.Generals[i], r)
		}
	}
	m := h.sc.nav.cmdrs
	found := false
	for _, c := range m.List {
		found = found || (c.Name == "Jeanne" && c.Side == ui.CmdrFrench && !c.Hostile)
	}
	if !found {
		t.Fatalf("the hero is not a French commander: %+v", m.List)
	}
	h.briefDraw()
	s := ui.BuildCommanders(h.assets, m).String()
	if !strings.Contains(s, "OBJMENU/fancybar @103,220") || !strings.Contains(s, "OBJMENU/icon_f @31,257") || strings.Contains(s, "BG_") {
		t.Fatalf("list:\n%s", s)
	}
	var row string
	back := false
	for _, b := range h.briefButtons() {
		back = back || b.ID == ui.BriefBack
		if row == "" && strings.HasPrefix(b.ID, "cmdr") && b.ID != ui.CmdrUp && b.ID != ui.CmdrDown {
			row = b.ID
		}
	}
	if !back || row == "" {
		t.Fatalf("buttons: back %v row %q", back, row)
	}
	h.briefInput(keys(), row, true, false, sc)
	if m.Sel < 0 || m.Hover != row {
		t.Fatalf("row click: sel %d hover %q", m.Sel, m.Hover)
	}
	h.briefDraw()
	if s = ui.BuildCommanders(h.assets, m).String(); !strings.Contains(s, "OBJMENU/BG_F @570,202") || !strings.Contains(s, "OBJMENU/TXT_FH @550,482") {
		t.Fatalf("panel:\n%s", s)
	}
	if f := ui.BuildCommandersFrame(m).String(); !strings.Contains(f, "IMG_F @550,182") {
		t.Fatalf("frame: %s", f)
	}
	h.briefInput(keys(), "", false, true, sc)
	if h.sc.nav.page != 0 {
		t.Fatalf("Esc left page %d", h.sc.nav.page)
	}
	h.openBriefPage(4, sc)
	h.briefInput(keys(), ui.BriefBack, true, false, sc)
	if h.sc.nav.page != 0 {
		t.Fatalf("BACK left page %d", h.sc.nav.page)
	}
}

// TestCommandersTroops: the team members 0x725870 draws are the valid
// members other than the commander, with type code, HP and level.
func TestCommandersTroops(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 1)
	sc := ps.mp.script
	var leader int32
	var members []int
	sc.ents.Units.ForEachLive(func(rec int32, u *entities.Unit) {
		if leader == 0 && u.Sub33 != nil && int8(u.Sub33[teamOffCount]) > 0 {
			leader, members = rec, teamList(u.Sub33[:])
		}
	})
	if leader == 0 {
		t.Skip("no team in mission 1")
	}
	lu, _ := sc.ents.Units.Get(leader)
	lu.Raw[entities.UnitOffTier], lu.Raw[unitOffStripGate] = 4, 0
	lu.NationID = int16(sc.NationID("ENGLISH"))
	copy(lu.Raw[0x3D:], "Talbot\x00")
	var c *ui.Commander
	list := h.commanders(sc)
	for i := range list {
		if list[i].Name == "Talbot" {
			c = &list[i]
		}
	}
	if c == nil || c.Side != ui.CmdrEnglish || !c.HasTeam || c.TeamCount != len(members) {
		t.Fatalf("commander %+v", c)
	}
	n := 0
	for _, r := range members {
		mu, ok := sc.ents.Units.Get(int32(r))
		if !ok || int32(r) == leader {
			continue
		}
		ut, _ := sc.utypes.ByID(unitTypeID(mu))
		if got := c.Troops[n]; got.Type != ut.Def.Code || got.HP != int(mu.HP) || got.MaxHP != int(mu.BaseMaxHP) || got.Level != entities.UnitLevel(mu) {
			t.Fatalf("troop %d = %+v", n, got)
		}
		n++
	}
	if n == 0 || n != len(c.Troops) {
		t.Fatalf("%d troops, want %d", len(c.Troops), n)
	}
	if !c.Hostile {
		t.Fatal("an English commander is hostile to the hero")
	}
	lu.Raw[unitOffStripGate] = 1
	for _, c := range h.commanders(sc) {
		if c.Name == "Talbot" {
			t.Fatal("+0x30 != 0 must hide the unit")
		}
	}
}
