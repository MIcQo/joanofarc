package world

import "testing"

// TestShippedNodeMeshesInsideNodeBox measures, on the shipped worlds, how far
// a node's walk mesh reaches past its CreateNode square (0..Size in the node
// frame). The engine's mesh lookup (missionPreview.navAt) takes the mesh of
// the loaded node whose box holds the point, which equals the original's
// search over every loaded mesh record (0x6AAE70) wherever the meshes stay
// inside their boxes: in missions 1-7 all do; in mission 8 S6L1_1 reaches 10
// units and S6L1_8 67 units past their boxes, so within those strips the
// original can also find the neighbour's polygon.
func TestShippedNodeMeshesInsideNodeBox(t *testing.T) {
	fsys := openData(t)
	for n := 1; n <= 8; n++ {
		w, err := LoadMission(fsys, n)
		if err != nil {
			t.Fatalf("mission %d: %v", n, err)
		}
		for _, s := range w.Stages {
			if s.Nav == nil {
				continue
			}
			var over float32
			for _, p := range s.Nav.Points {
				x, y := float32(p[0]), float32(p[1])
				over = max(over, -x, x-s.Size[0], -y, y-s.Size[1])
			}
			want := float32(0)
			if n == 8 && (s.Node.Name == "S6L1_1" || s.Node.Name == "S6L1_8") {
				want = map[string]float32{"S6L1_1": 10, "S6L1_8": 67}[s.Node.Name]
			}
			if over != want {
				t.Errorf("mission %d node %s: mesh reaches %v past its box, want %v", n, s.Node.Name, over, want)
			}
		}
	}
}
