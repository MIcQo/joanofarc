package input

import (
	"testing"

	"joanofarc/internal/platform"
)

// EdgePoll presses the action bound in the given scheme to a key, mouse or
// joypad press edge of one poll; a held button presses only once.
func TestEdgePollActions(t *testing.T) {
	b := newBindings()
	f7, _ := ScancodeOf(platform.KeyF7)
	b.Set(SchemeFPS, ActSaveMenu, Binding{DeviceKeyboard, int(f7)})
	b.Set(SchemeJ, ActCharacterDetails, Binding{DeviceJoypad, 7})
	b.Set(SchemeFPS, ActMessageLog, Binding{DeviceMouse, 3})
	var p EdgePoll
	in := platform.InputSnapshot{KeysPressed: map[platform.Key]bool{platform.KeyF7: true}}
	if f := p.Poll(b, SchemeFPS, in); !f.IsPressed(ActSaveMenu) {
		t.Fatal("F7 -> SAVE GAME MENU")
	}
	if f := p.Poll(b, SchemeK, in); f.IsPressed(ActSaveMenu) {
		t.Fatal("unbound in K")
	}
	mid := platform.InputSnapshot{MouseDown: map[platform.MouseButton]bool{platform.MouseMiddle: true}}
	if f := p.Poll(b, SchemeFPS, mid); !f.IsPressed(ActMessageLog) {
		t.Fatal("middle button edge")
	}
	if f := p.Poll(b, SchemeFPS, mid); f.IsPressed(ActMessageLog) {
		t.Fatal("held middle button: no second press")
	}
	pad := platform.InputSnapshot{Pad: platform.PadState{Present: true, Buttons: make([]bool, 8)}}
	pad.Pad.Buttons[6] = true
	if f := p.Poll(b, SchemeJ, pad); !f.IsPressed(ActCharacterDetails) {
		t.Fatal("JOYPAD7 -> VIEW CHARACTER DETAILS in J")
	}
	if f := p.Poll(b, SchemeJ, pad); f.IsPressed(ActCharacterDetails) {
		t.Fatal("held pad button: no second press")
	}
	if f := p.Poll(nil, SchemeFPS, in); f.IsPressed(ActSaveMenu) {
		t.Fatal("no bindings, no press")
	}
}
