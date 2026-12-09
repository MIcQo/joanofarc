package engine

import (
	"fmt"

	"joanofarc/internal/platform"
)

// Mode identifies the engine's top-level game mode, preserving the original
// numeric IDs stored at sys+0x3A (docs/01-executable-overview.md §8.1,
// docs/02-architecture.md §3.2).
//
// Open question Q1.1: modes 1, 2, 11, and 13 have small or empty handlers in
// the original binary; their numeric IDs are preserved here and refined when
// those screens are investigated.
type Mode uint8

const (
	ModeNone Mode = 0
	// ModeUnknown1 is requested from a single call site with no enter/exit handler (Q1.1).
	ModeUnknown1 Mode = 1
	// ModeInitLoading is the initialization/loading screen (Q1.1).
	ModeInitLoading Mode = 2
	// ModeMainMenu is the main menu (menu animations, save list, scenario dir).
	ModeMainMenu Mode = 3
	// ModeMission is active in-mission simulation and HUD.
	ModeMission Mode = 9
	// ModeUnknown11 has a small handler whose purpose is not yet identified (Q1.1).
	ModeUnknown11 Mode = 11
	// ModeScenarioLoad is the scenario loading screen (SL_BG1, SL_COM).
	ModeScenarioLoad Mode = 12
	// ModeUnknown13 has a small handler whose purpose is not yet identified (Q1.1).
	ModeUnknown13 Mode = 13
	// ModeMovies plays logo/intro movies; the initial boot mode.
	ModeMovies Mode = 14
	// ModeCredits displays the credits scroll.
	ModeCredits Mode = 15
)

// String returns a human-readable label for m.
func (m Mode) String() string {
	switch m {
	case ModeNone:
		return "None(0)"
	case ModeUnknown1:
		return "Unknown(1)"
	case ModeInitLoading:
		return "InitLoading(2)"
	case ModeMainMenu:
		return "MainMenu(3)"
	case ModeMission:
		return "Mission(9)"
	case ModeUnknown11:
		return "Unknown(11)"
	case ModeScenarioLoad:
		return "ScenarioLoad(12)"
	case ModeUnknown13:
		return "Unknown(13)"
	case ModeMovies:
		return "Movies(14)"
	case ModeCredits:
		return "Credits(15)"
	default:
		return fmt.Sprintf("Mode(%d)", uint8(m))
	}
}

// ModeHandler receives lifecycle, tick, and render callbacks for a game mode.
type ModeHandler interface {
	Enter(prev Mode)
	Exit(next Mode)
	Update(dtMS int64, input platform.InputSnapshot)
	Render(w platform.Window)
}

// ModeFuncs is a convenience adapter implementing ModeHandler via optional
// function fields.
type ModeFuncs struct {
	OnEnter  func(prev Mode)
	OnExit   func(next Mode)
	OnUpdate func(dtMS int64, input platform.InputSnapshot)
	OnRender func(w platform.Window)
	// OnInput, if set, receives every frame's input poll exactly once, also
	// on frames that run no simulation tick (key presses and mouse motion are
	// cleared by each poll, so tick-only handlers would lose them).
	OnInput func(input platform.InputSnapshot)
}

// Input forwards a frame's poll to OnInput.
func (f ModeFuncs) Input(input platform.InputSnapshot) {
	if f.OnInput != nil {
		f.OnInput(input)
	}
}

// InputHandler is implemented by mode handlers that consume every frame's
// input (see ModeFuncs.OnInput).
type InputHandler interface {
	Input(input platform.InputSnapshot)
}

func (f ModeFuncs) Enter(prev Mode) {
	if f.OnEnter != nil {
		f.OnEnter(prev)
	}
}

func (f ModeFuncs) Exit(next Mode) {
	if f.OnExit != nil {
		f.OnExit(next)
	}
}

func (f ModeFuncs) Update(dtMS int64, input platform.InputSnapshot) {
	if f.OnUpdate != nil {
		f.OnUpdate(dtMS, input)
	}
}

func (f ModeFuncs) Render(w platform.Window) {
	if f.OnRender != nil {
		f.OnRender(w)
	}
}

// ModeFSM manages deferred game-mode transitions matching sys+0x3A (current),
// sys+0x3B (previous), and sys+0x3C (requested) in doc 01 §8.1.
type ModeFSM struct {
	current    Mode
	previous   Mode
	pending    Mode
	hasPending bool
	handlers   map[Mode]ModeHandler
}

// NewModeFSM constructs a ModeFSM starting in ModeNone.
func NewModeFSM() *ModeFSM {
	return &ModeFSM{
		handlers: make(map[Mode]ModeHandler),
	}
}

// Register binds handler h to mode m.
func (f *ModeFSM) Register(m Mode, h ModeHandler) {
	f.handlers[m] = h
}

// Current returns the currently active mode (sys+0x3A).
func (f *ModeFSM) Current() Mode {
	return f.current
}

// Previous returns the previously active mode (sys+0x3B).
func (f *ModeFSM) Previous() Mode {
	return f.previous
}

// Pending returns the deferred requested mode (sys+0x3C) and whether a switch
// is queued for the next frame.
func (f *ModeFSM) Pending() (Mode, bool) {
	return f.pending, f.hasPending
}

// Request schedules a deferred transition to next, to be applied at the start
// of the next frame via ApplyPending (doc 01 §8.1, doc 07 §4).
func (f *ModeFSM) Request(next Mode) {
	f.pending = next
	f.hasPending = true
}

// ApplyPending performs any queued mode switch in the original order:
// Exit(old) -> update Previous/Current -> Enter(new) (doc 01 §8.1).
// Returns true if a mode change occurred.
func (f *ModeFSM) ApplyPending() bool {
	if !f.hasPending {
		return false
	}
	next := f.pending
	f.hasPending = false
	if next == f.current {
		return false
	}
	old := f.current
	if h, ok := f.handlers[old]; ok && h != nil {
		h.Exit(next)
	}
	f.previous = old
	f.current = next
	if h, ok := f.handlers[next]; ok && h != nil {
		h.Enter(old)
	}
	return true
}

// Handler returns the registered ModeHandler for the current mode, or nil.
func (f *ModeFSM) Handler() ModeHandler {
	return f.handlers[f.current]
}
