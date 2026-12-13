// Package platform isolates OS windowing, OpenGL 3.3 core context creation,
// and raw input devices behind Go interfaces (docs/07-go-architecture.md §2, §3).
//
// This is the only package tree in the module that uses CGO (via GLFW and GL).
// When built with CGO_ENABLED=0, NewWindow returns ErrNoCGO while HeadlessWindow
// remains available for non-CGO tests and headless tooling.
package platform

import "errors"

const (
	// DefaultWindowTitle matches the original executable's window title (doc 01 §5).
	DefaultWindowTitle = "Wars & Warriors: Joan of Arc"
	// DefaultWidth and DefaultHeight match the original 1024x768 resolution.
	DefaultWidth  = 1024
	DefaultHeight = 768
)

// ErrNoCGO is returned by NewWindow when built without CGO support.
var ErrNoCGO = errors.New("platform: GLFW/OpenGL window requires a CGO-enabled build (CGO_ENABLED=1)")

// WindowConfig configures creation of a platform window and OpenGL 3.3 context.
type WindowConfig struct {
	Title      string
	Width      int
	Height     int
	Fullscreen bool
	VSync      bool
	Resizable  bool
	Hidden     bool // create an invisible offscreen window for headless GPU captures
}

// DefaultWindowConfig returns the default 1024x768 windowed configuration.
func DefaultWindowConfig() WindowConfig {
	return WindowConfig{
		Title:     DefaultWindowTitle,
		Width:     DefaultWidth,
		Height:    DefaultHeight,
		VSync:     true,
		Resizable: true,
	}
}

// Key identifies a physical keyboard key in platform-independent form.
type Key int

const (
	KeyUnknown Key = iota
	KeyEscape
	KeyEnter
	KeySpace
	KeyTab
	KeyBackspace
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyLeftShift
	KeyRightShift
	KeyLeftControl
	KeyRightControl
	KeyLeftAlt
	KeyRightAlt
	KeyA
	KeyB
	KeyC
	KeyD
	KeyE
	KeyF
	KeyG
	KeyH
	KeyI
	KeyJ
	KeyK
	KeyL
	KeyM
	KeyN
	KeyO
	KeyP
	KeyQ
	KeyR
	KeyS
	KeyT
	KeyU
	KeyV
	KeyW
	KeyX
	KeyY
	KeyZ
	Key0
	Key1
	Key2
	Key3
	Key4
	Key5
	Key6
	Key7
	Key8
	Key9
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
	// Punctuation, numpad and navigation keys (M3: every DirectInput scancode
	// named in STD.SET KEYDESC has a Key).
	KeyMinus
	KeyEqual
	KeyLeftBracket
	KeyRightBracket
	KeySemicolon
	KeyApostrophe
	KeyGraveAccent
	KeyBackslash
	KeyComma
	KeyPeriod
	KeySlash
	KeyKP0
	KeyKP1
	KeyKP2
	KeyKP3
	KeyKP4
	KeyKP5
	KeyKP6
	KeyKP7
	KeyKP8
	KeyKP9
	KeyKPDecimal
	KeyKPDivide
	KeyKPMultiply
	KeyKPSubtract
	KeyKPAdd
	KeyPause
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyInsert
	KeyDelete
)

// MouseButton identifies a mouse button.
type MouseButton int

const (
	MouseLeft MouseButton = iota
	MouseRight
	MouseMiddle
)

// InputSnapshot captures the input device state accumulated since the previous
// PollEvents call.
type InputSnapshot struct {
	KeysDown    map[Key]bool
	KeysPressed map[Key]bool // keys newly pressed since the previous poll
	MouseDown   map[MouseButton]bool
	// MousePressed latches buttons pressed since the previous poll, so a click
	// whose press and release both land between two polls is not lost (as
	// KeysPressed does for keys).
	MousePressed   map[MouseButton]bool
	MouseX         float64 // absolute position in framebuffer pixels, from the left
	MouseY         float64 // absolute position in framebuffer pixels, from the top
	MouseDX        float64
	MouseDY        float64
	ScrollX        float64
	ScrollY        float64
	Focused        bool
	CloseRequested bool
	// Pad is the first joystick (the J scheme's device 1); zero when absent.
	Pad PadState
}

// PadState is one poll of the first joystick, in the DirectInput model the
// original reads (0x597C80): stick X/Y, the POV hat and buttons JOYPAD1..n.
type PadState struct {
	Present bool
	// X, Y are the stick axes in -1..1, Y positive towards the player (down),
	// as DirectInput and GLFW both report it.
	X, Y float32
	// Hat is the POV direction in hundredths of a degree clockwise from up
	// (0, 4500 .. 31500), -1 when centred.
	Hat int
	// Buttons are held states; index 0 is JOYPAD1 (DEFAULTK J_JOYPAD code 1).
	Buttons []bool
}

// HatPOV converts hat direction bits to the DirectInput POV value
// (hundredths of a degree clockwise from up, -1 centred). Opposite bits
// cancel.
func HatPOV(up, right, down, left bool) int {
	if up && down {
		up, down = false, false
	}
	if left && right {
		left, right = false, false
	}
	switch {
	case up && right:
		return 4500
	case right && down:
		return 13500
	case down && left:
		return 22500
	case left && up:
		return 31500
	case up:
		return 0
	case right:
		return 9000
	case down:
		return 18000
	case left:
		return 27000
	}
	return -1
}

// framebufferCursor converts absolute window coordinates to framebuffer pixels.
func framebufferCursor(x, y float64, windowW, windowH, framebufferW, framebufferH int) (float64, float64) {
	if windowW <= 0 || windowH <= 0 || framebufferW <= 0 || framebufferH <= 0 {
		return x, y
	}
	return x * float64(framebufferW) / float64(windowW), y * float64(framebufferH) / float64(windowH)
}

// IsKeyDown reports whether k is currently held.
func (s InputSnapshot) IsKeyDown(k Key) bool {
	return s.KeysDown[k]
}

// IsKeyPressed reports whether k transitioned to pressed since the last poll.
func (s InputSnapshot) IsKeyPressed(k Key) bool {
	return s.KeysPressed[k]
}

// MouseClicked reports a press of b in this poll for a UI that tracks the
// button itself (wasDown = its state at the previous poll): a down edge, or
// the latched MousePressed of a click pressed and released between two polls.
func (s InputSnapshot) MouseClicked(b MouseButton, wasDown bool) bool {
	return s.MousePressed[b] || (s.MouseDown[b] && !wasDown)
}

// CursorCapturer is implemented by windows that can capture the mouse:
// captured, the cursor is hidden and locked to the window. Mouse look uses
// relative motion (MouseDX/MouseDY).
type CursorCapturer interface {
	SetCursorCaptured(captured bool)
	CursorCaptured() bool
}

// Window abstracts an OS window, OpenGL 3.3 surface, and input poll source.
type Window interface {
	PollEvents() InputSnapshot
	Clear(r, g, b, a float32)
	SwapBuffers()
	ShouldClose() bool
	SetShouldClose(v bool)
	FramebufferSize() (width, height int)
	SetTitle(title string)
	Focused() bool
	GLVersion() string
	RenderDevice() RenderDevice
	Close()
}
