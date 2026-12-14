package engine

import "testing"

// The target panel (0x6FE280 / 0x6FD8B0): set snapshots the HP, the shown HP
// eases by at most 40 per tick toward the real HP, and the target clears 3000 ms
// after the last set, independent of the frame length.
func TestHUDTargetEaseAndTimeout(t *testing.T) {
	t.Parallel()
	eng, _ := uiEngine(t)
	ps := eng.preview.play
	for _, dt := range []int{2, 33} {
		ps.target = hudTarget{}
		var rec int32
		for r := int32(1); r < 4000 && rec == 0; r++ {
			if u, ok := ps.mp.ents.Units.Get(r); ok && r != ps.recno && u.HP > 0 {
				rec = r
			}
		}
		if rec == 0 {
			t.Skip("no unit")
		}
		u, _ := ps.mp.ents.Units.Get(rec)
		hp0 := u.HP
		ps.target.set(ps, rec)
		if ps.target.rec != rec || ps.target.shownHP != int(hp0) {
			t.Fatalf("dt %d: set: %+v", dt, ps.target)
		}
		u.HP = hp0 - 100 // damage lands after the snapshot
		for ms := 0; ms < 66; ms += dt {
			ps.mm.clock += int64(dt)
			ps.target.step(ps, dt)
		}
		if got := ps.target.shownHP; got != int(hp0)-80 {
			t.Fatalf("dt %d: after 2 ease ticks shown %d want %d", dt, got, int(hp0)-80)
		}
		if ps.targetInfo() == nil {
			t.Fatalf("dt %d: panel model missing", dt)
		}
		for ms := 66; ms <= 3100; ms += dt {
			ps.mm.clock += int64(dt)
			ps.target.step(ps, dt)
		}
		if ps.target.rec != 0 || ps.targetInfo() != nil {
			t.Fatalf("dt %d: target must clear 3000 ms after the last set", dt)
		}
		u.HP = hp0
	}
}
