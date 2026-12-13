package engine

import (
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/ui"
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

// World is the BaseHost state with the UI formatter attached: the script
// format_string calls the same 0x5A31E0 as the UI (0x65E060, i65 9 [C]).
func (h *WorldHost) World() *gscript.WorldState {
	w := h.BaseHost.World()
	if w.Format == nil {
		w.Format = ui.Format
	}
	return w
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
