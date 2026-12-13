//go:build cgo

package platform

import (
	"fmt"
	"runtime"

	"github.com/go-gl/gl/v3.3-core/gl"
	"github.com/go-gl/glfw/v3.3/glfw"
)

type glfwWindow struct {
	win       *glfw.Window
	glVersion string
	glDev     *glDevice
	closed    bool

	keysDown    map[Key]bool
	keysPressed map[Key]bool
	mouseDown   map[MouseButton]bool
	mousePress  map[MouseButton]bool // pressed since the previous poll

	mouseX, mouseY   float64
	mouseDX, mouseDY float64
	hasMousePos      bool
	scrollX, scrollY float64
	focused          bool
	captured         bool
}

// NewWindow creates a GLFW 3.3 window with an OpenGL 3.3 core context and
// 24-bit depth / 8-bit stencil buffers (ADR-001, docs/07-go-architecture.md §2).
//
// Must be called from the main goroutine; locks the calling goroutine to its
// OS thread until Close is called (doc 07 §4).
func NewWindow(cfg WindowConfig) (Window, error) {
	runtime.LockOSThread()

	if err := glfw.Init(); err != nil {
		runtime.UnlockOSThread()
		return nil, fmt.Errorf("platform: glfw init: %w", err)
	}

	if cfg.Width <= 0 {
		cfg.Width = DefaultWidth
	}
	if cfg.Height <= 0 {
		cfg.Height = DefaultHeight
	}
	if cfg.Title == "" {
		cfg.Title = DefaultWindowTitle
	}

	glfw.WindowHint(glfw.ContextVersionMajor, 3)
	glfw.WindowHint(glfw.ContextVersionMinor, 3)
	glfw.WindowHint(glfw.OpenGLProfile, glfw.OpenGLCoreProfile)
	glfw.WindowHint(glfw.OpenGLForwardCompatible, glfw.True)
	glfw.WindowHint(glfw.DepthBits, 24)
	glfw.WindowHint(glfw.StencilBits, 8)
	if cfg.Resizable {
		glfw.WindowHint(glfw.Resizable, glfw.True)
	} else {
		glfw.WindowHint(glfw.Resizable, glfw.False)
	}
	if cfg.Hidden {
		glfw.WindowHint(glfw.Visible, glfw.False)
	} else {
		glfw.WindowHint(glfw.Visible, glfw.True)
	}

	var monitor *glfw.Monitor
	if cfg.Fullscreen && !cfg.Hidden {
		monitor = glfw.GetPrimaryMonitor()
	}

	win, err := glfw.CreateWindow(cfg.Width, cfg.Height, cfg.Title, monitor, nil)
	if err != nil {
		glfw.Terminate()
		runtime.UnlockOSThread()
		return nil, fmt.Errorf("platform: create window: %w", err)
	}

	win.MakeContextCurrent()
	if cfg.VSync {
		glfw.SwapInterval(1)
	} else {
		glfw.SwapInterval(0)
	}

	if err := gl.Init(); err != nil {
		win.Destroy()
		glfw.Terminate()
		runtime.UnlockOSThread()
		return nil, fmt.Errorf("platform: init OpenGL 3.3: %w", err)
	}

	fbW, fbH := win.GetFramebufferSize()
	gl.Viewport(0, 0, int32(fbW), int32(fbH))

	gw := &glfwWindow{
		win:         win,
		glVersion:   gl.GoStr(gl.GetString(gl.VERSION)),
		glDev:       newGLDevice(),
		keysDown:    make(map[Key]bool),
		keysPressed: make(map[Key]bool),
		mouseDown:   make(map[MouseButton]bool),
		mousePress:  make(map[MouseButton]bool),
		focused:     win.GetAttrib(glfw.Focused) == glfw.True,
	}

	win.SetFramebufferSizeCallback(func(_ *glfw.Window, width, height int) {
		gl.Viewport(0, 0, int32(width), int32(height))
	})
	win.SetFocusCallback(func(_ *glfw.Window, focused bool) {
		gw.focused = focused
	})
	win.SetKeyCallback(func(_ *glfw.Window, k glfw.Key, _ int, action glfw.Action, _ glfw.ModifierKey) {
		key := mapGLFWKey(k)
		if key == KeyUnknown {
			return
		}
		switch action {
		case glfw.Press:
			if !gw.keysDown[key] {
				gw.keysPressed[key] = true
			}
			gw.keysDown[key] = true
		case glfw.Release:
			delete(gw.keysDown, key)
		}
	})
	win.SetMouseButtonCallback(func(_ *glfw.Window, btn glfw.MouseButton, action glfw.Action, _ glfw.ModifierKey) {
		mb, ok := mapGLFWMouseButton(btn)
		if !ok {
			return
		}
		if action == glfw.Press {
			gw.mouseDown[mb] = true
			gw.mousePress[mb] = true
		} else if action == glfw.Release {
			delete(gw.mouseDown, mb)
		}
	})
	win.SetCursorPosCallback(func(_ *glfw.Window, x, y float64) {
		if gw.hasMousePos {
			gw.mouseDX += x - gw.mouseX
			gw.mouseDY += y - gw.mouseY
		}
		gw.mouseX = x
		gw.mouseY = y
		gw.hasMousePos = true
	})
	win.SetScrollCallback(func(_ *glfw.Window, xoff, yoff float64) {
		gw.scrollX += xoff
		gw.scrollY += yoff
	})

	return gw, nil
}

func (g *glfwWindow) PollEvents() InputSnapshot {
	glfw.PollEvents()

	keysDown := make(map[Key]bool, len(g.keysDown))
	for k, v := range g.keysDown {
		keysDown[k] = v
	}
	keysPressed := make(map[Key]bool, len(g.keysPressed))
	for k, v := range g.keysPressed {
		keysPressed[k] = v
	}
	clear(g.keysPressed)

	mouseDown := make(map[MouseButton]bool, len(g.mouseDown))
	for b, v := range g.mouseDown {
		mouseDown[b] = v
	}

	mousePressed := make(map[MouseButton]bool, len(g.mousePress))
	for b, v := range g.mousePress {
		mousePressed[b] = v
	}
	clear(g.mousePress)

	x, y := g.win.GetCursorPos()
	windowW, windowH := g.win.GetSize()
	framebufferW, framebufferH := g.win.GetFramebufferSize()
	x, y = framebufferCursor(x, y, windowW, windowH, framebufferW, framebufferH)

	snap := InputSnapshot{
		KeysDown:       keysDown,
		KeysPressed:    keysPressed,
		MouseDown:      mouseDown,
		MousePressed:   mousePressed,
		MouseX:         x,
		MouseY:         y,
		MouseDX:        g.mouseDX,
		MouseDY:        g.mouseDY,
		ScrollX:        g.scrollX,
		ScrollY:        g.scrollY,
		Focused:        g.focused,
		CloseRequested: g.win.ShouldClose(),
		Pad:            pollPad(glfw.Joystick1),
	}
	g.mouseDX, g.mouseDY = 0, 0
	g.scrollX, g.scrollY = 0, 0
	return snap
}

// pollPad reads the raw joystick (not the GLFW gamepad mapping): axes 0/1 are
// the stick, the first hat is the POV, buttons keep the device order
// (JOYPAD1 = button 0) [H: DirectInput and GLFW enumerate HID buttons in the
// same order].
func pollPad(joy glfw.Joystick) PadState {
	if !joy.Present() {
		return PadState{Hat: -1}
	}
	p := PadState{Present: true, Hat: -1}
	if ax := joy.GetAxes(); len(ax) >= 2 {
		p.X, p.Y = ax[0], ax[1]
	}
	if hats := joy.GetHats(); len(hats) > 0 {
		h := hats[0]
		p.Hat = HatPOV(h&glfw.HatUp != 0, h&glfw.HatRight != 0, h&glfw.HatDown != 0, h&glfw.HatLeft != 0)
	}
	bs := joy.GetButtons()
	p.Buttons = make([]bool, len(bs))
	for i, b := range bs {
		p.Buttons[i] = b == glfw.Press
	}
	return p
}

// SetCursorCaptured hides and locks the cursor for mouse look (GLFW
// CURSOR_DISABLED, with raw motion where supported) or releases it.
func (g *glfwWindow) SetCursorCaptured(captured bool) {
	if g.captured == captured {
		return
	}
	g.captured = captured
	if captured {
		g.win.SetInputMode(glfw.CursorMode, glfw.CursorDisabled)
		if glfw.RawMouseMotionSupported() {
			g.win.SetInputMode(glfw.RawMouseMotion, glfw.True)
		}
	} else {
		if glfw.RawMouseMotionSupported() {
			g.win.SetInputMode(glfw.RawMouseMotion, glfw.False)
		}
		g.win.SetInputMode(glfw.CursorMode, glfw.CursorNormal)
	}
	// The cursor position jumps when the mode changes: drop that motion.
	g.hasMousePos = false
	g.mouseDX, g.mouseDY = 0, 0
}

// CursorCaptured reports whether the cursor is captured.
func (g *glfwWindow) CursorCaptured() bool { return g.captured }

func (g *glfwWindow) Clear(r, gCol, b, a float32) {
	gl.ClearColor(r, gCol, b, a)
	gl.Clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT | gl.STENCIL_BUFFER_BIT)
}

func (g *glfwWindow) SwapBuffers() {
	g.win.SwapBuffers()
}

func (g *glfwWindow) ShouldClose() bool {
	return g.win.ShouldClose()
}

func (g *glfwWindow) SetShouldClose(v bool) {
	g.win.SetShouldClose(v)
}

func (g *glfwWindow) FramebufferSize() (int, int) {
	return g.win.GetFramebufferSize()
}

func (g *glfwWindow) SetTitle(title string) {
	g.win.SetTitle(title)
}

func (g *glfwWindow) Focused() bool {
	return g.focused
}

func (g *glfwWindow) GLVersion() string {
	return g.glVersion
}

func (g *glfwWindow) RenderDevice() RenderDevice {
	return g.glDev
}

func (g *glfwWindow) Close() {
	if g.closed {
		return
	}
	g.closed = true
	g.win.Destroy()
	glfw.Terminate()
	runtime.UnlockOSThread()
}

func mapGLFWMouseButton(b glfw.MouseButton) (MouseButton, bool) {
	switch b {
	case glfw.MouseButtonLeft:
		return MouseLeft, true
	case glfw.MouseButtonRight:
		return MouseRight, true
	case glfw.MouseButtonMiddle:
		return MouseMiddle, true
	default:
		return 0, false
	}
}

func mapGLFWKey(k glfw.Key) Key {
	switch k {
	case glfw.KeyEscape:
		return KeyEscape
	case glfw.KeyEnter, glfw.KeyKPEnter:
		return KeyEnter
	case glfw.KeySpace:
		return KeySpace
	case glfw.KeyTab:
		return KeyTab
	case glfw.KeyBackspace:
		return KeyBackspace
	case glfw.KeyUp:
		return KeyUp
	case glfw.KeyDown:
		return KeyDown
	case glfw.KeyLeft:
		return KeyLeft
	case glfw.KeyRight:
		return KeyRight
	case glfw.KeyLeftShift:
		return KeyLeftShift
	case glfw.KeyRightShift:
		return KeyRightShift
	case glfw.KeyLeftControl:
		return KeyLeftControl
	case glfw.KeyRightControl:
		return KeyRightControl
	case glfw.KeyLeftAlt:
		return KeyLeftAlt
	case glfw.KeyRightAlt:
		return KeyRightAlt
	case glfw.KeyA:
		return KeyA
	case glfw.KeyB:
		return KeyB
	case glfw.KeyC:
		return KeyC
	case glfw.KeyD:
		return KeyD
	case glfw.KeyE:
		return KeyE
	case glfw.KeyF:
		return KeyF
	case glfw.KeyG:
		return KeyG
	case glfw.KeyH:
		return KeyH
	case glfw.KeyI:
		return KeyI
	case glfw.KeyJ:
		return KeyJ
	case glfw.KeyK:
		return KeyK
	case glfw.KeyL:
		return KeyL
	case glfw.KeyM:
		return KeyM
	case glfw.KeyN:
		return KeyN
	case glfw.KeyO:
		return KeyO
	case glfw.KeyP:
		return KeyP
	case glfw.KeyQ:
		return KeyQ
	case glfw.KeyR:
		return KeyR
	case glfw.KeyS:
		return KeyS
	case glfw.KeyT:
		return KeyT
	case glfw.KeyU:
		return KeyU
	case glfw.KeyV:
		return KeyV
	case glfw.KeyW:
		return KeyW
	case glfw.KeyX:
		return KeyX
	case glfw.KeyY:
		return KeyY
	case glfw.KeyZ:
		return KeyZ
	case glfw.Key0:
		return Key0
	case glfw.Key1:
		return Key1
	case glfw.Key2:
		return Key2
	case glfw.Key3:
		return Key3
	case glfw.Key4:
		return Key4
	case glfw.Key5:
		return Key5
	case glfw.Key6:
		return Key6
	case glfw.Key7:
		return Key7
	case glfw.Key8:
		return Key8
	case glfw.Key9:
		return Key9
	case glfw.KeyF1:
		return KeyF1
	case glfw.KeyF2:
		return KeyF2
	case glfw.KeyF3:
		return KeyF3
	case glfw.KeyF4:
		return KeyF4
	case glfw.KeyF5:
		return KeyF5
	case glfw.KeyF6:
		return KeyF6
	case glfw.KeyF7:
		return KeyF7
	case glfw.KeyF8:
		return KeyF8
	case glfw.KeyF9:
		return KeyF9
	case glfw.KeyF10:
		return KeyF10
	case glfw.KeyF11:
		return KeyF11
	case glfw.KeyF12:
		return KeyF12
	case glfw.KeyMinus:
		return KeyMinus
	case glfw.KeyEqual:
		return KeyEqual
	case glfw.KeyLeftBracket:
		return KeyLeftBracket
	case glfw.KeyRightBracket:
		return KeyRightBracket
	case glfw.KeySemicolon:
		return KeySemicolon
	case glfw.KeyApostrophe:
		return KeyApostrophe
	case glfw.KeyGraveAccent:
		return KeyGraveAccent
	case glfw.KeyBackslash:
		return KeyBackslash
	case glfw.KeyComma:
		return KeyComma
	case glfw.KeyPeriod:
		return KeyPeriod
	case glfw.KeySlash:
		return KeySlash
	case glfw.KeyKP0:
		return KeyKP0
	case glfw.KeyKP1:
		return KeyKP1
	case glfw.KeyKP2:
		return KeyKP2
	case glfw.KeyKP3:
		return KeyKP3
	case glfw.KeyKP4:
		return KeyKP4
	case glfw.KeyKP5:
		return KeyKP5
	case glfw.KeyKP6:
		return KeyKP6
	case glfw.KeyKP7:
		return KeyKP7
	case glfw.KeyKP8:
		return KeyKP8
	case glfw.KeyKP9:
		return KeyKP9
	case glfw.KeyKPDecimal:
		return KeyKPDecimal
	case glfw.KeyKPDivide:
		return KeyKPDivide
	case glfw.KeyKPMultiply:
		return KeyKPMultiply
	case glfw.KeyKPSubtract:
		return KeyKPSubtract
	case glfw.KeyKPAdd:
		return KeyKPAdd
	case glfw.KeyPause:
		return KeyPause
	case glfw.KeyHome:
		return KeyHome
	case glfw.KeyEnd:
		return KeyEnd
	case glfw.KeyPageUp:
		return KeyPageUp
	case glfw.KeyPageDown:
		return KeyPageDown
	case glfw.KeyInsert:
		return KeyInsert
	case glfw.KeyDelete:
		return KeyDelete
	default:
		return KeyUnknown
	}
}
