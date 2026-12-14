package engine

import (
	"testing"

	"joanofarc/internal/ai"
)

// TestPlayTeamEngagesNoSlotDrift (live path, mission 1, i44 Q3): a hostile
// team shifted near the hero is stepped for several seconds. The search now
// writes the members' targets, so every member in sight engages, and no
// member keeps walking to its frozen formation slot while its living target
// is planar-nearer than that slot (the FOLLOW_FORMATION executor finishes the
// order then, 0x4BE770).
func TestPlayTeamEngagesNoSlotDrift(t *testing.T) {
	t.Parallel()
	ps, g, _ := teamAheadOfHero(t, 300)
	for _, a := range g {
		// The S1L1 camp IDLE task holds a unit until it is woken (see
		// TestPlayStruckIdleUnitWakes); end it so the native AI runs.
		ps.ai.EndTask(int(a.recno))
	}
	stale := map[int]int{} // consecutive ticks of a stale formation walk
	seen := map[int]bool{}
	targeted := map[int]bool{} // the search wrote a target at some tick
	for i := 0; i < 300; i++ { // ~10 s
		stepPlay(ps, 1, false)
		for _, a := range g {
			rec := int(a.recno)
			if aiEngaged(ps, rec) {
				seen[rec] = true
			}
			en := ps.ai.ents[rec]
			if en != nil && en.target != 0 {
				targeted[rec] = true
			}
			if en == nil || en.dead || en.act == nil || en.cur == nil || en.cur.ID != ai.OrderFollowFormation || en.cur.P[2] != 1 {
				stale[rec] = 0
				continue
			}
			tg := ps.ai.ents[en.target]
			if tg == nil || tg.dead {
				stale[rec] = 0
				continue
			}
			slot := ps.ai.local([3]float32{float32(en.cur.P[0]), float32(en.cur.P[1]), 0})
			tp := ps.ai.stagePos(tg)
			dS := sqDist2(slot[0], slot[1], a.pos[0], a.pos[1])
			dT := sqDist2(tp[0], tp[1], a.pos[0], a.pos[1])
			if dT < dS {
				// The think may write the target after the executor ran this
				// tick; the next executor run must finish the order.
				stale[rec]++
				if stale[rec] >= 2 {
					t.Fatalf("tick %d: rec %d walks to its slot (d2 %.0f) while target %d is nearer (d2 %.0f)", i, rec, dS, en.target, dT)
				}
			} else {
				stale[rec] = 0
			}
		}
	}
	for _, a := range g {
		rec := int(a.recno)
		en := ps.ai.ents[rec]
		// rt.los nil: every member is in sight [H: no obstacle quads].
		if en != nil && ps.ai.los != nil && !ps.ai.los(en, ps.ai.ents[ps.ai.hero]) {
			continue
		}
		// Engaged at any tick: a final-tick check is not an invariant of the
		// original (i44 section 6).
		if !seen[rec] {
			t.Errorf("rec %d never engaged (executed %v)", rec, ps.ai.Executed)
		}

		// Without the search write the target stays 0 (only hits set it),
		// which made the drift check above vacuous.
		if en != nil && !en.dead && !targeted[rec] {
			t.Errorf("rec %d never had a target", rec)
		}
	}
}
