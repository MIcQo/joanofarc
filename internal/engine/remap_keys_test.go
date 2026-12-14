package engine

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/ui"
)

// REMAP KEYS in a mission: F9, INPUT, REMAP KEYS, Control category, the Jump
// row, a key; CONFIRM stores the table in CONFIG +0xB4 / +0xB5 and the
// running session plays with the new key; CANCEL drops an unconfirmed change.
func TestRemapKeysPage(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	h := eng.preview.hud
	ps := eng.preview.play
	cfg := eng.configDat()
	if cfg.BindingsStored() {
		t.Skip("the install's CONFIG.DAT already stores bindings")
	}
	method := int(cfg.InputMethod())
	scheme, ok := schemeFromConfig(cfg.InputMethod())
	if !ok || ps.scheme != scheme {
		t.Skipf("session scheme %v does not follow CONFIG method %d", ps.scheme, method)
	}
	const jump = 16 // DEFAULTK row "Jump"
	oldJump := slices.Clone(ps.bindings.Get(scheme, input.ActJump))

	click := func(id string) {
		t.Helper()
		x, y := buttonCenter(t, ui.OptionButtons(h.assets, h.sc.opt), id)
		clickAt(eng, win, x, y)
	}
	pressKey(eng, win, platform.KeyF9)
	frames(eng, win, 2, 33*time.Millisecond)
	if h.pages.Current != ui.PageOptions {
		t.Fatal("F9 must open the options")
	}
	click("page" + strconv.Itoa(ui.OptInput))
	click(ui.OptRemap)
	if h.sc.opt.Page != ui.OptRemapPage {
		t.Fatalf("REMAP KEYS must open page 5, page %d", h.sc.opt.Page)
	}
	click("rc_r") // Movement -> Control
	rows := eng.remapStore(ps).Rows(method, 1)
	row := slices.Index(rows, jump)
	if row < 0 {
		t.Fatalf("Jump is not listed under Control: %v", rows)
	}
	click("rk" + strconv.Itoa(row))
	if !ui.RemapCapturing(h.sc.opt) {
		t.Fatal("the row click must start the capture")
	}
	// F7 is the save menu's page key: while the row waits it is the new
	// binding, not a page switch (0x73D830 skips 0x6F5A70).
	pressKey(eng, win, platform.KeyF7)
	frames(eng, win, 1, 33*time.Millisecond)
	if h.pages.Current != ui.PageOptions || ui.RemapCapturing(h.sc.opt) {
		t.Fatalf("the key must end the capture on the options page: page %v", h.pages.Current)
	}
	if n, _ := eng.keyTable().KeyName(method, jump); n != "F7" {
		t.Fatalf("Jump shows %q, want F7", n)
	}
	if cfg.BindingsStored() {
		t.Fatal("nothing is stored before CONFIRM")
	}
	// CANCEL: back to the input page with the old key.
	click(ui.OptCancel)
	if n, _ := eng.keyTable().KeyName(method, jump); h.sc.opt.Page != ui.OptInput || n == "F7" {
		t.Fatalf("CANCEL: page %d, Jump %q", h.sc.opt.Page, n)
	}
	if got := ps.bindings.Get(scheme, input.ActJump); !slices.Equal(got, oldJump) {
		t.Fatalf("CANCEL changed the session: %v", got)
	}
	// Again, with CONFIRM.
	click(ui.OptRemap)
	click("rk" + strconv.Itoa(row))
	pressKey(eng, win, platform.KeyF7)
	frames(eng, win, 1, 33*time.Millisecond)
	click(ui.OptConfirm)
	if h.sc.opt.Page != ui.OptInput || !cfg.BindingsStored() {
		t.Fatalf("CONFIRM: page %d stored %v", h.sc.opt.Page, cfg.BindingsStored())
	}
	kb := cfg.Bindings()[jump-1]
	if got := map[int]uint32{0: kb.U24, 1: kb.U28, 3: kb.U2C}[method]; got != 0x41 {
		t.Fatalf("CONFIG row %d method %d key %#x, want 0x41 (F7)", jump, method, got)
	}
	want := input.Binding{Device: input.DeviceKeyboard, Code: 0x41}
	if got := ps.bindings.Get(scheme, input.ActJump); !slices.Contains(got, want) {
		t.Fatalf("the session must jump on F7 now: %v", got)
	}
	// The save menu had F7: it took its default back or Jump's old key, so
	// no two rows share F7.
	for id := 1; id <= eng.keyTable().Len(); id++ {
		if n, _ := eng.keyTable().KeyName(method, id); n == "F7" && id != jump {
			t.Fatalf("row %d still shows F7", id)
		}
	}
	// A fresh table built from the stored CONFIG has the remap (0x4CC220 at start-up).
	eng.fe.keys = nil
	if n, _ := eng.keyTable().KeyName(method, jump); n != "F7" {
		t.Fatalf("reloaded table shows %q", n)
	}
	b2, _ := input.FromDefaultK(nil)
	if err := eng.loadKeyTable(b2); err != nil {
		t.Fatal(err)
	}
	if got := b2.Get(scheme, input.ActJump); !slices.Contains(got, want) {
		t.Fatalf("a new session must start with the stored remap: %v", got)
	}
}

// remapInput: modifier keys are state bits with a one-frame history, other
// keys the frame's key event (lowest scancode of a frame's set).
func TestRemapInputPoll(t *testing.T) {
	e := &Engine{fe: &frontEnd{}}
	snap := func(down, pressed []platform.Key) platform.InputSnapshot {
		s := platform.InputSnapshot{KeysDown: map[platform.Key]bool{}, KeysPressed: map[platform.Key]bool{},
			MousePressed: map[platform.MouseButton]bool{}}
		for _, k := range down {
			s.KeysDown[k] = true
		}
		for _, k := range pressed {
			s.KeysPressed[k] = true
		}
		return s
	}
	in := e.remapInput(snap([]platform.Key{platform.KeyLeftShift}, []platform.Key{platform.KeyLeftShift}))
	if in.Key != 0 || in.Mods != ui.ModLShift || in.PrevMods != 0 {
		t.Fatalf("shift press: %+v", in)
	}
	in = e.remapInput(snap([]platform.Key{platform.KeyLeftShift, platform.KeyS, platform.KeyA}, []platform.Key{platform.KeyS, platform.KeyA}))
	if in.Key != 0x1E || in.Mods != ui.ModLShift || in.PrevMods != ui.ModLShift {
		t.Fatalf("held shift plus keys: %+v", in)
	}
	s := snap(nil, []platform.Key{platform.KeyEscape})
	s.MousePressed[platform.MouseRight] = true
	s.Pad = platform.PadState{Present: true, Buttons: []bool{false, true}}
	in = e.remapInput(s)
	if in.Key != 1 || in.Mods != 0 || in.PrevMods != ui.ModLShift || !in.MouseR || in.MouseL || !in.PadPresent || !in.Pad[1] || in.Pad[0] {
		t.Fatalf("esc, mouse, pad: %+v", in)
	}
}
