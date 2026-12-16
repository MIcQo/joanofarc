package engine

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/world"
)

// TestScenarioScriptPlaythrough runs every shipped scenario script through the
// script-driven population path on the synthetic clock, twice with the same
// seed. It fails on VM errors, panics and nondeterminism only; the coverage
// report (missing built-ins, unreached end conditions) is written to
// $JOA_SCRIPT_REPORT, or the test temp dir, and logged. JOA_SCRIPT_MINUTES
// overrides the 10 simulated minutes per script. Each script runs unaided and
// with the oracle (hero visits places, hostile units die) and with the primary
// goals forced to WIN halfway (exercises the driver's win path). No built-in
// call of any of the 35 scripts may reach the unimplemented path (no handler,
// or a host without the system the handler needs): the M8b acceptance bar.
func TestScenarioScriptPlaythrough(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	scripts := ListScenarioScripts(fsys)
	if len(scripts) != 35 {
		t.Fatalf("found %d scenario scripts, want 35", len(scripts))
	}
	// The plain and force runs reach every built-in, end-condition state and
	// per-script distinct call count of a 10-minute run within 3 simulated
	// minutes (coverage reports compared); the oracle run keeps 10, where it
	// still reaches more (S2L1, S4L1, S5L1, S6L1 differ at 5).
	minutes, oracleMinutes := 3, 10
	if v, err := strconv.Atoi(os.Getenv("JOA_SCRIPT_MINUTES")); err == nil && v > 0 {
		minutes, oracleMinutes = v, v
	}
	if miss := UnregisteredBuiltins(); len(miss) != 0 {
		t.Errorf("%d built-ins have no handler: %v", len(miss), miss)
	}
	// Preload the 8 campaign worlds once: RunScriptPlaythrough only reads them.
	type missionWorld struct {
		w *world.World
		n int
	}
	worldByScript := make(map[string]missionWorld, 8)
	for n := 1; n <= 8; n++ {
		if mw, err := world.LoadMission(fsys, n); err == nil && mw.Step != nil {
			key := strings.ToLower(resources.ScriptBaseName(mw.Step.ScriptFileName))
			if _, exists := worldByScript[key]; !exists {
				worldByScript[key] = missionWorld{w: mw, n: n}
			}
		}
	}
	// Scripts are independent worlds: flatten all mode × script × determinism
	// pairs into one worker pool (heaviest oracle runs first) so no straggler
	// script leaves the remaining cores idle, then judge in deterministic order.
	modes := []PlaythroughOptions{
		{Minutes: minutes, Seed: 1},
		{Minutes: oracleMinutes, Seed: 1, Oracle: true},
		{Minutes: minutes, Seed: 1, ForceWin: true},
	}
	type pair struct{ a, b ScriptReport }
	results := make([][]pair, len(modes))
	for m := range modes {
		results[m] = make([]pair, len(scripts))
	}
	type job struct {
		mode   int
		script int
		second bool
	}
	// Schedule oracle (index 1) first so the longest 10-minute runs start immediately.
	jobs := make(chan job, len(modes)*len(scripts)*2)
	for _, m := range []int{1, 0, 2} {
		for i := range scripts {
			jobs <- job{mode: m, script: i, second: false}
			jobs <- job{mode: m, script: i, second: true}
		}
	}
	close(jobs)
	var wg sync.WaitGroup
	workers := runtime.NumCPU()
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				sp := scripts[j.script]
				base := resources.ScriptBaseName(sp)
				mw := worldByScript[strings.ToLower(strings.SplitN(base, "_", 2)[0])]
				rep := runScriptPlaythrough(fsys, sp, mw.w, mw.n, modes[j.mode])
				if j.second {
					results[j.mode][j.script].b = rep
				} else {
					results[j.mode][j.script].a = rep
				}
			}
		}()
	}
	wg.Wait()
	var reps []ScriptReport
	for m, opts := range modes {
		for i, sp := range scripts {
			a, b := results[m][i].a, results[m][i].b
			if a.Err != "" || a.Panic != "" {
				t.Errorf("%s (%s): error %q panic %q", sp, opts.Mode(), a.Err, a.Panic)
			}
			if len(a.Unimpl) != 0 {
				t.Errorf("%s (%s): built-ins hit the unimplemented path: %v", sp, opts.Mode(), a.Unimpl)
			}
			if a.Digest != b.Digest || a.Ticks != b.Ticks {
				t.Errorf("%s (%s): nondeterministic: %s/%d vs %s/%d", sp, opts.Mode(), a.Digest, a.Ticks, b.Digest, b.Ticks)
			}
			reps = append(reps, a)
		}
	}
	checkS7L1(t, reps)
	for _, mode := range []string{"plain", "oracle", "force"} {
		reached, total := 0, 0
		for _, r := range reps {
			if r.Mode == mode {
				total++
				if r.EndReached() {
					reached++
				}
			}
		}
		t.Logf("mode=%s end conditions reached: %d/%d scripts", mode, reached, total)
	}
	out := os.Getenv("JOA_SCRIPT_REPORT")
	if out == "" {
		out = filepath.Join(t.TempDir(), "script-coverage.txt")
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	WriteScriptCoverage(f, reps, UnregisteredInScripts(fsys, scripts))
	t.Logf("coverage report: %s", out)
}

// checkS7L1: with the .uni pass seeding the map units and the wipe black hold
// of the cut scene (state 7) modelled, S7L1 no longer stalls on its
// WAIT{ is_cut_scene_status_black_screen } after end_cut_scene_2(0,1): the
// entry script runs through its cut scenes (millions of calls instead of the
// ~1.8k it made before) and passes the del_unit / change_camera steps hidden
// behind the black frame.
func checkS7L1(t *testing.T, reps []ScriptReport) {
	t.Helper()
	found := false
	for _, r := range reps {
		if r.Script != "script/scenario/S7L1.sce" {
			continue
		}
		found = true
		if n := sum(r.Calls); r.Mode == "plain" && n < 100000 {
			t.Errorf("%s (%s): only %d built-in calls, the script is stalled", r.Script, r.Mode, n)
		}
		if r.Mode == "plain" {
			// Opening cutscene uses start_cut_scene -> end_cut_scene_2 ->
			// is_cut_scene_status_black_screen -> del_unit. (start_cut_scene_2
			// previously fired in plain mode only because CP1252 mismatch left
			// orleans_recno == 0 and triggered his wounded-retreat cutscene.)
			for _, name := range []string{"start_cut_scene", "end_cut_scene_2", "is_cut_scene_status_black_screen", "del_unit"} {
				if r.Calls[name] == 0 {
					t.Errorf("%s never called %s", r.Script, name)
				}
			}
		}
		if r.Mode == "force" && !r.EndReached() {
			t.Errorf("%s (force): the win path did not run", r.Script)
		}
	}
	if !found {
		t.Error("S7L1.sce not in the report")
	}
}
