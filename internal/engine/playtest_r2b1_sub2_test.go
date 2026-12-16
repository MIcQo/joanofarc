package engine

import (
	"strings"
	"testing"

	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/platform"
	"joanofarc/internal/rules"
	"joanofarc/internal/ui"
)

// TestR2B1PostMission1VictoryBriefSelection verifies the post-Mission-1 victory
// debrief hub (0x6E7880 -> 0x7226A0(2)) and transition into Mission 2
// (scenario_02.scr -> S3L1_obj.obj / MISSION_BRIEF_2, 0x7246F0), plus
// Mission 3 (scenario_03.scr -> S2L1_obj.obj / MISSION_BRIEF_3).
func TestR2B1PostMission1VictoryBriefSelection(t *testing.T) {
	t.Parallel()
	r := newFERig(t)
	eng := r.eng
	r.until("main menu", 20, r.mode(ModeMainMenu))
	r.frames(5)
	r.newGame(1)
	r.until("mission 1", 800, r.mode(ModeMission))

	h1 := eng.preview.hud
	sc1 := eng.preview.mission.script
	h1.briefModalOpen(sc1)
	if !h1.openBriefPage(1, sc1) {
		t.Fatal("mission 1 page 1 did not open")
	}
	if !strings.HasPrefix(h1.sc.brief.Background, "Convinced that she is on a higher mission") {
		t.Fatalf("mission 1 brief text %.60q", h1.sc.brief.Background)
	}
	if v := h1.briefVoice(); v != "MISSION_BRIEF_1" {
		t.Fatalf("mission 1 voice %q, want MISSION_BRIEF_1", v)
	}
	h1.briefLeave()

	// Victory -> De-brief hub (0x7226A0(2)): row 0 opens page 7 (stats), not
	// Mission 1's brief text, and bottom bar has RESTART / LOAD / NEXT.
	sc1.State().MissionOver = true
	sc1.State().Result = gscript.ResultWon
	h1.sc.debriefStats = h1.debriefModel(sc1, eng.preview.play)
	h1.briefDebriefOpen(sc1)
	if h1.sc.nav.hub == nil || !h1.sc.nav.hub.Debrief {
		t.Fatal("debrief hub flag not set")
	}
	var hasNext, hasBack bool
	for _, b := range h1.briefButtons() {
		if b.ID == ui.BriefNext {
			hasNext = true
		}
		if b.ID == ui.BriefBack {
			hasBack = true
		}
	}
	if !hasNext || hasBack {
		t.Fatalf("debrief hub buttons: hasNext=%v hasBack=%v, want true/false", hasNext, hasBack)
	}
	if !h1.openBriefPage(1, sc1) || h1.sc.nav.page != 7 {
		t.Fatalf("debrief row 0 opened page %d, want 7", h1.sc.nav.page)
	}

	// Next Mission -> Mode 13 -> Mode 12 -> Mission 2 (scenario_02.scr = S3L1).
	h1.sc.hooks.Next()
	r.until("mission 2", 900, func() bool {
		return eng.Modes.Current() == ModeMission && eng.fe.cur == 2 && eng.preview != nil && eng.preview.hud != nil
	})
	h2 := eng.preview.hud
	sc2 := eng.preview.mission.script
	w2 := h2.missionWorld()
	if w2 == nil || w2.Step == nil || w2.Step.ObjectiveFileName != "S3L1_obj" {
		t.Fatalf("mission 2 step %+v, want S3L1_obj", w2)
	}
	h2.briefModalOpen(sc2)
	if !h2.openBriefPage(1, sc2) {
		t.Fatal("mission 2 page 1 did not open")
	}
	if !strings.HasPrefix(h2.sc.brief.Background, "The Bastard of Orl") {
		t.Fatalf("mission 2 brief text %.60q, want S3L1_obj.obj", h2.sc.brief.Background)
	}
	if v := h2.briefVoice(); v != "MISSION_BRIEF_2" {
		t.Fatalf("mission 2 voice %q, want MISSION_BRIEF_2", v)
	}
	// Esc returns to hub, second Esc closes.
	if closed := h2.briefInput(platform.InputSnapshot{}, "", false, true, sc2); closed || h2.sc.nav.page != 0 {
		t.Fatalf("first Esc: closed=%v page=%d", closed, h2.sc.nav.page)
	}
	if closed := h2.briefInput(platform.InputSnapshot{}, "", false, true, sc2); !closed {
		t.Fatal("second Esc on hub must close brief")
	}

	// Next Mission -> Mission 3 (scenario_03.scr = S2L1_obj.obj / MISSION_BRIEF_3).
	h2.sc.hooks.Next()
	r.until("mission 3", 900, func() bool {
		return eng.Modes.Current() == ModeMission && eng.fe.cur == 3 && eng.preview != nil && eng.preview.hud != nil
	})
	h3 := eng.preview.hud
	sc3 := eng.preview.mission.script
	w3 := h3.missionWorld()
	if w3 == nil || w3.Step == nil || w3.Step.ObjectiveFileName != "S2L1_obj" {
		t.Fatalf("mission 3 step %+v, want S2L1_obj", w3)
	}
	h3.briefModalOpen(sc3)
	if !h3.openBriefPage(1, sc3) {
		t.Fatal("mission 3 page 1 did not open")
	}
	if !strings.HasPrefix(h3.sc.brief.Background, "After the failed attempt to siege Orl") {
		t.Fatalf("mission 3 brief text %.60q, want S2L1_obj.obj", h3.sc.brief.Background)
	}
	if v := h3.briefVoice(); v != "MISSION_BRIEF_3" {
		t.Fatalf("mission 3 voice %q, want MISSION_BRIEF_3", v)
	}
}

// TestR2B1Mission2KillPanelAndCitizenDeath reproduces Mission 2 (scenario_02.scr
// / S3L1) kill-panel initialization and verifies citizen deaths increment
// DAT_00A5918D (CitizenKilled) and DAT_00A59199 (FCitizenKilled) per 0x7C6240
// (dis 0x7C7A52..0x7C7A9A).
func TestR2B1Mission2KillPanelAndCitizenDeath(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 2)
	sc := ps.mp.script
	ws := sc.State()

	// Mission 2 S3L1_tactic.sce lines 225, 603, 1490.
	liveVM(t, sc, `{
		FUNC("set_kill_citizen_limit", 18)
		FUNC("set_citizen_killed_count")
		FUNC("start_kill_interface")
	}`)
	m := killPanelModel(ws)
	if !m.Slots[0].Open || m.Slots[0].Type != ui.KillCitizens || m.Slots[0].Cur != 0 || m.Slots[0].Target != 18 {
		t.Fatalf("kill panel init: %+v", m.Slots[0])
	}
	if dl := ui.BuildKillPanel(h.assets, ui.Default, m).String(); !strings.Contains(dl, "KILL/panel") || !strings.Contains(dl, "KILL/icon") || !strings.Contains(dl, `"0/18"`) {
		t.Fatalf("kill panel draw missing expected sprites/text:\n%s", dl)
	}

	hero := ps.heroCU()
	var maleCit, femaleCit, soldier *cunit
	for _, rec := range ps.cb.order {
		cu := ps.cb.units[rec]
		if cu == nil || cu.died || cu.rec == ps.cb.hero {
			continue
		}
		vr := ps.cb.record(cu)
		if vr == nil {
			continue
		}
		if cu.class == rules.ClassCitizen && !ps.cb.hostile(cu, hero) {
			if typ, ok := sc.utypes.ByID(rdI16(vr.Raw[:], entities.UnitOffType)); ok {
				sex := strings.TrimSpace(typ.Def.Raw["sex"])
				if len(sex) > 0 && sex[0] == 'F' && femaleCit == nil {
					femaleCit = cu
				} else if (len(sex) == 0 || sex[0] != 'F') && maleCit == nil {
					maleCit = cu
				}
			}
		} else if cu.class != rules.ClassCitizen && soldier == nil {
			soldier = cu
		}
	}
	if maleCit == nil || femaleCit == nil || soldier == nil {
		t.Fatalf("missing test units in Mission 2: male=%v female=%v soldier=%v", maleCit != nil, femaleCit != nil, soldier != nil)
	}

	// Non-citizen death must not increment citizen counters.
	ps.cb.onDeath(soldier, hero)
	if ws.CitizenKilled != 0 || ws.Misc.FCitizenKilled != 0 {
		t.Fatalf("soldier death incremented citizen counters: %d / %d", ws.CitizenKilled, ws.Misc.FCitizenKilled)
	}

	// Male citizen death increments CitizenKilled only.
	ps.cb.onDeath(maleCit, nil)
	if ws.CitizenKilled != 1 || ws.Misc.FCitizenKilled != 0 {
		t.Fatalf("after male citizen death: killed=%d female=%d, want 1/0", ws.CitizenKilled, ws.Misc.FCitizenKilled)
	}

	// Female citizen death increments both CitizenKilled and FCitizenKilled.
	ps.cb.onDeath(femaleCit, nil)
	if ws.CitizenKilled != 2 || ws.Misc.FCitizenKilled != 1 {
		t.Fatalf("after female citizen death: killed=%d female=%d, want 2/1", ws.CitizenKilled, ws.Misc.FCitizenKilled)
	}
	m = killPanelModel(ws)
	if m.Slots[0].Cur != 2 {
		t.Fatalf("kill panel Cur=%d, want 2", m.Slots[0].Cur)
	}
	if dl := ui.BuildKillPanel(h.assets, ui.Default, m).String(); !strings.Contains(dl, `"2/18"`) {
		t.Fatalf("kill panel draw did not update to 2/18:\n%s", dl)
	}
}

// TestR2B1Mission2BastardPortrait reproduces Mission 2 (scenario_02.scr / S3L1)
// dialogue with "The Bastard of Orléans" (CP1252 0xE9 in S3L1_tactic.sce) and
// proves search_unit_by_name, add_dialog, attention_call_message_2, and
// AttentionPortrait all resolve to the non-empty MESSAGE/BASTARD portrait.
func TestR2B1Mission2BastardPortrait(t *testing.T) {
	t.Parallel()
	_, ps, h := bootHUD(t, 2)
	sc := ps.mp.script

	// Exact CP1252 lookup strings from S3L1_tactic.sce lines 372 and 2522.
	liveVM(t, sc, `{
		INT a
		INT b
		a = FUNC("search_unit_by_name", "The Bastard of Orl`+"\xe9"+`ans")
		b = FUNC("search_unit_by_name", "the Bastard of Orl`+"\xe9"+`ans")
		DIALOG("add_dialog", a, "[0026N]...You must be Joan! Well met, I am the Bastard of Orl`+"\xe9"+`ans.")
		FUNC("attention_call_message_2", "[0042N]Our gate guard must have been a spy!", b)
	}`)
	ws := sc.State()
	if len(ws.Dialogs) == 0 {
		t.Fatal("dialog not queued")
	}
	dl := ws.Dialogs[len(ws.Dialogs)-1]
	if dl.Unit <= 0 {
		t.Fatalf("search_unit_by_name failed for The Bastard of Orléans: recno=%d", dl.Unit)
	}
	p := h.portrait(sc, dl)
	if p != "BASTARD" {
		t.Fatalf("dialog portrait = %q, want BASTARD", p)
	}
	if r, ok := h.assets.Sprite(ui.TableMessage, p); !ok || r.Width == 0 || r.Height == 0 {
		t.Fatalf("MESSAGE/%s sprite missing or empty: ok=%v %+v", p, ok, r)
	}
	draw := ui.BuildDialog(h.assets, ui.Default, &ui.DialogModel{
		BarState: 2, BarAlpha: 255, Text: dialogBody(dl.Text), Shown: -1, Portrait: p,
	}).String()
	if !strings.Contains(draw, "MESSAGE/BASTARD") {
		t.Fatalf("BuildDialog did not draw MESSAGE/BASTARD:\n%s", draw)
	}

	if len(ws.Attention) == 0 {
		t.Fatal("attention_call_message_2 not queued")
	}
	att := ws.Attention[len(ws.Attention)-1]
	ap, at := h.attentionUnit(sc, att.Unit, att.Text)
	if ap != "BASTARD" {
		t.Fatalf("attentionUnit portrait = %q, want BASTARD", ap)
	}
	if !strings.HasPrefix(at, "_The Bastard of Orléans:_ ") {
		t.Fatalf("attentionUnit text = %q, want UTF-8 Bastard prefix", at)
	}
	if gp := ui.AttentionPortrait("The Bastard of Orl\xe9ans", sc.heroArmour); gp != "BASTARD" {
		t.Fatalf("AttentionPortrait CP1252 = %q, want BASTARD", gp)
	}
}
