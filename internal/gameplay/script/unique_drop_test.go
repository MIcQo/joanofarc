package script

import "testing"

type dropMem struct {
	*memUnits
	dropped   []int
	retreatAt int32 // +0x114 seen during the drop
}

func (d *dropMem) DropUnique(u int) {
	d.dropped = append(d.dropped, u)
	d.retreatAt = int32(rec(d.recs[TabUnit][u-1]).i32(uRetreat))
}

func TestScriptDeleteUniqueDrop(t *testing.T) {
	setup := func(tier int, floorItem bool) (*dropMem, int) {
		m := &dropMem{memUnits: newMem()}
		u := m.unit("Boss", 1, 1)
		r := rec(m.recs[TabUnit][u-1])
		r.s32(uTier, tier)
		r.s16(uDropItem, 4)
		r.s32(uRetreat, 7)
		it := m.NewItem(4)
		if floorItem {
			rec(m.recs[TabItem][it-1]).s32(0xA2, 1)
		}
		return m, u
	}

	m, u := setup(4, false)
	if deleteUnit(m, u) != 1 || len(m.dropped) != 1 || m.retreatAt != 0 {
		t.Fatalf("level 4 without a floor copy: dropped %v, +0x114 during drop %d", m.dropped, m.retreatAt)
	}

	m, u = setup(3, false)
	deleteUnit(m, u)
	if len(m.dropped) != 0 {
		t.Fatal("level 3: no drop")
	}

	m, u = setup(5, true)
	deleteUnit(m, u)
	if len(m.dropped) != 0 {
		t.Fatal("a floor item of the unique type exists: no drop")
	}

	// +0x114 is restored after the drop when the unit is still there.
	m, u = setup(4, false)
	scriptUniqueDrop(m, u, rec(m.recs[TabUnit][u-1]))
	if got := rec(m.recs[TabUnit][u-1]).i32(uRetreat); got != 7 || m.retreatAt != 0 {
		t.Fatalf("+0x114 = %d after, %d during", got, m.retreatAt)
	}
}
