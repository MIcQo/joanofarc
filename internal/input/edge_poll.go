package input

import "joanofarc/internal/platform"

// EdgePoll turns single platform polls into per-frame action press edges for
// the interface hotkeys (the page keys of the mission command handler
// 0x6F5A70, DEFAULTK actions 0x22..0x29). It runs on the polled input of
// every rendered frame, also while a page pauses the world, when the play
// Sampler is neither fed nor ticked. The press test is the original's
// "pressed this frame" 0x4CB820 against the bindings of the active scheme,
// so remapped keys and the J scheme's joypad buttons open the pages too.
type EdgePoll struct {
	mouse map[platform.MouseButton]bool
	pad   []bool
}

// Poll returns a Frame whose Pressed array holds the actions bound (in scheme
// s) to a key, mouse button or joypad button pressed in this poll; the other
// Frame fields stay zero. A nil b presses nothing.
func (p *EdgePoll) Poll(b *Bindings, s Scheme, in platform.InputSnapshot) Frame {
	var f Frame
	press := func(bind Binding) {
		if b == nil {
			return
		}
		for _, a := range b.ActionsFor(s, bind) {
			f.Pressed[a] = true
		}
	}
	for k, on := range in.KeysPressed {
		if !on {
			continue
		}
		if sc, ok := ScancodeOf(k); ok {
			press(Binding{DeviceKeyboard, int(sc)})
		}
	}
	prev := p.mouse
	p.mouse = map[platform.MouseButton]bool{}
	for _, btn := range []platform.MouseButton{platform.MouseLeft, platform.MouseRight, platform.MouseMiddle} {
		if in.MouseClicked(btn, prev[btn]) {
			press(Binding{DeviceMouse, mouseCode(btn)})
		}
		p.mouse[btn] = in.MouseDown[btn]
	}
	var pad []bool
	if s == SchemeJ && in.Pad.Present {
		for i, down := range in.Pad.Buttons {
			if down && !(i < len(p.pad) && p.pad[i]) {
				press(Binding{DeviceJoypad, i + 1})
			}
		}
		pad = append(pad, in.Pad.Buttons...)
	}
	p.pad = pad
	for a := range f.Pressed {
		f.Down[a] = f.Pressed[a]
	}
	return f
}
