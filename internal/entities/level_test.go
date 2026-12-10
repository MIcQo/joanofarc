package entities

import (
	"os"
	"testing"

	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

// i9 Q3: rows (level, exp, att, ski) of STD.SET LEVEL, including the rows from
// level 20 where the 9-char EXPERIENCE field runs into the next column.
var i9Levels = [30][3]int{
	{1000, 5, 1}, {3200, 5, 1}, {5800, 5, 1}, {10400, 6, 1}, {17800, 6, 1}, {28500, 6, 1}, {45600, 6, 1},
	{73000, 7, 1}, {109600, 7, 1}, {161070, 7, 1}, {209470, 7, 1}, {272260, 8, 1}, {326830, 8, 1},
	{392170, 8, 1}, {485870, 8, 1}, {573300, 9, 2}, {676600, 9, 2}, {784870, 9, 2}, {910440, 9, 2},
	{1108880, 10, 2}, {1347470, 10, 2}, {1536160, 10, 2}, {1735850, 10, 2}, {1961480, 11, 2},
	{2306660, 11, 2}, {2583550, 11, 2}, {2893510, 11, 2}, {3240780, 12, 2}, {3629740, 12, 2}, {4065260, 12, 2},
}

func realLevelTable(t *testing.T) *LevelTable {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	std, err := resources.LoadSTDSet(fsys)
	if err != nil {
		t.Fatal(err)
	}
	return NewLevelTable(std.Level)
}

func TestLevelTableRealData(t *testing.T) {
	lt := realLevelTable(t)
	if lt.Len() != MaxLevel {
		t.Fatalf("LEVEL has %d rows, want %d", lt.Len(), MaxLevel)
	}
	for i, want := range i9Levels {
		r, ok := lt.Rec(i + 1)
		if !ok || r.Experience != want[0] || r.AttPoint != want[1] || r.SkiPoint != want[2] {
			t.Errorf("level %d = %+v, want exp %d att %d ski %d", i+1, r, want[0], want[1], want[2])
		}
	}
	if _, ok := lt.Rec(31); ok {
		t.Fatal("rec(31) must be nil: level 30 never advances")
	}
	// HUD/F1 bar bounds: prev = rec(level-1).exp (0 at level 1), next = rec(level).exp.
	if p, n, ok := lt.Bounds(1); !ok || p != 0 || n != 1000 {
		t.Fatalf("bounds(1) = %d %d %v", p, n, ok)
	}
	if p, n, ok := lt.Bounds(20); !ok || p != 910440 || n != 1108880 {
		t.Fatalf("bounds(20) = %d %d %v", p, n, ok)
	}
	if _, _, ok := lt.Bounds(MaxLevel); ok {
		t.Fatal("no bar at level 30")
	}
	// Bar width: spriteW * (xp-prev) / (next-prev), integer division (level 4: prev 5800, next 10400).
	if w := lt.BarWidth(100, 5800+4600/2, 4); w != 50 {
		t.Fatalf("bar width %d", w)
	}
}

func newHero(level int, xp int32) *Unit {
	u := &Unit{XP: xp}
	u.Raw[UnitOffLevel] = byte(level)
	return u
}

func TestLevelUpLoopAndPoints(t *testing.T) {
	rows := make([]resources.LevelRow, 0, MaxLevel)
	for i, r := range i9Levels {
		rows = append(rows, resources.LevelRow{Level: i + 1, Experience: r[0], AttPoint: r[1], SkiPoint: r[2]})
	}
	lt := NewLevelTable(rows)

	u := newHero(1, 999)
	if lt.LevelUp(u) != 0 || UnitLevel(u) != 1 {
		t.Fatal("below rec(1).exp nothing happens")
	}
	u.XP = 1000
	if lt.LevelUp(u) != 1 || UnitLevel(u) != 2 || UnitXPPoints(u) != 5 || UnitComboPoints(u) != 1 {
		t.Fatalf("level %d points %d/%d", UnitLevel(u), UnitXPPoints(u), UnitComboPoints(u))
	}
	// One big award advances several levels, paying each old level's points.
	u = newHero(1, 17799) // reaches level 5: rows 1..4 paid = att 5+5+5+6, ski 4
	if g := lt.LevelUp(u); g != 4 || UnitLevel(u) != 5 || UnitXPPoints(u) != 21 || UnitComboPoints(u) != 4 {
		t.Fatalf("gained %d level %d points %d/%d", g, UnitLevel(u), UnitXPPoints(u), UnitComboPoints(u))
	}
	// Level 30 never advances; XP keeps accumulating.
	u = newHero(MaxLevel, 9_000_000)
	if lt.LevelUp(u) != 0 || UnitLevel(u) != MaxLevel {
		t.Fatal("level 30 must not advance")
	}
	// Reaching 4065260 at level 29 gives level 30 (row 29 pays 12/2) and stops.
	u = newHero(29, 4065260)
	if lt.LevelUp(u) != 1 || UnitLevel(u) != MaxLevel || UnitXPPoints(u) != 12 {
		t.Fatalf("29 -> %d points %d", UnitLevel(u), UnitXPPoints(u))
	}
	var none *LevelTable
	if none.LevelUp(newHero(1, 1_000_000)) != 0 {
		t.Fatal("no table, no level-up")
	}
}

func TestLevelUpTreatsUnsetLevelAsOne(t *testing.T) {
	lt := NewLevelTable([]resources.LevelRow{{Level: 1, Experience: 1000, AttPoint: 5, SkiPoint: 1}, {Level: 2, Experience: 3200}})
	u := newHero(0, 1000)
	if lt.LevelUp(u) != 1 || UnitLevel(u) != 2 {
		t.Fatalf("level %d", UnitLevel(u))
	}
}
