package entities

import (
	"encoding/binary"
	"testing"

	"joanofarc/internal/resources"
)

// i10 Q2: a level-up sets current HP and EP to the new maxima (0x4FE510 /
// 0x4FE5D0 with max), in the typed fields and the raw record.
func TestLevelUpFullHeal(t *testing.T) {
	lt := NewLevelTable([]resources.LevelRow{{Level: 1, Experience: 1000, AttPoint: 5, SkiPoint: 1}, {Level: 2, Experience: 3200}, {Level: 3, Experience: 5800}})
	u := newHero(1, 1000)
	u.HP, u.Energy, u.BaseMaxHP, u.MaxEnergy = 10, 3, 500, 120
	if lt.LevelUp(u) != 1 {
		t.Fatal("no level")
	}
	if u.HP != 500 || u.Energy != 120 || u.MaxHP != 500 {
		t.Fatalf("hp %d ep %d mirror %d, want 500/120/500", u.HP, u.Energy, u.MaxHP)
	}
	if got := binary.LittleEndian.Uint32(u.Raw[UnitOffHP:]); got != 500 {
		t.Fatalf("raw hp %d", got)
	}
	if got := binary.LittleEndian.Uint32(u.Raw[UnitOffEnergy:]); got != 120 {
		t.Fatalf("raw ep %d", got)
	}
	// No level gained: no heal.
	v := newHero(1, 10)
	v.HP, v.BaseMaxHP = 10, 500
	if lt.LevelUp(v) != 0 || v.HP != 10 {
		t.Fatalf("no heal without a level-up: hp %d", v.HP)
	}
}

// i10 Q3: the potion pick minimises |amount - missing|, ties to the lower index.
func TestPickRecoveryItem(t *testing.T) {
	cases := []struct {
		amounts []int
		missing int
		want    int
	}{
		{nil, 10, -1},
		{[]int{50, 200, 100}, 90, 2},
		{[]int{50, 200, 100}, 1000, 1},
		{[]int{100, 100}, 100, 0}, // tie -> lower index
		{[]int{80, 120}, 100, 0},
	}
	for _, c := range cases {
		if got := PickRecoveryItem(c.amounts, c.missing); got != c.want {
			t.Errorf("PickRecoveryItem(%v, %d) = %d, want %d", c.amounts, c.missing, got, c.want)
		}
	}
}
