package engine

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"testing"

	"joanofarc/internal/resources/vfs"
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
	// Scripts are independent worlds: run them concurrently, then judge in order.
	type pair struct{ a, b ScriptReport }
	var reps []ScriptReport
	for _, opts := range []PlaythroughOptions{
		{Minutes: minutes, Seed: 1}, {Minutes: oracleMinutes, Seed: 1, Oracle: true}, {Minutes: minutes, Seed: 1, ForceWin: true},
	} {
		runs := make([]pair, len(scripts))
		var wg sync.WaitGroup
		sem := make(chan struct{}, runtime.NumCPU())
		for i, sp := range scripts {
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				runs[i] = pair{RunScriptPlaythrough(fsys, sp, opts), RunScriptPlaythrough(fsys, sp, opts)}
			}()
		}
		wg.Wait()
		for i, sp := range scripts {
			a, b := runs[i].a, runs[i].b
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
			for _, name := range []string{"start_cut_scene_2", "end_cut_scene_2", "is_cut_scene_status_black_screen", "del_unit"} {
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
