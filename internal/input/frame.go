package input

import (
	"math"

	"joanofarc/internal/platform"
)

// Frame is the action state for one simulation step (a rendered frame of the
// original loop, or a fixed 30 Hz tick). Input that
// arrives between ticks is folded into the next frame, so a key tapped and
// released within one tick still counts as pressed (doc 02 §8.1: input is
// simulation input and is snapshotted per tick).
type Frame struct {
	Down    [actionCount]bool
	Pressed [actionCount]bool
	// LookDeg is the accumulated horizontal mouse look in degrees (FPS scheme;
	// positive turns left, i.e. counter-clockwise seen from above).
	LookDeg float32
	// LookPitchDeg is the whole-degree aim-mode mouse pitch (positive looks
	// down, before the invert option).
	LookPitchDeg float32
	// CursorX/CursorY give the mouse position at the end of the tick in
	// framebuffer pixels, with the origin at the top left.
	CursorX, CursorY float64
	// Click / RightClick report a mouse button pressed during the tick
	// (RTS selection and orders; independent of the scheme bindings).
	Click, RightClick bool
	// Shift is held (RTS additive selection).
	Shift bool
	// Ctrl and Alt are held (RTS group assign / recall).
	Ctrl, Alt bool
	// Digit is the digit key 1..9 pressed during the tick (0 = none).
	Digit int
	// Zoom is the accumulated mouse-wheel movement.
	Zoom float64
	// MouseDX/MouseDY are the raw mouse motion (pixels) during the tick, and
	// RightDown whether the right button is held (camera orbit while the
	// cursor is free).
	MouseDX, MouseDY float32
	RightDown        bool
	// Pad is the joystick at the end of the tick (J scheme only; PadOn false
	// otherwise or without a device): raw stick axes in PadStickAxis units and
	// the POV hat (hundredths of a degree, -1 centred).
	PadOn      bool
	PadX, PadY int
	PadHat     int
}

// PadStickAxis is the calibrated range of stick axes 0/1 (0x597E00). The
// DirectInput range acquisition was not traced; 0..65535 is the DirectInput
// default [H]. Angle and class only depend on the offset relative to the range.
var PadStickAxis = PadAxis{0, 65535}

// PadRaw converts a -1..1 platform axis to the raw PadStickAxis value; 0 maps
// exactly to the integer centre, so a resting stick has no direction.
func PadRaw(v float32) int {
	a := PadStickAxis
	half := (a.Max - a.Min) / 2
	r := a.centre() + int(math.Round(float64(v)*float64(half)))
	return min(max(r, a.Min), a.Max)
}

// PadAngle is the stick angle of 0x433AF0 for the tick (-1 none).
func (f *Frame) PadAngle() float32 {
	if !f.PadOn {
		return -1
	}
	return StickAngle(f.PadX, f.PadY, PadStickAxis, PadStickAxis)
}

// PadClass is the stick magnitude class of 0x433930 (0 without a pad).
func (f *Frame) PadClass() int {
	if !f.PadOn {
		return 0
	}
	return StickClass(f.PadX, f.PadY, PadStickAxis, PadStickAxis)
}

// PadDigital is the 8-way digital direction of 0x598040 (stick, else hat):
// dx -1 left / +1 right, dy -1 forward / +1 back.
func (f *Frame) PadDigital() (dx, dy int) {
	if !f.PadOn {
		return 0, 0
	}
	dx, dy = DigitalAxis(f.PadX, PadStickAxis), DigitalAxis(f.PadY, PadStickAxis)
	if dx == 0 && dy == 0 {
		hx, hy := HatAsStick(f.PadHat)
		dx, dy = DigitalAxis(hx, PadHatAxis), DigitalAxis(hy, PadHatAxis)
	}
	return dx, dy
}

// IsDown reports whether a is held.
func (f *Frame) IsDown(a Action) bool { return a > 0 && a < actionCount && f.Down[a] }

// IsPressed reports whether a was pressed during the tick.
func (f *Frame) IsPressed(a Action) bool { return a > 0 && a < actionCount && f.Pressed[a] }

// Sampler folds platform snapshots into tick frames for one scheme.
type Sampler struct {
	Bindings *Bindings
	Scheme   Scheme
	// Sens is the mouse sensitivity option (float at options+0x6F / ctl+0xE1,
	// range [-1,1], default 0.0 [C: h1 §3.4, h5 Q1.17]). On-foot look scale
	// k = ((Sens+1)*0.7 + 0.2) * 0.2 degrees per count [C: FUN_00431790 re-
	// decompiled; _DAT_009cfbb4 = 0x3e4ccccd = 0.2f, _DAT_009cfbb8 = 0x3ecccccd
	// = 0.4f, _DAT_009cf784 = 1.0, _DAT_009cfa00 = 0.7, _DAT_009cf9f0 = 0.2,
	// FUN_004322d0 returns ctl+0xE1]. h5's "*0.08" is the RANGE-mode look
	// (FUN_0042bcd0, _DAT_009cf9e8 = 0.08), not this one.
	Sens float32
	// Scoped is the controller's MOUNTED flag ctl+0xC4 (not a scope). 0x431790
	// would scale k by 0.4 instead of 0.2 with it, but its only call
	// (0x43118D in 0x430480) sits on the ctl+0xC4 == 0 side, so the doubled
	// look never takes effect: while Scoped the engine drops the tick's
	// on-foot look and runs the mounted look 0x43F000 (MountedLook).
	Scoped bool
	// StateClamp applies the +-45 degree per-frame yaw clamp of hero state 0x1c.
	StateClamp bool
	// InvertPitch flips the vertical look (DAT_00a5802b).
	InvertPitch bool
	// RoundLook is the original's behaviour [C: 0x431790]: each poll's look is
	// truncated to whole degrees, yaw = ftol(dx*k), and the remainder is
	// DISCARDED (no carry). A slow mouse move therefore gives 0 degrees per
	// frame, and the total turn depends on the polling rate exactly as in the
	// original (at 500 fps a few pixels per frame turn nothing). Set false for
	// the exact fractional look (tests). On by default.
	RoundLook bool

	cur               Frame
	keys              map[platform.Key]bool
	lookAcc, pitchAcc float64
	buttons           map[platform.MouseButton]bool
	pad               platform.PadState // last joystick poll (J scheme)
}

// MaxLookYawDeg is the per-frame yaw clamp in action states 0x1c/0x1d.
const MaxLookYawDeg = 45

// LookScale returns k = ((Sens+1)*0.7 + 0.2) * 0.2 (0.4 when scoped) in degrees
// per pixel [C, FUN_00431790].
func (sp *Sampler) LookScale() float64 {
	k := ((float64(sp.Sens)+1)*0.7 + 0.2) * 0.2
	if sp.Scoped {
		k = ((float64(sp.Sens)+1)*0.7 + 0.2) * 0.4
	}
	return k
}

// NewSampler creates a sampler for bindings b and scheme s.
func NewSampler(b *Bindings, s Scheme) *Sampler {
	return &Sampler{Bindings: b, Scheme: s, Sens: 0, RoundLook: true, keys: map[platform.Key]bool{}, buttons: map[platform.MouseButton]bool{}}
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
		if k >= platform.Key1 && k <= platform.Key9 {
			sp.cur.Digit = int(k-platform.Key1) + 1
		}
		if sc, ok := ScancodeOf(k); ok {
			for _, a := range sp.Bindings.ActionsFor(sp.Scheme, Binding{DeviceKeyboard, int(sc)}) {
				sp.cur.Pressed[a] = true
			}
		}
	}
	prev := sp.buttons
	sp.buttons = map[platform.MouseButton]bool{}
	press := func(b platform.MouseButton) {
		for _, a := range sp.Bindings.ActionsFor(sp.Scheme, Binding{DeviceMouse, mouseCode(b)}) {
			sp.cur.Pressed[a] = true
		}
		switch b {
		case platform.MouseLeft:
			sp.cur.Click = true
		case platform.MouseRight:
			sp.cur.RightClick = true
		}
	}
	for b, down := range in.MouseDown {
		if down {
			sp.buttons[b] = true
		}
		if down && !prev[b] {
			press(b)
		}
	}
	// A click pressed and released between two polls only shows in the
	// latched MousePressed set; it is a press all the same.
	for b, p := range in.MousePressed {
		if p && (!in.MouseDown[b] || prev[b]) {
			press(b)
		}
	}
	if sp.Scheme == SchemeFPS {
		// Per-poll look (see RoundLook): truncated per poll, no carry.
		k := sp.LookScale()
		y := -in.MouseDX * k
		p := in.MouseDY * k
		if sp.InvertPitch {
			p = -p
		}
		if sp.RoundLook {
			y, p = math.Trunc(y), math.Trunc(p)
		}
		sp.lookAcc += y
		sp.pitchAcc += p
	}
	sp.cur.MouseDX += float32(in.MouseDX)
	sp.cur.MouseDY += float32(in.MouseDY)
	sp.cur.CursorX, sp.cur.CursorY = in.MouseX, in.MouseY
	sp.cur.Zoom += in.ScrollY
	sp.feedPad(in.Pad)
}

// feedPad takes the joystick of one poll (device 1 of the J scheme, read
// through 0x4CB820/0x4CB6D0): a button's down edge presses the action bound
// to "pad:<n>" (n = button index + 1, JOYPAD1..), held buttons are held
// actions at Tick, and the stick and hat of the last poll are the tick's.
func (sp *Sampler) feedPad(p platform.PadState) {
	if sp.Scheme != SchemeJ || !p.Present {
		sp.pad = platform.PadState{Hat: -1}
		return
	}
	for i, down := range p.Buttons {
		was := i < len(sp.pad.Buttons) && sp.pad.Buttons[i]
		if down && !was {
			for _, a := range sp.Bindings.ActionsFor(sp.Scheme, Binding{DeviceJoypad, i + 1}) {
				sp.cur.Pressed[a] = true
			}
		}
	}
	sp.pad = platform.PadState{Present: true, X: p.X, Y: p.Y, Hat: p.Hat, Buttons: append([]bool(nil), p.Buttons...)}
}

// FeedTaken is Feed for a poll whose presses of the given mouse buttons and
// keys a UI already took (a dialog line advanced by the click): they make no
// press edge, Click or action press here. A taken button that stays held is
// recorded as held, so it makes no edge on a later poll either.
func (sp *Sampler) FeedTaken(in platform.InputSnapshot, buttons []platform.MouseButton, keys []platform.Key) {
	if len(buttons) == 0 && len(keys) == 0 {
		sp.Feed(in)
		return
	}
	if len(keys) > 0 {
		kp := make(map[platform.Key]bool, len(in.KeysPressed))
		for k, v := range in.KeysPressed {
			kp[k] = v
		}
		for _, k := range keys {
			delete(kp, k)
		}
		in.KeysPressed = kp
	}
	if len(buttons) > 0 {
		mp := make(map[platform.MouseButton]bool, len(in.MousePressed))
		for b, v := range in.MousePressed {
			mp[b] = v
		}
		for _, b := range buttons {
			delete(mp, b)
			if in.MouseDown[b] {
				sp.buttons[b] = true // no down edge against the previous poll
			}
		}
		in.MousePressed = mp
	}
	sp.Feed(in)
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
			case DeviceJoypad:
				if i := b.Code - 1; i >= 0 && i < len(sp.pad.Buttons) && sp.pad.Buttons[i] {
					f.Down[a] = true
				}
			}
		}
		if f.Pressed[a] {
			f.Down[a] = true
		}
	}
	f.Shift = sp.keys[platform.KeyLeftShift] || sp.keys[platform.KeyRightShift]
	f.Ctrl = sp.keys[platform.KeyLeftControl] || sp.keys[platform.KeyRightControl]
	f.Alt = sp.keys[platform.KeyLeftAlt] || sp.keys[platform.KeyRightAlt]
	f.RightDown = sp.buttons[platform.MouseRight]
	look, pitch := sp.lookAcc, sp.pitchAcc
	if sp.StateClamp {
		look = math.Max(-MaxLookYawDeg, math.Min(MaxLookYawDeg, look))
	}
	if sp.RoundLook { // the original keeps no remainder, clamped excess included
		sp.lookAcc, sp.pitchAcc = 0, 0
	} else {
		sp.lookAcc -= look
		sp.pitchAcc -= pitch
	}
	f.LookDeg, f.LookPitchDeg = float32(look), float32(pitch)
	f.PadOn, f.PadHat = sp.pad.Present, -1
	if f.PadOn {
		f.PadX, f.PadY, f.PadHat = PadRaw(sp.pad.X), PadRaw(sp.pad.Y), sp.pad.Hat
	}
	sp.cur = Frame{CursorX: f.CursorX, CursorY: f.CursorY}
	return f
}

// Intent is the hero's movement request for one tick.
type Intent struct {
	Forward int     // +1 forward, -1 back, 0 none
	Strafe  int     // +1 right, -1 left
	TurnDeg float32 // whole-degree mouse yaw this tick (positive = counter-clockwise)
	Walk    bool    // walk instead of run
	// MoveAngle is the screen angle a of FUN_00431570 (90 forward, 180 left,
	// 270 back, 360 right; -1 none).
	MoveAngle float32
	// FaceCamera: set the hero heading to CamHeadingFor(camera, MoveAngle)
	// before moving (FUN_0042fe30 via FUN_004352f0).
	FaceCamera bool
	// Drift: apply the camera yaw drift for MoveAngle (K/J only).
	Drift bool
}

// ScreenAngle is FUN_00431570: the movement angle in degrees (CCW from screen
// right, forward = 90) of the held direction keys, -1 for none. Left and right
// together cancel each other.
func ScreenAngle(fwd, back, left, right bool) float32 {
	if left && right {
		left, right = false, false
	}
	switch {
	case fwd && left:
		return 135
	case fwd && right:
		return 45
	case fwd:
		return 90
	case back && left:
		return 225
	case back && right:
		return 315
	case left:
		return 180
	case right:
		return 360
	case back:
		return 270
	}
	return -1
}

// CamHeadingFor is FUN_0042fe30: the hero heading (integer degrees) for
// screen angle a given the camera yaw in degrees. Forward gives the camera
// heading, left camera+90, right camera-90, back camera+180.
func CamHeadingFor(camHDeg, a float32) float32 {
	hd := camHDeg
	for hd < 0 {
		hd += 360
	}
	r := int(hd + a - 90) // ftol truncates toward zero
	r %= 360
	for r < 0 {
		r += 360
	}
	return float32(r)
}

// MouseTurnHeading is the heading update of FUN_00431790: ftol(heading+yaw)
// wrapped into [0,360).
func MouseTurnHeading(heading, yawDeg float32) float32 {
	h := int(heading + yawDeg)
	h %= 360
	if h < 0 {
		h += 360
	}
	return float32(h)
}

// strafeTask is FUN_00438110: the strafe/back/diagonal task table. Forward
// alone is the walk task; fwd+back and three-key combinations issue nothing.
func strafeTask(in *Intent, fwd, back, left, right bool) {
	switch {
	case fwd && !back && !left && !right:
		in.Forward, in.Walk = 1, true
	case back && !fwd && !left && !right:
		in.Forward = -1
	case left && !fwd && !back && !right:
		in.Strafe = -1
	case right && !fwd && !back && !left:
		in.Strafe = 1
	case fwd && left && !back && !right:
		in.Forward, in.Strafe = 1, -1
	case fwd && right && !back && !left:
		in.Forward, in.Strafe = 1, 1
	case back && left && !fwd && !right:
		in.Forward, in.Strafe = -1, -1
	case back && right && !fwd && !left:
		in.Forward, in.Strafe = -1, 1
	}
}

// MoveIntent derives the movement intent from a frame, following the original
// controllers [C: docs/ghidra/h1-controller.md §2.1, §2.2].
//
// FPS (FUN_00430480): A/D/S and diagonals issue strafe tasks and never turn
// the hero or camera; W alone faces the camera heading and runs (Shift walks);
// the mouse yaw turns hero and camera together. A+D together does nothing
// (not even mouse look).
//
// K/J (FUN_004343E0): the arrows are camera-relative runs (heading from the
// camera, camera drifts for left/right); Shift+arrows are strafe tasks.
// J (0x432D30, i1 §5): a joystick stick outside its dead zone gives the
// angle of 0x433AF0 as the key angle of the K chain (camera-relative heading
// and drift); class 3 runs, classes 1/2 walk. With the centre button held the
// strafe table runs on the stick's 8-way digital direction [H: the strafe
// table reads keys in the original; the digital code 0x598040 stands in for
// them]. Without a pad (or with the stick centred) the J keyboard column uses
// the K logic.
func MoveIntent(f *Frame, s Scheme) Intent {
	in := Intent{MoveAngle: -1}
	if s == SchemeJ {
		if c := f.PadClass(); c > 0 {
			if f.IsDown(ActCenterCamera) {
				dx, dy := f.PadDigital()
				strafeTask(&in, dy < 0, dy > 0, dx < 0, dx > 0)
				return in
			}
			in.MoveAngle = f.PadAngle()
			in.FaceCamera = in.MoveAngle >= 0
			in.Drift = in.MoveAngle >= 0
			in.Forward, in.Walk = 1, c < 3
			return in
		}
	}
	fwd, back := f.IsDown(ActMoveForward), f.IsDown(ActMoveBack)
	if s == SchemeFPS {
		left, right := f.IsDown(ActStrafeLeft), f.IsDown(ActStrafeRight)
		switch {
		case left && right:
			return in
		case left || right:
			strafeTask(&in, fwd, back, left, right)
		case back:
			strafeTask(&in, false, true, false, false)
		case fwd:
			in.MoveAngle, in.FaceCamera = 90, true
			in.Forward, in.Walk = 1, f.IsDown(ActWalk)
		}
		in.TurnDeg = f.LookDeg
		return in
	}
	left, right := f.IsDown(ActTurnLeft), f.IsDown(ActTurnRight)
	shift := f.IsDown(ActCenterCamera)
	moving := fwd || back || left || right
	if !moving {
		return in
	}
	if shift {
		// Shift-centre eases the camera towards the hero heading
		// (Camera.ShiftCentre, 0x4384E0).
		strafeTask(&in, fwd, back, left, right)
		return in
	}
	in.MoveAngle = ScreenAngle(fwd, back, left, right)
	in.FaceCamera = in.MoveAngle >= 0
	in.Drift = in.MoveAngle >= 0
	in.Forward = 1 // task 0x0B for every direction (Down runs towards the camera)
	return in
}
