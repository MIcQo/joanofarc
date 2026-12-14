package engine

import (
	"strings"
	"testing"
	"time"

	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/ui"
)

func click(eng *Engine, win *platform.HeadlessWindow, dt time.Duration) {
	for _, down := range []bool{true, false} {
		win.EnqueueInput(platform.InputSnapshot{Focused: true, MouseX: 512, MouseY: 300,
			MouseDown: map[platform.MouseButton]bool{platform.MouseLeft: down}})
		eng.StepFrame(dt)
	}
}

// The opening dialogue of mission 1 (S1L1_tactic: set_cut_scene_flag(1),
// WAIT{add_dialog [0013N]}, WAIT{add_dialog [0014N]}, set_cut_scene_flag(0)).
// The bars ramp in first; a line is revealed by the typewriter only once they
// are full and then stays up until the player clicks (0x63C1C0 / 0x63D7B0); a
// click during the reveal shows the whole line without advancing; Esc ends
// the cut scene instead of opening the menu (0x6CA5C0). 2 ms and 33 ms
// frames reveal in the same time.
func TestOpeningDialogueWaitsForClick(t *testing.T) {
	t.Parallel()
	revealMs := map[time.Duration]int64{}
	for _, dt := range []time.Duration{2 * time.Millisecond, 33 * time.Millisecond} {
		eng, win := uiEngine(t)
		h, sc := eng.preview.hud, eng.preview.mission.script
		h.playerCuts = true // the player's input of a real window
		ws := sc.State()
		step := func() { frames(eng, win, 1, dt) }
		for i := 0; i < int(60*time.Second/dt) && len(ws.Dialogs) == 0; i++ {
			step()
		}
		if len(ws.Dialogs) != 1 || !strings.HasPrefix(ws.Dialogs[0].Text, "[0013N]") {
			t.Fatalf("dt %v: opening dialogue not reached: %+v", dt, ws.Dialogs)
		}
		first := ws.Dialogs[0].ID
		gateAt := int64(-1)
		for i := 0; i < int(30*time.Second/dt) && !ws.Dialogs[0].Done; i++ {
			step()
			if gateAt < 0 && ws.Cut.Letterbox().DialogGate() {
				gateAt = eng.Clock.RealTimeMS
			}
		}
		if gateAt < 0 || !ws.Dialogs[0].Done {
			t.Fatalf("dt %v: line not revealed (gate at %d)", dt, gateAt)
		}
		revealMs[dt] = eng.Clock.RealTimeMS - gateAt
		frames(eng, win, int(15*time.Second/dt), dt)
		if ws.Dialogs[0].ID != first || !ws.Cut.Letterbox().DialogGate() {
			t.Fatalf("dt %v: the line must stay up until a click: %+v", dt, ws.Dialogs)
		}
		click(eng, win, dt)
		for i := 0; i < 100 && ws.Dialogs[0].ID == first; i++ {
			step()
		}
		if !strings.HasPrefix(ws.Dialogs[0].Text, "[0014N]") || h.pages.Current != ui.PageNone {
			t.Fatalf("dt %v: click must show the next line: %+v page %v", dt, ws.Dialogs, h.pages.Current)
		}
		second := ws.Dialogs[0].ID
		click(eng, win, dt) // during the reveal: shows the whole line only
		frames(eng, win, 30, dt)
		if ws.Dialogs[0].ID != second || !ws.Dialogs[0].Done || h.tw.Shown() < len([]rune(dialogBody(ws.Dialogs[0].Text))) {
			t.Fatalf("dt %v: revealing click: %+v shown %d", dt, ws.Dialogs, h.tw.Shown())
		}
		pressKey(eng, win, platform.KeyEscape)
		if h.pages.Current != ui.PageNone || ws.Cut.State != 4 {
			t.Fatalf("dt %v: Esc in the cut scene: page %v state %d", dt, h.pages.Current, ws.Cut.State)
		}
		frames(eng, win, int(3*time.Second/dt), dt)
		if ws.Cut.Busy {
			t.Fatalf("dt %v: the bars must be gone 2 s after Esc: %+v", dt, ws.Cut)
		}
	}
	if d := revealMs[2*time.Millisecond] - revealMs[33*time.Millisecond]; d < -66 || d > 66 {
		t.Fatalf("reveal time depends on the frame length: %v", revealMs)
	}
}

// Joan starts mission 1 with her unit.res items in the equipment slots
// (0x4F8550): the sword in weapon slot A, the bow in the bow slot; the F1
// card's inventory shows them.
func TestHeroSpawnsWithDefaultWeapons(t *testing.T) {
	t.Parallel()
	eng, _ := uiEngine(t)
	ps, h := eng.preview.play, eng.preview.hud
	u := h.hero(ps)
	d := h.invData(ps, u)
	if d == nil {
		t.Fatal("no inventory")
	}
	code := func(slot int) string {
		if d.Slots[slot] == nil {
			return ""
		}
		it, _ := d.Info(d.Slots[slot].ID)
		return it.Def.Code
	}
	if code(ui.InvSlotA) != "JOAN_SWORD_LV1" || code(ui.InvSlotBow) != "Bow" && code(ui.InvSlotBow) != "BOW" {
		t.Fatalf("slots: A %q B %q bow %q ammo %q", code(ui.InvSlotA), code(ui.InvSlotB), code(ui.InvSlotBow), code(ui.InvSlotAmmo))
	}
	if d.Slots[ui.InvSlotA].Level != 1 || d.Slots[ui.InvSlotA].Count != 1 || weaponKind(u.Equipment) != 1 {
		t.Fatalf("sword entry %+v, mode %d", d.Slots[ui.InvSlotA], weaponKind(u.Equipment))
	}
}

// add_dialog voices its own "[0013N]" line (0x65FD70 -> 0x639380); an explicit
// set_dialog_voice wins; texts without the prefix are silent.
func TestDialogVoiceKeyFromLinePrefix(t *testing.T) {
	cases := map[string]gscript.Dialog{
		"[0013N]We must make haste": {Text: "[0013N]We must make haste"},
		"[0014N]x":                  {Text: "[0014N]formatted", Voice: "[0014N]x"},
		"":                          {Text: "plain text"},
	}
	for want, d := range cases {
		if got := dialogVoiceKey(d); got != want {
			t.Errorf("dialogVoiceKey(%+v) = %q, want %q", d, got, want)
		}
	}
}

// A dialog line takes the click that advances it: the same press must not
// reach the play input as a hero attack (FPS scheme: mouse 1 = LIGHT ATTACK)
// or a Click. The click here is a short tap (pressed and released between two
// polls), seen only through the MousePressed latch, so the HUD's own click
// test must use the latch too. Without a dialog the same tap is a play press.
func TestDialogClickNotAPlayPress(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	h, sc, ps := eng.preview.hud, eng.preview.mission.script, eng.preview.play
	h.playerCuts = true
	ps.sampler.Scheme = input.SchemeFPS
	tap := platform.InputSnapshot{Focused: true, MouseX: 512, MouseY: 300,
		MousePressed: map[platform.MouseButton]bool{platform.MouseLeft: true}}

	// Control: no dialog up yet (first frames of the mission).
	ps.sampler.Tick()
	if len(sc.State().Dialogs) != 0 {
		t.Skip("dialog already up")
	}
	if h.input(tap, sc, ps) {
		t.Fatal("HUD took the frame without a page")
	}
	ps.feed(tap)
	if f := ps.sampler.Tick(); !f.Click || !f.IsPressed(input.ActLightAttack) {
		t.Fatalf("a tap without a dialog must be a play press: click %v light %v", f.Click, f.IsPressed(input.ActLightAttack))
	}

	ws := sc.State()
	for i := 0; i < 2000 && !(len(ws.Dialogs) > 0 && ws.Cut.Letterbox().DialogGate()); i++ {
		frames(eng, win, 1, 33*time.Millisecond)
	}
	if len(ws.Dialogs) == 0 {
		t.Fatal("opening dialogue not reached")
	}
	first := ws.Dialogs[0].ID
	h.input(tap, sc, ps) // reveals the line at once
	ps.feed(tap)
	if f := ps.sampler.Tick(); f.Click || f.IsPressed(input.ActLightAttack) {
		t.Fatalf("the dialog's tap leaked into play: click %v light %v", f.Click, f.IsPressed(input.ActLightAttack))
	}
	if !ws.Dialogs[0].Done {
		t.Fatal("the latched tap did not reveal the line")
	}
	h.input(tap, sc, ps) // every line done: lets the dialog wait advance
	ps.feed(tap)
	if f := ps.sampler.Tick(); f.Click || f.IsPressed(input.ActLightAttack) {
		t.Fatalf("the advancing tap leaked into play: click %v light %v", f.Click, f.IsPressed(input.ActLightAttack))
	}
	for i := 0; i < 100 && ws.Dialogs[0].ID == first; i++ {
		frames(eng, win, 1, 33*time.Millisecond)
	}
	if len(ws.Dialogs) == 0 || ws.Dialogs[0].ID == first {
		t.Fatalf("the latched tap did not advance the line: %+v", ws.Dialogs)
	}
	if ps.cb.heroSwing() != nil || ps.combo != "" {
		t.Fatalf("a hero attack started from the dialog click: combo %q", ps.combo)
	}
}
