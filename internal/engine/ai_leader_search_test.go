package engine

import (
	"math"
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/animation"
)

// groupedHostiles returns hostile native-AI actors that belong to a team
// (leader or member), at most n.
func groupedHostiles(ps *playSession, n int) []*missionActor {
	var out []*missionActor
	for _, a := range ps.mp.actors {
		en := ps.ai.ents[int(a.recno)]
		if a.nation != 1 || en == nil || ps.ai.Leader(int(a.recno)) == 0 || !en.hasRow || en.aiID < 1 || en.aiID > 7 ||
			clipFor(a, animation.ActionKey{Position: "STAND", Movement: "ATTACK", Combo: "A"}) == nil {
			continue
		}
		out = append(out, a)
		if len(out) == n {
			break
		}
	}
	return out
}

// TestPlayGroupedEnemiesEngage: team members and leaders near the hero find
// their leader (search "L") and fall through to E-search and ATTACK instead of
// queueing FOLLOW_FORMATION every think (h3-ai.md leaderPreamble).
func TestPlayGroupedEnemiesEngage(t *testing.T) {
	t.Parallel()
	for _, m := range []int{1, 3} {
		_, ps := bootPlay(t, m, false)
		group := groupedHostiles(ps, 6)
		if len(group) < 2 {
			t.Logf("mission %d: only %d grouped hostiles", m, len(group))
			continue
		}
		for i, a := range group {
			ps.ai.EndTask(int(a.recno))
			ang := float64(i) * 0.9
			d := float32(250 + 40*i)
			a.pos = [3]float32{ps.pos[0] + d*float32(math.Cos(ang)), ps.pos[1] + d*float32(math.Sin(ang)), ps.pos[2]}
			a.mover = nil
			a.place()
		}
		// i44 section 6: engaged at any tick, not "target != 0 at the last
		// tick", which the original does not hold.
		seen := runTicksEngaged(ps, group, 900)
		// Only members whose leader was placed with them count: a member whose
		// leader stayed farther than 1000 follows formation instead (see
		// TestPlaySearchLeaderRange).
		placed := map[int]bool{}
		for _, a := range group {
			placed[int(a.recno)] = true
		}
		engaged, want := 0, 0
		for _, a := range group {
			if !placed[ps.ai.Leader(int(a.recno))] {
				continue
			}
			want++
			if seen[int(a.recno)] {
				engaged++
			}
		}
		if engaged < want {
			t.Errorf("mission %d: only %d of %d grouped enemies engaged (%v)", m, engaged, want, ps.ai.Executed)
		}
	}
}

// TestPlaySearchLeaderRange: "L" is -1 for a leader, the leader within 1000,
// and 0 for a member farther than 1000 (which then follows formation).
func TestPlaySearchLeaderRange(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	var member *missionActor
	for _, a := range groupedHostiles(ps, 1000) {
		if l := ps.ai.Leader(int(a.recno)); l != 0 && l != int(a.recno) && ps.ai.ents[l] != nil && !ps.ai.ents[l].dead {
			member = a
			break
		}
	}
	if member == nil {
		t.Skip("no hostile team member")
	}
	u := int(member.recno)
	l := ps.ai.Leader(u)
	if got := ps.ai.Search(l, "L", 1000); got != -1 {
		t.Errorf("leader search L = %d want -1", got)
	}
	lx, ly, lz := ps.ai.Pos(l)
	member.pos = [3]float32{lx + 100, ly, lz}
	member.mover = nil
	member.place()
	if got := ps.ai.Search(u, "L", 1000); got != l {
		t.Fatalf("member near leader: L = %d want %d", got, l)
	}
	member.pos = [3]float32{lx + 1500, ly, lz}
	member.mover = nil
	member.place()
	if got := ps.ai.Search(u, "L", 1000); got != 0 {
		t.Fatalf("member 1500 from leader: L = %d want 0", got)
	}
	// the AI preamble then queues FOLLOW_FORMATION.
	en := ps.ai.get(u)
	ps.ai.EndTask(u)
	en.queue.Clear()
	ai.Dispatch(ps.ai, en.aiID, u)
	if !en.queue.Has(ai.OrderFollowFormation) {
		t.Errorf("far member (ai %d) did not queue FOLLOW_FORMATION", en.aiID)
	}
}
