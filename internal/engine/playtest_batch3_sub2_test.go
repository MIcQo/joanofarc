package engine

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/ui"
)

// TestMission1InGameMenuOverlaysSMSXPAndCombo reproduces the Mission 1 failure
// mode where active SMS ticker, XP odometer, and hit combo meter painted over
// the in-game pause/options/brief menu instead of being suppressed/underlaid
// (0x4D48F0: 0x4303F0(0xA55AD0) gates 0x6F9B60 -> 0x6FE660/0x702740;
// 0x6E5140(1) gates normal SMS on DAT_00A55AD0 == 0).
func TestMission1InGameMenuOverlaysSMSXPAndCombo(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps, h, sc := eng.preview.play, eng.preview.hud, eng.preview.mission.script
	ws := sc.State()
	ws.Cut.Active = false
	ws.Cut.Busy = false

	// Activate SMS ticker, XP odometer, and hit combo simultaneously.
	h.Notice("You have picked up Bread.", 0, 0)
	h.sms.Advance(16)
	h.sms.Advance(500)
	h.xp.Push(250)
	h.xp.Advance(250)
	comboCount := 2
	ps.cb.combo.Hit(comboCount, ps.cb.clock)
	ps.cb.clock += 200
	ps.cb.combo.Step(ps.cb.clock, false, &comboCount)

	if len(ui.BuildSMS(h.assets, ui.Default, &h.sms).Cmds) == 0 {
		t.Fatal("precondition: SMS ticker must have visible commands")
	}
	if len(ui.BuildXPOdometer(h.assets, ui.Default, &h.xp).Cmds) == 0 {
		t.Fatal("precondition: XP odometer must have visible commands")
	}
	if len(ui.BuildHitCombo(h.assets, ui.Default, &ps.cb.combo, ps.cb.clock).Cmds) == 0 {
		t.Fatal("precondition: hit combo meter must have visible commands")
	}

	// Count HUD-only quads with PageNone vs backdrop menu pages.
	drawCount := func(page ui.Page) int {
		h.pages.Current = page
		if page != ui.PageNone {
			h.pageInput(platform.InputSnapshot{}, false, sc)
		}
		batch := eng.preview.stage.Scene.UI2D
		batch.Reset()
		h.draw(ps, sc, 16)
		return batch.QuadCount()
	}

	// With PageMenu open, toggling SMS/XP/combo on or off must not change the
	// queued quad count because 0x4D48F0 and 0x6E5140(1) suppress all three.
	for _, page := range []ui.Page{ui.PageMenu, ui.PageOptions, ui.PageBrief} {
		withOverlays := drawCount(page)
		if withOverlays == 0 {
			t.Fatalf("page %v drew no quads", page)
		}
		savedSMS, savedXP, savedCombo := h.sms, h.xp, ps.cb.combo
		h.sms.Clear()
		h.xp = ui.XPOdometer{}
		ps.cb.combo = ui.ComboWidget{}
		withoutOverlays := drawCount(page)
		h.sms, h.xp, ps.cb.combo = savedSMS, savedXP, savedCombo
		if withOverlays != withoutOverlays {
			t.Fatalf("page %v: HUD overlays leaked into backdrop menu (with=%d, without=%d quads)", page, withOverlays, withoutOverlays)
		}
	}

	// Interrupt SMS (kind 2, e.g. "Loading map...") draws in pass 2 (0x6E5140(2))
	// above the menu.
	baseMenu := drawCount(ui.PageMenu)
	h.Notice("Loading map...", 2, 0)
	h.sms.Advance(16)
	h.sms.Advance(500)
	withInterrupt := drawCount(ui.PageMenu)
	if withInterrupt <= baseMenu {
		t.Fatalf("kind-2 SMS must draw over PageMenu (base=%d, with=%d)", baseMenu, withInterrupt)
	}

	// Verify PageCard (non-backdrop page) draws AFTER HUD/XP/combo/SMS quads so
	// the card overlays them cleanly.
	h.sms.Clear()
	h.Notice("You have picked up Bread.", 0, 0)
	h.sms.Advance(16)
	h.sms.Advance(500)
	h.pages.Current = ui.PageNone
	frames(eng, win, 1, 16*time.Millisecond)
	batch := eng.preview.stage.Scene.UI2D
	batch.Reset()
	h.draw(ps, sc, 16)
	hudOnly := batch.QuadCount()

	h.pages.Current = ui.PageCard
	batch.Reset()
	h.draw(ps, sc, 16)
	withCard := batch.QuadCount()
	if withCard <= hudOnly {
		t.Fatalf("PageCard must append its quads after HUD overlays (hudOnly=%d, withCard=%d)", hudOnly, withCard)
	}
}

// TestMission1DialogueControlPlaceholdersAndRebind reproduces Mission 1's
// second opening dialogue line ([0014N] in S1L1_tactic.sce) and proves that
// _A_ATTACK_, _B_ATTACK_, _DEFEND_ (and rebound keys / GAME_OBJECTIVE_KEY)
// resolve to the active bound key names (0x65E0A0 -> 0x4CB5B0) and render with
// 0x63B830 highlight markup (no literal underscores).
func TestMission1DialogueControlPlaceholdersAndRebind(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps, h, sc := eng.preview.play, eng.preview.hud, eng.preview.mission.script
	h.playerCuts = true
	ws := sc.State()
	dt := 33 * time.Millisecond

	// Advance to opening dialogue line 1 ([0013N]).
	for i := 0; i < 600 && len(ws.Dialogs) == 0; i++ {
		frames(eng, win, 1, dt)
	}
	if len(ws.Dialogs) != 1 || !strings.HasPrefix(ws.Dialogs[0].Text, "[0013N]") {
		t.Fatalf("opening line [0013N] not reached: %+v", ws.Dialogs)
	}
	// Wait for reveal and click to advance to [0014N].
	first := ws.Dialogs[0].ID
	for i := 0; i < 600 && !ws.Dialogs[0].Done; i++ {
		frames(eng, win, 1, dt)
	}
	click(eng, win, dt)
	for i := 0; i < 100 && ws.Dialogs[0].ID == first; i++ {
		frames(eng, win, 1, dt)
	}
	if !strings.HasPrefix(ws.Dialogs[0].Text, "[0014N]") {
		t.Fatalf("expected [0014N], got %q", ws.Dialogs[0].Text)
	}

	gotText := dialogBody(ws.Dialogs[0].Text)
	for _, raw := range []string{"A_ATTACK", "B_ATTACK", "DEFEND"} {
		if strings.Contains(gotText, raw) {
			t.Fatalf("unsubstituted placeholder %q in Mission 1 dialogue: %q", raw, gotText)
		}
	}
	wantA := h.keyName(ps, 0x0D)
	wantB := h.keyName(ps, 0x0E)
	wantD := h.keyName(ps, 0x0C)
	if wantA == "" || wantB == "" || wantD == "" {
		t.Fatalf("expected non-empty default key names: A=%q B=%q D=%q", wantA, wantB, wantD)
	}
	for _, want := range []string{"_" + wantA + "_", "_" + wantB + "_", "_" + wantD + "_"} {
		if !strings.Contains(gotText, want) {
			t.Fatalf("dialogue %q missing bound key token %q", gotText, want)
		}
	}

	// BuildDialog must set Highlight=true (0x63B830 uVar19=1) so the '_'
	// highlight delimiters are stripped and key names render in red.
	dl := ui.BuildDialog(h.assets, ui.Default, &ui.DialogModel{
		BarState: 2, BarAlpha: 255, Text: gotText, Shown: -1, Portrait: h.portrait(sc, ws.Dialogs[0]),
	})
	var foundText bool
	for _, c := range dl.Cmds {
		if c.Kind == ui.CmdText {
			foundText = true
			if !c.Highlight {
				t.Fatalf("BuildDialog text cmd must set Highlight=true (0x63B830)")
			}
		}
	}
	if !foundText {
		t.Fatal("BuildDialog emitted no text command")
	}

	// Rebind A_ATTACK, B_ATTACK, DEFEND to custom keys and verify live lookup
	// reflects the new bindings (including GAME_OBJECTIVE_KEY 0x28).
	ps.bindings.Set(ps.scheme, input.ActLightAttack, input.Binding{Device: input.DeviceKeyboard, Code: 0x24}) // J
	ps.bindings.Set(ps.scheme, input.ActHeavyAttack, input.Binding{Device: input.DeviceKeyboard, Code: 0x25}) // K
	ps.bindings.Set(ps.scheme, input.ActDefend, input.Binding{Device: input.DeviceKeyboard, Code: 0x26})      // L
	if got := ws.KeyString(0x0D); !strings.EqualFold(got, "J") {
		t.Fatalf("rebound A_ATTACK = %q, want J", got)
	}
	if got := ws.KeyString(0x0E); !strings.EqualFold(got, "K") {
		t.Fatalf("rebound B_ATTACK = %q, want K", got)
	}
	if got := ws.KeyString(0x0C); !strings.EqualFold(got, "L") {
		t.Fatalf("rebound DEFEND = %q, want L", got)
	}
	if got := ws.KeyString(0x28); got == "" {
		t.Fatal("GAME_OBJECTIVE_KEY (0x28) resolved to empty string")
	}
}

// TestMission1DialogueVoiceOverPlays reproduces Mission 1 launched via S1L1.sce
// (which includes S1L1_tactic.sce) and proves that Resource/S1L1_tactic.RES is
// loaded and its voice-over cues (line 13 -> 0x4002, line 14 -> 0x4003) play
// when the opening dialogues appear (0x63F580 -> 0x639560, 0x65FD70 -> 0x639380,
// 0x63B5E0 -> 0x4CF0F0).
func TestMission1DialogueVoiceOverPlays(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)

	// Attach a real AudioRuntime on a FakeDevice, then load Mission 1's voice
	// bank using the exact path stage_preview.go uses for interactive play.
	std, err := resources.LoadSTDSet(eng.FS)
	if err != nil {
		t.Fatalf("LoadSTDSet: %v", err)
	}
	bank, err := resources.OpenSoundBank(eng.FS)
	if err != nil {
		t.Fatalf("OpenSoundBank: %v", err)
	}
	fake := platform.NewFakeDevice()
	eng.initAudioOn(std, bank, fake)
	sc := eng.preview.mission.script
	vb, err := resources.OpenVoiceBanks(eng.FS, sc.voiceBankNames())
	if err != nil {
		t.Fatalf("OpenVoiceBanks(%v): %v", sc.voiceBankNames(), err)
	}
	eng.Audio.Voice = vb
	eng.preview.voice = newDialogVoice(eng.Audio, eng.FS.ReadFile, slog.Default())
	if vb.Len() != 5 {
		t.Fatalf("S1L1 voice bank len = %d, want 5", vb.Len())
	}

	h := eng.preview.hud
	h.playerCuts = true
	ws := sc.State()
	dt := 33 * time.Millisecond

	wantLine13, ok := vb.FindIn("S1L1_tactic", 13)
	if !ok {
		t.Fatal("S1L1_tactic line 13 not found in voice bank")
	}
	wantLine14, ok := vb.FindIn("S1L1_tactic", 14)
	if !ok {
		t.Fatal("S1L1_tactic line 14 not found in voice bank")
	}

	// Step until line 1 ([0013N]) opens and its letterbox gate triggers voice 0x4002.
	for i := 0; i < 600 && (len(ws.Dialogs) == 0 || eng.preview.voice.voices[ws.Dialogs[0].ID].ID == 0); i++ {
		frames(eng, win, 1, dt)
	}
	if len(ws.Dialogs) == 0 {
		t.Fatal("line 13 dialog never opened")
	}
	first := ws.Dialogs[0].ID
	v13 := eng.preview.voice.voices[first]
	if v13.ID != wantLine13 || v13.Slot == 0 {
		t.Fatalf("line 13 voice = %+v, want ID %#x with non-zero slot", v13, wantLine13)
	}
	if !eng.Audio.Sys.Mixer().SlotPlaying(v13.Slot) || eng.Audio.Sys.Mixer().Slot(v13.Slot).SoundID != wantLine13 {
		t.Fatalf("line 13 voice slot %d not playing %#x", v13.Slot, wantLine13)
	}
	startsAfter13 := len(fake.Starts)
	if startsAfter13 == 0 {
		t.Fatal("FakeDevice recorded no starts for line 13")
	}

	// Wait for line 1 reveal and click to advance to line 2 ([0014N]).
	for i := 0; i < 600 && !ws.Dialogs[0].Done; i++ {
		frames(eng, win, 1, dt)
	}
	click(eng, win, dt)
	for i := 0; i < 100 && (len(ws.Dialogs) == 0 || ws.Dialogs[0].ID == first); i++ {
		frames(eng, win, 1, dt)
	}
	if len(ws.Dialogs) == 0 || ws.Dialogs[0].ID == first {
		t.Fatalf("click did not advance to line 14: %+v", ws.Dialogs)
	}
	second := ws.Dialogs[0].ID
	for i := 0; i < 60 && eng.preview.voice.voices[second].ID == 0; i++ {
		frames(eng, win, 1, dt)
	}
	v14 := eng.preview.voice.voices[second]
	if v14.ID != wantLine14 || v14.Slot == 0 {
		t.Fatalf("line 14 voice = %+v, want ID %#x with non-zero slot (dialog=%+v)", v14, wantLine14, ws.Dialogs[0])
	}
	if !eng.Audio.Sys.Mixer().SlotPlaying(v14.Slot) || eng.Audio.Sys.Mixer().Slot(v14.Slot).SoundID != wantLine14 {
		t.Fatalf("line 14 voice slot %d not playing %#x", v14.Slot, wantLine14)
	}
	if len(fake.Starts) <= startsAfter13 {
		t.Fatalf("FakeDevice recorded no new start for line 14 (before=%d, after=%d)", startsAfter13, len(fake.Starts))
	}
}
