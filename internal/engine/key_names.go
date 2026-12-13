package engine

import (
	"joanofarc/internal/input"
	"joanofarc/internal/resources"
)

// keyTables are the STD.SET DEFAULTK rows (original action id = row number)
// and the KEYDESC display names, loaded once for the key-name lookups.
type keyTables struct {
	rows  []resources.DefaultKeyRow
	names *input.KeyNames
	tried bool
}

func (h *hudRuntime) keyTables() *keyTables {
	k := &h.sc.keys
	if !k.tried && h.e.FS != nil {
		k.tried = true
		if std, err := resources.LoadSTDSet(h.e.FS); err == nil {
			k.rows, k.names = std.DefaultK, input.NewKeyNames(std.KeyDesc)
		}
	}
	return k
}

// keyName is 0x4CB5B0(scheme, action): the display name of the first binding
// of the original action id (1-based DEFAULTK row) in the active scheme; ""
// when the action has no binding or the tables are missing. The scheme
// is the stored one (the RTS mode keeps the scheme it was entered with) [H] (i57 r34).
func (h *hudRuntime) keyName(ps *playSession, orig int) string {
	k := h.keyTables()
	if ps == nil || ps.bindings == nil || orig < 1 || orig > len(k.rows) {
		return ""
	}
	act, ok := input.ActionOfLabel(k.rows[orig-1].KeyAction)
	if !ok {
		return ""
	}
	// 0x4CB5B0: the joypad scheme prefers the joypad button (+0x22) over the
	// keyboard key; the others the keyboard key over the mouse button.
	order := [...]input.Device{input.DeviceKeyboard, input.DeviceMouse, input.DeviceJoypad}
	if ps.scheme == input.SchemeJ {
		order = [...]input.Device{input.DeviceJoypad, input.DeviceKeyboard, input.DeviceMouse}
	}
	bs := ps.bindings.Get(ps.scheme, act)
	for _, dev := range order {
		for _, b := range bs {
			if b.Device == dev {
				if n := k.names.Name(b.Device, b.Code); n != "" {
					return n
				}
			}
		}
	}
	return ""
}

// comboKeys are the bound key names of a known row by skill kind
// (0x6EF9E0 / i29 2.1): 0xB action 0xC; 0xC joypad scheme "ATTCOMB 2" text,
// else action 4 "+" action 4; 0xD joypad action 0xD "+" 0xE, else 0xF; 0xE
// action 0x12. Other kinds show none.
func (h *hudRuntime) comboKeys(ps *playSession, kind int) []string {
	pad := ps.scheme == input.SchemeJ
	n := func(a int) string { return h.keyName(ps, a) }
	switch kind {
	case 0xB:
		return []string{n(0xC)}
	case 0xC:
		if pad {
			return []string{h.assets.String("ATTCOMB", 2)}
		}
		return []string{n(4), "+", n(4)}
	case 0xD:
		if pad {
			return []string{n(0xD), "+", n(0xE)}
		}
		return []string{n(0xF)}
	case 0xE:
		return []string{n(0x12)}
	}
	return nil
}
