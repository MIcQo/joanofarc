package engine

import (
	"os"
	"path"
	"strings"
	"testing"

	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

// TestMission1ObjectsDrawable: every object placed on mission 1's stage is
// drawn: baked from its .pro model, drawn live as a structure (not removed)
// or drawn live as a skinned object (tents).
func TestMission1ObjectsDrawable(t *testing.T) {
	t.Parallel()
	eng, _ := bootPlay(t, 1, true)
	pv := eng.preview
	ss, wo := pv.stage, pv.objs
	set, _ := wo.structureSet()
	live := map[int]bool{}
	for i := range ss.Stage.Props {
		if wo.structProps[i] {
			live[i] = true
		}
	}
	for _, d := range wo.props {
		for i, p := range ss.Stage.Props {
			if p == d.prop {
				live[i] = true
			}
		}
	}
	for _, d := range wo.structs {
		if d.s.Removed || len(d.s.Views(set.Clock, nil)) == 0 {
			t.Errorf("structure %q at %v not drawn", d.s.Name, d.s.Pos)
		}
		for _, v := range d.s.Views(set.Clock, nil) {
			if wo.model(v.Model, d.s.Proto.Dir) == nil {
				t.Errorf("structure %q model %s not loaded", d.s.Name, v.Model)
			}
		}
	}
	if ss.PropsMissing != 0 {
		t.Errorf("%d object models missing from the bake", ss.PropsMissing)
	}
	isBaked := func(p resources.StageProp) bool {
		for _, sec := range ss.Scene.Sectors {
			for _, pl := range sec.Planes {
				if pl.HasBounds && strings.EqualFold(pl.Name, p.ObjectName) &&
					absf((pl.Min[0]+pl.Max[0])/2-p.X) < 1 && absf((pl.Min[1]+pl.Max[1])/2-p.Y) < 1 {
					return true
				}
			}
		}
		return false
	}
	baked, missing := 0, 0
	for i, p := range ss.Stage.Props {
		if live[i] {
			if isBaked(p) {
				t.Errorf("object %s%s drawn live and baked", p.Path, p.ObjectFile)
			}
			continue
		}
		if isBaked(p) {
			baked++
			continue
		}
		missing++
		t.Errorf("object %s%s at %.0f,%.0f not drawn", p.Path, p.ObjectFile, p.X, p.Y)
	}
	t.Logf("mission 1: %d objects, %d baked, %d structures, %d skinned, %d missing",
		len(ss.Stage.Props), baked, len(wo.structs), len(wo.props), missing)
	if len(wo.props) == 0 {
		t.Error("no skinned stage objects (tents) drawn")
	}
}

// TestAllMissionObjectsResolve: on every stage of every mission each placed
// object has a type whose model file exists (what the bake and the live
// drawer load).
func TestAllMissionObjectsResolve(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fs, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	types, err := loadObjectTypes(fs)
	if err != nil {
		t.Fatal(err)
	}
	loaded := map[string]bool{}
	for _, e := range fs.Glob(".stg") {
		if !strings.HasPrefix(strings.ToLower(e.RelPath), "map/scenario") {
			continue
		}
		stg, err := resources.LoadSTG(fs, e.RelPath)
		if err != nil || stg == nil {
			continue
		}
		smo, am1, bad := 0, 0, 0
		for _, p := range stg.Props {
			f, d := propModelOf(types, p)
			k := strings.ToLower(d + "|" + f)
			ok, seen := loaded[k]
			if !seen {
				if strings.EqualFold(path.Ext(f), ".am1") {
					_, err = resources.LoadSkinnedModel(fs, f, d)
				} else {
					_, _, err = resources.LoadSMO(fs, f, d)
				}
				ok = f != "" && err == nil
				loaded[k] = ok
			}
			if !ok {
				bad++
				t.Errorf("%s: %s%s has no loadable model", e.RelPath, p.Path, p.ObjectFile)
				continue
			}
			if strings.EqualFold(path.Ext(f), ".am1") {
				am1++
			} else {
				smo++
			}
		}
		t.Logf("%s: %d objects, %d rigid, %d skinned, %d unresolved", e.RelPath, len(stg.Props), smo, am1, bad)
	}
}
