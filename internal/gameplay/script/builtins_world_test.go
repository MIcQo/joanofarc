package script

import (
	"strings"
	"testing"
)

// run executes src once with a fake host at the given clock and returns the
// VM, the host and the named variables.
func runWorld(t *testing.T, src string, now int64, names ...string) (*VM, *fakeHost, map[string]int) {
	t.Helper()
	h := &fakeHost{}
	h.Now = now
	vm := New(parse(t, src, nil), Config{Host: h})
	vm.Tick()
	if vm.Err != nil {
		t.Fatal(vm.Err)
	}
	out := map[string]int{}
	for _, n := range names {
		v, ok := vm.Var(n)
		if !ok {
			t.Fatalf("no variable %s", n)
		}
		out[n] = v.I
	}
	return vm, h, out
}

func TestWorldTableDriven(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want map[string]int
	}{
		{"end condition ids", `{ INT a INT b a = FUNC("add_end_condition") b = FUNC("add_end_condition") }`, map[string]int{"a": 1, "b": 2}},
		{"finish names", `{ INT c INT f INT g INT h c = FUNC("add_end_condition")
			FUNC("set_end_condition_finish", c, "WIN") f = FUNC("get_end_condition_finish", c)
			FUNC("set_end_condition_finish", c, "LOSE") g = FUNC("get_end_condition_finish", c)
			FUNC("set_end_condition_finish", c, "bogus") h = FUNC("get_end_condition_finish", c) }`, map[string]int{"f": 1, "g": 2, "h": 2}},
		{"enabled defaults on", `{ INT c INT e c = FUNC("add_end_condition") e = FUNC("get_end_condition_enabled", c)
			FUNC("set_end_condition_enabled", c, 0) }`, map[string]int{"e": 1}},
		{"gold award returns amount", `{ INT c INT r c = FUNC("add_end_condition") r = FUNC("set_end_condition_gold_award", c, 2500) }`, map[string]int{"r": 2500}},
		{"out of range end condition is harmless", `{ INT r r = FUNC("set_end_condition_type", 99, 1) }`, map[string]int{"r": 1}},
		{"citizen counters", `{ INT a INT b INT c INT d
			FUNC("increase_citizen_saved") a = FUNC("increase_citizen_saved") b = FUNC("get_citizen_saved")
			FUNC("set_citizen_saved") c = FUNC("get_citizen_saved") d = FUNC("increase_citizen_saved") }`, map[string]int{"a": 1, "b": 2, "c": 0, "d": 0}},
		{"economy", `{ INT g INT r INT f
			FUNC("add_reputation", 5) FUNC("add_reputation", 7) r = FUNC("get_reputation")
			FUNC("set_total_food", 40) f = FUNC("get_total_food") g = FUNC("set_kill_citizen_limit", 0) }`, map[string]int{"r": 12, "f": 40, "g": 0}},
		{"main character", `{ INT a FUNC("set_main_character", 4, 1) a = FUNC("get_main_character") }`, map[string]int{"a": 4}},
		{"time limit", `{ INT a FUNC("set_game_time_limit", 900) a = FUNC("get_game_time_limit") }`, map[string]int{"a": 900}},
		{"unit flags", `{ INT a INT b INT c INT d
			FUNC("set_can_interact_flag", 3, 1) a = FUNC("get_can_interact_flag", 3)
			FUNC("set_can_bribe_flag", 3, 2) FUNC("set_can_bribe_flag", 3, 1) b = FUNC("get_can_bribe_flag", 3)
			FUNC("set_interact_stage", 3, 4) c = FUNC("get_interact_stage", 3) d = FUNC("get_interact_stage", 0) }`, map[string]int{"a": 1, "b": 0, "c": 4, "d": 0}},
		{"gate flags", `{ INT a INT b a = FUNC("set_gate_invincible", 5, 1) b = FUNC("set_gate_invincible", 0, 1) }`, map[string]int{"a": 1, "b": -1}},
		{"attention shown quirk", `{ INT a INT b FUNC("attention_call_message", "hello", 1) a = FUNC("is_attention_call_message_shown", "hello")
			b = FUNC("is_attention_call_message_shown", "other") }`, map[string]int{"a": 0, "b": 1}},
		{"recruit ids stable", `{ INT a INT b INT c a = FUNC("search_recruit_list_by_code", "X") b = FUNC("search_recruit_list_by_code", "Y") c = FUNC("search_recruit_list_by_code", "X") }`, map[string]int{"a": 1, "b": 2, "c": 1}},
		{"facility spawn count", `{ INT a FUNC("facility_barrack_add_member", 7, 1, 2, 2, 2) FUNC("facility_barrack_add_member", 7, 1, 3, 2, 2) a = FUNC("get_spawning_count", 7)
			FUNC("reset_spawn_count_in_facility", 7) }`, map[string]int{"a": 5}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			names := make([]string, 0, len(c.want))
			for n := range c.want {
				names = append(names, n)
			}
			_, _, got := runWorld(t, c.src, 1000, names...)
			for n, w := range c.want {
				if got[n] != w {
					t.Errorf("%s = %d, want %d", n, got[n], w)
				}
			}
		})
	}
}

func TestWorldStrings(t *testing.T) {
	vm, _, _ := runWorld(t, `{ STRING s STRING k STRING u
		s = FUNC("format_string", "Press _%1s_ or _%2s_ (%%) %3s", "A", FUNC("get_key_string", "DEFEND"), 7)
		k = FUNC("get_key_string", "NOPE") u = FUNC("dialog_text", "[0001N]Hi") }`, 0)
	if v, _ := vm.Var("s"); v.S != "Press _A_ or _DEFEND_ (%) 7" {
		t.Errorf("format_string = %q", v.S)
	}
	if v, _ := vm.Var("k"); v.S != "" {
		t.Errorf("unknown key = %q", v.S)
	}
}

func TestWorldTimersAndCounts(t *testing.T) {
	vm := New(parse(t, `{ INT a INT b FUNC("set_scenario_count_time") a = FUNC("get_scenario_count_time") b = FUNC("get_scenario_count_time_2") }`, nil), Config{Host: &fakeHost{}})
	w := vm.ctx.Host.World()
	w.AdvanceTimers(5000)
	vm.Tick()
	if a, _ := vm.Var("a"); a.I != 0 {
		t.Errorf("reset timer = %d", a.I)
	}
	if b, _ := vm.Var("b"); b.I != 5000 {
		t.Errorf("timer 2 = %d", b.I)
	}
}

// Dialogs only exist on DIALOG nodes; add_dialog blocks a WAIT only inside a
// cut scene and completes after its display time or on skip.
func TestWorldDialogWait(t *testing.T) {
	src := `{
		INT d INT after
		FUNC("set_cut_scene_flag", 1)
		WAIT { d = DIALOG("add_dialog", 5, "[0001N]Hello there") }
		after = 1
	}`
	h := &fakeHost{}
	vm := New(parse(t, src, nil), Config{Host: h})
	vm.Tick()
	if v, _ := vm.Var("after"); v.I != 0 {
		t.Fatal("dialog in a cut scene must block")
	}
	if id, _ := vm.Var("d"); id.I != 1 {
		t.Fatalf("dialog id %d", id.I)
	}
	h.Now += DialogMinMs + 1
	vm.Tick()
	if v, _ := vm.Var("after"); v.I != 1 {
		t.Fatal("dialog must complete after its display time")
	}
	// skip
	h2 := &fakeHost{}
	vm2 := New(parse(t, src, nil), Config{Host: h2})
	vm2.Tick()
	h2.World().SkipCutscene(true)
	vm2.Tick()
	if v, _ := vm2.Var("after"); v.I != 1 {
		t.Fatal("skip must complete the dialog")
	}
	// outside a cut scene add_dialog never blocks
	vm3 := New(parse(t, strings.Replace(src, `FUNC("set_cut_scene_flag", 1)`, "", 1), nil), Config{Host: &fakeHost{}})
	vm3.Tick()
	if v, _ := vm3.Var("after"); v.I != 1 {
		t.Fatal("dialog outside a cut scene must not block")
	}
	// a FUNC-kind call of a DIALOG id is inert
	vm4, _, got := runWorld(t, `{ INT a a = FUNC("add_dialog", 5, "x") }`, 0, "a")
	if got["a"] != 0 || len(vm4.ctx.Host.World().Dialogs) != 0 {
		t.Fatal("FUNC add_dialog must do nothing")
	}
	// a new dialog closes the previous one; del_all clears
	_, h5, _ := runWorld(t, `{ DIALOG("add_dialog", 5, "a") DIALOG("add_dialog", 5, "b") }`, 0)
	if d := h5.World().Dialogs; len(d) != 1 || d[0].Text != "b" || d[0].ID != 2 {
		t.Fatalf("dialogs %+v", d)
	}
	_, h6, _ := runWorld(t, `{ DIALOG("add_dialog", 5, "a") DIALOG("del_all_dialog") }`, 0)
	if len(h6.World().Dialogs) != 0 {
		t.Fatal("del_all_dialog")
	}
}

func TestWorldCutScene(t *testing.T) {
	src := `{
		INT s INT first INT second INT fin
		WAIT { s = FUNC("start_cut_scene", 0, 1, 3, 200, 90, 5) }
		first = FUNC("start_cut_scene", 0, 1, 3, 200, 90, 5)
		FUNC("end_cut_scene", 0)
		WAIT { FUNC("is_cut_scene_finished") }
		fin = 1
	}`
	h := &fakeHost{}
	vm := New(parse(t, src, nil), Config{Host: h})
	vm.Tick()
	if v, _ := vm.Var("fin"); v.I != 0 || h.CutState() != 1 {
		t.Fatalf("camera track must run first (state %d)", h.CutState())
	}
	for i := 0; i < 10 && func() bool { v, _ := vm.Var("fin"); return v.I == 0 }(); i++ {
		h.Now += 500
		vm.Tick()
	}
	if v, _ := vm.Var("fin"); v.I != 1 {
		t.Fatal("cut scene must finish")
	}
	if v, _ := vm.Var("first"); v.I != 0 {
		t.Fatal("start while running is refused")
	}
	if h.CutsceneActive() || h.CutsceneBusy() {
		t.Fatal("cut scene must be over")
	}
	// invalid unit refuses
	_, _, got := runWorld(t, `{ INT a a = FUNC("start_cut_scene", 0, 1, 0, 200, 90, 5) }`, 0, "a")
	if got["a"] != 0 {
		t.Fatal("invalid unit")
	}
	// skip finishes a moving track
	h2 := &fakeHost{}
	vm2 := New(parse(t, `{ INT after WAIT { FUNC("start_cut_scene", 0, 1, 3, 1, 1, 1) } after = 1 }`, nil), Config{Host: h2})
	vm2.Tick()
	h2.World().SkipCutscene(true)
	vm2.Tick()
	if v, _ := vm2.Var("after"); v.I != 1 {
		t.Fatal("skip")
	}
}

func TestWorldModalWaits(t *testing.T) {
	for _, c := range []struct{ call string }{
		{`FUNC("show_scenario_brief")`}, {`FUNC("show_letter_interface", 1)`},
		{`FUNC("start_buy_interface", 2, 3)`}, {`FUNC("display_title_screen", "T", 1500, 0, 0)`},
	} {
		h := &fakeHost{}
		vm := New(parse(t, `{ INT after WAIT { `+c.call+` } after = 1 }`, nil), Config{Host: h})
		vm.Tick()
		if v, _ := vm.Var("after"); v.I != 0 {
			t.Fatalf("%s must block", c.call)
		}
		h.Now += 4000
		vm.Tick()
		if v, _ := vm.Var("after"); v.I != 1 {
			t.Fatalf("%s must complete", c.call)
		}
	}
}

func TestWorldDigestStable(t *testing.T) {
	a, b := NewWorldState(), NewWorldState()
	a.Gold, b.Gold = 5, 5
	a.Icons["x"], b.Icons["x"] = 1, 1
	if a.Digest() != b.Digest() {
		t.Fatal("digest not stable")
	}
	b.Gold = 6
	if a.Digest() == b.Digest() {
		t.Fatal("digest ignores state")
	}
}
