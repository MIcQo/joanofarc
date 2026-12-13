package engine

import (
	gscript "joanofarc/internal/gameplay/script"
)

// WorldHost is the engine side of the scenario/world script built-ins
// (internal/gameplay/script/builtins_world.go): it owns the script-visible
// WorldState (objectives, dialogs, camera/UI requests, economy, timers) and
// drives the script clock, from which the cut-scene, dialog, buy, brief, title
// and letter WAIT predicates settle deterministically.
//
// Embed it in the engine's script host; Host methods the unit/world systems
// implement override the BaseHost defaults it provides.
type WorldHost struct {
	gscript.BaseHost
}

// NewWorldHost returns a host with an empty world state at battle time 0.
func NewWorldHost() *WorldHost {
	h := &WorldHost{}
	h.World()
	return h
}

// State is the script-visible world state, for the subsystems that consume it
// (dialog UI, camera, audio, HUD, economy).
func (h *WorldHost) State() *gscript.WorldState { return h.World() }

// Advance moves the script clock (0xA500BA) by dt ms and advances the three
// scenario count timers. Call it once per battle tick before the script step.
func (h *WorldHost) Advance(dtMs int) {
	h.BaseHost.CutsceneActive() // settle ctl+0x744 at the update's start for the count-timer gate
	h.Now += int64(dtMs)
	h.World().AdvanceTimers(dtMs)
}

// RegisterFacility makes search_facility_by_name resolve name to recno.
func (h *WorldHost) RegisterFacility(name string, recno int) {
	h.World().Names[name] = recno
}
