package input

import (
	"strconv"
	"strings"

	"joanofarc/internal/resources"
)

// Input methods as the key table and CONFIG +0x6B number them.
const (
	MethodKeyboard = 0 // K_KEY column (+0x24)
	MethodJoypad   = 1 // J_JOYPAD (+0x22) and J_KEY (+0x28)
	MethodMouse    = 3 // FPS_KEY (+0x2C) and FPS_MOUSE (+0x23)
)

// Device kinds of a KEYDESC row (+0x27) and of the set call 0x4CBA40.
const (
	KindKey   = 0
	KindPad   = 1
	KindMouse = 2
)

// Sentinels the loader 0x4CAE70 stores for an empty DEFAULTK cell; KEYDESC
// names both "Not Available".
const (
	keyNone  = 0xFFFF
	byteNone = 0xFF
)

// mainMenuRow is the DEFAULTK row 0x4CBA40 refuses to change ("Main Game
// Menu", bound to Escape).
const mainMenuRow = 0x22

// KeyRow is one 0x30-byte record of the key table: a DEFAULTK row.
type KeyRow struct {
	Name   string // +0x00 KEY_ACTION
	JPad   uint8  // +0x22 joypad button, 1-based
	FMouse uint8  // +0x23 mouse button, 1-based
	KKey   uint32 // +0x24 keyboard method scancode
	JKey   uint32 // +0x28 joypad method scancode
	FKey   uint32 // +0x2C mouse method scancode
}

// KeyFields are the five fields of a record that CONFIG.DAT restores
// (0x4CC220).
type KeyFields struct {
	B22, B23      uint8
	U24, U28, U2C uint32
}

type keyDesc struct {
	kind uint8  // +0x27
	code uint32 // +0x00
	name string // +0x04
}

// KeyTable is the remap object 0xA48820 built by 0x4CAE70: the live records
// (+8), the DEFAULTK defaults (+0xC) and the KEYDESC names (+4). Row ids are
// 1-based DEFAULTK row numbers.
type KeyTable struct {
	cur, def []KeyRow
	desc     []keyDesc
}

// scanHex is sscanf("%x") on a cell: the leading hex digits, 0 when there
// are none (the record is zeroed before the scan).
func scanHex(s string) uint32 {
	s = strings.TrimSpace(s)
	n := 0
	for n < len(s) && strings.IndexByte("0123456789abcdefABCDEF", s[n]) >= 0 {
		n++
	}
	v, _ := strconv.ParseUint(s[:n], 16, 64)
	return uint32(v)
}

// scanDec is atoi on a cell.
func scanDec(s string) int {
	s = strings.TrimSpace(s)
	n := 0
	if n < len(s) && (s[n] == '-' || s[n] == '+') {
		n++
	}
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	v, _ := strconv.Atoi(s[:n])
	return v
}

// NewKeyTable is the loader 0x4CAE70: an empty key cell becomes 0xFFFF, an
// empty joypad or mouse cell 0xFF; keys and the joypad button are read as
// hex, the mouse button as decimal. The live records start as the defaults.
func NewKeyTable(rows []resources.DefaultKeyRow, desc []resources.KeyDescRow) *KeyTable {
	t := &KeyTable{}
	key := func(s string) uint32 {
		if strings.TrimSpace(s) == "" {
			return keyNone
		}
		return scanHex(s)
	}
	for _, r := range rows {
		row := KeyRow{Name: r.KeyAction, KKey: key(r.KKey), JKey: key(r.JKey), FKey: key(r.FPSKey), JPad: byteNone, FMouse: byteNone}
		if strings.TrimSpace(r.JJoypad) != "" {
			row.JPad = uint8(scanHex(r.JJoypad))
		}
		if strings.TrimSpace(r.FPSMouse) != "" {
			row.FMouse = uint8(scanDec(r.FPSMouse))
		}
		t.def = append(t.def, row)
	}
	t.cur = append([]KeyRow(nil), t.def...)
	for _, d := range desc {
		t.desc = append(t.desc, keyDesc{kind: uint8(scanDec(d.Device)), code: scanHex(d.Event), name: strings.TrimSpace(d.String)})
	}
	return t
}

// Len is the row count (+0x10).
func (t *KeyTable) Len() int { return len(t.cur) }

// Row returns the live record of row id (0x4CB580); ok is false out of range.
func (t *KeyTable) Row(id int) (KeyRow, bool) {
	if id < 1 || id > len(t.cur) {
		return KeyRow{}, false
	}
	return t.cur[id-1], true
}

// descName is 0x4CB9B0: the name of the first KEYDESC row of that kind and
// code; ok is false when there is none (the original returns NULL).
func (t *KeyTable) descName(kind int, code uint32) (string, bool) {
	for _, d := range t.desc {
		if int(d.kind) == kind && d.code == code {
			return d.name, true
		}
	}
	return "", false
}

// KeyName is 0x4CB5B0(method, id): the keyboard method shows its key; the
// joypad method its button, or the key when the button is 0 or 0xFF; the
// mouse method its key, or the mouse button when the key is 0 or 0xFFFF.
func (t *KeyTable) KeyName(method, id int) (string, bool) {
	r, ok := t.Row(id)
	if !ok {
		return "", false
	}
	switch method {
	case MethodKeyboard:
		return t.descName(KindKey, r.KKey)
	case MethodJoypad:
		if r.JPad == 0 || r.JPad == byteNone {
			return t.descName(KindKey, r.JKey)
		}
		return t.descName(KindPad, uint32(r.JPad))
	case MethodMouse:
		if r.FKey == 0 || r.FKey == keyNone {
			return t.descName(KindMouse, uint32(r.FMouse))
		}
		return t.descName(KindKey, r.FKey)
	}
	return "", false
}

// categoryRanges are the row id ranges of the seven remap categories
// (0x7478A0): Movement, Control, Command, Menus, Onscreen Indicators, Camera
// Control, Miscellaneous.
var categoryRanges = [7][2]int{{1, 10}, {0xB, 0x15}, {0x16, 0x20}, {0x23, 0x29}, {0x2A, 0x2E}, {0x2F, 0x33}, {0x35, 0x37}}

// CategoryRows is 0x7478A0(category): the row ids of the category's range
// whose key name for the method is neither "Not Available" nor "Escape"
// (case-insensitive compare 0x7C07B0). Another category value takes every
// row. A row without any name (NULL in the original, which then reads
// through it in the "Escape" compare) is kept; no shipped row reaches that.
func (t *KeyTable) CategoryRows(method, category int) []int {
	lo, hi := 1, len(t.cur)
	if category >= 0 && category < len(categoryRanges) {
		lo, hi = categoryRanges[category][0], categoryRanges[category][1]
	}
	var out []int
	for id := lo; id <= hi && id <= len(t.cur); id++ {
		n, ok := t.KeyName(method, id)
		if ok && (strings.EqualFold(n, "Not Available") || strings.EqualFold(n, "Escape")) {
			continue
		}
		out = append(out, id)
	}
	return out
}

// Set is 0x4CBA40(method, id, kind, code): bind row id of the method to a
// key (kind 0, scancode), joypad button (kind 1) or mouse button (kind 2),
// both 0-based. Nothing happens for row 0x22 or when KEYDESC has no row for
// the input (code for keys, code + 1 for buttons). The last other row that
// held the same input gets its default back when no row uses that default,
// else the value row id had before.
func (t *KeyTable) Set(method, id, kind int, code uint32) bool {
	if id == mainMenuRow || id < 1 || id > len(t.cur) {
		return false
	}
	valid := false
	for _, d := range t.desc {
		if int(d.kind) != kind {
			continue
		}
		if (kind == KindKey && d.code == code) || ((kind == KindPad || kind == KindMouse) && d.code == code+1) {
			valid = true
		}
	}
	if !valid {
		return false
	}
	cur, def := t.cur, t.def
	n := min(len(cur), 0x37)
	row := &cur[id-1]
	switch method {
	case MethodKeyboard:
		if kind != KindKey {
			break
		}
		old := row.KKey
		row.KKey = code
		hit := 0
		for j := 1; j <= n; j++ {
			if j != id && code != 0 && cur[j-1].KKey == code {
				hit = j
			}
		}
		if hit == 0 {
			break
		}
		free := true
		for j := 1; j <= n; j++ { // this scan skips row id, not the displaced row
			if j != id && cur[j-1].KKey != 0 && cur[j-1].KKey == def[hit-1].KKey {
				free = false
			}
		}
		if free {
			cur[hit-1].KKey = def[hit-1].KKey
		} else {
			cur[hit-1].KKey = old
		}
	case MethodJoypad:
		oldKey, oldPad := row.JKey, row.JPad
		var key uint32
		var pad uint8
		if kind == KindKey {
			key = code
		} else if kind == KindPad {
			pad = uint8(code) + 1
		}
		row.JKey, row.JPad = key, pad
		hit := 0
		for j := 1; j <= n; j++ {
			if j != id && ((key != 0 && cur[j-1].JKey == key) || (pad != 0 && cur[j-1].JPad == pad)) {
				hit = j
			}
		}
		if hit == 0 {
			break
		}
		free := true
		for j := 1; j <= n; j++ {
			if j != hit && ((cur[j-1].JKey != 0 && cur[j-1].JKey == def[hit-1].JKey) || (cur[j-1].JPad != 0 && cur[j-1].JPad == def[hit-1].JPad)) {
				free = false
			}
		}
		if free {
			cur[hit-1].JKey, cur[hit-1].JPad = def[hit-1].JKey, def[hit-1].JPad
		} else {
			cur[hit-1].JKey, cur[hit-1].JPad = oldKey, oldPad
		}
	case MethodMouse:
		oldKey, oldBtn := row.FKey, row.FMouse
		var key uint32
		var btn uint8
		if kind == KindKey {
			key = code
		} else if kind == KindMouse {
			btn = uint8(code) + 1
		}
		row.FKey, row.FMouse = key, btn
		hit := 0
		for j := 1; j <= n; j++ {
			if j != id && ((key != 0 && cur[j-1].FKey == key) || (btn != 0 && cur[j-1].FMouse == btn)) {
				hit = j
			}
		}
		if hit == 0 {
			break
		}
		free := true
		for j := 1; j <= n; j++ {
			if j != hit && ((cur[j-1].FKey != 0 && cur[j-1].FKey == def[hit-1].FKey) || (cur[j-1].FMouse != 0 && cur[j-1].FMouse == def[hit-1].FMouse)) {
				free = false
			}
		}
		if free {
			cur[hit-1].FKey, cur[hit-1].FMouse = def[hit-1].FKey, def[hit-1].FMouse
		} else {
			cur[hit-1].FKey, cur[hit-1].FMouse = oldKey, oldBtn
		}
	}
	return true
}

// Default is 0x4CB410(method): every row of that method's columns returns to
// DEFAULTK; the other methods keep their bindings.
func (t *KeyTable) Default(method int) {
	for i := range t.cur {
		switch method {
		case MethodKeyboard:
			t.cur[i].KKey = t.def[i].KKey
		case MethodJoypad:
			t.cur[i].JKey, t.cur[i].JPad = t.def[i].JKey, t.def[i].JPad
		case MethodMouse:
			t.cur[i].FKey, t.cur[i].FMouse = t.def[i].FKey, t.def[i].FMouse
		}
	}
}

// Fields are the live records as 0x4CC380 copies them to CONFIG +0xB5.
func (t *KeyTable) Fields() []KeyFields {
	out := make([]KeyFields, len(t.cur))
	for i, r := range t.cur {
		out[i] = KeyFields{B22: r.JPad, B23: r.FMouse, U24: r.KKey, U28: r.JKey, U2C: r.FKey}
	}
	return out
}

// Restore is 0x4CC220: with stored == nil (CONFIG +0xB4 == 0) the live
// records are the defaults again, else the five fields of each row come from
// the stored copy.
func (t *KeyTable) Restore(stored []KeyFields) {
	if stored == nil {
		copy(t.cur, t.def)
		return
	}
	for i := range t.cur {
		if i >= len(stored) {
			break
		}
		f := stored[i]
		t.cur[i].JPad, t.cur[i].FMouse, t.cur[i].KKey, t.cur[i].JKey, t.cur[i].FKey = f.B22, f.B23, f.U24, f.U28, f.U2C
	}
}

// LoadTable replaces the live bindings of all three schemes by the key
// table's records, with the reading FromDefaultK gives a DEFAULTK row: a key
// binds unless it is 0 or 0xFFFF, a joypad or mouse button unless it is 0 or
// 0xFF. The DEFAULTK defaults kept for Reset and Overrides do not change.
func (b *Bindings) LoadTable(t *KeyTable) {
	for s := range b.m {
		b.m[s] = map[Action][]Binding{}
	}
	for _, r := range t.cur {
		act, ok := ActionOfLabel(r.Name)
		if !ok {
			continue
		}
		key := func(s Scheme, c uint32) {
			if c != 0 && c != keyNone {
				b.m[s][act] = append(b.m[s][act], Binding{DeviceKeyboard, int(c)})
			}
		}
		btn := func(s Scheme, d Device, c uint8) {
			if c != 0 && c != byteNone {
				b.m[s][act] = append(b.m[s][act], Binding{d, int(c)})
			}
		}
		key(SchemeK, r.KKey)
		key(SchemeJ, r.JKey)
		btn(SchemeJ, DeviceJoypad, r.JPad)
		key(SchemeFPS, r.FKey)
		btn(SchemeFPS, DeviceMouse, r.FMouse)
	}
}
