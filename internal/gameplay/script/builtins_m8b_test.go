package script

import (
	"fmt"
	"math"
	"testing"

	fscript "joanofarc/internal/format/script"
)

// jdn is the textbook Julian day number of a Gregorian date; calculate_date
// (0x57F990) is exactly that (year 1, 1 Jan = 1721426 = 1 + 0x1A4451).
func jdn(y, m, d int) int {
	a := (m - 14) / 12
	return 1461*(y+4800+a)/4 + 367*(m-2-12*a)/12 - 3*((y+4900+a)/100)/4 + d - 32075
}

func TestEveryBuiltinHasAHandler(t *testing.T) {
	reg, _ := Core()
	for _, b := range fscript.Builtins {
		if _, ok := reg[b.ID]; !ok && b.Name != "" {
			t.Errorf("built-in %#x %s has no handler", b.ID, b.Name)
		}
	}
}

func TestM8bWorldTableDriven(t *testing.T) {
	cases := []struct {
		name string
		src  string
		now  int64
		want map[string]int
	}{
		{"calculate_date", `{ INT a INT b INT c INT d INT e INT f
			a = FUNC("calculate_date", 1, 1, 1) b = FUNC("calculate_date", 1429, 4, 29) c = FUNC("calculate_date", 1429, 4, 31)
			d = FUNC("calculate_date", 1429, 13, 1) e = FUNC("calculate_date", 1429, 2, 29) f = FUNC("calculate_date", 1428, 2, 29) }`,
			0, map[string]int{"a": jdn(1, 1, 1), "b": jdn(1429, 4, 29), "c": -1, "d": -1, "e": -1, "f": jdn(1428, 2, 29)}},
		{"start date fields", `{ INT y INT m INT d INT dt
			FUNC("set_game_start_date", 1429, 4, 29, 725, 0, 1440)
			y = FUNC("get_game_year") m = FUNC("get_game_month") d = FUNC("get_game_day") dt = FUNC("get_game_date") }`,
			0, map[string]int{"y": 1429, "m": 4, "d": 29, "dt": gregorian(1429, 4, 29)}},
		{"challenge block aliasing", `{ INT a INT b INT c INT d INT e INT f
			FUNC("set_challenge_flag", "strength", 1, 3) a = FUNC("get_challenge_flag", "STRENGTH", 1)
			FUNC("set_challenge_flag", "DEXTERITY", 0, 200) b = FUNC("get_challenge_flag", "dexterity", 0)
			FUNC("set_challenge_restart_duration", "STRENGTH", 0, 258) c = FUNC("get_challenge_restart_duration", "STRENGTH", 0)
			d = FUNC("get_challenge_flag", "DEFENSE", 2)
			FUNC("set_challenge_duration", 99) e = FUNC("get_challenge_duration")
			FUNC("set_challenge_restart_duration", "bogus", 4, 7) f = FUNC("get_challenge_restart_duration", "STRENGTH", 4) }`,
			0, map[string]int{"a": 3, "b": -56, "c": 258, "d": 2, "e": 99, "f": 7}},
		{"scenario generals", `{ INT a
			FUNC("add_scenario_general", 5) FUNC("add_scenario_general", 7) FUNC("add_scenario_general", 0) FUNC("remove_scenario_general", 5) a = 1 }`,
			0, map[string]int{"a": 1}},
		{"counters", `{ INT a INT b INT c INT d
			FUNC("set_fcitizen_killed_count", 9) a = FUNC("get_fcitizen_killed_count")
			FUNC("set_house_burnt_count", 4) b = FUNC("get_house_burnt_count")
			FUNC("set_objective_count_time", 77) c = FUNC("get_objective_count_time") d = FUNC("get_cut_scene_status") }`,
			0, map[string]int{"a": 0, "b": 0, "c": 77, "d": 0}},
		{"end conditions delete last", `{ INT a INT b INT c INT d
			FUNC("add_end_condition") FUNC("add_end_condition") a = FUNC("del_end_condition") b = FUNC("del_end_condition") c = FUNC("del_end_condition") d = FUNC("add_end_condition") }`,
			0, map[string]int{"a": 1, "b": 0, "c": 0, "d": 1}},
		{"gate and wall", `{ INT a INT b INT c INT d INT e
			FUNC("set_gate_need_key", 5, 3) a = FUNC("get_gate_need_key", 5) b = FUNC("get_gate_need_key", 0) c = FUNC("gate_open")
			d = FUNC("set_wall_hp", 7, 50) e = FUNC("set_wall_hp", 0, 50) }`,
			0, map[string]int{"a": 3, "b": -1, "c": 0, "d": 0, "e": 0}},
		{"order para words", `{ INT a INT b INT c INT d
			a = FUNC("string_to_order_para", "ABCDEFGHIJKL", 1) b = FUNC("string_to_order_para", "ABCDEFGHIJKL", 2)
			c = FUNC("string_to_order_para", "AB", 1) d = FUNC("string_to_order_para", "ABCD", 4) }`,
			0, map[string]int{"a": 0x41424344, "b": 0x45464748, "c": 0x41420000, "d": 0}},
		{"misc setters return 1", `{ INT a INT b INT c INT d INT e INT f
			a = FUNC("set_snow_level", 3) b = FUNC("set_ride_mode", 1) c = FUNC("change_scenario_step", 4)
			d = FUNC("set_can_recruit_flag", 2, 1) e = FUNC("start_weather_effect", 1) f = FUNC("close_inventory_interface") }`,
			0, map[string]int{"a": 1, "b": 1, "c": 1, "d": 1, "e": 1, "f": 1}},
		{"real time", `{ INT a a = FUNC("get_scenario_passed_real_time") }`, 4000, map[string]int{"a": 4000}},
		{"minimap icon without ui", `{ INT a a = FUNC("get_minimap_icon_display_enable", 1) }`, 0, map[string]int{"a": 0}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			names := make([]string, 0, len(c.want))
			for k := range c.want {
				names = append(names, k)
			}
			vm, h, got := runWorld(t, c.src, c.now, names...)
			for k, w := range c.want {
				if got[k] != w {
					t.Errorf("%s = %d, want %d", k, got[k], w)
				}
			}
			m := h.World().Misc
			switch c.name {
			case "scenario generals":
				if m.GeneralCount != 1 || m.Generals[0] != 7 || m.Generals[1] != 0 {
					t.Errorf("generals %v n=%d", m.Generals[:3], m.GeneralCount)
				}
			case "misc setters return 1":
				if m.SnowLevel != 3 || m.RideMode != 1 || m.StepRequest != 4 || m.CanRecruit[2] != 1 || !m.WeatherStarted[1] {
					t.Errorf("misc %+v", m)
				}
			case "gate and wall":
				if h.World().WallHP[7] != 50 || len(h.World().WallHP) != 1 {
					t.Errorf("wall hp %v", h.World().WallHP)
				}
			}
			_ = vm
		})
	}
}

func TestRemoveMissingGeneralDropsLastEntry(t *testing.T) {
	_, h, _ := runWorld(t, `{ FUNC("add_scenario_general", 5) FUNC("add_scenario_general", 7) FUNC("remove_scenario_general", 99) }`, 0)
	if m := h.World().Misc; m.GeneralCount != 1 || m.Generals[0] != 5 || m.Generals[1] != 0 {
		t.Fatalf("%v n=%d", m.Generals[:3], m.GeneralCount)
	}
}

func TestGameClockFloatResults(t *testing.T) {
	vm, _, _ := runWorld(t, `{ FLOAT h FLOAT m
		FUNC("set_game_start_date", 1429, 4, 29, 725, 0, 1440)
		h = FUNC("get_game_hour") m = FUNC("get_game_minute") }`, 0)
	if v, _ := vm.Var("h"); math.Abs(v.F-725.0/60) > 1e-6 {
		t.Errorf("hour %v", v.F)
	}
	// get_game_minute stores ftol(fmod(725, 60)) = 5 into the float slot.
	if v, _ := vm.Var("m"); v.F != float64(math.Float32frombits(5)) {
		t.Errorf("minute %v", v.F)
	}
	// The start time is clamped into [min, max] like 0x590B00.
	vm, _, _ = runWorld(t, `{ FLOAT h FUNC("set_game_start_date", 1429, 4, 29, 2000, 0, 1440) h = FUNC("get_game_hour") }`, 0)
	if v, _ := vm.Var("h"); math.Abs(v.F-24) > 1e-6 {
		t.Errorf("clamped hour %v", v.F)
	}
}

// ---- unit hosts -------------------------------------------------------------

// m8bHost is memUnits with headings, positions and a spawner.
type m8bHost struct {
	*memUnits
	dir   map[int]float64 // radians
	moved map[int][3]float64
	deg   map[int]float64
}

func newM8b() *m8bHost {
	m := newMem()
	// type 3: trebuchet-like engine (kind 10): pusher at slot 0 and two operators.
	m.uInfo[3] = UnitTypeInfo{Class: 8, Kind: 10, Attach: []AttachPoint{
		{Mask: 1, X: 10, Y: 0, Z: 5, Dir: 90},
		{Mask: 2, X: 0, Y: 20, Z: 0, Dir: 0},
		{Mask: 2, X: 0, Y: -20, Z: 0, Dir: 180, Weapon: 4},
	}}
	m.uInfo[1] = UnitTypeInfo{Class: 1, Flags: 0x2443, Ranking: 1}
	m.uTypes["ENGINE"] = 3
	return &m8bHost{memUnits: m, dir: map[int]float64{}, moved: map[int][3]float64{}, deg: map[int]float64{}}
}

func (h *m8bHost) UnitDir(u int) float64 { return h.dir[u] }
func (h *m8bHost) SetUnitDir(u int, d float64) {
	h.deg[u] = d
	h.dir[u] = d * degToRad
}
func (h *m8bHost) SetUnitPos(u int, x, y, z float64) {
	h.moved[u] = [3]float64{x, y, z}
	r := unitRec(h, u)
	r.sf32(uPos, float32(x))
	r.sf32(uPos+4, float32(y))
	r.sf32(uPos+8, float32(z))
}
func (h *m8bHost) SpawnUnitByType(typeID, nation int) int {
	n := h.unit("recruit", nation, typeID)
	return n
}

func (h *m8bHost) at(u int, x, y, z float32) rec {
	r := unitRec(h, u)
	r.sf32(uPos, x)
	r.sf32(uPos+4, y)
	r.sf32(uPos+8, z)
	return r
}

func TestM8bUnitFields(t *testing.T) {
	h := newM8b()
	a := h.unit("A", 1, 1)
	b := h.unit("B", 1, 1)
	ra := unitRec(h, a)
	ra.s16(uMedals, 3)
	ra.s16(uKillsA, 4)
	ra.s16(uKillsB, 5)
	ra.s32(uRiding, 9)
	ra.s32(uMode, 1)
	vm := run(t, h, `INT med INT kill INT med0 INT kill0 INT horse INT att INT idle INT hp0 INT hp1 INT ret INT rs INT hp2 INT ctl INT ctl0
		INT tgt INT gw INT gw0 INT can INT can0 INT sid INT fl`, `
		med = FUNC("get_unit_medal_number", 1) kill = FUNC("get_unit_killed_number", 1)
		med0 = FUNC("get_unit_medal_number", 9) kill0 = FUNC("get_unit_killed_number", 9)
		horse = FUNC("get_unit_horse_recno", 1) att = FUNC("is_attack_mode", 1) idle = FUNC("is_idle_mode", 1)
		hp0 = FUNC("get_unit_hp", 1) FUNC("set_unit_hp", 1, 5000) hp1 = FUNC("get_unit_hp", 1)
		ret = FUNC("set_unit_hp", 9, 1) rs = FUNC("reset_unit_hp", 1) hp2 = FUNC("get_unit_hp", 1)
		ctl = FUNC("get_control_flag", 1) ctl0 = FUNC("get_control_flag", 9)
		tgt = FUNC("set_unit_target_unit_recno", 1, 2)
		FUNC("set_getting_weapon_flag", 1, 1) gw = FUNC("is_getting_weapon", 1) FUNC("set_getting_weapon_flag", 1, 0) gw0 = FUNC("is_getting_weapon", 1)
		can = FUNC("can_attach", 1) can0 = FUNC("can_attach", 9)
		sid = FUNC("set_unit_id", 1, 7) FUNC("set_unit_can_rided_flag", 1, 1)
	`)
	ints(t, vm, map[string]int{"med": 3, "kill": 9, "med0": -1, "kill0": -1, "horse": 9, "att": 1, "idle": 0,
		"hp0": 100, "hp1": 5000, "ret": 0, "rs": 1, "hp2": 100, "ctl": 1, "ctl0": -1, "tgt": 1, "gw": 1, "gw0": 0, "can": 0, "can0": -1, "sid": 1})
	if ra.i16(uTarget) != 2 || ra.i16(uType) != 7 || ra.u8(uCanRided) != 1 || ra.i16(uAnimSpec) != 0 {
		t.Errorf("record target %d type %d rided %d pose %d", ra.i16(uTarget), ra.i16(uType), ra.u8(uCanRided), ra.i16(uAnimSpec))
	}
	_ = b
}

func TestM8bGettingWeaponPose(t *testing.T) {
	h := newM8b()
	a := h.unit("A", 1, 1)
	run(t, h, ``, `FUNC("set_getting_weapon_flag", 1, 1)`)
	if unitRec(h, a).i16(uAnimSpec) != 4 {
		t.Fatalf("pose %d", unitRec(h, a).i16(uAnimSpec))
	}
}

func TestM8bTowerStateMachineAndTraining(t *testing.T) {
	h := newM8b()
	a := h.unit("A", 1, 1)
	ra := unitRec(h, a)
	step := func(flag int, want int) {
		t.Helper()
		run(t, h, ``, `FUNC("mount_siege_tower_to_wall", 1, 1, `+itoa(flag)+`)`)
		if got := ra.i32(uTower); got != want {
			t.Fatalf("flag %d: state %d, want %d", flag, got, want)
		}
	}
	step(0, 0)
	step(1, 1)
	step(1, 1)
	step(0, 0)
	ra.s32(uTower, 2)
	step(1, 2)
	step(0, 3)
	step(1, 2)

	ra.s32(uStateFlag, 5)
	ra.s32(uHP, 10)
	ra.s32(uMaxEnergy, 40)
	run(t, h, ``, `FUNC("set_unit_training_mode", 1, 1)`)
	if ra.i32(uStateFlag) != 1 || ra.i32(uTrainSaved) != 5 || ra.i32(uHP) != 100 || ra.i32(uEnergy) != 40 {
		t.Fatalf("training on: flag %d saved %d hp %d ep %d", ra.i32(uStateFlag), ra.i32(uTrainSaved), ra.i32(uHP), ra.i32(uEnergy))
	}
	run(t, h, ``, `FUNC("set_unit_training_mode", 1, 0)`)
	if ra.i32(uStateFlag) != 5 || ra.i32(uTrainMode) != 0 {
		t.Fatalf("training off: flag %d", ra.i32(uStateFlag))
	}
}

func TestM8bTaskStateLeaderDistanceAndActivation(t *testing.T) {
	h := newM8b()
	lead := h.unit("L", 1, 1)
	m1 := h.unit("M1", 1, 1)
	m2 := h.unit("M2", 1, 1)
	for _, u := range []int{lead, m1, m2} {
		unitRec(h, u).s16(uTeam, 5)
	}
	rl := unitRec(h, lead)
	setRanking(h, lead, rl, 3)
	joinTeam(h, m1, unitRec(h, m1), lead)
	joinTeam(h, m2, unitRec(h, m2), lead)
	rl.s32(uTaskState, 7)
	unitRec(h, m1).s8(uActive, 1)
	unitRec(h, m2).s8(uActive, 1)
	vm := run(t, h, `INT own INT inh INT lead INT none INT fd INT fd0 INT set INT set0 INT ldr INT ldr0 INT act`, `
		own = FUNC("get_curr_task_state", 1)
		inh = FUNC("get_curr_task_state", 2)
		set = FUNC("set_curr_task_state", 2, 9)
		fd = FUNC("get_follow_unit_distance", 1) fd0 = FUNC("get_follow_unit_distance", 0)
		ldr = FUNC("get_leader_recno", 2) ldr0 = FUNC("get_leader_recno", 1)
		set0 = FUNC("set_curr_task_state", 99, 1)
		FUNC("deactivate_team_member", 2)
		act = FUNC("activate_unit", 3)
	`)
	// Two members: band 2 -> 200 + 2 * 100.
	ints(t, vm, map[string]int{"own": 7, "inh": 7, "set": 1, "set0": 0, "ldr": lead, "ldr0": 0, "act": 3, "fd": 400, "fd0": 0})
	if unitRec(h, m1).u8(uActive) != 0 || unitRec(h, m2).u8(uActive) != 1 {
		t.Errorf("deactivate_team_member(2) must stop the whole team, then activate_unit(3) restarts one: %d %d", unitRec(h, m1).u8(uActive), unitRec(h, m2).u8(uActive))
	}
	if unitRec(h, m1).i32(uTaskState) != 9 {
		t.Errorf("task state %d", unitRec(h, m1).i32(uTaskState))
	}
}

func TestM8bFollowDistanceBands(t *testing.T) {
	for _, c := range []struct{ members, want int }{{1, 300}, {2, 400}, {4, 400}, {5, 500}, {9, 500}, {10, 600}, {16, 600}, {17, 700}, {25, 700}, {26, 200}} {
		h := newM8b()
		lead := h.unit("L", 1, 1)
		rl := unitRec(h, lead)
		makeLeader(h, lead, rl)
		tm := h.Team(lead, false)
		tm[2] = byte(c.members)
		vm := run(t, h, `INT fd`, `fd = FUNC("get_follow_unit_distance", 1)`)
		ints(t, vm, map[string]int{"fd": c.want})
	}
}

func TestM8bItemQueries(t *testing.T) {
	h := newM8b()
	u := h.unit("A", 1, 1)
	h.at(u, 0, 0, 0)
	gate, wall, box, other := h.NewItem(1), h.NewItem(2), h.NewItem(3), h.NewItem(4)
	ig := unitRec2(h, TabItem, other)
	ig.sf32(iPos, 3)
	ig.sf32(iPos+4, 4)
	ig.sf32(iPos+8, 12)
	h.dir[u] = 0
	vm := run(t, h, `INT g1 INT g0 INT w1 INT b1 INT b0 INT bad INT dist INT dist0 INT rot INT rot2 INT ad INT ad0 INT fl INT ret FLOAT px FLOAT pz FLOAT pbad`, `
		g1 = FUNC("is_item_gate", 1) g0 = FUNC("is_item_gate", 2) w1 = FUNC("is_item_wall", 2) b1 = FUNC("is_item_box", 3) b0 = FUNC("is_item_box", 4)
		bad = FUNC("is_item_box", 99)
		dist = FUNC("get_item_dist", 1, 4) dist0 = FUNC("get_item_dist", 1, 99)
		rot = FUNC("get_item_rotation", 1, 4) ad = FUNC("get_item_angle_diff", 1, 4) ad0 = FUNC("get_item_angle_diff", 1, 99)
		fl = FUNC("is_item_on_floor", 4) ret = FUNC("set_item_dir", 4, 90)
		px = FUNC("get_item_pos_x", 4) pz = FUNC("get_item_pos_z", 4) pbad = FUNC("get_item_pos_x", 99)
	`)
	ints(t, vm, map[string]int{"g1": 1, "g0": 0, "w1": 1, "b1": 1, "b0": 0, "bad": 0, "dist": 13, "dist0": 0, "fl": 0, "ret": 1})
	// Target at atan2(4,3) = 53.13 degrees with heading 0: 0x505A00 is heading
	// minus bearing (i17), so -53.13 truncates to -53.
	ints(t, vm, map[string]int{"rot": -53, "ad": -53, "ad0": 0})
	if v, _ := vm.Var("px"); v.F != 3 {
		t.Errorf("px %v", v.F)
	}
	if v, _ := vm.Var("pz"); v.F != 12 {
		t.Errorf("pz %v", v.F)
	}
	if v, _ := vm.Var("pbad"); v.F != 0 || v.T != fscript.Float {
		t.Errorf("pbad %v", v)
	}
	if math.Abs(float64(unitRec2(h, TabItem, other).f32(0x62))-math.Pi/2) > 1e-6 {
		t.Errorf("item heading %v", unitRec2(h, TabItem, other).f32(0x62))
	}
	_, _, _ = gate, wall, box
}

func unitRec2(h UnitHost, t Table, n int) rec { return tabRec(h, t, n) }

func TestM8bBearingAndAngleDiff(t *testing.T) {
	h := newM8b()
	a := h.unit("A", 1, 1)
	b := h.unit("B", 2, 1)
	h.at(a, 0, 0, 0)
	h.at(b, 0, 10, 0)
	h.dir[a] = math.Pi / 2 // facing +y: the target is straight ahead
	h.dir[b] = 0
	vm := run(t, h, `INT d0 INT d1 INT inv INT same`, `
		d0 = FUNC("get_angle_diff", 1, 2) d1 = FUNC("get_angle_diff", 2, 1) inv = FUNC("get_angle_diff", 1, 9)
		same = FUNC("get_angle_diff", 1, 1)
	`)
	ints(t, vm, map[string]int{"d0": 0, "d1": 90, "inv": 0, "same": 0})
}

func TestM8bWillBeAttackedAndKnockDown(t *testing.T) {
	h := newM8b()
	hero := h.unit("H", 1, 1)
	foe := h.unit("F", 2, 1)
	h.at(hero, 0, 0, 0)
	h.at(foe, 10, 0, 0)
	h.dir[foe] = math.Pi // foe faces -x, towards the hero
	unitRec(h, foe).s16(uAction16, 0x1C)
	n := h.nation()
	_ = n
	vm := run(t, h, `INT a INT b INT c`, `a = FUNC("will_be_attacked", 1, 2) b = FUNC("will_be_attacked", 2, 1)`)
	ints(t, vm, map[string]int{"a": 1, "b": 0})
	unitRec(h, foe).s16(uAction16, 0x99)
	vm = run(t, h, `INT a`, `a = FUNC("will_be_attacked", 1, 2)`)
	ints(t, vm, map[string]int{"a": 0})

	// A hostile unit lying down in front of the hero within 60.
	h2 := newM8b()
	n1, n2 := h2.nation(), h2.nation()
	rn := unitRec2(h2, TabNation, n1)
	rn.s8(relSub(rn, n2)+1, 1)
	hero2 := h2.unit("H", n1, 1)
	foe2 := h2.unit("F", n2, 1)
	h2.at(hero2, 0, 0, 0)
	h2.at(foe2, 30, 0, 0)
	unitRec(h2, foe2).s16(uAction16, 0x41)
	vm = run(t, h2, `INT a INT b`, `a = FUNC("is_facing_knock_down_enemy", 1)`)
	ints(t, vm, map[string]int{"a": 1})
	h2.at(foe2, 61, 0, 0)
	vm = run(t, h2, `INT a`, `a = FUNC("is_facing_knock_down_enemy", 1)`)
	ints(t, vm, map[string]int{"a": 0})
	h2.at(foe2, -30, 0, 0) // behind
	vm = run(t, h2, `INT a`, `a = FUNC("is_facing_knock_down_enemy", 1)`)
	ints(t, vm, map[string]int{"a": 0})
	// Rush/energy shortcut: hostile to the hero.
	h2.main = hero2
	vm = run(t, h2, `INT a INT b INT c INT d`, `a = FUNC("can_rush_attack", 2) b = FUNC("can_energy_attack", 2) c = FUNC("can_rush_attack", 9) d = FUNC("can_attack_down", 2)`)
	ints(t, vm, map[string]int{"a": 1, "b": 1, "c": 0, "d": 0})
}

func TestM8bIsUnitParked(t *testing.T) {
	h := newM8b()
	u := h.unit("A", 1, 1)
	pl := h.place("Camp", 1, [6]float32{-100, -100, -100, 100, 100, 100})
	pr := unitRec2(h, TabPlace, pl)
	pr.s32(0xC2, 2)
	pr.sf32(0xC6, 50)
	pr.sf32(0xC6+4, 60)
	pr.sf32(0xC6+8, 0)
	pr.sf32(0x15E+4, 1.5) // facing of slot 1
	r := h.at(u, 55, 60, 0)
	r.s16(uPlace, pl)
	r.s16(6, 1)
	h.dir[u] = 1.55
	parked := func() int {
		vm := run(t, h, `INT p`, `p = FUNC("is_unit_parked", 1)`)
		v, _ := vm.Var("p")
		return v.I
	}
	if parked() != 1 {
		t.Fatal("unit on the slot facing it must be parked")
	}
	h.dir[u] = 1.7
	if parked() != 0 {
		t.Error("facing off by 0.2 rad must not be parked")
	}
	h.dir[u] = 1.5
	h.at(u, 61, 60, 0)
	if parked() != 0 {
		t.Error("11 units away must not be parked")
	}
	h.at(u, 55, 60, 0)
	r.s16(6, 3) // slot past the place's count
	if parked() != 0 {
		t.Error("slot beyond count")
	}
	r.s16(6, 0)
	if parked() != 0 {
		t.Error("no slot")
	}
}

func TestM8bAttachModel(t *testing.T) {
	h := newM8b()
	eng := h.unit("Engine", 1, 3)
	crew1 := h.unit("C1", 1, 1)
	crew2 := h.unit("C2", 1, 1)
	crew3 := h.unit("C3", 1, 1)
	re := h.at(eng, 100, 200, 0)
	re.s16(uAttCan, 1)
	h.dir[eng] = math.Pi / 2 // slot points are rotated 90 degrees
	for _, c := range []int{crew1, crew2, crew3} {
		h.at(c, 0, 0, 0).s16(uAction16, 1)
	}
	vm := run(t, h, `INT none INT can INT x0 INT y0 INT z0 INT bad INT n0 INT m INT f`, `
		none = FUNC("is_all_attached", 1, "F")
		can = FUNC("can_attach", 1)
		x0 = FUNC("get_nearest_attach_point_x", 1, 0) y0 = FUNC("get_nearest_attach_point_y", 1, 0) z0 = FUNC("get_nearest_attach_point_z", 1, 0)
		bad = FUNC("get_nearest_attach_point_x", 99, 0)
		n0 = FUNC("get_nearest_attach_point", 2, 1, "X")
		m = FUNC("is_all_attached", 1, "X") f = FUNC("is_all_attached", 99, "F")
	`)
	// (10,0,5) rotated by 90 degrees about Z = (0,10,5); plus the engine at (100,200,0).
	// x is 100 + 10*cos(float32(pi/2)) = 99.9999996, which __ftol truncates to 99
	// like the original does with the same single-precision matrix.
	ints(t, vm, map[string]int{"none": 0, "can": 1, "x0": 99, "y0": 210, "z0": 5, "bad": -1, "n0": -1, "f": -1})
	// Gender "X" matches no slot: vacuously all attached (once the engine has slots).
	ints(t, vm, map[string]int{"m": 1})

	// Nearest F slot to crew1 at the origin: slot 1 is at (100-20, 200+0) = (80,200),
	// slot 2 at (120,200): slot 1 is nearer; it is reserved for the unit.
	vm = run(t, h, `INT n INT again`, `n = FUNC("get_nearest_attach_point", 2, 1, "F")`)
	ints(t, vm, map[string]int{"n": 1})
	at := h.Side().Attach[eng]
	if at.Res[1] != crew1 {
		t.Fatalf("reservation %v", at.Res)
	}
	// A reserved slot is skipped by the next search.
	vm = run(t, h, `INT n`, `n = FUNC("get_nearest_attach_point", 3, 1, "F")`)
	ints(t, vm, map[string]int{"n": 2})

	// move_and_attach_unit: crew1 -> slot 1 (free; reservation is ignored), crew2 -> slot 2.
	vm = run(t, h, `INT a INT b INT c INT all INT idx INT eng2 FLOAT dist`, `
		a = FUNC("move_and_attach_unit", 2, 1, "F") b = FUNC("move_and_attach_unit", 3, 1, "F") c = FUNC("move_and_attach_unit", 4, 1, "F")
		all = FUNC("is_all_attached", 1, "F") idx = FUNC("get_attaching_index", 3) eng2 = FUNC("get_attaching_unit_recno", 3)
		dist = FUNC("dist_to_attaching_point", 3)
	`)
	ints(t, vm, map[string]int{"a": 1, "b": 1, "c": 0, "all": 1, "idx": 2, "eng2": 1})
	if v, _ := vm.Var("dist"); v.F > 1e-3 {
		t.Errorf("crew moved onto its slot but dist = %v", v.F)
	}
	if got := h.moved[2]; math.Abs(got[0]-80) > 1e-3 || math.Abs(got[1]-200) > 1e-3 {
		t.Errorf("crew1 moved to %v", got)
	}
	// The kind-10 engine gives pose 11 / 12 by slot index; the weapon of slot 2 is created.
	if p := unitRec(h, crew1).i16(uAnimSpec); p != 11 {
		t.Errorf("slot 1 pose %d", p)
	}
	if p := unitRec(h, crew2).i16(uAnimSpec); p != 12 {
		t.Errorf("slot 2 pose %d", p)
	}
	// 0x50A480 on hand slot A: crew2 holds a new item of the slot's weapon
	// type, crew1 (no slot weapon) holds nothing.
	if w := unitRec(h, crew2).i16(uHandA); w == 0 || tabRec(h, TabItem, w).i16(iType) != 4 || unitRec(h, crew1).i16(uHandA) != 0 {
		t.Errorf("hand slot A: crew2 %d, crew1 %d", w, unitRec(h, crew1).i16(uHandA))
	}
	// The pusher slot is still empty.
	vm = run(t, h, `INT m`, `m = FUNC("is_all_attached", 1, "M")`)
	ints(t, vm, map[string]int{"m": 0})

	// Stale occupant: crew2 attached elsewhere -> slot cleared and 0.
	unitRec(h, crew2).s32(uAttEngine, 77)
	vm = run(t, h, `INT f`, `f = FUNC("is_all_attached", 1, "F")`)
	ints(t, vm, map[string]int{"f": 0})
	if at.Occ[2] != 0 {
		t.Errorf("stale slot not cleared: %v", at.Occ)
	}

	// Detach one slot, then all; bad index and bad engine.
	vm = run(t, h, `INT d1 INT d2 INT d3 INT d4 INT da`, `
		d1 = FUNC("detach_unit", 1, 1) d2 = FUNC("detach_unit", 1, 7) d3 = FUNC("detach_unit", 99, 0) d4 = FUNC("detach_unit", 1, -1)
		da = FUNC("get_attaching_unit_recno", 2)
	`)
	ints(t, vm, map[string]int{"d1": 1, "d2": 0, "d3": -1, "d4": 1, "da": 0})
	if unitRec(h, crew1).i32(uAttEngine) != 0 || unitRec(h, crew1).i32(uAttCache) != -1 || unitRec(h, crew1).i16(uAnimSpec) != 0 {
		t.Errorf("crew1 not released")
	}
	for i, o := range at.Occ {
		if o != 0 {
			t.Errorf("slot %d still held by %d", i, o)
		}
	}
}

func TestM8bAttachUnitRequiresRangeFacingAndAction(t *testing.T) {
	h := newM8b()
	eng := h.unit("Engine", 1, 3)
	crew := h.unit("C", 1, 1)
	h.at(eng, 0, 0, 0).s16(uAttCan, 1)
	rc := h.at(crew, 0, 20, 0) // on the first F slot (0,20)
	rc.s16(uAction16, 1)
	call := func(dist int) int {
		vm := run(t, h, `INT a`, `a = FUNC("attach_unit", 2, 1, "F", `+itoa(dist)+`)`)
		v, _ := vm.Var("a")
		return v.I
	}
	h.dir[crew] = 0.5
	if call(30) != 0 {
		t.Error("unit not facing the slot direction must fail")
	}
	h.dir[crew] = 0
	rc.s16(uAction16, 0x99)
	if call(30) != 0 {
		t.Error("action outside 0x508AB0's set must fail")
	}
	rc.s16(uAction16, 1)
	h.at(crew, 0, 100, 0)
	if call(30) != 0 {
		t.Error("too far must fail")
	}
	h.at(crew, 0, 25, 0)
	if call(30) != 1 {
		t.Fatal("close, facing, free: must attach")
	}
	if h.Side().Attach[eng].Occ[1] != crew || rc.i32(uAttIndex) != 1 {
		t.Errorf("slot state %v idx %d", h.Side().Attach[eng].Occ, rc.i32(uAttIndex))
	}
	if h.deg[crew] != 0 { // engine heading 0 + slot facing 0
		t.Errorf("crew heading %v", h.deg[crew])
	}
	vm := run(t, h, `INT a INT b`, `a = FUNC("attach_unit", 2, 1, "Q", 30) b = FUNC("attach_unit", 9, 1, "F", 30)`)
	ints(t, vm, map[string]int{"a": -1, "b": -1})
}

func TestM8bTeamBuiltins(t *testing.T) {
	h := newM8b()
	n1, n2 := h.nation(), h.nation()
	h.nations["FRENCH"] = n2
	lead := h.unit("L", n1, 1)
	m := h.unit("M", n1, 1)
	other := h.unit("O", n1, 1)
	rl, rm := unitRec(h, lead), unitRec(h, m)
	setRanking(h, lead, rl, 3)
	setUnitTeam(h, lead, 8)
	setUnitTeam(h, m, 8)
	unitRec(h, other).s16(uTeam, 8)
	h.at(lead, 100, 100, 5).s32(uRegion, 4)
	rm.sf32(uFormOffset, 3)
	rm.sf32(uFormOffset+4, -2)
	rm.sf32(uFormOffset+8, 1)
	h.dir[lead] = math.Pi / 2
	vm := run(t, h, `INT r0 INT bad INT rec INT n2 INT nbad`, `
		r0 = FUNC("set_team_member_pos", 1)
		bad = FUNC("set_team_nation2", 8, "NOWHERE")
		n2 = FUNC("set_team_nation2", 8, "FRENCH")
		rec = FUNC("recruit_team_member", 1, "SOLDIER", 3)
	`)
	ints(t, vm, map[string]int{"r0": 0, "bad": 0, "n2": 1, "rec": 1})
	if rm.f32(uPos) != 103 || rm.f32(uPos+4) != 98 || rm.f32(uPos+8) != 6 || rm.i32(uRegion) != 4 {
		t.Errorf("member pos %v %v %v region %d", rm.f32(uPos), rm.f32(uPos+4), rm.f32(uPos+8), rm.i32(uRegion))
	}
	if math.Abs(h.deg[m]-90) > 1e-4 {
		t.Errorf("member heading %v", h.deg[m])
	}
	if unitRec(h, other).i16(uNation) != n2 || rl.i16(uNation) != n2 {
		t.Errorf("nation by team id: %d %d", unitRec(h, other).i16(uNation), rl.i16(uNation))
	}
	tm := h.Team(lead, false)
	if int(int8(tm[2])) != 1+3 { // m plus three recruits
		t.Errorf("team size %d", tm[2])
	}
	if len(h.recs[TabUnit]) != 3+3 {
		t.Errorf("units %d", len(h.recs[TabUnit]))
	}
	// Capped at 0x14 members.
	tm[2] = 0x14
	vm = run(t, h, `INT rec`, `rec = FUNC("recruit_team_member", 1, "SOLDIER", 5)`)
	if len(h.recs[TabUnit]) != 6 {
		t.Errorf("recruited past the cap: %d units", len(h.recs[TabUnit]))
	}
	// A host without a spawner leaves it unimplemented.
	vm = run(t, h.memUnits, `INT rec`, `rec = FUNC("recruit_team_member", 1, "SOLDIER", 1)`)
	_ = vm
}

func TestM8bPlaceQueries(t *testing.T) {
	h := newM8b()
	n1, n2 := h.nation(), h.nation()
	h.nations["FRENCH"] = n2
	h.nations["ENGLISH"] = n1
	rn := unitRec2(h, TabNation, n1)
	rn.s8(relSub(rn, n2)+1, 1)
	pl := h.place("Camp", 1, [6]float32{0, 0, -10, 100, 100, 10})
	me := h.unit("Me", n1, 1)
	foe := h.unit("Foe", n2, 1)
	cit := h.unit("Cit", n2, 4)
	h.uInfo[4] = UnitTypeInfo{Class: 0}
	h.at(me, 500, 500, 0)
	h.at(foe, 50, 50, 0)
	h.at(cit, 60, 60, 0)
	vm := run(t, h, `INT e INT e2 INT n INT n2 INT ncit INT nonation INT badplace INT va`, `
		e = FUNC("enemy_exist_in_place", 1, 1) n = FUNC("number_of_people_by_nation_in_place", 1, "FRENCH")
		n2 = FUNC("number_of_people_by_nation_in_place", 1, "ENGLISH") nonation = FUNC("number_of_people_by_nation_in_place", 1, "")
		badplace = FUNC("enemy_exist_in_place", 9, 1) va = FUNC("get_place_unit_view_angle", 1)
	`)
	ints(t, vm, map[string]int{"e": 1, "n": 1, "n2": 0, "nonation": 0, "badplace": 0})
	// Without the foe, the citizen alone does not count by nation.
	unitRec(h, foe).s32(uHP, 0)
	vm = run(t, h, `INT n INT e`, `n = FUNC("number_of_people_by_nation_in_place", 1, "FRENCH") e = FUNC("enemy_exist_in_place", 1, 1)`)
	ints(t, vm, map[string]int{"n": 0, "e": 1}) // the citizen is hostile (enemy_exist counts every unit), but is not "people"
	_ = pl
	unitRec2(h, TabPlace, 1).sf32(pView, 2.9)
	vm = run(t, h, `INT va`, `va = FUNC("get_place_unit_view_angle", 1)`)
	ints(t, vm, map[string]int{"va": 166}) // 2.9 / 0.017453292 truncated: degrees [C i59]
}

// TestViewAngleRoundTripI59: set stores float32(deg * float32 0.017453292), get
// divides back and truncates, so many degrees come back one lower (i59 Q1).
func TestViewAngleRoundTripI59(t *testing.T) {
	h := newM8b()
	h.place("Camp", 1, [6]float32{0, 0, -10, 100, 100, 10})
	for _, c := range [][2]int{{0, 0}, {4, 4}, {5, 4}, {10, 9}, {13, 12}, {180, 180}, {360, 360}} {
		vm := run(t, h, `INT va`, fmt.Sprintf(`FUNC("set_place_unit_view_angle", 1, %d) va = FUNC("get_place_unit_view_angle", 1)`, c[0]))
		ints(t, vm, map[string]int{"va": c[1]})
	}
}

func TestM8bBribeFlagAndFacility(t *testing.T) {
	h := newM8b()
	pl := h.place("Camp", 1, [6]float32{0, 0, -10, 100, 100, 10})
	a := h.unit("A", 2, 1)
	b := h.unit("B", 2, 1)
	c := h.unit("C", 2, 5)
	d := h.unit("D", 2, 1)
	h.at(a, 10, 10, 0)
	h.at(b, 20, 20, 0).s16(uBribe, 2)
	h.at(c, 30, 30, 0)
	h.at(d, 500, 500, 0)
	vm := run(t, h, `INT r INT bad`, `r = FUNC("set_units_in_place_can_bribe_flag", 1, 1, 1) bad = FUNC("set_units_in_place_can_bribe_flag", 1, 9, 1)`)
	ints(t, vm, map[string]int{"r": 1, "bad": 0})
	if unitRec(h, a).i16(uBribe) != 1 || unitRec(h, b).i16(uBribe) != 2 || unitRec(h, c).i16(uBribe) != 0 || unitRec(h, d).i16(uBribe) != 0 {
		t.Errorf("bribe flags %d %d %d %d", unitRec(h, a).i16(uBribe), unitRec(h, b).i16(uBribe), unitRec(h, c).i16(uBribe), unitRec(h, d).i16(uBribe))
	}
	// is_inside_facility: facility +0x6D names the place.
	fn := h.add(TabFacility)
	rec(h.recs[TabFacility][fn-1]).s32(0x6D, pl)
	unitRec2(h, TabPlace, pl).s32(pActive, 1)
	h.at(a, 10, 10, 0).s32(uRegion, 1)
	vm = run(t, h, `INT in INT out INT badf`, `in = FUNC("is_inside_facility", 1, 1) out = FUNC("is_inside_facility", 4, 1) badf = FUNC("is_inside_facility", 1, 9)`)
	ints(t, vm, map[string]int{"in": 1, "out": 0, "badf": 0})
}

func TestM8bUnimplementedStubsKeepOriginalResultTypes(t *testing.T) {
	h := newM8b()
	u := h.unit("A", 1, 1)
	_ = u
	vm := run(t, h, `INT a INT b INT c INT d INT e INT f FLOAT g FLOAT i INT j INT k`, `
		a = FUNC("is_facing_enemy", 1, 1) b = FUNC("get_default_weapon", 1) c = FUNC("get_default_weapon", 9)
		d = FUNC("drop_item_on_floor", 1, 99, 0) e = FUNC("switch_controllable_unit", 0) f = FUNC("get_minimap_icon_display_enable", 3)
		g = FUNC("unit_dist_to_track", 1, 2, 0) i = FUNC("get_unit_cur_track_recno", 1)
		j = FUNC("switch_unit_model", 1, 1) k = FUNC("enable_unit_physic", 1, 0)
	`)
	ints(t, vm, map[string]int{"a": 1, "b": 1, "c": 0, "d": 0, "e": 1, "f": 0, "j": 1, "k": 1}) // a: zero displacement, heading 0 compare equal
	if v, _ := vm.Var("g"); v.T != fscript.Float || v.F != 0 {
		t.Errorf("unit_dist_to_track %v", v)
	}
	if h.Side().Get("model:1") != 1 {
		t.Errorf("model switch not recorded")
	}
	if got := h.World().Misc.SwitchRequests; len(got) != 1 || got[0] != 0 {
		t.Errorf("switch requests %v", got)
	}
}

// itemSearchHost records the 0x503680 arguments search_for_item passes.
type itemSearchHost struct {
	*m8bHost
	args []any
	ret  int
}

func (h *itemSearchHost) SearchItem(u int, filter string, r, flag int) int {
	h.args = []any{u, filter, r, flag}
	return h.ret
}

// search_for_item is 0x6519D0(unit, filter, range, flag) -> 0x503680: the
// shipped call search_for_item(u, "EW", 6000, 0) reaches the host search with
// those arguments; a host without the item search finds nothing.
func TestM8bSearchForItemAndAnimSpecial(t *testing.T) {
	h := newM8b()
	u := h.unit("A", 1, 1)
	vm := run(t, h, `INT none INT a INT b`, `
		none = FUNC("search_for_item", 1, "EW", 6000, 0)
		a = FUNC("change_animation_special", 1, "HAPPY") b = FUNC("change_animation_special", 9, "HAPPY")
	`)
	ints(t, vm, map[string]int{"none": 0, "a": 1, "b": 0})
	if unitRec(h, u).i16(uAnimSpec) != 2 {
		t.Errorf("pose %d", unitRec(h, u).i16(uAnimSpec))
	}
	sh := &itemSearchHost{m8bHost: newM8b(), ret: 7}
	sh.unit("A", 1, 1)
	vm = run(t, sh, `INT got INT bad`, `got = FUNC("search_for_item", 1, "EW", 6000, 0) bad = FUNC("search_for_item", 9, "EW", 6000, 0)`)
	ints(t, vm, map[string]int{"got": 7, "bad": 0})
	if fmt.Sprint(sh.args) != "[1 EW 6000 0]" {
		t.Errorf("search args %v", sh.args)
	}
}

func TestM8bActivationAndStopTasks(t *testing.T) {
	h := newM8b()
	a := h.unit("A", 1, 1)
	b := h.unit("B", 1, 1)
	ra, rb := unitRec(h, a), unitRec(h, b)
	ra.s8(uActive, 1)
	rb.s16(uTeam, 3)
	rb.s32(uTask, 0xF)
	rb.s32(uTaskUnit, 3)
	rb.s32(uAttCache, 0)
	rb.s32(uAttEngine, 3)
	eng := h.unit("E", 1, 3)
	unitRec(h, eng).s16(uAttCan, 1)
	at := attachSlots(h, eng, 3)
	at.Occ[0], at.Res[0] = b, b
	vm := run(t, h, `INT d INT s INT all`, `d = FUNC("deactivate_unit", 1) s = FUNC("stop_all_team_task", 3) all = FUNC("activate_all_unit")`)
	ints(t, vm, map[string]int{"d": 1, "s": 1, "all": 1})
	if ra.u8(uActive) != 0 {
		t.Errorf("unit still active")
	}
	if at.Occ[0] != 0 || at.Res[0] != 0 || rb.i32(uAttCache) != -1 || rb.i32(uAttEngine) != 0 {
		t.Errorf("crew slot not freed: %v %v cache %d", at.Occ, at.Res, rb.i32(uAttCache))
	}
}

// gameFake is a GameHost over the in-memory unit host.
type gameFake struct {
	*m8bHost
	down      bool
	tracks    map[int][2][3]float32
	icons     map[string]bool
	noMinimap bool
	switched  []int
	capacity  int
	defaulted []int
}

func (g *gameFake) UnitCanAttackDown(u int) bool { return g.down }
func (g *gameFake) TrackEnds(t int) (a, b [3]float32, ok bool) {
	e, ok := g.tracks[t]
	return e[0], e[1], ok
}
func (g *gameFake) MinimapIconEnabled(n string) (bool, bool) { return g.icons[n], !g.noMinimap }
func (g *gameFake) SwitchControllable(a int)                 { g.switched = append(g.switched, a) }
func (g *gameFake) DefaultWeapon(u int)                      { g.defaulted = append(g.defaulted, u) }

// Q4.27: the six script built-ins reach the live game through GameHost and
// keep the original's zero answers without it or for unknown objects.
func TestQ427SixIntegrations(t *testing.T) {
	g := &gameFake{m8bHost: newM8b(), down: true, icons: map[string]bool{"Gate": true},
		tracks: map[int][2][3]float32{7: {{30, 40, 0}, {300, 400, 0}}}}
	u := g.unit("A", 1, 1)
	_ = u
	// facing: the bearing (0,10) is 90 degrees = byte 64 -> 90 exactly; an
	// unequal or unquantised heading is not "facing".
	o := g.unit("B", 1, 1)
	unitRec2(g, TabUnit, u).sf32(uPos, 0)
	unitRec2(g, TabUnit, o).sf32(uPos+4, 10)
	unitRec2(g, TabUnit, u).sf32(uHeading, 90)
	vm := run(t, g, `INT a INT b INT c INT d INT e INT f FLOAT n FLOAT m FLOAT z`, `
		a = FUNC("is_facing_enemy", 1, 2)
		b = FUNC("can_attack_down", 1)
		n = FUNC("unit_dist_to_track", 1, 7, 0) m = FUNC("unit_dist_to_track", 1, 7, 1) z = FUNC("unit_dist_to_track", 1, 8, 0)
		c = FUNC("get_default_weapon", 1)
		d = FUNC("get_minimap_icon_display_enable", "Gate") e = FUNC("get_minimap_icon_display_enable", "Nope")
		f = FUNC("switch_controllable_unit", 3)
	`)
	ints(t, vm, map[string]int{"b": 1, "c": 1, "d": 1, "e": 0, "f": 1})
	if v, _ := vm.Var("a"); v.AsInt() != 1 {
		t.Fatalf("due-north displacement against desired heading 90: a=%v", v)
	}
	if !FacingEquals(0, 10, 90) || FacingEquals(0, 10, 88) {
		t.Fatal("exact equality of the quantised bearing")
	}
	if v, _ := vm.Var("n"); v.F != 50 {
		t.Errorf("first key distance %v", v.F) // (30,40)
	}
	if v, _ := vm.Var("m"); math.Abs(v.F-500) > 1e-6 {
		t.Errorf("last key distance %v", v.F) // (300,400)
	}
	if v, _ := vm.Var("z"); v.F != 0 {
		t.Errorf("unknown track %v", v.F)
	}
	if len(g.switched) != 1 || g.switched[0] != 3 || len(g.defaulted) != 1 {
		t.Errorf("hooks %v %v", g.switched, g.defaulted)
	}
	g.noMinimap = true
	vm = run(t, g, `INT d`, `d = FUNC("get_minimap_icon_display_enable", "Gate")`)
	ints(t, vm, map[string]int{"d": 0})
}

func TestFacingEqualsQuantisesBearing(t *testing.T) {
	if !FacingEquals(0, 0, 0) || FacingEquals(0, 0, 1) {
		t.Fatal("zero vector -> 0")
	}
	// +X axis is byte 0 = 0 degrees; the desired heading must match exactly.
	if !FacingEquals(10, 0, 0) || FacingEquals(10, 0, 1) {
		t.Fatal("0 degrees")
	}
	// a negative bearing wraps through the low byte: -90 deg -> byte 192 -> 270
	if !FacingEquals(0, -10, 270) {
		t.Fatal("wrapped byte")
	}
}

func (g *gameFake) TeamCapacity(l, n int) (int, bool) { return g.capacity, g.capacity > 0 }

// share_team_member honours the host's capacity (0x448080 with equipment):
// with capacity 1 only one member moves, without a host answer the plain
// leadership capacity (>= 9) lets two move (the original's every-other quirk).
func TestShareTeamMemberUsesHostCapacity(t *testing.T) {
	share := func(capacity int) int {
		g := &gameFake{m8bHost: newM8b(), capacity: capacity}
		g.nation()
		l1, a, b := g.unit("L1", 1, 1), g.unit("A", 1, 1), g.unit("B", 1, 1)
		c := g.unit("C", 1, 1)
		l2 := g.unit("L2", 1, 1)
		run(t, g, "INT x", `
			FUNC("set_unit_ranking", 1, "GENERAL") FUNC("set_unit_ranking", 5, "GENERAL")
			FUNC("set_unit_team", 1, 5) FUNC("set_unit_team", 2, 5) FUNC("set_unit_team", 3, 5) FUNC("set_unit_team", 4, 5)
			FUNC("set_unit_team", 5, 6)
			x = FUNC("share_team_member", 5, 1, 2)`)
		_, _, _, _ = l1, a, b, c
		return len(teamMembers(g.Team(l2, false)))
	}
	if got := share(1); got != 1 {
		t.Fatalf("capacity 1: destination holds %d", got)
	}
	if got := share(0); got != 2 {
		t.Fatalf("no host capacity: destination holds %d", got)
	}
}
