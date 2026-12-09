package script

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"joanofarc/internal/ai"
	fscript "joanofarc/internal/format/script"
)

// fakeHost records host calls and serves canned answers.
type fakeHost struct {
	BaseHost
	log      []string
	nextUnit int
	byCode   map[string]int
	orderEnd int64 // OrderDone is true once Clock >= orderEnd
}

func (h *fakeHost) rec(f string, a ...any) { h.log = append(h.log, fmt.Sprintf(f, a...)) }
func (h *fakeHost) LoadUnit(code, nation string) int {
	h.rec("LoadUnit %s %s", code, nation)
	return 0 // not in a saved game: the script then calls add_unit
}
func (h *fakeHost) AddUnit(code, nation string) int {
	h.nextUnit++
	h.rec("AddUnit %s %s -> %d", code, nation, h.nextUnit)
	return h.nextUnit
}
func (h *fakeHost) SetUnitPos(u int, x, y, z float64) {
	h.rec("SetUnitPos %d %g %g %g", u, float32(x), float32(y), float32(z))
}
func (h *fakeHost) SetUnitDir(u int, d float64) { h.rec("SetUnitDir %d %g", u, d) }
func (h *fakeHost) GiveTask(u, task int, p [5]int, team bool) {
	h.rec("GiveTask %d task=%d %v team=%v", u, task, p, team)
}
func (h *fakeHost) GiveOrder(u, o int, p [7]int)  { h.rec("GiveOrder %d order=%d %v", u, o, p) }
func (h *fakeHost) OrderDone(u, o int) bool       { return h.Now >= h.orderEnd }
func (h *fakeHost) SearchUnitByCode(c string) int { return h.byCode[c] }
func (h *fakeHost) SetUnitMode(u int, m ai.Mode)  { h.rec("SetUnitMode %d %d", u, m) }
func (h *fakeHost) SetUnitAttackBehaviour(u int, b string) {
	h.rec("SetUnitAttackBehaviour %d %s", u, b)
}
func (h *fakeHost) SearchForUnit(u int, f string, r int) int {
	h.rec("Search %d %s %d", u, f, r)
	return 7
}
func (h *fakeHost) UnitRange(u, k int) int    { return 100*u + k }
func (h *fakeHost) CurrTaskPara(u, n int) int { return 10*u + n }

func parse(t *testing.T, src string, files map[string]string) *fscript.Script {
	t.Helper()
	open := func(p string) ([]byte, error) {
		if s, ok := files[p]; ok {
			return []byte(s), nil
		}
		return nil, os.ErrNotExist
	}
	sc, err := fscript.Parse([]byte(src), "t", open)
	if err != nil {
		t.Fatal(err)
	}
	return sc
}

// counters replaces random_number with a function that counts calls and
// returns its argument, so operand evaluation can be observed.
func counters() (Registry, Predicates, *int) {
	n := 0
	r, p := Core()
	r.reg("random_number", func(c *Ctx, a Args) (Value, error) { n++; return a[0], nil })
	return r, p, &n
}

func TestExpressionSemantics(t *testing.T) {
	cases := []struct {
		expr  string
		want  Value
		calls int // random_number calls made
	}{
		{"7 / 2", Float(3.5), 0},
		{"6 / 3", Float(2), 0},
		{"1 + 2 * 3", Int(7), 0},
		{"10 - 4 - 3", Int(3), 0},
		{"2 ^ 3 ^ 2", Int(64), 0}, // left associative
		{"2 ^ 3 * 2", Int(16), 0},
		{"2.0 ^ 2.0 * 3.0", Float(12), 0},
		{"1 + 0.5", Float(1.5), 0},
		{"3 < 4", Int(1), 0},
		{"3 < 4 == 1", Int(1), 0},
		{`"abc" == "abc"`, Int(1), 0},
		{`"abc" < "abd"`, Int(1), 0},
		{"-3 + 5", Int(2), 0},
		{"!0 + !5", Int(1), 0},
		{"1.5 == 1.5", Int(1), 0},
		{"2 == 2.0", Int(1), 0},
		// && short-circuits inside math expressions, || never does
		{`0 && FUNC("random_number", 1)`, Int(0), 0},
		{`1 && FUNC("random_number", 1)`, Int(1), 1},
		{`1 || FUNC("random_number", 1)`, Int(1), 1},
		{`0 || FUNC("random_number", 0)`, Int(0), 1},
		{`FUNC("random_number", 0) && FUNC("random_number", 1) || FUNC("random_number", 1)`, Int(1), 2},
	}
	for _, tc := range cases {
		reg, preds, _ := counters()
		got := evalProbe(t, tc.expr, reg, preds)
		if got.T != tc.want.T || got.I != tc.want.I || got.F != tc.want.F {
			t.Errorf("%s: got %v want %v", tc.expr, got, tc.want)
		}
		reg2, preds2, n2 := counters()
		evalProbe(t, tc.expr, reg2, preds2)
		if *n2 != tc.calls {
			t.Errorf("%s: %d built-in calls, want %d", tc.expr, *n2, tc.calls)
		}
	}
}

// evalProbe evaluates expr by running `{ FLOAT/INT ... }` and capturing it
// through a probe built-in (random_number replaced is already used, so use
// get_scenario_stage as the sink).
func evalProbe(t *testing.T, expr string, reg Registry, preds Predicates) Value {
	t.Helper()
	var got Value
	reg.reg("set_scenario_stage", func(c *Ctx, a Args) (Value, error) { got = a[0]; return Int(0), nil })
	vm := New(parse(t, `{ FUNC("set_scenario_stage", `+expr+`) }`, nil), Config{Host: &fakeHost{}, Funcs: reg, Preds: preds})
	vm.Tick()
	if vm.Err != nil {
		t.Fatalf("%s: %v", expr, vm.Err)
	}
	return got
}

func TestConditionNoShortCircuit(t *testing.T) {
	// Condition level: (a) && b evaluates both operands.
	reg, preds, n := counters()
	vm := New(parse(t, `{ INT x if ((0) && FUNC("random_number", 1)) { x = 1 } else { x = 2 } }`, nil), Config{Host: &fakeHost{}, Funcs: reg, Preds: preds})
	vm.Tick()
	if v, _ := vm.Var("x"); v.I != 2 || *n != 1 {
		t.Fatalf("x=%v calls=%d (condition-level && must evaluate both operands)", v, *n)
	}
	// Math level: 0 && call short-circuits.
	reg, preds, n = counters()
	vm = New(parse(t, `{ INT x if (0 && FUNC("random_number", 1)) { x = 1 } else { x = 2 } }`, nil), Config{Host: &fakeHost{}, Funcs: reg, Preds: preds})
	vm.Tick()
	if v, _ := vm.Var("x"); v.I != 2 || *n != 0 {
		t.Fatalf("x=%v calls=%d", v, *n)
	}
}

func TestWaitContinuationsAcrossTicks(t *testing.T) {
	h := &fakeHost{}
	kicks := 0
	reg, preds := Core()
	reg.reg("random_number", func(c *Ctx, a Args) (Value, error) { kicks++; return Int(0), nil })
	vm := New(parse(t, `{
		INT before INT after
		before = before + 1
		WAIT { FUNC("pause_script", 100) FUNC("random_number", 1) }
		after = after + 1
	}`, nil), Config{Host: h, Funcs: reg, Preds: preds})
	vals := func() (int, int) {
		b, _ := vm.Var("before")
		a, _ := vm.Var("after")
		return b.I, a.I
	}
	vm.Tick() // enters WAIT: kick off, blocked until the deadline passes
	if b, a := vals(); b != 1 || a != 0 || kicks != 1 || vm.PauseDeadline() != 100 {
		t.Fatalf("tick1 before=%d after=%d kicks=%d deadline=%d", b, a, kicks, vm.PauseDeadline())
	}
	for _, now := range []int64{33, 66, 100} { // strictly greater needed: 100 is not enough
		h.Now = now
		vm.Tick()
		if b, a := vals(); b != 1 || a != 0 || kicks != 1 {
			t.Fatalf("now=%d before=%d after=%d kicks=%d (the body must not be re-run and the WAIT must resume)", now, b, a, kicks)
		}
	}
	h.Now = 101
	vm.Tick() // WAIT completes, the pass finishes, the root restarts next tick
	if b, a := vals(); b != 1 || a != 1 {
		t.Fatalf("after wake before=%d after=%d", b, a)
	}
	vm.Tick() // second pass: new kick-off
	if b, _ := vals(); b != 2 || kicks != 2 {
		t.Fatalf("second pass before=%d kicks=%d", b, kicks)
	}
}

func TestIfResumesWithoutReevaluatingCondition(t *testing.T) {
	h := &fakeHost{}
	reg, preds := Core()
	conds := 0
	reg.reg("random_number", func(c *Ctx, a Args) (Value, error) { conds++; return Int(1), nil })
	vm := New(parse(t, `{
		INT n
		if (FUNC("random_number", 1)) {
			WAIT { FUNC("pause_script", 50) }
			n = n + 1
		}
	}`, nil), Config{Host: h, Funcs: reg, Preds: preds})
	vm.Tick()
	h.Now = 10
	vm.Tick()
	h.Now = 51
	vm.Tick()
	if v, _ := vm.Var("n"); v.I != 1 || conds != 1 {
		t.Fatalf("n=%v conds=%d", v, conds)
	}
}

func TestExitAndInit(t *testing.T) {
	h := &fakeHost{}
	reg, preds := Core()
	var seq []int
	reg.reg("random_number", func(c *Ctx, a Args) (Value, error) { seq = append(seq, a.Int(0)); return Int(0), nil })
	vm := New(parse(t, `{
		init { FUNC("random_number", 1) }
		FUNC("random_number", 2)
		if (1) { FUNC("random_number", 3) exit }
		FUNC("random_number", 4)
	}`, nil), Config{Host: h, Funcs: reg, Preds: preds})
	vm.Tick()
	vm.Tick()
	if want := []int{1, 2, 3, 2, 3}; !reflect.DeepEqual(seq, want) {
		t.Fatalf("seq %v want %v (init once; exit restarts the root next tick)", seq, want)
	}
	// After a (re)load init{} runs again.
	seq = nil
	vm.Reload()
	vm.Tick()
	if want := []int{1, 2, 3}; !reflect.DeepEqual(seq, want) {
		t.Fatalf("after reload %v want %v", seq, want)
	}
}

func TestExitInsideIncludeEndsOnlyIncludePass(t *testing.T) {
	reg, preds := Core()
	var seq []int
	reg.reg("random_number", func(c *Ctx, a Args) (Value, error) { seq = append(seq, a.Int(0)); return Int(0), nil })
	files := map[string]string{"sub.sce": `{ FUNC("random_number", 2) exit FUNC("random_number", 9) }`}
	vm := New(parse(t, `{ FUNC("random_number", 1) SCRIPT("sub.sce") FUNC("random_number", 3) }`, files), Config{Host: &fakeHost{}, Funcs: reg, Preds: preds})
	vm.Tick()
	if want := []int{1, 2, 3}; !reflect.DeepEqual(seq, want) {
		t.Fatalf("%v want %v (parent continues after the include's exit)", seq, want)
	}
}

func TestFileLocalVariablesPersist(t *testing.T) {
	files := map[string]string{"sub.sce": `{ INT n n = n + 1 }`}
	vm := New(parse(t, `{ INT n n = n + 10 SCRIPT("sub.sce") }`, files), Config{Host: &fakeHost{}})
	vm.Tick()
	vm.Tick()
	if v, _ := vm.Var("n"); v.I != 20 {
		t.Fatalf("main n=%v", v)
	}
	if got := vm.vars[1].I; got != 2 { // the include's own n
		t.Fatalf("include n=%d", got)
	}
}

func TestDeclInitialiserRunsOnce(t *testing.T) {
	vm := New(parse(t, `{ INT n = 5 n = n + 1 }`, nil), Config{Host: &fakeHost{}})
	vm.Tick()
	vm.Tick()
	if v, _ := vm.Var("n"); v.I != 7 {
		t.Fatalf("n=%v", v)
	}
}

func TestGiveOrderBlocksWaitAndTaskIDs(t *testing.T) {
	h := &fakeHost{nextUnit: 4, orderEnd: 500}
	vm := New(parse(t, `{
		INT u INT done
		ACTION("give_task", 3, "FOLLOW_UNIT", 1, 2, 0, 0, 0)
		ACTION("give_team_task", 3, "SPECIAL2", 1)
		WAIT { ACTION("give_order", 3, "APPROACH_PLACE", 1, 1, 9, 0, 0, 0, 3000) }
		done = 1
	}`, nil), Config{Host: h})
	vm.Tick()
	if v, _ := vm.Var("done"); v.I != 0 {
		t.Fatal("give_order must block the WAIT")
	}
	h.Now = 600
	vm.Tick()
	if v, _ := vm.Var("done"); v.I != 1 {
		t.Fatal("WAIT must complete once the order is done")
	}
	want := []string{
		"GiveTask 3 task=10 [1 2 0 0 0] team=false",
		"GiveTask 3 task=102 [1 0 0 0 0] team=true",
		"GiveOrder 3 order=14 [1 1 9 0 0 0 3000]",
	}
	if !reflect.DeepEqual(h.log, want) {
		t.Fatalf("host log %q", h.log)
	}
}

func TestStageFlagsAndQueries(t *testing.T) {
	h := &fakeHost{byCode: map[string]int{"JOAN": 4}}
	vm := New(parse(t, `{
		INT j INT s INT r INT p INT f INT g
		j = FUNC("search_unit_by_code", "JOAN")
		s = FUNC("search_for_unit", j, "ENEMY", 600)
		r = FUNC("get_unit_range", 2, 3)
		p = FUNC("get_curr_task_para", 2, 1)
		FUNC("set_unit_mode", j, 2)
		FUNC("set_unit_attack_behaviour", j, "HOLD")
		FUNC("set_scenario_stage", 3)
		FUNC("set_scenario_bit_flag", 7, 1)
		FUNC("set_scenario_event_bit_flag_2", 5, 1)
		f = FUNC("get_scenario_bit_flag", 7)
		g = FUNC("get_scenario_event_bit_flag_2", 4) // bit 5 is set, 4 is not
		FUNC("set_scenario_mode", "typo")
	}`, nil), Config{Host: h})
	vm.Tick()
	for n, w := range map[string]int{"j": 4, "s": 7, "r": 203, "p": 21, "f": 1, "g": 0} {
		if v, _ := vm.Var(n); v.I != w {
			t.Errorf("%s=%v want %d", n, v, w)
		}
	}
	st := vm.State()
	if st.Stage != 3 || st.Flags != 1<<6 || st.Event[1] != 1<<4 || st.Mode != 3 {
		t.Fatalf("state %+v", st)
	}
	want := []string{"Search 4 ENEMY 600", "SetUnitMode 4 2", "SetUnitAttackBehaviour 4 HOLD"}
	if !reflect.DeepEqual(h.log, want) {
		t.Fatalf("%q", h.log)
	}
}

func TestUnimplementedLogsOnceAndReturnsZeroOfType(t *testing.T) {
	var seen []string
	vm := New(parse(t, `{
		INT i STRING s FLOAT f
		i = FUNC("get_attaching_index", 1)
		s = FUNC("get_unit_name", 1)
		f = FUNC("get_item_pos_x", 1)
		i = FUNC("get_nearest_attach_point_x", 5)
		i = FUNC("get_nearest_attach_point_x", 5)
	}`, nil), Config{Host: &fakeHost{}, Unimpl: func(id int, n string) { seen = append(seen, n) }})
	vm.Tick()
	if want := []string{"get_attaching_index", "get_unit_name", "get_item_pos_x", "get_nearest_attach_point_x"}; !reflect.DeepEqual(seen, want) {
		t.Fatalf("%v", seen)
	}
	if v, _ := vm.Var("s"); v.T != fscript.String || v.S != "" {
		t.Fatalf("s=%v", v)
	}
}

func TestCorePredicatesAreBlockingIDsOnly(t *testing.T) {
	_, p := Core()
	for id := range p {
		if _, ok := BlockingIDs[id]; !ok {
			t.Errorf("predicate for non-blocking id %#x", id)
		}
	}
	if len(BlockingIDs) != 14 {
		t.Fatal("11 FUNC ids + give_order + 2 DIALOG ids")
	}
	for id, name := range BlockingIDs {
		if b, _ := fscript.ByID(id); b.Name != name {
			t.Errorf("%#x is %s, listed as %s", id, b.Name, name)
		}
	}
}

func TestDriverGate(t *testing.T) {
	vm := New(parse(t, `{ INT n n = n + 1 }`, nil), Config{Host: &fakeHost{}})
	paused := true
	d := &Driver{VM: vm, Paused: func() bool { return paused }}
	if d.Tick() {
		t.Fatal("must not run while gated")
	}
	paused = false
	if !d.Tick() {
		t.Fatal("must run")
	}
	if v, _ := vm.Var("n"); v.I != 1 {
		t.Fatal(v)
	}
}

// ---- Mission 1 opening trace -------------------------------------------------

func openInstall(root string) fscript.Opener {
	return func(p string) ([]byte, error) {
		dir := root
		for _, part := range strings.Split(p, "/") {
			ents, err := os.ReadDir(dir)
			if err != nil {
				return nil, err
			}
			found := ""
			for _, e := range ents {
				if strings.EqualFold(e.Name(), part) {
					found = e.Name()
				}
			}
			if found == "" {
				return nil, os.ErrNotExist
			}
			dir = filepath.Join(dir, found)
		}
		return os.ReadFile(dir)
	}
}

func fmtCall(name string, a []Value) string {
	parts := make([]string, len(a))
	for i, v := range a {
		parts[i] = v.String()
	}
	return name + "(" + strings.Join(parts, ", ") + ")"
}

func TestMission1OpeningTrace(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	sc, err := Load(ScenarioPath("S1L1"), openInstall(root))
	if err != nil {
		t.Fatal(err)
	}
	h := &fakeHost{}
	var trace []string
	vm := New(sc, Config{Host: h, Trace: func(n string, a []Value) { trace = append(trace, fmtCall(n, a)) }})
	vm.Tick()
	want := []string{
		`get_scenario_stage()`,
		`set_game_start_date(1429, 4, 29, 720, 0, 1440)`,
		`set_nation_friendship("ENGLISH", "FRENCH", -77)`,
		`set_nation_friendship("FRENCH", "ENGLISH", -77)`,
		`set_relation_status("ENGLISH", "FRENCH", 0)`,
		`load_unit("JOAN_OF_ARC", "FRENCH")`,
		`load_unit("JEAN_DE_METZ", "FRENCH")`,
		`add_unit("JOAN_OF_ARC", "FRENCH")`,
		`add_unit("JEAN_DE_METZ", "FRENCH")`,
		`set_unit_pos(1, 15021, 12684, -45.375)`,
		`set_unit_pos(2, 14934, 12847, -45.61)`,
		`set_unit_dir(1, 115)`,
		`set_unit_dir(2, 295)`,
		`set_unit_ranking(1, "GENERAL")`,
		`set_unit_ranking(2, "GENERAL")`,
		`set_unit_team(1, 1)`,
		`set_unit_team(2, 2)`,
		`give_task(2, "FOLLOW_UNIT", 1, 1, 0, 0, 0)`,
		`set_main_character(1, 1)`,
		`set_charmove_detect_block_flag(1)`,
		`set_fog_distance(4096)`,
		`search_unit_by_code("JOAN_OF_ARC")`,
		`search_unit_by_code("JEAN_DE_METZ")`,
		`set_delay_before_win(15000)`,
		`get_scenario_stage()`,
	}
	if len(trace) < len(want) || !reflect.DeepEqual(trace[:len(want)], want) {
		n := len(trace)
		if n > len(want)+5 {
			n = len(want) + 5
		}
		t.Fatalf("trace differs; got:\n%s", strings.Join(trace[:n], "\n"))
	}
	wantHost := []string{
		"LoadUnit JOAN_OF_ARC FRENCH", "LoadUnit JEAN_DE_METZ FRENCH",
		"AddUnit JOAN_OF_ARC FRENCH -> 1", "AddUnit JEAN_DE_METZ FRENCH -> 2",
		"SetUnitPos 1 15021 12684 -45.375", "SetUnitPos 2 14934 12847 -45.61",
		"SetUnitDir 1 115", "SetUnitDir 2 295",
		"GiveTask 2 task=10 [1 1 0 0 0] team=false",
	}
	if len(h.log) < len(wantHost) || !reflect.DeepEqual(h.log[:len(wantHost)], wantHost) {
		t.Fatalf("host calls %q", h.log)
	}
	if vm.Err != nil {
		t.Fatal(vm.Err)
	}
	// The pass keeps running after init: the same trace again on a second
	// tick is stable (init is run-once) and nothing errors.
	for i := 0; i < 200; i++ {
		h.Now += 33
		vm.Tick()
	}
	if vm.Err != nil {
		t.Fatal(vm.Err)
	}
	t.Logf("first pass: %d built-in calls", len(trace))
}

// Every shipped scenario runs 300 ticks against a null host without a runtime error.
func TestShippedScriptsRunWithoutErrors(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	files, _ := filepath.Glob(filepath.Join(root, "script", "scenario", "S*L1.sce"))
	if len(files) == 0 {
		t.Fatal("no scenarios found")
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".sce")
		sc, err := Load(ScenarioPath(name), openInstall(root))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		h := &fakeHost{}
		vm := New(sc, Config{Host: h})
		for i := 0; i < 300; i++ {
			h.Now += 33
			vm.Tick()
			if vm.Err != nil {
				t.Errorf("%s tick %d: %v", name, i, vm.Err)
				break
			}
		}
	}
}

func runVars(t *testing.T, src string, h Host, names ...string) (*VM, map[string]int) {
	t.Helper()
	vm := New(parse(t, src, nil), Config{Host: h})
	vm.Tick()
	if vm.Err != nil {
		t.Fatal(vm.Err)
	}
	out := map[string]int{}
	for _, n := range names {
		v, _ := vm.Var(n)
		out[n] = v.I
	}
	return vm, out
}

func TestFlagBanksI3(t *testing.T) {
	vm, v := runVars(t, `{
		INT a INT b INT c INT d INT e INT f
		a = FUNC("set_scenario_bit_flag", 1, 1)
		FUNC("set_scenario_bit_flag", 33, 1)   // wraps to bit 0 again
		FUNC("set_scenario_bit_flag", 0, 1)    // idx 0 -> bit 31
		b = FUNC("get_scenario_bit_flag", 1)
		c = FUNC("get_scenario_bit_flag", 32)
		FUNC("set_scenario_event_bit_flag", 3, 2) // v=2 sets the neighbour bit (4)
		d = FUNC("get_scenario_event_bit_flag", 4)
		e = FUNC("get_scenario_event_bit_flag", 3)
		FUNC("set_scenario_event_bit_flag_2", 2, 1)
		FUNC("set_scenario_event_bit_flag_3", 2, 1)
		f = FUNC("reset_scenario_event_bit_flag")
	}`, &fakeHost{}, "a", "b", "c", "d", "e", "f")
	want := map[string]int{"a": 1, "b": 1, "c": 1, "d": 1, "e": 0, "f": 1}
	if !reflect.DeepEqual(v, want) {
		t.Fatalf("%v want %v", v, want)
	}
	s := vm.State()
	if s.Flags != 1|1<<31 || s.Event[0] != 0 || s.Event[1] != 2 || s.Event[2] != 2 {
		t.Fatalf("state %+v (reset clears event bank 1 only)", s)
	}
}

func TestFlagBackupRestoreAllFourDwords(t *testing.T) {
	vm, v := runVars(t, `{
		INT r
		FUNC("set_scenario_bit_flag", 1, 1)
		FUNC("set_scenario_event_bit_flag", 2, 1)
		FUNC("set_scenario_event_bit_flag_2", 3, 1)
		FUNC("set_scenario_event_bit_flag_3", 4, 1)
		r = FUNC("backup_bit_flag")
		FUNC("set_scenario_bit_flag", 1, 0)
		FUNC("set_scenario_bit_flag", 5, 1)
		FUNC("reset_scenario_event_bit_flag")
		FUNC("set_scenario_event_bit_flag_2", 3, 0)
		FUNC("set_scenario_event_bit_flag_3", 9, 1)
		FUNC("restore_bit_flag")
	}`, &fakeHost{}, "r")
	s := vm.State()
	if v["r"] != 1 || s.Flags != 1 || s.Event != [3]uint32{2, 4, 8} {
		t.Fatalf("r=%d state %+v", v["r"], s)
	}
}

func TestRandomNumberFormula(t *testing.T) {
	r := GameRNG{S: 0}
	// s = 0x15A4E35+1; r = (n * ((s>>16)&0x7FFF)) >> 15.
	s := uint32(0)
	for i := 0; i < 1000; i++ {
		s = s*0x015A4E35 + 1
		n := 1 + i%50
		want := (n * int((s>>16)&0x7FFF)) >> 15
		got := r.Rand(n)
		if got != want || got < 0 || got >= n {
			t.Fatalf("i=%d n=%d got %d want %d", i, n, got, want)
		}
	}
	if (&GameRNG{}).Rand(0) != 0 {
		t.Fatal("n=0")
	}
	// Deterministic through the VM, per seed.
	run := func(seed uint32) int {
		vm := New(parse(t, `{ INT x x = FUNC("random_number", 1000) }`, nil), Config{Host: &fakeHost{}, Seed: seed})
		vm.Tick()
		v, _ := vm.Var("x")
		return v.I
	}
	if run(5) != run(5) {
		t.Fatal("not deterministic")
	}
}

func TestBuiltinReturnValuesI3(t *testing.T) {
	h := &fakeHost{}
	_, v := runVars(t, `{
		INT a INT b INT c INT d INT e INT f INT g
		a = FUNC("set_unit_pos", 3, 1, 2, 3)
		b = FUNC("set_unit_dir", 3, 90)
		c = FUNC("set_unit_pos", 0, 1, 2, 3)
		d = FUNC("set_unit_dir", 0, 90)
		e = FUNC("get_unit_dir", 3)
		f = FUNC("set_scenario_stage", 4)
		g = FUNC("search_for_unit", 3, "ENEMY", 600, 1, 2, 3, 4, 5)
	}`, &dirHost{fakeHost: h, rad: 4.7}, "a", "b", "c", "d", "e", "f", "g")
	want := map[string]int{"a": 3, "b": 1, "c": 0, "d": 0, "e": 4, "f": 1, "g": 7}
	if !reflect.DeepEqual(v, want) {
		t.Fatalf("%v want %v", v, want)
	}
}

type dirHost struct {
	*fakeHost
	rad float64
}

func (h *dirHost) UnitDir(u int) float64 { return h.rad }

// uiHost drives the blocking predicates.
type uiHost struct {
	fakeHost
	buy, title, brief, letter, camBusy, active, busy, skip, aux bool
	state                                                       int
	skipOrder, orderDone                                        bool
}

func (h *uiHost) CutsceneCameraDone() bool { return !h.camBusy }
func (h *uiHost) BuyOpen() bool            { return h.buy }
func (h *uiHost) TitleBusy() bool          { return h.title }
func (h *uiHost) BriefOpen() bool          { return h.brief }
func (h *uiHost) LetterOpen() bool         { return h.letter }
func (h *uiHost) CutState() int            { return h.state }
func (h *uiHost) CutSkip() bool            { return h.skip }
func (h *uiHost) CutAux() bool             { return h.aux }
func (h *uiHost) CutsceneActive() bool     { return h.active }
func (h *uiHost) CutsceneBusy() bool       { return h.busy }
func (h *uiHost) OrderSkip(u, o int) bool  { return h.skipOrder }
func (h *uiHost) OrderDone(u, o int) bool  { return h.orderDone }

func TestBlockingPredicatesI3(t *testing.T) {
	_, preds := Core()
	cases := []struct {
		name string
		id   int
		set  func(h *uiHost)
		args Args
	}{
		{"camera", 0x12D, func(h *uiHost) { h.camBusy = true }, nil},
		{"buy", 0x130, func(h *uiHost) { h.buy = true }, nil},
		{"title", 0x149, func(h *uiHost) { h.title = true }, nil},
		{"brief", 0x181, func(h *uiHost) { h.brief = true }, nil},
		{"letter", 0x18E, func(h *uiHost) { h.letter = true }, nil},
		{"cut 0x128", 0x128, func(h *uiHost) { h.state = 1 }, nil},
		{"cut 0x129", 0x129, func(h *uiHost) { h.state = 3 }, nil},
		{"cut 0x12E", 0x12E, func(h *uiHost) { h.state = 5 }, nil},
		{"finished active", 0x186, func(h *uiHost) { h.active = true }, nil},
		{"finished busy", 0x186, func(h *uiHost) { h.busy = true }, nil},
		{"black", 0x12F, func(h *uiHost) { h.busy = true; h.state = 1 }, nil},
	}
	for _, c := range cases {
		h := &uiHost{}
		ctx := &Ctx{VM: &VM{}, Host: h, Call: &fscript.Call{}}
		if !preds[c.id](ctx, c.args) {
			t.Errorf("%s: idle host must be done", c.name)
		}
		c.set(h)
		if preds[c.id](ctx, c.args) {
			t.Errorf("%s: must block", c.name)
		}
	}
	// Cutscene predicate release conditions.
	h := &uiHost{state: 1}
	ctx := &Ctx{VM: &VM{}, Host: h, Call: &fscript.Call{}}
	for _, st := range []int{0, 2} {
		h.state = st
		if !preds[0x128](ctx, nil) {
			t.Errorf("state %d should release", st)
		}
	}
	h.state, h.skip = 1, true
	if !preds[0x128](ctx, nil) {
		t.Error("skip flag releases")
	}
	h = &uiHost{busy: true, state: 7}
	ctx.Host = h
	if !preds[0x12F](ctx, nil) {
		t.Error("black screen: state 7 releases")
	}
}

func TestGiveOrderPredicateShortcut(t *testing.T) {
	_, preds := Core()
	p := preds[0x143]
	call := &fscript.Call{NameID: 5}
	h := &uiHost{state: 1}
	ctx := &Ctx{VM: &VM{}, Host: h, Call: call}
	if p(ctx, Args{Int(2)}) { // pending order, no shortcut in state 1
		t.Fatal("must block")
	}
	h.orderDone = true
	if !p(ctx, Args{Int(2)}) {
		t.Fatal("done when the order is gone")
	}
	if !p(ctx, Args{Int(0)}) {
		t.Fatal("invalid unit is done")
	}
	h.orderDone, h.skipOrder, h.state = false, true, 0
	if !p(ctx, Args{Int(2)}) {
		t.Fatal("skip shortcut completes the order")
	}
	h.state, h.aux = 7, true // 6..8 shortcut needs the aux flag clear
	if p(ctx, Args{Int(2)}) {
		t.Fatal("aux set: no shortcut")
	}
	h.aux = false
	if !p(ctx, Args{Int(2)}) {
		t.Fatal("state 7 shortcut")
	}
}

func TestWaitBlocksOnUI(t *testing.T) {
	h := &uiHost{buy: true}
	vm := New(parse(t, `{ WAIT { FUNC("start_buy_interface") } FUNC("random_number", 1) INT x x = 1 }`, nil), Config{Host: h})
	vm.Tick()
	if v, _ := vm.Var("x"); v.I != 0 {
		t.Fatal("ran past an open buy interface")
	}
	h.buy = false
	vm.Tick()
	if v, _ := vm.Var("x"); v.I != 1 {
		t.Fatal("did not resume")
	}
}
