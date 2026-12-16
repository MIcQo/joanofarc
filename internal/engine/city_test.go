package engine

import (
	"path"
	"strings"
	"testing"
)

func TestCityStreamObjects(t *testing.T) {
	e, ps := bootPlay(t, 2, true)
	ns, wo := ps.nodeScenes, ps.pv.objs
	model := e.stagePropModel()
	for _, sn := range ps.mp.stream.nodes {
		st := sn.stage
		if st == ps.mp.stage {
			continue
		}
		for cycle := 0; cycle < 2; cycle++ {
			ns.show(st)
			ps.pv.refreshActors()
			n := ns.parts[st]
			if n == nil {
				t.Fatal("missing neighbour")
			}
			drawn := map[[3]float32]int{}
			count := 0
			for _, d := range wo.props {
				if d.node == n {
					drawn[matPos(d.mat)]++
				}
			}
			for _, d := range wo.structs {
				if d.node == n {
					count++
					drawn[[3]float32{d.prop.X, d.prop.Y, d.prop.Z}]++
					for _, sec := range n.part.Sectors {
						for _, pl := range sec.Planes {
							if pl.Name == d.prop.ObjectName && matPos(pl.Model) == [3]float32{d.prop.X, d.prop.Y, d.prop.Z} {
								t.Fatal("double baked", pl.Name)
							}
						}
					}
				}
			}
			if count == 0 {
				t.Fatal("no live structures")
			}
			for _, p := range n.ss.Stage.Props {
				f, _ := model(p)
				if !strings.EqualFold(path.Ext(f), ".am1") {
					continue
				}
				pos := [3]float32{p.X + (st.Origin[0] - ps.mp.stage.Origin[0]), p.Y + (st.Origin[1] - ps.mp.stage.Origin[1]), p.Z}
				if drawn[pos] != 1 {
					t.Errorf("%s at %v drawn %d times", f, pos, drawn[pos])
				}
			}
			ns.hide(st)
			ps.pv.refreshActors()
			for _, d := range wo.props {
				if d.node == n {
					t.Fatal("stale prop")
				}
			}
			for _, d := range wo.structs {
				if d.node == n {
					t.Fatal("stale structure")
				}
			}
		}
		return
	}
	t.Fatal("no neighbour")
}
