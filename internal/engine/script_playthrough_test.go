package engine

import (
	"os"
	"path/filepath"
	"strconv"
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
	minutes := 10
	if v, err := strconv.Atoi(os.Getenv("JOA_SCRIPT_MINUTES")); err == nil && v > 0 {
		minutes = v
	}
	if miss := UnregisteredBuiltins(); len(miss) != 0 {
		t.Errorf("%d built-ins have no handler: %v", len(miss), miss)
	}
	var reps []ScriptReport
	for _, opts := range []PlaythroughOptions{
		{Minutes: minutes, Seed: 1}, {Minutes: minutes, Seed: 1, Oracle: true}, {Minutes: minutes, Seed: 1, ForceWin: true},
	} {
		for _, sp := range scripts {
			a := RunScriptPlaythrough(fsys, sp, opts)
			b := RunScriptPlaythrough(fsys, sp, opts)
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
