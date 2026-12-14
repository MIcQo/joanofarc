package engine

import (
	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/ui"
)

// keyTable is the remap object 0xA48820: built once from STD.SET DEFAULTK /
// KEYDESC and then loaded from CONFIG.DAT (0x4CAE70 ends in 0x4CC220). nil
// without game data.
func (e *Engine) keyTable() *input.KeyTable {
	fe := e.fe
	if fe.keys == nil && e.FS != nil {
		std, err := resources.LoadSTDSet(e.FS)
		if err != nil {
			e.Logger.Warn("key table not loaded", "err", err)
			return nil
		}
		fe.keys = input.NewKeyTable(std.DefaultK, std.KeyDesc)
		fe.keys.Restore(storedKeyFields(e.configDat()))
	}
	return fe.keys
}

// storedKeyFields are the CONFIG +0xB5 records, nil while +0xB4 == 0.
func storedKeyFields(c *savecompat.ConfigDat) []input.KeyFields {
	kb := c.Bindings()
	if kb == nil {
		return nil
	}
	out := make([]input.KeyFields, len(kb))
	for i, b := range kb {
		out[i] = input.KeyFields(b)
	}
	return out
}

// loadKeyTable gives a session's bindings the key table's state (the
// original reads the table itself, 0x4CB820); the joa.toml developer
// overrides stay on top.
func (e *Engine) loadKeyTable(b *input.Bindings) error {
	if t := e.keyTable(); t != nil {
		b.LoadTable(t)
	}
	return b.ApplyOverrides(e.Config.Controls.Bindings)
}

// remapStore adapts the key table to the REMAP KEYS page; ps is the running
// session whose bindings follow a CONFIRM or CANCEL, nil in the main menu.
type remapStore struct {
	e  *Engine
	t  *input.KeyTable
	ps *playSession
}

// remapStore returns the page's store, nil without a key table.
func (e *Engine) remapStore(ps *playSession) ui.RemapStore {
	t := e.keyTable()
	if t == nil {
		return nil
	}
	return &remapStore{e: e, t: t, ps: ps}
}

func (s *remapStore) Rows(method, category int) []int { return s.t.CategoryRows(method, category) }

func (s *remapStore) ActionName(id int) string {
	r, _ := s.t.Row(id)
	return r.Name
}

func (s *remapStore) KeyName(method, id int) string {
	n, _ := s.t.KeyName(method, id)
	return n
}

func (s *remapStore) Set(method, id, kind int, code uint32) { s.t.Set(method, id, kind, code) }

func (s *remapStore) Default(method int) { s.t.Default(method) }

// Confirm is 0x4CC380: CONFIG +0xB4 = 1 and the records go to +0xB5; the
// file is written when the options menu closes.
func (s *remapStore) Confirm() {
	f := s.t.Fields()
	kb := make([]savecompat.KeyBinding, len(f))
	for i, v := range f {
		kb[i] = savecompat.KeyBinding(v)
	}
	s.e.configDat().SetBindings(kb)
	s.sync()
}

// Cancel is 0x4CC220: the stored records, or the defaults, come back.
func (s *remapStore) Cancel() {
	s.t.Restore(storedKeyFields(s.e.configDat()))
	s.sync()
}

func (s *remapStore) sync() {
	if s.ps == nil || s.ps.bindings == nil {
		return
	}
	if err := s.e.loadKeyTable(s.ps.bindings); err != nil {
		s.e.Logger.Warn("binding overrides", "err", err)
	}
}

// modifierScancodes are the keys 0x598BD0 turns into state bits instead of
// key events, with their bit of the modifier word (+0x150).
var modifierScancodes = map[input.Scancode]uint16{
	0x2A: ui.ModLShift, 0x36: ui.ModRShift, 0x1D: ui.ModLCtrl, 0x9D: ui.ModRCtrl, 0x38: ui.ModLAlt, 0xB8: ui.ModRAlt,
}

// lockScancodes (Caps, Num and Scroll Lock) toggle state bits in 0x598BD0
// and send no key event either.
var lockScancodes = map[input.Scancode]bool{0x3A: true, 0x45: true, 0x46: true}

// remapInput is one frame of the inputs the remap capture reads; it must run
// on every frame of the options menu so the previous modifier word (+0x152)
// is current. The platform reports the frame's presses as a set, so of
// several keys pressed in one frame the lowest scancode stands for the
// original's key event.
func (e *Engine) remapInput(in platform.InputSnapshot) ui.RemapInput {
	out := ui.RemapInput{PrevMods: e.fe.remapMods, PadPresent: in.Pad.Present}
	for k, down := range in.KeysDown {
		if sc, ok := input.ScancodeOf(k); ok && down {
			out.Mods |= modifierScancodes[sc]
		}
	}
	for k, pressed := range in.KeysPressed {
		sc, ok := input.ScancodeOf(k)
		if !ok || !pressed || lockScancodes[sc] {
			continue
		}
		if _, mod := modifierScancodes[sc]; mod {
			continue
		}
		if out.Key == 0 || int(sc) < out.Key {
			out.Key = int(sc)
		}
	}
	for i := range out.Pad {
		out.Pad[i] = i < len(in.Pad.Buttons) && in.Pad.Buttons[i]
	}
	out.MouseL = in.MousePressed[platform.MouseLeft]
	out.MouseR = in.MousePressed[platform.MouseRight]
	e.fe.remapMods = out.Mods
	return out
}
