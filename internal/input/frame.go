package input

import (
	"math"

	"joanofarc/internal/platform"
)

// Frame is the action state for one 30 Hz simulation tick. Input that
// arrives between ticks is folded into the next frame, so a key tapped and
// released within one tick still counts as pressed (doc 02 §8.1: input is
// simulation input and is snapshotted per tick).
type Frame struct {
	Down    [actionCount]bool
	Pressed [actionCount]bool
	// LookDeg is the accumulated horizontal mouse look in degrees (FPS scheme;
	// positive turns left, i.e. counter-clockwise seen from above).
	LookDeg float32
	// Cursor is the mouse position at the end of the tick (window pixels).
	CursorX, CursorY float64
	// Click / RightClick report a mouse button pressed during the tick
	// (RTS selection and orders; independent of the scheme bindings).
	Click, RightClick bool
	// Shift is held (RTS additive selection).
	Shift bool
	// Zoom is the accumulated mouse-wheel movement.
	Zoom float64
	// MouseDX/MouseDY are the raw mouse motion (pixels) during the tick, and
	// RightDown whether the right button is held (camera orbit while the
	// cursor is free).
	MouseDX, MouseDY float32
	RightDown        bool
}

// IsDown reports whether a is held.
func (f *Frame) IsDown(a Action) bool { return a > 0 && a < actionCount && f.Down[a] }

// IsPressed reports whether a was pressed during the tick.
func (f *Frame) IsPressed(a Action) bool { return a > 0 && a < actionCount && f.Pressed[a] }

// Sampler folds platform snapshots into tick frames for one scheme.
type Sampler struct {
	Bindings *Bindings
	Scheme   Scheme
	// MouseDegPerPixel converts mouse motion to look degrees [H: 0.25].
	MouseDegPerPixel float32
	// RoundLook rounds each tick's look to whole degrees (Q2.15 [H]: reported
	// only by a third-party patch; off by default).
	RoundLook bool

	cur     Frame
	keys    map[platform.Key]bool
	buttons map[platform.MouseButton]bool
	lookAcc float64
}

// NewSampler creates a sampler for bindings b and scheme s.
func NewSampler(b *Bindings, s Scheme) *Sampler {
	return &Sampler{Bindings: b, Scheme: s, MouseDegPerPixel: 0.25,
		keys: map[platform.Key]bool{}, buttons: map[platform.MouseButton]bool{}}
}

// Feed adds one platform poll. Snapshots carry the full held state, so the
// held keys and buttons are replaced; presses accumulate until Tick.
func (sp *Sampler) Feed(in platform.InputSnapshot) {
	clear(sp.keys)
	for k, down := range in.KeysDown {
		if down {
			sp.keys[k] = true
		}
	}
	for k := range in.KeysPressed {
		sp.keys[k] = true
		if sc, ok := ScancodeOf(k); ok {
			if a, ok := sp.Bindings.ActionFor(sp.Scheme, Binding{DeviceKeyboard, int(sc)}); ok {
				sp.cur.Pressed[a] = true
			}
		}
	}
	prev := sp.buttons
	sp.buttons = map[platform.MouseButton]bool{}
	for b, down := range in.MouseDown {
		was := prev[b]
		if down {
			sp.buttons[b] = true
		}
		if down && !was {
			code := mouseCode(b)
			if a, ok := sp.Bindings.ActionFor(sp.Scheme, Binding{DeviceMouse, code}); ok {
				sp.cur.Pressed[a] = true
			}
			switch b {
			case platform.MouseLeft:
				sp.cur.Click = true
			case platform.MouseRight:
				sp.cur.RightClick = true
			}
		}
	}
	if sp.Scheme == SchemeFPS {
		sp.lookAcc += -in.MouseDX * float64(sp.MouseDegPerPixel)
	}
	sp.cur.MouseDX += float32(in.MouseDX)
	sp.cur.MouseDY += float32(in.MouseDY)
	sp.cur.CursorX, sp.cur.CursorY = in.MouseX, in.MouseY
	sp.cur.Zoom += in.ScrollY
}

func mouseCode(b platform.MouseButton) int {
	switch b {
	case platform.MouseLeft:
		return 1
	case platform.MouseRight:
		return 2
	}
	return 3
}

// Tick returns the frame for the tick that just ended and starts the next.
func (sp *Sampler) Tick() Frame {
	f := sp.cur
	for a := Action(1); a < actionCount; a++ {
		for _, b := range sp.Bindings.Get(sp.Scheme, a) {
			switch b.Device {
			case DeviceKeyboard:
				if k, ok := KeyOf(Scancode(b.Code)); ok && sp.keys[k] {
					f.Down[a] = true
				}
			case DeviceMouse:
				for btn, down := range sp.buttons {
					if down && mouseCode(btn) == b.Code {
						f.Down[a] = true
					}
				}
			}
		}
		if f.Pressed[a] {
			f.Down[a] = true
		}
	}
	f.Shift = sp.keys[platform.KeyLeftShift] || sp.keys[platform.KeyRightShift]
	f.RightDown = sp.buttons[platform.MouseRight]
	look := sp.lookAcc
	if sp.RoundLook {
		look = math.Trunc(look)
	}
	sp.lookAcc -= look
	f.LookDeg = float32(look)
	sp.cur = Frame{CursorX: f.CursorX, CursorY: f.CursorY}
	return f
}

// Intent is the hero's movement request for one tick.
type Intent struct {
	Forward int     // +1 forward, −1 back, 0 none
	Strafe  int     // +1 right, −1 left
	TurnDeg float32 // heading change this tick (positive = counter-clockwise)
	Walk    bool    // walk instead of run
}

// KeyTurnDeg is the keyboard turn rate in degrees per tick for the K scheme's
// turn keys [H: not decoded; GAMEPLAY.RES TURN_ANG (6) is the horse limit].
const KeyTurnDeg = 6

// MoveIntent derives the movement intent from a frame: the K scheme turns with
// the left/right keys, the FPS scheme strafes with A/D and turns with the
// mouse.
func MoveIntent(f *Frame, s Scheme) Intent {
	var in Intent
	if f.IsDown(ActMoveForward) {
		in.Forward++
	}
	if f.IsDown(ActMoveBack) {
		in.Forward--
	}
	if f.IsDown(ActStrafeRight) {
		in.Strafe++
	}
	if f.IsDown(ActStrafeLeft) {
		in.Strafe--
	}
	if f.IsDown(ActTurnLeft) {
		in.TurnDeg += KeyTurnDeg
	}
	if f.IsDown(ActTurnRight) {
		in.TurnDeg -= KeyTurnDeg
	}
	if s == SchemeFPS {
		in.TurnDeg += f.LookDeg
	}
	in.Walk = f.IsDown(ActWalk)
	return in
}
