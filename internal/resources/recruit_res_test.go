package resources

import (
	"os"
	"testing"

	"joanofarc/internal/resources/vfs"
)

func TestParseRecruitListText(t *testing.T) {
	l := parseRecruitList("S8L8_WORKSHOP", "VERSION 1.0\nCode        : S8L8_workshop\nLOCATION\t: Workshop of Paris\nLevel : 3\nSellingRatio\t:\t0.5\nCANNON\t\t: 2\t: 0\nFAUCONNEAU\t: 2.5\t: 7 \nEND\n")
	if l.Code != "S8L8_workshop" || l.Location != "Workshop of Paris" || l.Level != 3 || l.Population != -1 || l.SellingRatio != 0.5 {
		t.Fatalf("header %+v", l)
	}
	if len(l.Rows) != 2 || l.Rows[1] != (RecruitRow{Code: "FAUCONNEAU", F: 2.5, N: 7}) {
		t.Fatalf("rows %+v", l.Rows)
	}
	if d := parseRecruitList("X", "Code : X\nEND\n"); d.Location != "X" {
		t.Fatalf("default location %q", d.Location)
	}
}

// TestRecruitListsShipped: the shipped file, ids in file order, the code
// lookup on the Code line (case-insensitive).
func TestRecruitListsShipped(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	r, err := LoadRecruitLists(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if r.IDByCode("default") != 1 || r.IDByCode("DEFAULT_WORKSHOP") != 3 || r.IDByCode("s8l8_WORKSHOP") != 6 || r.IDByCode("nope") != 0 {
		t.Fatalf("ids %d %d %d", r.IDByCode("default"), r.IDByCode("DEFAULT_WORKSHOP"), r.IDByCode("s8l8_WORKSHOP"))
	}
	d, _ := r.ByID(1)
	if d.Level != 10 || d.Population != 200 || len(d.Rows) != 6 || d.Rows[0].Code != "FRENCH_LIGHT_INFANTRY" || d.Rows[0].F != 1 || d.Rows[0].N != 50 {
		t.Fatalf("DEFAULT %+v", d)
	}
	w, _ := r.ByID(r.IDByCode("WOOD_WORKSHOP"))
	if len(w.Rows) != 1 || w.Rows[0].Code != "TREBUCHET" || w.Rows[0].F != 2 || w.Rows[0].N != 0 {
		t.Fatalf("WOOD_WORKSHOP %+v", w)
	}
}
