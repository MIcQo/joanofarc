package script

import "testing"

// Two SCRIPT("x") sites run one shared root: one set of cursors, one run-once
// state and one set of variables (0x645DE0, i21).
func TestIncludeSitesShareState(t *testing.T) {
	files := map[string]string{"sub.sce": `{ INT n n = n + 1 }`}
	vm := New(parse(t, `{ SCRIPT("sub.sce") SCRIPT("sub.sce") }`, files), Config{Host: &fakeHost{}})
	vm.Tick()
	if got := vm.vars[0].I; got != 2 {
		t.Fatalf("shared include n=%d, want 2 (both sites bump one variable)", got)
	}
}

// 0x590540 advances the state even for a zero range and ends in a logical
// shift, so a negative range wraps instead of sign-extending.
func TestGameRNGLogicalShiftAndDraw(t *testing.T) {
	r := GameRNG{}
	if r.Rand(0) != 0 || r.S != 1 {
		t.Fatalf("zero range must consume one draw: S=%#x", r.S)
	}
	r = GameRNG{S: 5}
	got := r.Rand(-3)
	want := int(uint32(int32(-3)*int32((r.S>>16)&0x7FFF)) >> 15)
	if got != want || got < 0 {
		t.Fatalf("negative range %d want %d", got, want)
	}
	// An injected stream replaces the private one.
	vm := New(parse(t, `{ INT x x = FUNC("random_number", 10) }`, nil), Config{Host: &fakeHost{}, Rand: func(n int) int { return n - 1 }})
	vm.Tick()
	if v, _ := vm.Var("x"); v.I != 9 {
		t.Fatalf("injected rand x=%d", v.I)
	}
}

func TestGetKeyStringCaseInsensitive(t *testing.T) {
	h := &fakeHost{}
	vm := New(parse(t, `{ STRING a STRING b a = FUNC("get_key_string", "a_attack") b = FUNC("get_key_string", "nonsense") }`, nil), Config{Host: h})
	vm.Tick()
	if v, _ := vm.Var("a"); v.S != "A_ATTACK" {
		t.Fatalf("a=%q", v.S)
	}
	if v, _ := vm.Var("b"); v.S != "" {
		t.Fatalf("b=%q", v.S)
	}
}

func TestRelAngleDegHeadingMinusBearing(t *testing.T) {
	// East-facing unit, target due north: -90 (i17 q416).
	if got := RelAngleDeg(0, 0, 0, 0, 10); got < -90.001 || got > -89.999 {
		t.Fatalf("got %v", got)
	}
	if RelAngleDeg(1, 3, 4, 3, 4) != 0 {
		t.Fatal("coincident positions give 0")
	}
}

func TestTitleNotBusyAtClockZero(t *testing.T) {
	h := &fakeHost{}
	if h.TitleBusy() {
		t.Fatal("no title shown at Now == 0")
	}
}

// The team post-pass works per sector in two passes: a follower placed before
// its leader still joins it, and a repeated group in another sector does not.
func TestSeedSectorTeamsTwoPass(t *testing.T) {
	h := newM8b()
	f1 := h.unit("F1", 1, 1) // follower before its leader
	l1 := h.unit("L1", 1, 1)
	f2 := h.unit("F2", 1, 1) // same group number, other sector
	l2 := h.unit("L2", 1, 1)
	SeedSectorTeams(h, []SeedTeamUnit{{f1, 0, 7}, {l1, 3, 7}})
	SeedSectorTeams(h, []SeedTeamUnit{{f2, 0, 7}, {l2, 3, 7}})
	if got := unitRec(h, f1).i16(uLeader); got != l1 {
		t.Fatalf("f1 leader %d want %d", got, l1)
	}
	if got := unitRec(h, f2).i16(uLeader); got != l2 {
		t.Fatalf("f2 leader %d want %d", got, l2)
	}
}

// Quantity < 1 removes every matching entry (0x458430).
func TestRemoveItemQuantityBelowOneRemovesAll(t *testing.T) {
	h := newM8b()
	u := h.unit("A", 1, 1)
	unitRec(h, u).s32(uEquip, 1)
	h.Side().Set("inv:"+itoa(u)+":5", 4)
	vm := run(t, h, `INT r`, `r = FUNC("remove_item_from_unit_inventory", 5, `+itoa(u)+`, 0)`)
	ints(t, vm, map[string]int{"r": 1}) // 0x498970 returns 1
	if h.Side().Get("inv:"+itoa(u)+":5") != 0 {
		t.Fatal("entries left")
	}
	// The two-argument form is qty 0 as well (dis 0x64E4FE push 0) [C: i52].
	h.Side().Set("inv:"+itoa(u)+":5", 3)
	vm = run(t, h, `INT r`, `r = FUNC("remove_item_from_unit_inventory", 5, `+itoa(u)+`)`)
	ints(t, vm, map[string]int{"r": 1})
	if h.Side().Get("inv:"+itoa(u)+":5") != 0 {
		t.Fatal("2-arg remove left entries")
	}
}

// i61: a follower joins every same-group leader of its sector (no break); its
// +0x37 ends at the last one.
func TestSeedSectorTeamsJoinsEveryLeader(t *testing.T) {
	h := newM8b()
	f := h.unit("F", 1, 1)
	l1 := h.unit("L1", 1, 1)
	l2 := h.unit("L2", 1, 1)
	SeedSectorTeams(h, []SeedTeamUnit{{f, 0, 7}, {l1, 3, 7}, {l2, 3, 7}})
	if got := unitRec(h, f).i16(uLeader); got != l2 {
		t.Fatalf("f leader %d want last leader %d", got, l2)
	}
	for _, l := range []int{l1, l2} {
		if n := int(int8(h.Team(l, false)[2])); n != 1 {
			t.Fatalf("leader %d members %d want 1", l, n)
		}
	}
}

// i61: S2L1 sector 58: Joan (GENERAL, Group 1) leads the 3 Group-1 light
// infantry placed after her, and Jean (Group 2) keeps his own 3.
func TestSeedSectorTeamsJoanLeadsThreeLightInfantry(t *testing.T) {
	h := newM8b()
	joan := h.unit("JOAN", 1, 1)
	jean := h.unit("JEAN", 1, 1)
	var sector []SeedTeamUnit
	sector = append(sector, SeedTeamUnit{joan, 4, 1}, SeedTeamUnit{jean, 4, 2})
	var li1, li2 []int
	for i := 0; i < 3; i++ {
		a, b := h.unit("A", 1, 1), h.unit("B", 1, 1)
		li1, li2 = append(li1, a), append(li2, b)
		sector = append(sector, SeedTeamUnit{a, 0, 1}, SeedTeamUnit{b, 0, 2})
	}
	SeedSectorTeams(h, sector)
	for i := range li1 {
		if got := unitRec(h, li1[i]).i16(uLeader); got != joan {
			t.Fatalf("joan LI leader %d want %d", got, joan)
		}
		if got := unitRec(h, li2[i]).i16(uLeader); got != jean {
			t.Fatalf("jean LI leader %d want %d", got, jean)
		}
	}
	if n := int(int8(h.Team(joan, false)[2])); n != 3 {
		t.Fatalf("joan members %d want 3", n)
	}
}
