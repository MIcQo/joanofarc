package script

import (
	"encoding/binary"
	"strings"
	"testing"
)

// memUnits is an in-memory UnitHost: packed records per table, a type table by
// code, a team struct per leader and a side-state store.
type memUnits struct {
	BaseHost
	recs    [5][][]byte // index 0 = recno 1
	teams   map[int][]byte
	side    SideState
	uTypes  map[string]int
	uInfo   map[int]UnitTypeInfo
	iTypes  map[string]int
	iInfo   map[int]ItemTypeInfo
	nations map[string]int
	main    int
	rts     int
	quit    int
	order   int
	search  map[int]int // SearchForUnit(u,"E",...) result by unit
}

func newMem() *memUnits {
	return &memUnits{
		teams: map[int][]byte{}, uTypes: map[string]int{"SOLDIER": 1, "SIEGE": 2},
		uInfo:   map[int]UnitTypeInfo{1: {Class: 1, Flags: 0x2443}, 2: {Class: 8}},
		iTypes:  map[string]int{"gate": 1, "wall": 2, "box": 3, "key": 4, "flag_e": 5, "flag_f": 6},
		iInfo:   map[int]ItemTypeInfo{1: {Class: 1, Code: "gate"}, 2: {Class: 4, Code: "wall"}, 3: {Class: 10, Code: "box"}, 4: {Class: 0, Code: "key", MaxLevel: 3, MinLevel: 1}, 5: {Class: 4, Code: "flag_e"}, 6: {Class: 4, Code: "flag_f"}},
		nations: map[string]int{"ENGLISH": 1, "FRENCH": 2}, search: map[int]int{},
	}
}

func (m *memUnits) add(t Table) int {
	m.recs[t] = append(m.recs[t], make([]byte, RecSize[t]))
	return len(m.recs[t])
}

func (m *memUnits) unit(name string, nation, typ int) int {
	n := m.add(TabUnit)
	r := rec(m.recs[TabUnit][n-1])
	r.s16(0, n)
	r.s16(uNation, nation)
	r.s16(uType, typ)
	r.s32(uHP, 100)
	r.s32(uBaseMaxHP, 100)
	r.s32(uRegion, 1)
	copy(r[uName:], name)
	return n
}

func (m *memUnits) nation() int {
	n := m.add(TabNation)
	rec(m.recs[TabNation][n-1]).s16(0, n)
	return n
}

func (m *memUnits) place(name string, nation int, box [6]float32) int {
	n := m.add(TabPlace)
	r := rec(m.recs[TabPlace][n-1])
	copy(r[pName:], name)
	r.s32(pNation, nation)
	r.s32(pActive, 1)
	for i, f := range box {
		r.sf32(pBox+4*i, f)
	}
	return n
}

func (m *memUnits) Slots(t Table) int { return len(m.recs[t]) }
func (m *memUnits) Rec(t Table, n int) []byte {
	if n < 1 || n > len(m.recs[t]) {
		return nil
	}
	return m.recs[t][n-1]
}
func (m *memUnits) Touch(Table, int)        {}
func (m *memUnits) Side() *SideState        { return &m.side }
func (m *memUnits) UnitTypeID(c string) int { return m.uTypes[strings.ToUpper(c)] }
func (m *memUnits) UnitTypeInfo(i int) UnitTypeInfo {
	return m.uInfo[i]
}
func (m *memUnits) ItemTypeID(c string) int         { return m.iTypes[c] }
func (m *memUnits) ItemTypeInfo(i int) ItemTypeInfo { return m.iInfo[i] }
func (m *memUnits) NationID(n string) int           { return m.nations[strings.ToUpper(n)] }
func (m *memUnits) Hostile(a, b int) bool {
	if a == b {
		return false
	}
	if a == 0 || b == 0 {
		return true
	}
	if na := nationOf(m, a); na != nil {
		return na.u8(relSub(na, b)+1) != 0
	}
	return true
}
func (m *memUnits) Team(u int, create bool) []byte {
	if t, ok := m.teams[u]; ok {
		return t
	}
	if !create {
		return nil
	}
	m.teams[u] = make([]byte, 0x58)
	rec(m.recs[TabUnit][u-1]).s32(uTeamPtr, 1)
	return m.teams[u]
}
func (m *memUnits) DropTeam(u int) {
	delete(m.teams, u)
	rec(m.recs[TabUnit][u-1]).s32(uTeamPtr, 0)
}
func (m *memUnits) DeleteUnit(u int) { m.recs[TabUnit][u-1] = nil }
func (m *memUnits) NewItem(t int) int {
	n := m.add(TabItem)
	rec(m.recs[TabItem][n-1]).s16(iType, t)
	return n
}
func (m *memUnits) DeleteItem(i int) { m.recs[TabItem][i-1] = nil }
func (m *memUnits) AddExperience(u, xp int) {
	r := rec(m.recs[TabUnit][u-1])
	r.s32(uXP, r.i32(uXP)+xp)
}
func (m *memUnits) SetLevel(u, l int) bool {
	rec(m.recs[TabUnit][u-1]).s16(uLevel, l)
	return true
}
func (m *memUnits) MainUnit() int           { return m.main }
func (m *memUnits) CurrOrder(u int) int     { return m.order }
func (m *memUnits) TrackID(n string) int    { return len(n) }
func (m *memUnits) CharMoveMode() int       { return m.rts }
func (m *memUnits) QuitRTSMode()            { m.quit++ }
func (m *memUnits) SellListID(c string) int { return len(c) }
func (m *memUnits) SearchForUnit(u int, f string, r int) int {
	return m.search[u]
}

// run executes body (declarations + statements) once and returns the INT/STRING
// variables named in vars.
func run(t *testing.T, h Host, decl, body string) *VM {
	t.Helper()
	vm := New(parse(t, "{ "+decl+"\n"+body+" }", nil), Config{Host: h})
	vm.Tick()
	if vm.Err != nil {
		t.Fatal(vm.Err)
	}
	return vm
}

func ints(t *testing.T, vm *VM, want map[string]int) {
	t.Helper()
	for k, w := range want {
		if v, ok := vm.Var(k); !ok || v.I != w {
			t.Errorf("%s = %v, want %d", k, v, w)
		}
	}
}

func TestUnitQueriesAndSetters(t *testing.T) {
	m := newMem()
	a := m.unit("Alpha", 2, 1)
	b := m.unit("alpha", 2, 1) // same name, higher recno: the descending scan finds it first
	c := m.unit("Gamma", 1, 1)
	_ = a
	rec(m.recs[TabUnit][c-1]).s32(uHP, 0) // dead
	vm := run(t, m, `INT s1 INT s2 INT s3 INT d1 INT d2 INT d3 INT d4 INT db1 INT db2 INT db3 INT db4 STRING nm INT lv0 INT lv INT hp INT del INT del0`, `
		s1 = FUNC("search_unit_by_name", "ALPHA")
		s2 = FUNC("search_unit_by_name", "nobody")
		s3 = FUNC("search_unit_by_name", "")
		d1 = FUNC("is_unit_dead", 3)
		d2 = FUNC("is_unit_dead", 1)
		d3 = FUNC("is_unit_dead", 99)
		d4 = FUNC("is_unit_dead", 0)
		db1 = FUNC("is_unit_dead_by_name", 99, "Alpha")
		db2 = FUNC("is_unit_dead_by_name", 1, "Beta")
		db3 = FUNC("is_unit_dead_by_name", 1, "alpha")
		db4 = FUNC("is_unit_dead_by_name", 3, "Gamma")
		FUNC("set_unit_name", 1, "Renamed")
		nm = FUNC("get_unit_name", 1)
		lv0 = FUNC("get_unit_level", 99)
		FUNC("set_unit_level", 1, 4)
		lv = FUNC("get_unit_level", 1)
		FUNC("add_unit_experience", 1, 250)
		hp = FUNC("get_unit_hp_percentage", 1)
		del0 = FUNC("del_unit", 99)
		del = FUNC("del_unit", 2)
	`)
	ints(t, vm, map[string]int{"s1": b, "s2": 0, "s3": 0, "d1": 1, "d2": 0, "d3": 0, "d4": 0,
		"db1": 1, "db2": 1, "db3": 0, "db4": 1, "lv0": -1, "lv": 4, "hp": 100, "del0": 0, "del": 1})
	if v, _ := vm.Var("nm"); v.S != "Renamed" {
		t.Errorf("name %q", v.S)
	}
	if rec(m.recs[TabUnit][0]).i32(uXP) != 250 {
		t.Errorf("xp")
	}
	if m.recs[TabUnit][1] != nil {
		t.Errorf("unit 2 not deleted")
	}
}

func TestUnitFlagSettersReturnCodes(t *testing.T) {
	m := newMem()
	u := m.unit("U", 1, 1)
	// name: (valid result, invalid result, offset, size, value)
	cases := []struct {
		fn              string
		ok, bad         int
		check           func(r rec) int
		extra, wantStor int
	}{
		{"set_unit_retreat", 1, 1, func(r rec) int { return r.i32(uRetreat) }, 5, 5},
		{"set_interact_unit_recno", 1, 1, func(r rec) int { return r.i16(uInteractU) }, 7, 7},
		{"set_interact_item_recno", 1, 1, func(r rec) int { return r.i16(uInteractI) }, 8, 8},
		{"set_unit_armor_id", 1, 1, func(r rec) int { return r.i16(uArmorID) }, 9, 9},
		{"set_unit_vision_range", 1, 0, func(r rec) int { return r.i32(uVision) }, 300, 300},
		{"set_unit_drop_item_level", 1, 0, func(r rec) int { return r.i32(uDropLevel) }, 4, 4},
		{"set_unit_hide_in_command_interface", 1, 0, func(r rec) int { return r.u8(uHideCmd) }, 1, 1},
		{"set_prisoner_can_be_attacked_flag", 1, 0, func(r rec) int { return r.u8(uPrisonAtk) }, 1, 1},
		{"set_unit_degree", 1, 0, func(r rec) int { return int(r.f32(uHeading)) }, 90, 90},
	}
	for _, c := range cases {
		t.Run(c.fn, func(t *testing.T) {
			vm := run(t, m, "INT ok INT bad", `ok = FUNC("`+c.fn+`", 1, `+itoa(c.extra)+`)
				bad = FUNC("`+c.fn+`", 77, `+itoa(c.extra)+`)`)
			ints(t, vm, map[string]int{"ok": c.ok, "bad": c.bad})
			if got := c.check(rec(m.recs[TabUnit][u-1])); got != c.wantStor {
				t.Errorf("stored %d want %d", got, c.wantStor)
			}
		})
	}
	vm := run(t, m, "INT g1 INT g2 INT g3 INT g4", `
		g1 = FUNC("get_unit_retreat", 1)
		g2 = FUNC("get_unit_retreat", 50)
		g3 = FUNC("get_interact_unit_recno", 1)
		g4 = FUNC("get_unit_armor_id", 1)`)
	ints(t, vm, map[string]int{"g1": 5, "g2": 0, "g3": 7, "g4": 9})
}

func TestSetUnitDropItemAndRiding(t *testing.T) {
	m := newMem()
	u := m.unit("U", 1, 1)
	m.unit("Horse", 0, 1)
	m.unit("Cart", 0, 1)
	m.iInfo[4] = ItemTypeInfo{Code: "key", MinLevel: 6}
	vm := run(t, m, "INT a INT b INT c INT d INT e INT f INT g", `
		a = FUNC("set_unit_drop_item_id", 1, 4)
		b = FUNC("set_unit_drop_item_id", 55, 4)
		c = FUNC("set_unit_ride_horse", 1, 2)
		d = FUNC("get_unit_riding_recno", 1)
		e = FUNC("set_unit_ride_cart", 1, 3)
		f = FUNC("set_unit_ride_off_cart", 1)
		g = FUNC("set_unit_ride_cart", 55, 3)`)
	ints(t, vm, map[string]int{"a": 1, "b": 0, "c": u, "d": 2, "e": u, "f": 1, "g": 0})
	r := rec(m.recs[TabUnit][0])
	if r.i16(uDropItem) != 4 || r.i32(uDropLevel) != 6 {
		t.Errorf("drop item %d level %d", r.i16(uDropItem), r.i32(uDropLevel))
	}
	if r.i32(uCartRider) != 0 || rec(m.recs[TabUnit][2]).i32(uCartCart) != 0 {
		t.Errorf("cart link not cleared")
	}
}

func TestCutSceneProcessFlags(t *testing.T) {
	m := newMem()
	l := m.unit("L", 1, 1)
	a := m.unit("A", 1, 1)
	b := m.unit("B", 1, 1)
	m.nation()
	run(t, m, "INT x", `
		FUNC("set_unit_ranking", 1, "GENERAL")
		FUNC("set_unit_team", 1, 5)
		FUNC("set_unit_team", 2, 5)
		FUNC("set_unit_team", 3, 5)
		x = FUNC("set_unit_team_can_process_in_cut_scene", 1, 1)`)
	for _, u := range []int{l, a, b} {
		if rec(m.recs[TabUnit][u-1]).u8(uCanProcess) != 1 {
			t.Errorf("unit %d flag", u)
		}
	}
	vm := run(t, m, "INT bad INT all INT one", `
		bad = FUNC("set_unit_can_process_in_cut_scene", 40, 1)
		FUNC("set_unit_can_process_in_cut_scene", 0, 0)
		all = FUNC("set_unit_can_process_in_cut_scene", 0, 0)
		one = FUNC("set_unit_can_process_in_cut_scene", 2, 1)`)
	ints(t, vm, map[string]int{"bad": 0, "all": 1, "one": 1})
	if rec(m.recs[TabUnit][0]).u8(uCanProcess) != 0 || rec(m.recs[TabUnit][1]).u8(uCanProcess) != 1 {
		t.Errorf("flags after 0 / 1")
	}
}

func TestTeams(t *testing.T) {
	m := newMem()
	m.nation() // slot 1 = ENGLISH
	m.nation() // slot 2 = FRENCH
	l := m.unit("Leader", 2, 1)
	a := m.unit("A", 2, 1)
	b := m.unit("B", 2, 1)
	o := m.unit("Other", 2, 1)
	vm := run(t, m, "INT r INT j1 INT j2 INT lead INT size INT usize INT usz0 INT con INT none", `
		r = FUNC("set_unit_ranking", 1, "GENERAL")
		j1 = FUNC("set_unit_team", 2, 7)
		FUNC("set_unit_team", 1, 7)
		j2 = FUNC("set_unit_team", 3, 7)
		lead = FUNC("get_unit_team_leader_by_team_id", 7)
		size = FUNC("get_team_size", 7)
		usize = FUNC("get_unit_team_size", 3)
		usz0 = FUNC("get_unit_team_size", 4)
		con = FUNC("contain_team_member", 7)
		none = FUNC("get_unit_team_leader_by_team_id", 99)`)
	// A set its team before the leader had the id (no leader yet: returns 0);
	// setting the leader's id then gathers A; B joins directly.
	ints(t, vm, map[string]int{"r": l, "j1": 0, "j2": 1, "lead": l, "size": 2, "usize": 2, "usz0": 0, "con": 1, "none": 0})
	_ = o
	if got := teamMembers(m.teams[l]); len(got) != 2 || got[0] != a || got[1] != b {
		t.Fatalf("members %v", got)
	}
	if rec(m.recs[TabUnit][a-1]).i16(uLeader) != l || rec(m.recs[TabUnit][a-1]).i16(uTeam) != 7 {
		t.Errorf("member link")
	}

	vm = run(t, m, "INT n INT bad INT prisoner INT cf", `
		n = FUNC("set_team_nation", 7, "ENGLISH")
		bad = FUNC("set_team_nation", 99, "ENGLISH")
		FUNC("set_team_control_flag", 7, 0)
		FUNC("set_team_prisoner", 7, 1, 9)
		FUNC("disable_team_drop_item", 7)`)
	ints(t, vm, map[string]int{"n": 1, "bad": 0})
	for _, u := range []int{l, a, b} {
		r := rec(m.recs[TabUnit][u-1])
		if r.i16(uNation) != 1 || r.u8(uControl) != 1 || r.u8(uPrisoner) != 1 || r.u8(uPrisoner2) != 9 {
			t.Errorf("unit %d nation %d control %d prisoner %d/%d", u, r.i16(uNation), r.u8(uControl), r.u8(uPrisoner), r.u8(uPrisoner2))
		}
	}
	run(t, m, "INT x", `x = FUNC("free_team_prisoner", 7)`)
	if rec(m.recs[TabUnit][a-1]).u8(uPrisoner) != 0 {
		t.Errorf("prisoner not freed")
	}
	// kill_team: every member and the leader lose their HP.
	run(t, m, "INT x", `x = FUNC("kill_team", 7)`)
	for _, u := range []int{l, a, b} {
		if r := rec(m.recs[TabUnit][u-1]); r.i32(uHP) != 0 {
			t.Errorf("unit %d hp %d", u, r.i32(uHP))
		}
	}
	// del_unit_team deletes the leader and its members.
	run(t, m, "INT x", `x = FUNC("del_unit_team", 7)`)
	for _, u := range []int{l, a, b} {
		if m.recs[TabUnit][u-1] != nil {
			t.Errorf("unit %d survives", u)
		}
	}
	if m.recs[TabUnit][o-1] == nil {
		t.Errorf("unrelated unit deleted")
	}
}

func TestTeamWithoutLeaderAndBribeFlags(t *testing.T) {
	m := newMem()
	a := m.unit("A", 1, 1)
	b := m.unit("B", 1, 2)
	rec(m.recs[TabUnit][a-1]).s16(uTeam, 3)
	rec(m.recs[TabUnit][b-1]).s16(uTeam, 3)
	run(t, m, "INT x", `FUNC("set_units_can_bribe_flag", 1, 1)`)
	vm := run(t, m, "INT c1 INT bribed INT c2 INT v", `
		c1 = FUNC("contain_team_member", 3)
		FUNC("set_unit_team_vision_range", 1, 555)
		v = 0
		bribed = FUNC("is_unit_bribed", 1)`)
	ints(t, vm, map[string]int{"c1": 1, "bribed": 0})
	if rec(m.recs[TabUnit][a-1]).i16(uBribe) != 1 || rec(m.recs[TabUnit][b-1]).i16(uBribe) != 0 {
		t.Errorf("bribe flag by type id")
	}
	if rec(m.recs[TabUnit][b-1]).i32(uVision) != 555 {
		t.Errorf("team vision without a leader sets every unit with the team id")
	}
	rec(m.recs[TabUnit][a-1]).s16(uBribe, 2) // bribed units are not changed again
	run(t, m, "INT x", `FUNC("set_units_can_bribe_flag", 1, 0)`)
	if rec(m.recs[TabUnit][a-1]).i16(uBribe) != 2 {
		t.Errorf("bribed unit overwritten")
	}
	run(t, m, "INT x", `x = FUNC("del_unit_team", 3)`)
	if m.recs[TabUnit][a-1] != nil || m.recs[TabUnit][b-1] != nil {
		t.Errorf("leaderless team not deleted")
	}
}

func TestPlaces(t *testing.T) {
	m := newMem()
	m.nation()
	m.nation()
	fr, en := 2, 1
	p1 := m.place("Camp", fr, [6]float32{0, 0, -10, 100, 100, 10})
	p2 := m.place("camp2", en, [6]float32{200, 0, -10, 300, 100, 10})
	in := m.unit("In", en, 1)
	out := m.unit("Out", en, 1)
	sg := m.unit("Siege", en, 2)
	rec(m.recs[TabUnit][in-1]).sf32(uPos, 50)
	rec(m.recs[TabUnit][in-1]).sf32(uPos+4, 50)
	rec(m.recs[TabUnit][out-1]).sf32(uPos, 250)
	rec(m.recs[TabUnit][out-1]).sf32(uPos+4, 50)
	rec(m.recs[TabUnit][sg-1]).sf32(uPos, 60)
	rec(m.recs[TabUnit][sg-1]).sf32(uPos+4, 60)
	m.main = in
	vm := run(t, m, "INT f1 INT f2 INT f3 INT i1 INT i2 INT i3 INT s1 INT s2 INT sp INT n INT fn INT ex INT pe INT pf INT ge INT view", `
		f1 = FUNC("search_place_by_name", "CAMP")
		f2 = FUNC("search_place_by_name", "Camp2")
		f3 = FUNC("search_place_by_name", "none")
		i1 = FUNC("is_unit_inside_place", 1, 1)
		i2 = FUNC("is_unit_inside_place", 1, 2)
		i3 = FUNC("is_unit_inside_place", 9, 1)
		s1 = FUNC("search_for_unit_in_place", 1, "E")
		s2 = FUNC("search_for_unit_in_place", 1, "P")
		sp = FUNC("get_spawn_unit_count_in_place", 1)
		n = FUNC("number_of_enemy_in_place", 1, 1)
		fn = FUNC("number_of_fightable_enemy_in_place", 1, 1)
		ex = FUNC("fightable_enemy_exist_in_place", 1, 1)
		pe = FUNC("people_by_nation_exist_in_place", 1, "ENGLISH")
		pf = FUNC("people_by_nation_exist_in_place", 1, "FRENCH")
		ge = FUNC("general_by_nation_exist_in_place", 1, "ENGLISH")
		FUNC("set_place_unit_view_angle", 1, 180)`)
	_ = p1
	_ = p2
	// Place 1 is French. Units inside: In (English, class 1) and the English
	// siege weapon. Hostile = different nations (no relation flags set: nation
	// records default to flag 0 so the fake reports not hostile).
	ints(t, vm, map[string]int{"f1": 1, "f2": 2, "f3": 0, "i1": 1, "i2": 0, "i3": 0, "s2": in, "sp": 0, "pe": 1, "pf": 0, "ge": 0})
	if v := rec(m.recs[TabPlace][0]).f32(pView); v < 3.14 || v > 3.15 {
		t.Errorf("view angle %v", v)
	}

	// Make the nations hostile and re-run the hostility-dependent queries.
	for _, n := range []int{1, 2} {
		na := nationOf(m, n)
		for b := 1; b <= 2; b++ {
			if b != n {
				na.s8(relSub(na, b)+1, 1)
			}
		}
	}
	rec(m.recs[TabUnit][in-1]).s32(uHP, 10)
	vm = run(t, m, "INT s1 INT n INT fn INT ex INT cap", `
		s1 = FUNC("search_for_unit_in_place", 1, "E")
		n = FUNC("number_of_enemy_in_place", 2, 1)
		fn = FUNC("number_of_fightable_enemy_in_place", 1, 4)
		ex = FUNC("fightable_enemy_exist_in_place", 2, 3)
		FUNC("set_place_captured", 1, 1)
		cap = FUNC("get_place_captured", 1)`)
	// The place search sees In first (ascending, type flags 0x2443); a French
	// unit 4 would count In and the siege unit, but fightable excludes class 8.
	ints(t, vm, map[string]int{"s1": in, "cap": 1})
	// set_place_captured moved the place from French to English ownership of
	// class-8 units: the English siege weapon is already English, nothing
	// changes; capturing with the place owned by English flips them to French.
	run(t, m, "INT x", `FUNC("set_place_captured", 2, 1)`)
	if rec(m.recs[TabUnit][sg-1]).i16(uNation) != en {
		t.Errorf("siege unit outside place 2 changed nation")
	}
	m.recs[TabPlace][1] = nil
	run(t, m, "INT x", `x = FUNC("set_place_captured", 2, 1)`)
}

func TestPlaceCaptureFlipsSiegeUnitsAndItems(t *testing.T) {
	m := newMem()
	m.nation()
	m.nation()
	m.place("Fort", 2, [6]float32{0, 0, -10, 100, 100, 10}) // French
	sg := m.unit("Ram", 2, 2)
	rec(m.recs[TabUnit][sg-1]).sf32(uPos, 10)
	rec(m.recs[TabUnit][sg-1]).sf32(uPos+4, 10)
	w := m.NewItem(2) // wall class 4
	wr := rec(m.recs[TabItem][w-1])
	wr.sf32(iPos, 20)
	wr.sf32(iPos+4, 20)
	wr.s16(iNation, 2)
	run(t, m, "INT x", `x = FUNC("set_place_captured", 1, 1)`)
	if rec(m.recs[TabUnit][sg-1]).i16(uNation) != 1 || wr.i16(iNation) != 1 {
		t.Errorf("capture: unit nation %d, wall nation %d (want English 1)", rec(m.recs[TabUnit][sg-1]).i16(uNation), wr.i16(iNation))
	}
	run(t, m, "INT x", `FUNC("set_place_nation_by_code", 1, "FRENCH")`)
	if rec(m.recs[TabUnit][sg-1]).i16(uNation) != 2 || wr.i16(iNation) != 2 {
		t.Errorf("set_place_nation_by_code did not move the siege unit / wall")
	}
	// change_all_item_in_place swaps item types inside the place and gives the
	// new item the place's nation.
	run(t, m, "INT x", `x = FUNC("change_all_item_in_place", 1, 2, 3)`)
	if m.recs[TabItem][w-1] != nil || len(m.recs[TabItem]) != 2 {
		t.Fatalf("items %d", len(m.recs[TabItem]))
	}
	if ni := rec(m.recs[TabItem][1]); ni.i16(iType) != 3 || ni.f32(iPos) != 20 || ni.i16(iNation) != 2 {
		t.Errorf("replacement item %d at %v nation %d", ni.i16(iType), ni.f32(iPos), ni.i16(iNation))
	}
}

func TestItemsAndInventory(t *testing.T) {
	m := newMem()
	m.nation()
	m.nation()
	u := m.unit("Hero", 2, 1)
	vm := run(t, m, "INT id INT bad INT a INT dup INT s1 INT s2 INT sc INT n INT del1 INT del INT del2 INT ref", `
		id = FUNC("item_code_to_id", "key")
		bad = FUNC("item_code_to_id", "nope")
		a = FUNC("add_item", "gate", "FRENCH")
		dup = FUNC("add_item_box", "box", "Chest", 1.0, 2.0, 3.0, 90, "key")
		FUNC("set_item_pos", 1, 5.5, 6.5, 7.5)
		n = FUNC("set_item_nation", 1, "ENGLISH")
		s1 = FUNC("search_item_by_name", "chest")
		s2 = FUNC("search_item_by_code", "GATE")
		sc = FUNC("search_item_by_code", "zzz")
		del1 = FUNC("is_item_deleted_by_name", 2, "Chest")
		del = FUNC("is_item_deleted_by_name", 2, "Other")
		del2 = FUNC("is_item_deleted_by_name", 9, "Chest")
		FUNC("set_item_can_interact_flag", 2, 1)
		ref = FUNC("add_item_ref", "key")`)
	ints(t, vm, map[string]int{"id": 4, "bad": 0, "a": 1, "dup": 2, "n": 1, "s1": 2, "s2": 1, "sc": 0, "del1": 0, "del": 1, "del2": 1, "ref": 1})
	g := rec(m.recs[TabItem][0])
	if g.f32(iPos) != 5.5 || g.i16(iNation) != 1 {
		t.Errorf("gate pos/nation %v %d", g.f32(iPos), g.i16(iNation))
	}
	if b := rec(m.recs[TabItem][1]); b.cstr(iName, 0x40) != "Chest" || b.f32(iPos+8) != 3 || b.i32(iCanInter) != 0x200 {
		t.Errorf("box %q %v %d", b.cstr(iName, 0x40), b.f32(iPos+8), b.i32(iCanInter))
	}
	if m.side.Get("box:2:item") != 4 {
		t.Errorf("box content")
	}

	// Inventory: no equipment pointer -> nothing is stored.
	vm = run(t, m, "INT g0 INT q0", `
		g0 = FUNC("give_item_to_unit", "key", 2, 3, 1)
		q0 = FUNC("get_item_quantity_in_unit_inventory", 4, 1)`)
	ints(t, vm, map[string]int{"g0": 0, "q0": 0})
	rec(m.recs[TabUnit][u-1]).s32(uEquip, 1)
	vm = run(t, m, "INT g1 INT glow INT gbadu INT q INT r2 INT q2 INT r3 INT q3 INT gt", `
		g1 = FUNC("give_item_to_unit", "key", 2, 3, 1)
		glow = FUNC("give_item_to_unit", "key", 0, 3, 1)
		gbadu = FUNC("give_item_to_unit", "key", 2, 3, 9)
		gt = FUNC("give_item_to_unit_troop", "key", 3, 1, 1)
		q = FUNC("get_item_quantity_in_unit_inventory", 4, 1)
		r2 = FUNC("remove_item_from_unit_inventory", 4, 1)
		q2 = FUNC("get_item_quantity_in_unit_inventory", 4, 1)
		r3 = FUNC("remove_item_from_unit_inventory", 4, 1, 10)
		q3 = FUNC("get_item_quantity_in_unit_inventory", 4, 1)`)
	// The 2-arg remove passes qty 0: every matching entry goes (dis 0x64E4FE,
	// 0x458430); 0x498970 returns 1 either way.
	ints(t, vm, map[string]int{"g1": 1, "glow": 0, "gbadu": 0, "gt": 1, "q": 4, "r2": 1, "q2": 0, "r3": 1, "q3": 0})

	vm = run(t, m, "INT d1 INT d2 INT bn", `
		d1 = FUNC("del_item", 1)
		FUNC("del_item_by_name", "Chest")
		d2 = FUNC("search_item_by_name", "Chest")`)
	ints(t, vm, map[string]int{"d1": 1, "d2": 0})
	if m.recs[TabItem][0] != nil || m.recs[TabItem][1] != nil {
		t.Errorf("items not deleted")
	}
}

func TestGateAndWallObjects(t *testing.T) {
	m := newMem()
	g := m.NewItem(1)
	w := m.NewItem(2)
	bx := m.NewItem(3)
	vm := run(t, m, "INT st INT stbox INT hp0 INT atk INT atkbox INT bad INT hp INT mx INT wh INT wm INT sh", `
		st = FUNC("get_gate_state", 1)
		stbox = FUNC("get_gate_state", 3)
		atk = FUNC("get_gate_attacked", 1)
		atkbox = FUNC("get_gate_attacked", 3)
		bad = FUNC("get_gate_state", 40)
		FUNC("set_gate_max_hp", 1, 500)
		sh = FUNC("set_gate_hp", 1, 450)
		hp = FUNC("get_gate_hp", 1)
		mx = FUNC("get_gate_max_hp", 1)
		hp0 = FUNC("get_gate_hp", 3)
		wh = FUNC("get_wall_hp", 2)
		wm = FUNC("get_wall_max_hp", 40)`)
	_ = g
	_ = w
	_ = bx
	ints(t, vm, map[string]int{"st": 0, "stbox": -1, "atk": 0, "atkbox": -1, "bad": -1, "hp": 450, "mx": 500, "sh": 0, "hp0": 0, "wh": 0, "wm": 0})
}

func TestNationsRelationsAndGlobals(t *testing.T) {
	m := newMem()
	m.nation()
	m.nation()
	vm := run(t, m, "INT f INT fbad INT rs INT rbad INT ms INT msbad INT xp INT mode INT rts INT critical INT stop INT gold INT bc INT bk INT cost INT q", `
		f = FUNC("set_nation_friendship", "ENGLISH", "FRENCH", -77)
		fbad = FUNC("set_nation_friendship", "ENGLISH", "NOWHERE", 5)
		rs = FUNC("set_relation_status", "ENGLISH", "FRENCH", 0)
		rbad = FUNC("set_relation_status", "FRENCH", "NOWHERE", 0)
		ms = FUNC("set_nation_military_strength", "FRENCH", 10)
		msbad = FUNC("set_nation_military_strength", "NOWHERE", 10)
		xp = FUNC("set_end_condition_experience_award", 3, 8000)
		mode = FUNC("get_charmove_mode")
		rts = FUNC("is_rts_mode")
		critical = FUNC("set_critical_attack_enabled", 1)
		stop = FUNC("set_stop_unit_process_flag", 1)
		gold = FUNC("get_unit_gold")
		bc = FUNC("get_enemy_bribed_count")
		bk = FUNC("get_bribed_enemy_kill_count")
		cost = FUNC("get_enemy_bribed_cost")
		q = FUNC("quit_rts_mode")`)
	ints(t, vm, map[string]int{"f": 1, "fbad": 0, "rs": 1, "rbad": 0, "ms": 1, "msbad": 0, "xp": 8000,
		"mode": 0, "rts": 0, "critical": 1, "stop": 1, "q": 1})
	en, fr := nationOf(m, 1), nationOf(m, 2)
	if en.i32(0x5D+(2-1)*0xF4) != -77 {
		t.Errorf("friendship %d", en.i32(0x5D+(2-1)*0xF4))
	}
	// relation status 0 = war: both directions flag hostile.
	if en.u8(relSub(en, 2)+1) != 1 || fr.u8(relSub(fr, 1)+1) != 1 || en.u8(relSub(en, 2)+3) != 0 {
		t.Errorf("relation flags %d %d", en.u8(relSub(en, 2)+1), fr.u8(relSub(fr, 1)+1))
	}
	run(t, m, "INT x", `FUNC("set_relation_status", "FRENCH", "ENGLISH", 4)`)
	// A fresh peace inside 5 minutes of a war declaration is ignored in the
	// forward direction only when the stored status is 1, so 4 applies.
	if en.u8(relSub(en, 2)+3) != 4 || en.u8(relSub(en, 2)+1) != 0 {
		t.Errorf("status 4: %d flag %d", en.u8(relSub(en, 2)+3), en.u8(relSub(en, 2)+1))
	}
	if m.side.Get("endxp:3") != 8000 || m.side.Get("critical_attack") != 1 || m.side.Get("stop_unit_process") != 1 {
		t.Errorf("globals %v", m.side.N)
	}
	m.rts = 4
	vm = run(t, m, "INT mode INT rts", `
		mode = FUNC("get_charmove_mode")
		rts = FUNC("is_rts_mode")
		FUNC("quit_rts_mode")`)
	ints(t, vm, map[string]int{"mode": 4, "rts": 1})
	if m.quit != 2 {
		t.Errorf("quit %d", m.quit)
	}
}

func TestWorldCountsAndTeamEnemy(t *testing.T) {
	m := newMem()
	m.nation()
	m.nation()
	u := m.unit("U", 1, 1)
	m.unit("Foe", 2, 1)
	m.unit("Ally", 1, 1)
	m.unit("Ram", 2, 2)
	foe := nationOf(m, 1)
	foe.s8(relSub(foe, 2)+1, 1)
	vm := run(t, m, "INT e INT f INT bad INT ex", `
		e = FUNC("number_of_enemy_in_world", 1)
		f = FUNC("number_of_friend_in_world", 1)
		bad = FUNC("number_of_enemy_in_world", 70)
		ex = FUNC("is_enemy_exist_for_unit_team", 1, 800)`)
	// Enemy count includes the siege weapon (only class 0 is skipped); friends
	// exclude class 8/9 and count the unit itself.
	ints(t, vm, map[string]int{"e": 2, "f": 2, "bad": 0, "ex": 0})
	m.search[u] = 3
	vm = run(t, m, "INT ex INT exbad", `
		ex = FUNC("is_enemy_exist_for_unit_team", 1, 800)
		exbad = FUNC("is_enemy_exist_for_unit_team", 90, 800)`)
	ints(t, vm, map[string]int{"ex": 1, "exbad": 0})
}

func TestFacilityShopAndMisc(t *testing.T) {
	m := newMem()
	f := m.add(TabFacility)
	rec(m.recs[TabFacility][f-1]).sf32(0x29, 30)
	u := m.unit("U", 1, 1)
	rec(m.recs[TabUnit][u-1]).sf32(uPos, 0)
	vm := run(t, m, "INT add INT ord INT fol INT d INT dbad INT shop INT shopbad INT regen INT list INT lbad INT way INT track INT task INT order INT att", `
		add = FUNC("facility_barrack_add_leader", 1, 2, 457, 1, "Name", "Short")
		ord = FUNC("facility_barrack_add_leader_order", 1, "SHOOT", 1, 2, 3, 4, 5)
		fol = FUNC("set_facility_follow_unit_recno", 1, 1)
		d = FUNC("get_unit_facility_distance", 1, 1)
		dbad = FUNC("get_unit_facility_distance", 1, 9)
		shop = FUNC("shop_set_sell_item_list", 1, 12)
		shopbad = FUNC("shop_set_sell_item_list", 9, 12)
		regen = FUNC("set_can_regen_sell_item", 1, 1)
		list = FUNC("search_item_sell_list_by_code", "abc")
		lbad = FUNC("search_item_sell_list_by_code", "")
		way = FUNC("minimap_set_way_point_follow_unit", 1, 1, 0)
		task = FUNC("get_curr_task", 1)
		order = FUNC("get_curr_order", 1)
		att = FUNC("is_attacked", 1)`)
	ints(t, vm, map[string]int{"add": 1, "ord": 1, "fol": 1, "d": 30, "dbad": 0xFFFF, "shop": 1, "shopbad": 0, "regen": 1, "list": 3, "lbad": 0, "way": 1, "task": 0, "order": 0, "att": 0})
	if got := m.side.L["barrack:1"]; len(got) != 1 || got[0] != "2,457,1,Name,Short" {
		t.Errorf("barrack %v", got)
	}
	if m.side.Get("barrack_order:1") == 0 || m.side.Get("selllist:1") != 12 || m.side.Get("facility_follow:1") != 1 {
		t.Errorf("facility side state %v", m.side.N)
	}
	r := rec(m.recs[TabUnit][u-1])
	r.s16(uAction, 0x29)
	r.s32(uTask, 6)
	m.order = 3
	vm = run(t, m, "INT task INT order INT att", `
		task = FUNC("get_curr_task", 1)
		order = FUNC("get_curr_order", 1)
		att = FUNC("is_attacked", 1)`)
	ints(t, vm, map[string]int{"task": 6, "order": 3, "att": 1})
}

func TestUnitHostMissingMakesBuiltinsUnimplemented(t *testing.T) {
	var seen []string
	vm := New(parse(t, `{ INT a a = FUNC("search_unit_by_name", "x") a = FUNC("set_unit_team", 1, 2) a = FUNC("search_unit_by_name", "y") }`, nil),
		Config{Host: &fakeHost{}, Unimpl: func(id int, n string) { seen = append(seen, n) }})
	vm.Tick()
	if len(seen) != 2 || seen[0] != "search_unit_by_name" || seen[1] != "set_unit_team" {
		t.Fatalf("%v", seen)
	}
}

func TestRecordHelpers(t *testing.T) {
	r := rec(make([]byte, 16))
	r.s16(2, -5)
	r.s32(4, -70000)
	r.sf32(8, 1.5)
	copy(r[12:], "abc")
	if r.i16(2) != -5 || r.i32(4) != -70000 || r.f32(8) != 1.5 || r.cstr(12, 4) != "abc" || binary.LittleEndian.Uint16(r[2:]) != 0xFFFB {
		t.Fatal("record helpers")
	}
	if itoa(-120) != "-120" || itoa(0) != "0" {
		t.Fatal("itoa")
	}
}

// teamLeaderByID (0x6581F0) prefers the last nation, then the highest recno
// within it; the one-pass walk must pick the same unit as the nested walk.
func TestTeamLeaderByIDOrder(t *testing.T) {
	m := newMem()
	m.nation()
	m.nation()
	m.nation()
	var us []int
	for _, n := range []int{3, 2, 3, 1, 2, 5} { // nation 5 has no record
		us = append(us, m.unit("U", n, 1))
	}
	lead := func(u, team int) {
		r := rec(m.recs[TabUnit][u-1])
		r.s32(uTeamPtr, 1)
		r.s16(uTeam, team)
	}
	for _, u := range us {
		lead(u, 4)
	}
	nested := func(tid int) int {
		for n := m.Slots(TabNation); n >= 1; n-- {
			if nationOf(m, n) == nil {
				continue
			}
			for u := m.Slots(TabUnit); u >= 1; u-- {
				r := unitRec(m, u)
				if r != nil && r.i16(uNation) == n && r.isLeader() && r.i16(uTeam) == tid {
					return u
				}
			}
		}
		return 0
	}
	if got, want := teamLeaderByID(m, 4), nested(4); got != want || got != us[2] {
		t.Fatalf("leader %d, nested walk %d, want %d", got, want, us[2])
	}
	rec(m.recs[TabUnit][us[2]-1]).s16(uTeam, 9) // the nation-3 leader at the higher recno leaves
	if got, want := teamLeaderByID(m, 4), nested(4); got != want || got != us[0] {
		t.Fatalf("leader %d, nested walk %d, want %d", got, want, us[0])
	}
	if teamLeaderByID(m, 77) != 0 {
		t.Fatal("unknown team id")
	}
}

// 0x65C770 l.25-33: the SMS 4 argument is the type's display name (+0x18),
// not the script's item code.
func TestGiveItemSMSUsesDisplayName(t *testing.T) {
	m := newMem()
	u := m.unit("U", 1, 1)
	m.main = u
	rec(m.recs[TabUnit][u-1]).s32(uEquip, 1)
	m.iInfo[4] = ItemTypeInfo{Code: "key", Name: "Iron Key", MinLevel: 1, MaxLevel: 9}
	run(t, m, "INT g", `g = FUNC("give_item_to_unit", "key", 2, 1, 1)`)
	ws := m.World()
	if len(ws.Notices) != 1 || ws.Notices[0].Row != 4 || ws.Notices[0].Arg != "Iron Key" {
		t.Fatalf("notices %+v", ws.Notices)
	}
}
