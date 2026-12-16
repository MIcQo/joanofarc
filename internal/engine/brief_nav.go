package engine

import (
	"strconv"
	"strings"

	"joanofarc/internal/platform"
	"joanofarc/internal/ui"
	"joanofarc/internal/world"
)

// briefNav is the objective menu's page switch (0x721A60) behind the F12 page:
// the hub (page 0) opens the sub pages; Esc or BACK on a sub page returns to
// the hub (0x721A60(0)), on the hub it closes the menu. Implemented pages:
// 1 / 2 / 5 (background, objectives, battleground: the BriefModel tabs; page
// 5 also draws the 3-D map scene with its markers, brief_map.go), 8
// (strategic command) and 9 (siege weapons: the shell with HELP and the help
// popup, the six unit rows, the stat panel and the 3-D preview,
// brief_siege.go) and 3 (townships: the territory list of 0x738920 with its
// hover panel, and the map scene through camera +0x109 panned by 0x738340,
// brief_towns.go) and 4 (commanders: the general list of 0x728390, the
// selected commander's panel, troops and 3-D preview, brief_cmdr.go). Page 1
// shows the step's objective file and plays the mission brief voice
// (0x7246F0, stopped by 0x724BF0 on leaving the page).
type briefNav struct {
	page  int // 0 hub, else the page number
	hub   *ui.BriefHubModel
	strat *ui.StrategicModel
	siege *ui.BriefModel
	// towns is page 3's list; townShell its brief shell (frame, title, BACK).
	towns     *ui.TownshipsModel
	townShell *ui.BriefModel
	// townFrame is page 3's hover frame widget +0xD7 (alpha only): made
	// once per mission (0x71D2D0), so it outlives the menu opens.
	townFrame ui.Tween
	// cmdrs is page 4's list and panel; cmdrShell its brief shell.
	cmdrs     *ui.CommandersModel
	cmdrShell *ui.BriefModel
	// cmdrView is the selected commander's preview actor (brief_cmdr.go).
	cmdrView *cmdrPreview
	// siegeRows and siegeView are page 9's rows / panel model and its
	// preview actor (brief_siege.go).
	siegeRows *ui.SiegeModel
	siegeView *siegePreview
	popup     *ui.Popup // a help popup (siege page; workshop via openHelpPopup)
	// textHeld is the page 1 scroll arrow in its pressed state (widget +0x8A)
	// and textTimer the repeat accumulator +0x91 (0x724210).
	textHeld  string
	textTimer int
	text      string
}

// briefVoiceMax is the last mission with a brief voice: the switch of
// 0x7246F0 / 0x724BF0 covers MISSION_BRIEF_1..8.
const briefVoiceMax = 8

// missionWorld returns the active mission's world record (from h.ps or
// h.e.preview) so brief text, voice and picture lookups work even before the
// first input frame latches h.ps.
func (h *hudRuntime) missionWorld() *world.World {
	if h.ps != nil && h.ps.mp != nil && h.ps.mp.world != nil {
		return h.ps.mp.world
	}
	if h.e != nil && h.e.preview != nil && h.e.preview.mission != nil {
		return h.e.preview.mission.world
	}
	return nil
}

// briefObjText is the file read of 0x7246F0: SCRIPT\SCENARIO\<objective
// file name of the step record, +0x104>.OBJ, read whole as latin-1. ok is
// false when the file does not exist or cannot be read.
func (h *hudRuntime) briefObjText() (text string, ok bool) {
	w := h.missionWorld()
	if h.e == nil || h.e.FS == nil || w == nil || w.Step == nil {
		return "", false
	}
	b, err := h.e.FS.ReadFile("script/scenario/" + w.Step.ObjectiveFileName + ".obj")
	if err != nil {
		return "", false
	}
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r), true
}

// briefVoice is the voice code of the mission ("" beyond mission 8).
func (h *hudRuntime) briefVoice() string {
	w := h.missionWorld()
	if h.assets == nil || w == nil {
		return ""
	}
	if m := w.Mission; m >= 1 && m <= briefVoiceMax {
		return "MISSION_BRIEF_" + strconv.Itoa(m)
	}
	return ""
}

// briefTextOpen is 0x7246F0: the page text is the objective file; only when
// it loaded the voice MISSION_BRIEF_<mission number> (1..8) plays. Without
// the file the text is OBJMENU row 15 (0x4DBD30) and there is no voice.
func (h *hudRuntime) briefTextOpen() {
	h.sc.brief.TextPage, h.sc.brief.TextScroll = true, ui.BriefTextTop // +0x8D = 0xFFFC
	text, ok := h.briefObjText()
	if !ok {
		h.sc.brief.Background = h.assets.String("OBJMENU", 15)
		return
	}
	h.sc.brief.Background = text
	if v := h.briefVoice(); v != "" && h.ps != nil {
		h.ps.audioCode(v)
	}
}

// briefTextClose is the voice stop of 0x724BF0: 0x4CECD0 on the sound id of
// the mission's MISSION_BRIEF_<n>, whether or not the page started it.
func (h *hudRuntime) briefTextClose() {
	n := &h.sc.nav
	h.sc.brief.TextPage, h.sc.brief.TextScroll, h.sc.brief.Pressed = false, ui.BriefTextTop, false
	n.textHeld = ""
	if v := h.briefVoice(); v != "" && h.ps != nil && h.ps.audio != nil {
		h.ps.audio.stopCode(v)
	}
}

// briefLeave is the leave half of the sub page switch 0x721A60 (the switch on
// the current sub page +0x80 before the new one is stored): page 1 stops the
// brief voice (0x724BF0), page 5 removes the map markers (0x731930) and page
// 9 drops the siege preview (0x73B1C0); page 3 fades the hover frame out
// (0x738D00). Every
// way out of a sub page goes through it: BACK (0x721A60(0)), and the close of
// the whole menu 0x722950 -> 0x721A60(6), which the brief input 0x720CA0
// calls for Esc on the hub and for a page key that 0x6F5A70 accepted (l.160:
// in a mission, sub page != 6). The mission reset 0x71D2D0 calls 0x724BF0
// directly as well.
func (h *hudRuntime) briefLeave() {
	n := &h.sc.nav
	switch n.page {
	case 1:
		h.briefTextClose()
	case 3:
		ui.TownFrameClose(&n.townFrame) // 0x738D00
	case 5:
		h.mapMarkersClose() // 0x731930
	case 9:
		n.siegeRows, n.siegeView = nil, nil
	}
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
	*n = briefNav{hub: &ui.BriefHubModel{}, townFrame: n.townFrame} // no mode-9 shift in the objective menu
}

// briefModalOpen opens the objective menu hub for show_scenario_brief
// (0x65EE60 -> 0x6F5CC0 -> 0x7226A0(0)).
func (h *hudRuntime) briefModalOpen(sc *missionScript) {
	if sc != nil {
		h.sc.brief = h.briefModel(sc.State(), false)
	} else {
		h.sc.brief = &ui.BriefModel{}
	}
	h.sc.page = ui.PageNone
	h.briefOpen()
	h.mapSceneLoad(sc)
	h.townOpen(sc)
}

// briefDebriefOpen opens the objective menu hub in debrief mode after victory
// (0x6E7880 -> 0x7226A0(2)): row 0 opens page 7 (debrief stats) instead of
// page 1 (mission brief text), and the bottom bar holds RESTART / LOAD / NEXT.
func (h *hudRuntime) briefDebriefOpen(sc *missionScript) {
	if sc != nil {
		h.sc.brief = h.briefModel(sc.State(), true)
	} else {
		h.sc.brief = &ui.BriefModel{Debrief: true}
	}
	n := &h.sc.nav
	*n = briefNav{hub: &ui.BriefHubModel{Debrief: true}, townFrame: n.townFrame}
	h.mapSceneLoad(sc)
	h.townOpen(sc)
}

// scrPic keeps a territory picture only when its atlas is the S<n>_SCR
// texture the menu load 0x71EFC0 brought in for this mission (ui/brief_scr.go).
func (h *hudRuntime) scrPic(pic string) string {
	if h.assets == nil || h.ps == nil || h.ps.mp == nil || h.ps.mp.world == nil {
		return ""
	}
	return ui.BriefScrPic(h.assets, h.ps.mp.world.Mission, pic)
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
	if page == 1 && n.hub != nil && n.hub.Debrief {
		page = 7 // 0x720CA0 l.110: row 0 opens debrief statistics in debrief mode
	}
	switch page {
	case 1, 2, 5:
		s.brief.Tab = map[int]ui.BriefTab{1: ui.TabBackground, 2: ui.TabObjectives, 5: ui.TabBattleground}[page]
		if page == 1 {
			h.briefTextOpen()
		}
		if page == 5 {
			h.mapMarkersOpen(sc) // 0x730BE0 (brief_map.go)
		}
	case 3:
		n.towns = &ui.TownshipsModel{Towns: h.townships(sc)} // 0x738B50 -> 0x738920(0)
		n.townShell = &ui.BriefModel{Title: s.brief.Title, Tab: ui.TabBackground, Selected: -1}
	case 4:
		n.cmdrs = ui.NewCommanders(h.commanders(sc)) // 0x728A90 -> 0x728390(0)
		n.cmdrView = nil
		// Title: OBJMENU 7 (0x71F690 case 4, 0x4DBBB0).
		n.cmdrShell = &ui.BriefModel{Title: h.assets.String("OBJMENU", 7), Tab: ui.TabBackground, Selected: -1}
	case 7:
		if s.debriefStats == nil && sc != nil && h.ps != nil {
			s.debriefStats = h.debriefModel(sc, h.ps)
		}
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
	case 3: // 0x7380B0: the two arrows, then Esc (0x1B) alone goes back
		n.towns.Hover, n.townShell.Hover = id, id
		back = esc || (click && id == ui.BriefBack)
		if click {
			ui.TownshipsClick(n.towns, id)
		}
	case 4: // 0x7277A0: the arrows, BACK +0x70 (or Esc, 0x6218C0(0x1B, ..)), the unit rows
		n.cmdrs.Hover, n.cmdrShell.Hover = id, id
		back = esc || (click && id == ui.BriefBack)
		if click {
			prev := n.cmdrs.Sel
			ui.CommandersClick(n.cmdrs, id)
			h.cmdrSync(sc, prev) // 0x729200 on a new row, the actor dropped with the selection
		}
	case 0:
		n.hub.Hover = id
		if n.hub.Debrief {
			if click {
				switch id {
				case ui.BriefRestart:
					h.hook("restart mission", s.hooks.Restart)
				case ui.BriefLoad:
					s.victoryDismis = true
					h.pages.Press(ui.PageLoad)
				case ui.BriefNext:
					h.hook("next mission", s.hooks.Next)
				default:
					h.openBriefPage(ui.BriefHubPage(id), sc)
				}
			}
			return false // 0x720CA0 param_1[1]==1: debrief hub has no BACK or Esc close
		}
		if click {
			if id == ui.BriefBack {
				return true
			}
			h.openBriefPage(ui.BriefHubPage(id), sc)
		}
		return back
	case 7: // 0x72C740: debrief statistics page; BACK or Esc returns to hub
		if s.debriefStats != nil {
			s.debriefStats.Hover = id
		}
		back = esc || (click && id == ui.BriefBack)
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
		if n.page == 1 {
			h.briefTextInput(in.MouseDown[platform.MouseLeft], id, click)
		}
		if click && id != "" && ui.ClickBrief(s.brief, id) {
			back = true
		}
	}
	if back {
		h.briefLeave()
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
	case n.page == 3:
		return append(ui.BriefButtons(h.assets, n.townShell), ui.TownshipsButtons(h.assets, n.towns)...)
	case n.page == 4:
		return append(ui.BriefButtons(h.assets, n.cmdrShell), ui.CommandersButtons(h.assets, n.cmdrs)...)
	case n.page == 7:
		return ui.DebriefButtons(h.assets, s.debriefStats)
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
	case 3:
		if m := s.mapScene; m != nil && len(m.actors) != 0 {
			h.addSubView(m.townView()) // camera +0x109 (0x720BC0 page 3)
		}
		h.renderer.Draw(ui.BuildBrief(h.assets, ui.Default, n.townShell))
		n.towns.FrameAlpha = n.townFrame.Alpha
		h.renderer.Draw(ui.BuildTownships(h.assets, n.towns))
	case 4:
		h.renderer.Draw(ui.BuildBrief(h.assets, ui.Default, n.cmdrShell))
		h.renderer.Draw(ui.BuildCommanders(h.assets, n.cmdrs))
		if p := n.cmdrView; p != nil { // camera +0x155 between the two 2-D passes
			h.renderer.MarkUnderlay()
			h.addSubView(p.subView())
		}
		h.renderer.Draw(ui.BuildCommandersFrame(n.cmdrs)) // 0x727740
	case 7:
		if s.debriefStats != nil {
			h.renderer.Draw(ui.BuildDebrief(h.assets, ui.Default, s.debriefStats))
		}
	case 8:
		h.renderer.Draw(ui.BuildStrategic(h.assets, ui.Default, n.strat))
	case 9:
		h.renderer.Draw(ui.BuildBrief(h.assets, ui.Default, n.siege))
		h.renderer.Draw(ui.BuildSiege(h.assets, n.siegeRows))
		if p := n.siegeView; p != nil {
			h.addSubView(p.subView()) // camera +0x179, drawn under the popup too
		}
	default:
		if m := s.mapScene; n.page == 5 && m != nil && len(m.actors) != 0 {
			h.addSubView(m.subView()) // camera +0x1CC (0x720BC0, +0x1E0 set)
		}
		h.renderer.Draw(ui.BuildBrief(h.assets, ui.Default, s.brief))
	}
	if n.popup != nil {
		n.popup.Hover, n.popup.Pressed = s.hover, false
		h.renderer.Draw(ui.BuildPopup(h.assets, ui.Default, n.popup))
	}
}

// townships are the rows source of 0x738920: every territory record in recno
// order (the sorted-name order of territoryOrderOf) with its name +4, terrain
// +0x26, ScrName +0x3C and the icon family of its owner +0x38 (0x7370B0:
// FRENCH, ENGLISH or MERCEN, other).
func (h *hudRuntime) townships(sc *missionScript) []ui.Township {
	if h.ps == nil || h.ps.mp == nil || h.ps.mp.world == nil {
		return nil
	}
	var out []ui.Township
	for i, d := range territoryOrderOf(h.ps.mp.world.Territories) {
		owner := int(world.NationForKingdom(d.Kingdom))
		if sc != nil {
			if v, ok := sc.Side().N[territoryKey(i+1)]; ok {
				owner = v
			}
		}
		side := ui.TownNeutral
		switch owner {
		case int(world.NationForKingdom("FRENCH")):
			side = ui.TownFrench
		case int(world.NationForKingdom("ENGLISH")), int(world.NationForKingdom("MERCEN")):
			side = ui.TownEnemy
		}
		pic := d.ScrName // the record field is 8 bytes (as territoryPic)
		if len(pic) > 8 {
			pic = pic[:8]
		}
		out = append(out, ui.Township{Name: d.Name, Terrain: int(territoryType[strings.ToLower(d.Type)]), Side: side, Pic: h.scrPic(pic),
			Coord: [2]int32{int32(d.Coordinate[0]), int32(d.Coordinate[1])}})
	}
	return out
}

// briefTextInput is the arrow part of 0x724210 (page 1). The arrows are
// 0x6211D0 buttons polled by 0x6218C0: the press only sets the pressed state
// +0x8A, the release inside the button is the click. A click steps the text
// one line (the up arrow also clears the repeat timer +0x91); while an arrow
// stays pressed with the cursor inside it, briefTextAdvance repeats the step.
func (h *hudRuntime) briefTextInput(down bool, id string, click bool) {
	n, m := &h.sc.nav, h.sc.brief
	switch {
	case click && (id == ui.BriefTextUp || id == ui.BriefTextDown):
		n.textHeld = id
	case n.textHeld != "" && !down:
		if id == n.textHeld {
			if id == ui.BriefTextUp {
				ui.BriefTextStep(h.assets, m, -1)
				n.textTimer = 0
			} else {
				ui.BriefTextStep(h.assets, m, 1)
			}
		}
		n.textHeld = ""
	}
	m.Pressed = n.textHeld != ""
}

// briefTextAdvance is the hold repeat of 0x724210: the real frame time
// (DAT_00A500B6) adds to +0x91 while an arrow is pressed under the cursor;
// above 99 it loses 100 and the text steps one line (once per frame).
func (h *hudRuntime) briefTextAdvance(realDtMs int64) {
	n := &h.sc.nav
	if n.page != 1 || n.textHeld == "" || h.sc.hover != n.textHeld || h.sc.brief == nil || !h.sc.brief.TextPage {
		return
	}
	n.textTimer += int(realDtMs)
	if n.textTimer > 99 {
		n.textTimer -= 100
		dir := 1
		if n.textHeld == ui.BriefTextUp {
			dir = -1
		}
		ui.BriefTextStep(h.assets, h.sc.brief, dir)
	}
}
