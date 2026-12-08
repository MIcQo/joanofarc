package render

import (
	"path/filepath"
	"strconv"
	"testing"

	"joaspikes/internal/testdata"
)

func TestPSO(t *testing.T) {
	for _, p := range testdata.Glob(t, ".pso") {
		ma, mi, ins, err := ParsePSO(testdata.Read(t, p))
		if err != nil {
			t.Fatalf("%s: %v", filepath.Base(p), err)
		}
		var ops []string
		for _, i := range ins {
			ops = append(ops, i.Op)
		}
		t.Logf("%s: ps.%d.%d %v", filepath.Base(p), ma, mi, ops)
		if len(ins) < 2 || ins[1].Op != "texkill" {
			t.Errorf("%s: expected texkill as 2nd instruction (clip plane)", filepath.Base(p))
		}
	}
}

func TestNVO(t *testing.T) {
	total := 0
	for _, p := range testdata.Glob(t, ".nvo") {
		names, err := ParseNVO(testdata.Read(t, p))
		if err != nil {
			t.Fatalf("%s: %v", filepath.Base(p), err)
		}
		if len(names) == 0 {
			t.Errorf("%s: no fragments", filepath.Base(p))
		}
		total += len(names)
	}
	if total == 0 {
		t.Skip("no .nvo files")
	}
	t.Logf("%d fragments", total)
}

// Every stage named by a .day schedule must exist in common.lgt (2 lights each) and common.sca.
func TestDayStagesResolve(t *testing.T) {
	root := testdata.Root(t)
	lgt := KV(testdata.Read(t, filepath.Join(root, "map", "common.lgt")))
	sca := KV(testdata.Read(t, filepath.Join(root, "map", "common.sca")))
	lights := map[string]int{}
	for _, s := range Stages(lgt) {
		lights[s]++
	}
	scat := map[string]bool{}
	for _, s := range Stages(sca) {
		scat[s] = true
	}
	for s, n := range lights {
		if n != 2 {
			t.Errorf("common.lgt stage %s has %d lights, want 2 (directional + ambient)", s, n)
		}
	}
	days := testdata.Glob(t, ".day")
	for _, p := range days {
		kv := KV(testdata.Read(t, p))
		want := -1
		for _, pr := range kv {
			if pr[0] == "StageCount" {
				want, _ = strconv.Atoi(pr[1])
			}
		}
		st := Stages(kv)
		if len(st) != want {
			t.Errorf("%s: StageCount %d but %d stages", filepath.Base(p), want, len(st))
		}
		for _, s := range st {
			if lights[s] == 0 || !scat[s] {
				t.Errorf("%s: stage %q missing (lgt %d, sca %v)", filepath.Base(p), s, lights[s], scat[s])
			}
		}
	}
	t.Logf("%d .day files, %d light stages, %d scatter stages; all referenced stages resolve", len(days), len(lights), len(scat))
}

// map\special.lgt / special.sca: weather override stages (Rain, Snow, Lightning), loaded by 0x4A6840.
func TestSpecialStages(t *testing.T) {
	root := testdata.Root(t)
	lgt := Stages(KV(testdata.Read(t, filepath.Join(root, "map", "special.lgt"))))
	sca := Stages(KV(testdata.Read(t, filepath.Join(root, "map", "special.sca"))))
	n := map[string]int{}
	for _, s := range lgt {
		n[s]++
	}
	sc := map[string]bool{}
	for _, s := range sca {
		sc[s] = true
	}
	for s, c := range n {
		if c != 2 {
			t.Errorf("special.lgt %s: %d lights, want 2", s, c)
		}
	}
	for _, want := range []string{"Rain", "Snow"} {
		if n[want] == 0 || !sc[want] {
			t.Errorf("weather stage %s missing (lgt %d, sca %v)", want, n[want], sc[want])
		}
	}
	t.Logf("special.lgt stages %v; special.sca stages %v", keys(n), sca)
}

func keys(m map[string]int) []string {
	var k []string
	for s := range m {
		k = append(k, s)
	}
	return k
}
