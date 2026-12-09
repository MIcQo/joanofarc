package engine

import (
	"fmt"

	"joanofarc/internal/platform"
)

// Mode identifies the engine's top-level game mode, preserving the original
// numeric IDs stored at sys+0x3A (docs/01-executable-overview.md §8.1,
// docs/02-architecture.md §3.2). Roles confirmed by Ghidra (g2 Q1.1): the
// per-mode enter/exit table is the switch in 0x499540, render is 0x4D48F0,
// input 0x52F930 and update 0x4E5FC0. Modes 4-8 and 10 are unused legacy.
type Mode uint8

const (
	// ModeNone is the boot value 0; 0x499540(0) at shutdown only runs the exit
	// handler of the current mode [C 0x4D6DA3].
	ModeNone Mode = 0
	// ModeReturnToMenu (1) has no enter/exit/render handler; its single input
	// pass (0x47B7C0) requests mode 3, so it lasts exactly one frame [C].
	ModeReturnToMenu Mode = 1
	// ModeSampleScene (2) is a dead developer scene (map\sample.pfd, world
	// "sampleW", enter 0x4797A0 / exit 0x47B2B0). Nothing ever requests it [C].
	ModeSampleScene Mode = 2
	// ModeMainMenu is the main menu (menu animations, save list, scenario dir).
	ModeMainMenu Mode = 3
	// ModeMission is active in-mission simulation and HUD; it has no enter or
	// exit handler (setup happens in the loaders) [C].
	ModeMission Mode = 9
	// ModeSkipToMission (11) is a dead stub: enter sets flag 0xA58F90=1, exit
	// clears it, input requests mode 9. Never requested [C 0x75F580..0x75FA50].
	ModeSkipToMission Mode = 11
	// ModeScenarioLoad is the scenario loading screen (SL_BG1, SL_COM);
	// enter 0x755E30, exit 0x756190, state machine 0x75F180 ends with setter(9).
	ModeScenarioLoad Mode = 12
	// ModeNextMissionHop (13) is the next-mission transition stub: enter/exit
	// set and clear flag 0xA58F90; its input (0x755D80) loads mission index+1
	// and requests mode 12. Entered only by the IMMEDIATE switch from the
	// in-game menu (0x720CA0), never through the deferred setter [C].
	ModeNextMissionHop Mode = 13
	// ModeMovies plays logo/intro movies; the initial boot mode.
	ModeMovies Mode = 14
	// ModeCredits displays the credits scroll.
	ModeCredits Mode = 15
)

// Deprecated aliases for the pre-reverse-engineering names.
const (
	ModeUnknown1    = ModeReturnToMenu
	ModeInitLoading = ModeSampleScene
	ModeUnknown11   = ModeSkipToMission
	ModeUnknown13   = ModeNextMissionHop
)

// IsDead reports whether the original never enters m (modes 2 and 11 are never
// requested; 4-8 and 10 are unused legacy table entries) [C g2 Q1.1].
func (m Mode) IsDead() bool {
	switch m {
	case ModeSampleScene, ModeSkipToMission, 4, 5, 6, 7, 8, 10:
		return true
	}
	return false
}

// modeEdges is the transition graph recovered from the original (g2 Q1.1).
// Edges reached only through the immediate switch are listed in immediateEdges.
var modeEdges = map[Mode][]Mode{
	ModeNone:           {ModeMovies},
	ModeMovies:         {ModeReturnToMenu},
	ModeReturnToMenu:   {ModeMainMenu},
	ModeMainMenu:       {ModeScenarioLoad, ModeCredits},
	ModeScenarioLoad:   {ModeMission},
	ModeMission:        {ModeMainMenu, ModeScenarioLoad, ModeCredits},
	ModeNextMissionHop: {ModeScenarioLoad},
	ModeCredits:        {ModeMainMenu},
}

// immediateEdges are the transitions the original performs through a direct
// 0x499540 call instead of the deferred setter.
var immediateEdges = map[Mode][]Mode{
	ModeMission:  {ModeNextMissionHop}, // 0x720CA0 (in-game menu, kind 2)
	ModeMainMenu: {ModeScenarioLoad},   // 0x751750
}

// Transitions returns the known successors of m via the deferred setter.
func Transitions(m Mode) []Mode { return append([]Mode(nil), modeEdges[m]...) }

// ImmediateTransitions returns the known successors of m reached through the
// immediate switch (SwitchNow).
func ImmediateTransitions(m Mode) []Mode { return append([]Mode(nil), immediateEdges[m]...) }

// String returns a human-readable label for m.
func (m Mode) String() string {
	switch m {
	case ModeNone:
		return "None(0)"
	case ModeReturnToMenu:
		return "ReturnToMenu(1)"
	case ModeSampleScene:
		return "SampleScene(2)"
	case ModeMainMenu:
		return "MainMenu(3)"
	case ModeMission:
		return "Mission(9)"
	case ModeSkipToMission:
		return "SkipToMission(11)"
	case ModeScenarioLoad:
		return "ScenarioLoad(12)"
	case ModeNextMissionHop:
		return "NextMissionHop(13)"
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

// Request is the deferred setter 0x4D7E70 (sys+0x3C = next); it is applied at
// the top of the next frame via ApplyPending (doc 01 §8.1, doc 07 §4). Only
// {14,15,1,3,9,12} are ever passed to it in the original.
func (f *ModeFSM) Request(next Mode) {
	f.pending = next
	f.hasPending = true
}

// ApplyPending applies the queued request at the top of the frame, before
// render: if requested != current, run switchTo (0x499960 -> 0x499540). A
// request equal to the current mode is dropped. Returns true on a change.
func (f *ModeFSM) ApplyPending() bool {
	if !f.hasPending {
		return false
	}
	next := f.pending
	f.hasPending = false
	if next == f.current {
		return false
	}
	f.switchTo(next)
	return true
}

// SwitchNow is the immediate switch (direct 0x499540 call, e.g. 0x720CA0 ->
// mode 13, 0x751750 -> mode 12). Unlike ApplyPending it re-runs exit(cur) and
// enter(new) even when new == current, and it also cancels any queued request
// that equals new (the original sets +0x3C = new).
func (f *ModeFSM) SwitchNow(next Mode) {
	f.switchTo(next)
}

// switchTo mirrors 0x499540: exit(old); if old != new {prev=old; cur=new};
// pending=new; enter(new). Enter runs even when new == old [C g2 Q1.1].
func (f *ModeFSM) switchTo(next Mode) {
	old := f.current
	if h, ok := f.handlers[old]; ok && h != nil {
		h.Exit(next)
	}
	if old != next {
		f.previous = old
		f.current = next
	}
	f.pending = next
	f.hasPending = false
	if h, ok := f.handlers[next]; ok && h != nil {
		h.Enter(old)
	}
}

// Handler returns the registered ModeHandler for the current mode, or nil.
func (f *ModeFSM) Handler() ModeHandler {
	return f.handlers[f.current]
}
