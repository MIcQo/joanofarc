package resources

import (
	"os"
	"testing"

	"joanofarc/internal/resources/vfs"
)

func TestDrawLastToFirstWeights(t *testing.T) {
	d := &DropLists{Lists: []DropList{
		{Name: "A", Total: 10, Entries: []DropEntry{{Item: 1, Level: 1, Weight: 3}, {Item: 2, Level: 4, Weight: 7}}},
		{Name: "Z", Total: 0, Entries: []DropEntry{{Item: 1, Weight: 0}}},
	}}
	// Entries are consumed from the last: r 1..7 -> item 2, r 8..10 -> item 1.
	for r := 0; r < 10; r++ {
		it, lv := d.Draw(1, func(n int) int { return r })
		want, wl := 2, 4
		if r >= 7 {
			want, wl = 1, 1
		}
		if it != want || lv != wl {
			t.Errorf("rand %d: item %d level %d", r, it, lv)
		}
	}
	if it, _ := d.Draw(2, func(int) int { t.Fatal("empty list rolled"); return 0 }); it != 0 {
		t.Error("empty list drew an item")
	}
	if it, _ := d.Draw(0, nil); it != 0 {
		t.Error("index 0")
	}
}

// The mounted data holds the 12 *_DI percentages (GAMEPLAY.RES) and the 37
// drop lists whose names the unit.res DropItemList keys use.
func TestRealDropData(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Skip(err)
	}
	gp, err := LoadGameplay(fsys, false)
	if err != nil {
		t.Fatal(err)
	}
	if gp.DropInf != [7]int{0, 10, 12, 10, 8, 8, 8} || gp.DropCap != [7]int{0, 100, 100, 100, 100, 100, 100} {
		t.Errorf("drop chances inf %v cap %v", gp.DropInf, gp.DropCap)
	}
	items, err := LoadItems(fsys)
	if err != nil {
		t.Fatal(err)
	}
	d, err := LoadDropLists(fsys, items)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Lists) != 37 || d.Index("Light_inf") == 0 || d.Index("NONE") != 0 || d.Index("unique_random_list") != 37 {
		t.Fatalf("lists %d light_inf %d none %d", len(d.Lists), d.Index("Light_inf"), d.Index("NONE"))
	}
	li := d.Lists[d.Index("Light_inf")-1]
	if li.Total != 40 || len(li.Entries) != 5 {
		t.Errorf("Light_inf total %d entries %d", li.Total, len(li.Entries))
	}
	if d.Lists[0].Total != 0 {
		t.Error("DEFAULT list should draw nothing")
	}
	// Item-0 drops (0x50AFE0 / 0x464030): the re-roll writes id 0 only for
	// an empty draw; the shipped unique list has positive weights summing
	// to Total, so every r in 1..Total lands on an entry with an item.
	ul := d.Lists[d.Index("unique_random_list")-1]
	if ul.Total <= 0 {
		t.Fatal("unique_random_list is empty")
	}
	for r := 0; r < ul.Total; r++ {
		if id, _ := d.Draw(37, func(int) int { return r }); id <= 0 {
			t.Fatalf("unique_random_list draw %d gives item %d", r, id)
		}
	}
}
