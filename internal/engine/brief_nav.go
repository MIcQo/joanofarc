package engine

import (
	"strings"

	"joanofarc/internal/platform"
	"joanofarc/internal/ui"
)

// briefNav is the objective menu's page switch (0x721A60) behind the F12 page:
// the hub (page 0) opens the sub pages; Esc or BACK on a sub page returns to
// the hub (0x721A60(0)), on the hub it closes the menu. Implemented pages:
// 1 / 2 / 5 (background, objectives, battleground: the BriefModel tabs), 8
// (strategic command) and 9 (siege weapons: the shell with HELP and the help
// popup, the six unit rows, the stat panel and the 3-D preview,
// brief_siege.go). Townships (3) and commanders (4) have no Go page, their
// hub rows do nothing.
type briefNav struct {
	page  int // 0 hub, else the page number
	hub   *ui.BriefHubModel
	strat *ui.StrategicModel
	siege *ui.BriefModel
	// siegeRows and siegeView are page 9's rows / panel model and its
	// preview actor (brief_siege.go).
	siegeRows *ui.SiegeModel
	siegeView *siegePreview
	popup     *ui.Popup // a help popup (siege page; workshop via openHelpPopup)
	text      string
}

// desFile reads a DES\ text file as latin-1; "" when it is missing.
func (h *hudRuntime) desFile(name string) string {
	if h.e.FS == nil {
		return ""
	}
	b, err := h.e.FS.ReadFile("des/" + strings.ReplaceAll(strings.TrimPrefix(name, `DES\`), `\`, "/"))
	if err != nil {
		return ""
	}
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

// openHelpPopup shows a help popup (siege page now; the workshop screen opens
// its own with WorkshopHelpPopup when it exists). OK or Esc closes it.
func (h *hudRuntime) openHelpPopup(p *ui.Popup) { h.sc.nav.popup = p }

// briefOpen resets the menu to the hub when the brief page opens.
func (h *hudRuntime) briefOpen() {
	n := &h.sc.nav
	*n = briefNav{hub: &ui.BriefHubModel{}} // no mode-9 shift in the objective menu
}

// strategicKeys are the bound key names an entry substitutes: entry 0 action
// 0x17, entry 1 actions 0x30..0x33 [C: i41 1.1].
func (h *hudRuntime) strategicKeys(entry int) []string {
	ps := h.ps
	switch entry {
	case 0:
		return []string{h.keyName(ps, 0x17)}
	case 1:
		return []string{h.keyName(ps, 0x30), h.keyName(ps, 0x31), h.keyName(ps, 0x32), h.keyName(ps, 0x33)}
	}
	return nil
}

// openBriefPage switches to a hub page; false when the page is not ported.
func (h *hudRuntime) openBriefPage(page int, sc *missionScript) bool {
	n, s := &h.sc.nav, &h.sc
	switch page {
	case 1, 2, 5:
		s.brief.Tab = map[int]ui.BriefTab{1: ui.TabBackground, 2: ui.TabObjectives, 5: ui.TabBattleground}[page]
	case 8:
		n.strat = ui.NewStrategic()
	case 9:
		n.siege = &ui.BriefModel{Title: s.brief.Title, Tab: ui.TabBackground, HelpOnly: true, Selected: -1}
		n.siege.Title = h.assets.String("OBJMENU", 63)
		n.siegeRows, n.siegeView = ui.NewSiege(h.siegeAvail(sc)), nil // 0x73B160 -> 0x73B2E0
	default:
		return false
	}
	n.page = page
	return true
}

// briefInput drives the F12 page; returns true when the menu closes.
func (h *hudRuntime) briefInput(in platform.InputSnapshot, id string, click, esc bool, sc *missionScript) (closed bool) {
	s, n := &h.sc, &h.sc.nav
	enter := in.IsKeyPressed(platform.KeyEnter)
	if n.popup != nil { // a help popup is modal: OK, Enter or Esc close it
		if (click && id == ui.PopupOK) || esc || enter {
			n.popup = nil
		}
		return false
	}
	back := esc || enter
	switch n.page {
	case 0:
		n.hub.Hover = id
		if click {
			if id == ui.BriefBack {
				return true
			}
			h.openBriefPage(ui.BriefHubPage(id), sc)
		}
		return back
	case 8:
		n.strat.Hover = id
		if click && id != "" {
			if ui.StrategicClick(n.strat, id) {
				back = true
			} else if n.strat.Selected >= 0 && n.strat.Text == "" {
				n.strat.Text = h.desFile(ui.StrategicFile(n.strat.Selected))
				n.strat.Keys = h.strategicKeys(n.strat.Selected)
			}
		}
	case 9:
		n.siege.Hover = id
		n.siegeRows.Hover = id
		switch {
		case click && ui.SiegeRowOf(id) >= 0:
			h.siegeSelect(sc, ui.SiegeRowOf(id))
		case click && id == ui.BriefHelp:
			h.openHelpPopup(ui.SiegeHelpPopup(h.assets, h.desFile(ui.SiegeHelpFile)))
		case click && id == ui.BriefBack:
			back = true // BACK returns to the hub (0x721A60(0))
		}
	default: // 1, 2, 5: the brief model
		s.brief.Hover = id
		if click && id != "" && ui.ClickBrief(s.brief, id) {
			back = true
		}
	}
	if back {
		if n.page == 9 {
			n.siegeRows, n.siegeView = nil, nil // 0x73B1C0 drops the preview
		}
		n.page = 0 // 0x721A60(0)
	}
	return false
}

// briefButtons are the hit rectangles of the current sub page (and popup).
func (h *hudRuntime) briefButtons() []ui.Button {
	s, n := &h.sc, &h.sc.nav
	switch {
	case n.popup != nil:
		return ui.PopupButtons(h.assets, ui.Default, n.popup)
	case n.page == 0:
		return ui.BriefHubButtons(h.assets, n.hub)
	case n.page == 8:
		return ui.StrategicButtons(h.assets, n.strat)
	case n.page == 9:
		return append(ui.BriefButtons(h.assets, n.siege), ui.SiegeButtons(h.assets, n.siegeRows)...)
	}
	return ui.BriefButtons(h.assets, s.brief)
}

// briefDraw queues the current sub page (and the popup over it).
func (h *hudRuntime) briefDraw() {
	s, n := &h.sc, &h.sc.nav
	if n.hub == nil || s.brief == nil {
		return
	}
	switch n.page {
	case 0:
		h.renderer.Draw(ui.BuildBriefHub(h.assets, ui.Default, n.hub))
	case 8:
		h.renderer.Draw(ui.BuildStrategic(h.assets, ui.Default, n.strat))
	case 9:
		h.renderer.Draw(ui.BuildBrief(h.assets, ui.Default, n.siege))
		h.renderer.Draw(ui.BuildSiege(h.assets, n.siegeRows))
		if p := n.siegeView; p != nil {
			h.addSubView(p.subView()) // camera +0x179, drawn under the popup too
		}
	default:
		h.renderer.Draw(ui.BuildBrief(h.assets, ui.Default, s.brief))
	}
	if n.popup != nil {
		n.popup.Hover, n.popup.Pressed = s.hover, false
		h.renderer.Draw(ui.BuildPopup(h.assets, ui.Default, n.popup))
	}
}
