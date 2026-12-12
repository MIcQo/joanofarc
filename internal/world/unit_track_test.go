package world

import (
	"os"
	"path/filepath"
	"testing"
)

const trkSample = "CreateTrackArray\r\n{\r\n\tsize:1;\r\n}\r\nCreateTrack\r\n{\r\n\tmap_name:sample\r\n\tcode:BAT_TRK\r\n\ttrack_point_count:4\r\n" +
	"\ttrack_point_recno:1\r\n\ttrack_point_type:0\r\n\ttrack_point_pos_x:0\r\n\ttrack_point_pos_y:0\r\n\ttrack_point_pos_z:5\r\n\tadj_point_count:2\r\n" +
	"\ttrack_point_recno:2\r\n\ttrack_point_type:0\r\n\ttrack_point_pos_x:100\r\n\ttrack_point_pos_y:0\r\n\ttrack_point_pos_z:0\r\n\tadj_point_count:2\r\n" +
	"\ttrack_point_recno:3\r\n\ttrack_point_type:0\r\n\ttrack_point_pos_x:0\r\n\ttrack_point_pos_y:300\r\n\ttrack_point_pos_z:0\r\n\tadj_point_count:2\r\n" +
	"\ttrack_point_recno:4\r\n\ttrack_point_type:0\r\n\ttrack_point_pos_x:100\r\n\ttrack_point_pos_y:100\r\n\ttrack_point_pos_z:0\r\n\tadj_point_count:1\r\n" +
	"\tedge_start:1\r\n\tedge_end:2\r\n\tedge_start:1\r\n\tedge_end:3\r\n\tedge_start:2\r\n\tedge_end:4\r\n\tedge_start:3\r\n\tedge_end:4\r\n}\r\n"

// The .trk grammar of 0x4EBB40 (i53): positional keys, x/y + origin, z raw,
// ids in file order, an edge into a full adjacency list dropped (node 4 has
// one slot, so the 4 -> 3 half of edge 3-4 is lost; 3 -> 4 is kept).
func TestParseTrk(t *testing.T) {
	s := ParseTrk([]byte(trkSample), 1000, 2000)
	if len(s.Tracks) != 1 || s.ID("bat_trk") != 1 || s.ID("x") != 0 {
		t.Fatalf("tracks %+v", s.Tracks)
	}
	tr := s.Get(1)
	if len(tr.Nodes) != 4 || tr.Nodes[1].Pos != [3]float32{1100, 2000, 0} || tr.Nodes[0].Pos[2] != 5 {
		t.Fatalf("nodes %+v", tr.Nodes)
	}
	if a := tr.Nodes[3].Adj; len(a) != 1 || a[0] != 1 {
		t.Errorf("node 4 adj %v", a)
	}
	if a := tr.Nodes[2].Adj; a[0] != 0 || a[1] != 3 {
		t.Errorf("node 3 adj %v", a)
	}
	// Route 1 -> 4 must go through 2 (3-4 was dropped).
	r := tr.Route([3]float32{1001, 2001, 5}, [3]float32{1100, 2101, 0}, 500)
	want := [][3]float32{{1000, 2000, 5}, {1100, 2000, 0}, {1100, 2100, 0}, {1100, 2101, 0}}
	if len(r) != len(want) {
		t.Fatalf("route %v", r)
	}
	for i := range r {
		if r[i] != want[i] {
			t.Fatalf("route %v, want %v", r, want)
		}
	}
	if tr.Route([3]float32{1000, 2000, 5}, [3]float32{1100, 2100, 0}, 1) != nil {
		t.Error("budget 1 must fail")
	}
}

// Every shipped .trk parses; every node reachable from node 1 routes.
func TestShippedTrk(t *testing.T) {
	dir := os.Getenv("JOA_DATA_DIR")
	if dir == "" {
		t.Skip("JOA_DATA_DIR unset")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "map", "*", "*.trk"))
	if len(files) == 0 {
		t.Skip("no .trk")
	}
	nonEmpty := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		s := ParseTrk(b, 0, 0)
		if len(s.Tracks) > 0 {
			nonEmpty++
		}
		for _, tr := range s.Tracks {
			if len(tr.Nodes) < 2 {
				continue
			}
			// S4L1_1 "default" is two components (nodes 1-7 and 8-35): only
			// a reachable end must route.
			seen := map[int]bool{0: true}
			for q := []int{0}; len(q) > 0; q = q[1:] {
				for _, c := range tr.Nodes[q[0]].Adj {
					if c >= 0 && !seen[c] {
						seen[c] = true
						q = append(q, c)
					}
				}
			}
			for k := range seen {
				if tr.Route(tr.Nodes[0].Pos, tr.Nodes[k].Pos, 1000) == nil {
					t.Errorf("%s %s: no route to node %d", filepath.Base(f), tr.Code, k+1)
				}
			}
		}
	}
	if nonEmpty != 9 {
		t.Errorf("non-empty .trk %d, want 9", nonEmpty)
	}
}

// TestRouteTieNewFirst: with every node weight 0 (0x4EBD50 memsets the
// nodes) the 0x45D0F0 key is f alone and a new node goes before an equal
// one, so of two equal-cost routes the one through the later-inserted
// neighbour wins.
func TestRouteTieNewFirst(t *testing.T) {
	tr := &Track{Nodes: []TrackNode{
		{Pos: [3]float32{0, 0, 0}, Adj: []int{1, 2}},     // s
		{Pos: [3]float32{100, 0, 0}, Adj: []int{0, 3}},   // a (inserted first)
		{Pos: [3]float32{0, 100, 0}, Adj: []int{0, 3}},   // b (inserted second, f ties a)
		{Pos: [3]float32{100, 100, 0}, Adj: []int{1, 2}}, // g
	}}
	r := tr.Route([3]float32{0, 0, 0}, [3]float32{100, 100, 0}, 100)
	if len(r) != 4 || r[1] != tr.Nodes[2].Pos {
		t.Fatalf("route %v, want s, b, g, goal", r)
	}
}
