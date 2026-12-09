package animation

import (
	"fmt"
	"strings"
	"sync"

	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

// Assets loads and caches clip libraries and resolves characters from the
// install: unit.res Model (the .AM1) + Animation (an ANIMATE code → action
// table) → UPPERFILE libraries and animscr.res hit scripts.
type Assets struct {
	FS      *vfs.FS
	STD     *resources.STDSet
	Scripts *resources.AnimScriptCatalogue

	mu   sync.Mutex
	libs map[string]libEntry
}

type libEntry struct {
	lib *Library
	err error
}

// NewAssets creates an asset loader. std and scripts may be nil (no action
// tables / no hit scripts).
func NewAssets(fsys *vfs.FS, std *resources.STDSet, scripts *resources.AnimScriptCatalogue) *Assets {
	return &Assets{FS: fsys, STD: std, Scripts: scripts, libs: map[string]libEntry{}}
}

// Library loads (once) the clip library named by an UPPERFILE value.
func (a *Assets) Library(name string) (*Library, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	a.mu.Lock()
	defer a.mu.Unlock()
	if e, ok := a.libs[key]; ok {
		return e.lib, e.err
	}
	var e libEntry
	cl, err := resources.LoadClipLibrary(a.FS, name)
	if err == nil {
		e.lib, e.err = NewLibrary(name, cl)
	} else {
		e.err = err
	}
	a.libs[key] = e
	return e.lib, e.err
}

// ActionSet resolves an ANIMATE code (or action table name). Problems with
// individual rows are returned alongside the set.
func (a *Assets) ActionSet(code string) (*ActionSet, []error, error) {
	if a.STD == nil {
		return nil, nil, fmt.Errorf("animation: no STD.SET loaded")
	}
	rows, ok := a.STD.ActionTableByCode(code)
	if !ok {
		return nil, nil, fmt.Errorf("animation: action table %q not found in STD.SET", code)
	}
	set, problems := NewActionSet(code, rows, a.Library, a.Scripts)
	return set, problems, nil
}

// Character is a skinned unit ready to animate.
type Character struct {
	Model   *resources.SkinnedModel
	Rig     *Rig
	Actions *ActionSet
	// Problems lists action rows whose clip or hit script did not resolve.
	Problems []error
}

// LoadCharacter loads a unit's mesh, rig and action set. modelOverride,
// when set, replaces the unit's Model (e.g. one of its ModelLevels).
func (a *Assets) LoadCharacter(unit resources.UnitDef, modelOverride string) (*Character, error) {
	model := unit.Model
	if modelOverride != "" {
		model = modelOverride
	}
	m, err := resources.LoadSkinnedModel(a.FS, model)
	if err != nil {
		return nil, fmt.Errorf("animation: unit %s: %w", unit.Code, err)
	}
	var skel *Skeleton
	if m.Skeleton != nil {
		skel = NewSkeleton(m.Skeleton)
	}
	ch := &Character{Model: m, Rig: NewRig(skel, m.Mesh.Bones)}
	if unit.ActionTable != "" && a.STD != nil {
		set, problems, err := a.ActionSet(unit.ActionTable)
		if err != nil {
			return nil, fmt.Errorf("animation: unit %s: %w", unit.Code, err)
		}
		ch.Actions, ch.Problems = set, problems
	}
	return ch, nil
}
