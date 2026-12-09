package script

import (
	"fmt"
	"strings"

	fscript "joanofarc/internal/format/script"
)

// Load parses the script at path (e.g. "script/scenario/S1L1.sce") with
// SCRIPT() includes resolved through open.
func Load(path string, open fscript.Opener) (*fscript.Script, error) {
	src, err := open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return fscript.Parse(src, path, open)
}

// Driver is the per-tick driver (0x471620's script step): it runs the VM
// unless the mission is paused or in a state that blocks scripts, and it can
// re-parse (Reload) after a load or a step change.
type Driver struct {
	VM *VM
	// Paused reports the gate `DAT_00A500C2 == 5 || DAT_00A59298 == 2`
	// (mode/state bytes whose meaning the engine supplies); nil = never.
	Paused func() bool
}

// Tick runs one script pass when not gated and reports whether it ran.
func (d *Driver) Tick() bool {
	if d.VM == nil || (d.Paused != nil && d.Paused()) {
		return false
	}
	d.VM.Tick()
	return true
}

// ScenarioPath is the script path for a scenario step's script name.
func ScenarioPath(name string) string {
	if !strings.HasSuffix(strings.ToLower(name), ".sce") {
		name += ".sce"
	}
	return "script/scenario/" + name
}
