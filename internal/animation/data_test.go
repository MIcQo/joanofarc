package animation

import (
	"math"
	"os"
	"sort"
	"strings"
	"testing"

	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

func dataAssets(t *testing.T) (*Assets, *resources.UnitCatalogue) {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set; skipping T1 animation data test")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	std, err := resources.LoadSTDSet(fsys)
	if err != nil {
		t.Fatal(err)
	}
	scripts, err := resources.LoadAnimScripts(fsys)
	if err != nil {
		t.Fatal(err)
	}
	units, err := resources.LoadUnits(fsys)
	if err != nil {
		t.Fatal(err)
	}
	return NewAssets(fsys, std, scripts), units
}

// skinSpread measures how well a pose explains a mesh's bind data: for each
// vertex with several influences, the largest distance between the
// per-influence model-space positions Mᵢ·pᵢ (0 when they agree exactly).
func skinSpread(m *resources.AM1, pose []Affine) (median float64, n int) {
	var errs []float64
	for _, o := range m.Objects {
		for _, v := range o.Vertices {
			if len(v.Influences) < 2 {
				continue
			}
			p0 := pose[v.Influences[0].Bone].Apply(v.Influences[0].Position)
			worst := 0.0
			for _, in := range v.Influences[1:] {
				p := pose[in.Bone].Apply(in.Position)
				d := math.Sqrt(float64((p[0]-p0[0])*(p[0]-p0[0]) + (p[1]-p0[1])*(p[1]-p0[1]) + (p[2]-p0[2])*(p[2]-p0[2])))
				worst = math.Max(worst, d)
			}
			errs = append(errs, worst)
		}
	}
	if len(errs) == 0 {
		return 0, 0
	}
	sort.Float64s(errs)
	return errs[len(errs)/2], len(errs)
}

// TestJoanConvention pins the S05 §3a conventions on Joan: model-space keys,
// column vectors. At the first key of her library the influences of every
// multi-influence vertex land on the same point (Joan is ~78 units tall).
func TestJoanConvention(t *testing.T) {
	assets, units := dataAssets(t)
	joan, ok := units.ByCode("JOAN_OF_ARC")
	if !ok {
		t.Fatal("JOAN_OF_ARC not in unit.res")
	}
	ch, err := assets.LoadCharacter(joan, "Joan_of_Arc.am1")
	if err != nil {
		t.Fatal(err)
	}
	lib, err := assets.Library("joan_of_arc")
	if err != nil {
		t.Fatal(err)
	}
	pose := make([]Affine, ch.Rig.Bones())
	ch.Rig.SampleClip(lib, lib.Clips[0], 0, pose)
	med, n := skinSpread(ch.Model.Mesh, pose)
	t.Logf("Joan: %d multi-influence vertices, median spread %.6f units", n, med)
	if n == 0 || med > 0.01 {
		t.Fatalf("median spread %.4f: keys are not model-space column-vector transforms", med)
	}
	// Composing the keys through the hierarchy (local keys) must be far worse.
	local := make([]Affine, len(pose))
	for i := range pose {
		if p := ch.Rig.Skeleton.Parents[i]; p >= 0 {
			local[i] = local[p].Mul(&pose[i])
		} else {
			local[i] = pose[i]
		}
	}
	if lmed, _ := skinSpread(ch.Model.Mesh, local); lmed < 1 {
		t.Fatalf("hierarchy-composed keys also fit (median %.4f); convention test is not discriminating", lmed)
	}
}

// TestLibrariesSampleKeysExactly is the M5 acceptance "sampled bone matrices
// equal reference keys at key times", over every library an action table uses.
func TestLibrariesSampleKeysExactly(t *testing.T) {
	assets, _ := dataAssets(t)
	libs := map[string]bool{}
	for _, rows := range assets.STD.ActionTables {
		for _, r := range rows {
			if f := strings.ToLower(strings.TrimSpace(r.UpperFile)); f != "" {
				libs[f] = true
			}
		}
	}
	checked, keys, missing := 0, 0, []string{}
	for name := range libs {
		lib, err := assets.Library(name)
		if err != nil {
			missing = append(missing, name)
			continue
		}
		checked++
		for b, tr := range lib.Tracks {
			for k, tm := range tr.Times {
				if k+1 < len(tr.Times) && tr.Times[k+1] == tm {
					continue // duplicated time: the later key is sampled
				}
				keys++
				if got := lib.SampleBone(b, tm); got != tr.Keys[k] {
					t.Fatalf("%s bone %d key %d at %v ms: sampled %v != key %v", name, b, k, tm, got, tr.Keys[k])
				}
			}
		}
	}
	sort.Strings(missing)
	t.Logf("%d libraries referenced by action tables, %d checked (%d keys), missing: %v", len(libs), checked, keys, missing)
	if checked == 0 {
		t.Fatal("no library checked")
	}
}

// TestAllUnitsResolve loads every unit.res character: mesh, rig, action set,
// clip and hit-script resolution, and rig ↔ library bone binding. It reports
// what does not resolve; it fails only on load errors of the unit's own model
// and on libraries that leave skinned mesh bones unbound.
func TestAllUnitsResolve(t *testing.T) {
	assets, units := dataAssets(t)
	var loaded, actions, problems int
	var spreads []float64
	unboundLibs := map[string]bool{}
	problemSamples := map[string]bool{}
	for _, u := range units.Units {
		if u.Model == "" || strings.EqualFold(u.Model, "none") {
			continue
		}
		ch, err := assets.LoadCharacter(u, "")
		if err != nil {
			t.Errorf("unit %s: %v", u.Code, err)
			continue
		}
		loaded++
		for _, p := range ch.Problems {
			problems++
			if len(problemSamples) < 12 {
				problemSamples[p.Error()] = true
			}
		}
		if ch.Actions == nil {
			continue
		}
		actions += len(ch.Actions.Actions)
		used := usedBones(ch.Model.Mesh)
		for _, lib := range ch.Actions.Libraries() {
			for _, b := range ch.Rig.Unbound(lib) {
				if used[b] {
					unboundLibs[u.Code+"→"+lib.Name+": "+ch.Rig.Skeleton.Names[b]] = true
				}
			}
		}
		if libs := ch.Actions.Libraries(); len(libs) > 0 && len(libs[0].Clips) > 0 {
			pose := make([]Affine, ch.Rig.Bones())
			ch.Rig.SampleClip(libs[0], libs[0].Clips[0], 0, pose)
			if med, n := skinSpread(ch.Model.Mesh, pose); n > 0 {
				spreads = append(spreads, med)
			}
		}
	}
	sort.Float64s(spreads)
	t.Logf("%d characters loaded, %d actions, %d unresolved rows; e.g. %v", loaded, actions, problems, keys(problemSamples))
	if len(spreads) > 0 {
		t.Logf("first-key skin spread over %d characters: median %.4f, max %.4f units", len(spreads), spreads[len(spreads)/2], spreads[len(spreads)-1])
	}
	if len(unboundLibs) > 0 {
		t.Errorf("skinned bones without a track: %v", keys(unboundLibs))
	}
	if loaded < 100 {
		t.Errorf("only %d characters loaded", loaded)
	}
}

func usedBones(m *resources.AM1) map[int]bool {
	used := map[int]bool{}
	for _, o := range m.Objects {
		for _, v := range o.Vertices {
			for _, in := range v.Influences {
				if in.Weight > 0 {
					used[int(in.Bone)] = true
				}
			}
		}
	}
	return used
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// TestJoanHitScripts checks that Joan's attack rows resolve to the animscr.res
// values of doc 04 §10b and fire their events at those times.
func TestJoanHitScripts(t *testing.T) {
	assets, _ := dataAssets(t)
	set, _, err := assets.ActionSet("JOAN_OF_ARC")
	if err != nil {
		t.Fatal(err)
	}
	a, ok := set.Find(ActionKey{Position: "STAND", Movement: "ATTACK", Combo: "A"})
	if !ok || !a.HasClip || a.Hit == nil {
		t.Fatalf("JOAN STAND/ATTACK/A = %+v", a)
	}
	h := a.Hit
	if h.StartTime != 267 || h.EndTime != 500 || h.Range != 74 || h.StartForceTime != 167 ||
		h.StartHorizontalAngle != -50 || h.EndHorizontalAngle != 30 || h.AttackForce != 3000 || len(h.Emitters) != 6 {
		t.Fatalf("JOAN_ATK_A = %+v", h.AnimScript)
	}
	if a.BlendMs() != 10 || !strings.EqualFold(a.Clip.Name, "F_ATKA") {
		t.Fatalf("blend %d clip %q", a.BlendMs(), a.Clip.Name)
	}
	t.Logf("F_ATKA: %d ms, events %+v", a.DurationMs(), a.Events())
}
