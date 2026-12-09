// Package input turns device state into game actions (S03, doc 07 §3): the
// three DEFAULTK control schemes and remapping, per-tick action frames,
// mouse look, the follow/RTS/track camera, and RTS selection and orders.
//
// input imports only resources and platform. It never touches gameplay: RTS
// orders leave through the OrderSink interface and command points are read
// through CommandPoints, both implemented by gameplay (M9).
package input

import (
	"strconv"
	"strings"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// Scancode is a DirectInput keyboard scancode (DIK_*), the key identity the
// original stores in STD.SET DEFAULTK and KEYDESC.
type Scancode uint16

// Scancodes used by the default bindings.
const (
	DIKEscape     Scancode = 0x01
	DIK1          Scancode = 0x02
	DIKTab        Scancode = 0x0F
	DIKQ          Scancode = 0x10
	DIKW          Scancode = 0x11
	DIKE          Scancode = 0x12
	DIKA          Scancode = 0x1E
	DIKS          Scancode = 0x1F
	DIKD          Scancode = 0x20
	DIKLeftShift  Scancode = 0x2A
	DIKSpace      Scancode = 0x39
	DIKF2         Scancode = 0x3C
	DIKNumMinus   Scancode = 0x4A
	DIKNumPlus    Scancode = 0x4E
	DIKUp         Scancode = 0xC8
	DIKLeft       Scancode = 0xCB
	DIKRight      Scancode = 0xCD
	DIKDown       Scancode = 0xD0
	DIKNotPresent Scancode = 0xFFFF
)

// keyScancodes maps platform keys to DirectInput scancodes (US layout).
var keyScancodes = map[platform.Key]Scancode{
	platform.KeyEscape: 0x01, platform.Key1: 0x02, platform.Key2: 0x03, platform.Key3: 0x04,
	platform.Key4: 0x05, platform.Key5: 0x06, platform.Key6: 0x07, platform.Key7: 0x08,
	platform.Key8: 0x09, platform.Key9: 0x0A, platform.Key0: 0x0B, platform.KeyMinus: 0x0C,
	platform.KeyEqual: 0x0D, platform.KeyBackspace: 0x0E, platform.KeyTab: 0x0F,
	platform.KeyQ: 0x10, platform.KeyW: 0x11, platform.KeyE: 0x12, platform.KeyR: 0x13,
	platform.KeyT: 0x14, platform.KeyY: 0x15, platform.KeyU: 0x16, platform.KeyI: 0x17,
	platform.KeyO: 0x18, platform.KeyP: 0x19, platform.KeyLeftBracket: 0x1A, platform.KeyRightBracket: 0x1B,
	platform.KeyEnter: 0x1C, platform.KeyLeftControl: 0x1D, platform.KeyA: 0x1E, platform.KeyS: 0x1F,
	platform.KeyD: 0x20, platform.KeyF: 0x21, platform.KeyG: 0x22, platform.KeyH: 0x23,
	platform.KeyJ: 0x24, platform.KeyK: 0x25, platform.KeyL: 0x26, platform.KeySemicolon: 0x27,
	platform.KeyApostrophe: 0x28, platform.KeyGraveAccent: 0x29, platform.KeyLeftShift: 0x2A,
	platform.KeyBackslash: 0x2B, platform.KeyZ: 0x2C, platform.KeyX: 0x2D, platform.KeyC: 0x2E,
	platform.KeyV: 0x2F, platform.KeyB: 0x30, platform.KeyN: 0x31, platform.KeyM: 0x32,
	platform.KeyComma: 0x33, platform.KeyPeriod: 0x34, platform.KeySlash: 0x35,
	platform.KeyRightShift: 0x36, platform.KeyKPMultiply: 0x37, platform.KeyLeftAlt: 0x38,
	platform.KeySpace: 0x39, platform.KeyF1: 0x3B, platform.KeyF2: 0x3C, platform.KeyF3: 0x3D,
	platform.KeyF4: 0x3E, platform.KeyF5: 0x3F, platform.KeyF6: 0x40, platform.KeyF7: 0x41,
	platform.KeyF8: 0x42, platform.KeyF9: 0x43, platform.KeyF10: 0x44, platform.KeyKP7: 0x47,
	platform.KeyKP8: 0x48, platform.KeyKP9: 0x49, platform.KeyKPSubtract: 0x4A, platform.KeyKP4: 0x4B,
	platform.KeyKP5: 0x4C, platform.KeyKP6: 0x4D, platform.KeyKPAdd: 0x4E, platform.KeyKP1: 0x4F,
	platform.KeyKP2: 0x50, platform.KeyKP3: 0x51, platform.KeyKP0: 0x52, platform.KeyKPDecimal: 0x53,
	platform.KeyF11: 0x57, platform.KeyF12: 0x58, platform.KeyRightControl: 0x9D,
	platform.KeyKPDivide: 0xB5, platform.KeyRightAlt: 0xB8, platform.KeyPause: 0xC5,
	platform.KeyHome: 0xC7, platform.KeyUp: 0xC8, platform.KeyPageUp: 0xC9, platform.KeyLeft: 0xCB,
	platform.KeyRight: 0xCD, platform.KeyEnd: 0xCF, platform.KeyDown: 0xD0, platform.KeyPageDown: 0xD1,
	platform.KeyInsert: 0xD2, platform.KeyDelete: 0xD3,
}

// ScancodeOf returns the DirectInput scancode of a platform key.
func ScancodeOf(k platform.Key) (Scancode, bool) {
	sc, ok := keyScancodes[k]
	return sc, ok
}

// KeyOf returns the platform key with scancode sc.
func KeyOf(sc Scancode) (platform.Key, bool) {
	for k, v := range keyScancodes {
		if v == sc {
			return k, true
		}
	}
	return platform.KeyUnknown, false
}

// Device is a KEYDESC device class.
type Device int

const (
	DeviceKeyboard Device = 0
	DeviceJoypad   Device = 1
	DeviceMouse    Device = 2
)

// KeyNames holds the KEYDESC display names (shown in the remap UI).
type KeyNames struct {
	names map[[2]int]string
}

// NewKeyNames indexes STD.SET KEYDESC rows (DEVICE, EVENT hex, STRING).
func NewKeyNames(rows []resources.KeyDescRow) *KeyNames {
	kn := &KeyNames{names: map[[2]int]string{}}
	for _, r := range rows {
		dev, err1 := strconv.Atoi(strings.TrimSpace(r.Device))
		ev, err2 := strconv.ParseUint(strings.TrimSpace(r.Event), 16, 32)
		if err1 != nil || err2 != nil {
			continue
		}
		kn.names[[2]int{dev, int(ev)}] = strings.TrimSpace(r.String)
	}
	return kn
}

// Name returns the display name of an input event, or "".
func (kn *KeyNames) Name(d Device, code int) string {
	if kn == nil {
		return ""
	}
	return kn.names[[2]int{int(d), code}]
}

// Len returns the number of named events.
func (kn *KeyNames) Len() int { return len(kn.names) }
