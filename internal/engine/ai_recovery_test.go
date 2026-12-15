package engine

import (
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/physics"
	"joanofarc/internal/rules"
)

// All five units already have a live path when hit. In S1L1 the path
// could arrive or detour during the fall, replacing it with a looping
// clip. The lock then never counted down and even new orders stalled.
func TestMissionOneCombatAfterMidWalkHit(t *testing.T) {
	for _, hit := range []string{"fall", "flinch"} {
		t.Run(hit, func(t *testing.T) {
			ps, team, lead := teamAheadOfHero(t, 900)
			rt := ps.ai
			jean := actorByType(ps, "JEAN_DE_METZ")
			archer := actorByType(ps, "ENGLISH_ARCHER_CAPTAIN")
			if jean == nil || archer == nil {
				t.Fatal("missing Jean or archer captain")
			}
			jean.pos = ps.pos
			jean.pos[1] -= 750
			jean.place()
			archer.pos = lead.pos
			archer.pos[1] += 400
			archer.place()
			actors := append(team, jean, archer)
			for _, a := range actors {
				if a != jean {
					ps.mp.script.unitsHost.GiveTask(int(a.recno), ai.TaskFollowUnit, [5]int{2, rt.hero}, false)
				}
			}
			ps.heroCU().hp = 10000 // keep Joan available as a target for repeated attacks
			stepPlay(ps, 32, false)
			type progress struct {
				start                  [3]float32
				resumed, moved, target bool
				swing                  *swing
				attacks                int
				last                   int
			}
			seen := map[*shot]bool{}
			stats := map[int]*progress{}
			for _, a := range actors {
				r := int(a.recno)
				if a.mover == nil {
					t.Fatalf("%d did not start following", r)
				}
				stats[r] = &progress{start: a.pos}
				u := ps.cb.get(r)

				if hit == "fall" {
					ps.cb.knockDown(u, ps.pos, 3000)
					if !rules.InDownState(u.action) {
						t.Fatalf("%d did not fall", r)
					}
				} else {
					ps.cb.react(u, 0x23)
				}
			}
			for i := 1; i <= 1100; i++ {
				stepPlay(ps, 1, false)
				for _, a := range actors {
					r := int(a.recno)
					en, u, s := rt.ents[r], ps.cb.get(r), stats[r]
					if u == nil || u.hp <= 0 {
						continue
					}
					if !s.resumed {
						if isReaction(u.action) || rules.InDownState(u.action) {
							if a.anim.Looping() || a.pos != s.start {
								t.Fatalf("tick %d unit %d lost reaction %#x", i, r, u.action)
							}
							continue
						}
						s.resumed = true
					}
					if a.mover != nil && a.pos != s.start {
						s.moved = true
					}
					if en.target != 0 || en.shot.unit != 0 {
						s.target = true
					}
					if a == archer {
						for _, arrow := range ps.cb.shots {
							if arrow.shooter == r && !seen[arrow] {
								seen[arrow] = true
								s.attacks++
								s.last = i
							}
						}
					} else if u.sw != nil && u.sw != s.swing {
						s.swing = u.sw
						s.attacks++
						s.last = i
					}
				}
			}
			for _, a := range actors {
				r := int(a.recno)
				s := stats[r]
				t.Logf("%d %s recovered=%v moved=%v targeted=%v attacks=%d last tick=%d", r, a.unit.Code, s.resumed, s.moved, s.target, s.attacks, s.last)
				if !s.resumed || !s.moved || !s.target || s.attacks < 2 || (ps.cb.get(r) != nil && ps.cb.get(r).hp > 0 && s.last < 550) {
					t.Errorf("%d did not resume sustained combat", r)
				}
			}
		})
	}
}

func TestMissionOneSpecialExpiresDuringAttack(t *testing.T) {
	_, ps := bootPlay(t, 1, false)
	stepPlay(ps, 400, false)
	jean := actorByType(ps, "JEAN_DE_METZ")
	if jean == nil {
		t.Fatal("missing Jean")
	}
	jean.mover = nil
	jean.pos = ps.pos
	jean.pos[1] -= 900
	jean.place()
	rt := ps.ai
	en := rt.ents[int(jean.recno)]
	rt.cancelOrders(en.rec)
	en.hasRow = false
	rt.postOrder(en.rec, ai.Order{ID: ai.OrderDownAttack, Prio: 3, Deadline: rt.clock + 34})
	stepPlay(ps, 1, false)
	u := ps.cb.get(en.rec)
	if u.action != 0x22 {
		t.Fatalf("expected down strike, action %#x", u.action)
	}
	stepPlay(ps, 60, false)
	if u.sw != nil || !rt.moveReady(en) {
		t.Fatalf("stranded action %#x after deadline, order %d", u.action, rt.CurrentOrder(en.rec))
	}
	en.hasRow = true
	ps.mp.script.unitsHost.GiveTask(en.rec, ai.TaskFollowUnit, [5]int{2, rt.hero}, false)
	stepPlay(ps, 120, false)
	if d := heroDist(ps, jean); d > 500 {
		t.Fatalf("failed to approach after strike: d=%f", d)
	}
}

// A task change (GiveTask -> cancelOrders) during a live AI attack swing or
// block must not strand cu.sw / cu.action (0x1C / 0x2B) after the clip ends.
func TestMissionOneGiveTaskDuringAttackOrBlockRecovers(t *testing.T) {
	for _, tc := range []struct {
		name  string
		order ai.Order
		want  int
	}{
		{"combo", ai.Order{ID: ai.OrderComboAttack, Prio: 3, P: [4]int{1}, Deadline: 5000}, 0x1C},
		{"block", ai.Order{ID: ai.OrderBlock, Prio: 3, Deadline: 5000}, 0x2B},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, ps := bootPlay(t, 1, false)
			stepPlay(ps, 400, false)
			jean := actorByType(ps, "JEAN_DE_METZ")
			if jean == nil {
				t.Fatal("missing Jean")
			}
			jean.mover = nil
			jean.pos = ps.pos
			jean.pos[1] -= 900
			jean.place()
			rt := ps.ai
			en := rt.ents[int(jean.recno)]
			rt.cancelOrders(en.rec)
			en.hasRow = false
			o := tc.order
			o.Deadline += rt.clock
			rt.postOrder(en.rec, o)
			stepPlay(ps, 1, false)
			u := ps.cb.get(en.rec)
			if u.action != tc.want {
				t.Fatalf("expected action %#x, got %#x", tc.want, u.action)
			}
			en.hasRow = true
			ps.mp.script.unitsHost.GiveTask(en.rec, ai.TaskFollowUnit, [5]int{2, rt.hero}, false)
			stepPlay(ps, 160, false)
			if u.sw != nil || u.action == tc.want {
				t.Fatalf("stranded after GiveTask: action=%#x sw=%v", u.action, u.sw)
			}
			if d := heroDist(ps, jean); d > 500 {
				t.Fatalf("did not resume following hero after %s cancel: d=%f", tc.name, d)
			}
		})
	}
}

// Flinching mid-combo, mid-special-attack, or mid-shift must not stall the
// order waiting for looping IDLE to finish once the flinch ends.
func TestMissionOneFlinchMidAttackOrShiftRecovers(t *testing.T) {
	for _, tc := range []struct {
		name  string
		order ai.Order
	}{
		{"combo", ai.Order{ID: ai.OrderComboAttack, Prio: 3, P: [4]int{1}, Deadline: 5000}},
		{"rush", ai.Order{ID: ai.OrderRushAttack, Prio: 3, Deadline: 5000}},
		{"shift", ai.Order{ID: ai.OrderShift, Prio: 3, P: [4]int{3}, Deadline: 5000}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, ps := bootPlay(t, 1, false)
			stepPlay(ps, 400, false)
			jean := actorByType(ps, "JEAN_DE_METZ")
			if jean == nil {
				t.Fatal("missing Jean")
			}
			rt := ps.ai
			en := rt.ents[int(jean.recno)]
			u := ps.cb.get(en.rec)
			u.ep = u.maxE
			rt.cancelOrders(en.rec)
			en.hasRow = false
			o := tc.order
			o.Deadline += rt.clock
			rt.postOrder(en.rec, o)
			stepPlay(ps, 1, false)
			ps.cb.react(u, 0x23)
			// Advance ~2 s (well before the 5 s deadline): flinch finishes and
			// the order must finish or restart cleanly rather than hanging in IDLE.
			stepPlay(ps, 65, false)
			if en.cur != nil && jean.anim.Looping() && u.action == 0 {
				t.Fatalf("order %d stalled on looping IDLE after flinch (started=%v)", en.cur.ID, en.started)
			}
		})
	}
}

// Blocked path wait expiration clears the blocked mover both when a detour
// fails and when a second block happens after a detour was tried (0x52DAA0).
func TestBlockedPathClearsMoverForReplan(t *testing.T) {
	cb, a, v, rt := pathWorld(t)
	v.act.pos = [3]float32{75, 0, 0}
	rt.ents[int(a.rec)] = &aiEnt{rec: int(a.rec), act: a.act}
	a.act.mover = &physics.Mover{Pos: a.act.pos, Heading: 0, Speed: 5}
	a.act.mover.Follow([][3]float32{a.act.pos, {400, 0, 0}})
	rt.tuneMover(a.act)
	rt.moveRequested(a.act, true)
	for ms := 0; ms < 1500 && a.act.mover != nil; ms += 33 {
		rt.clock += 33
		cb.ps.mp.stepOrders(33)
	}
	if a.act.mover != nil || !rt.pathOf(a.act).d.Tried {
		t.Fatalf("failed detour must clear blocked mover: mover=%v tried=%v", a.act.mover != nil, rt.pathOf(a.act).d.Tried)
	}
	// Simulate a second block while Tried is already true: 0x52DAA0 must clear
	// both the mover and Tried so the unit can replan and detour again.
	a.act.mover = &physics.Mover{Pos: a.act.pos, Heading: 0, Speed: 5}
	a.act.mover.Follow([][3]float32{a.act.pos, {400, 0, 0}})
	rt.tuneMover(a.act)
	rt.pathOf(a.act).d.Tried = true
	for ms := 0; ms < 1500 && a.act.mover != nil; ms += 33 {
		rt.clock += 33
		cb.ps.mp.stepOrders(33)
	}
	if a.act.mover != nil || rt.pathOf(a.act).d.Tried {
		t.Fatalf("second block must clear mover and Tried: mover=%v tried=%v", a.act.mover != nil, rt.pathOf(a.act).d.Tried)
	}
}
