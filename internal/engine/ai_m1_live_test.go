package engine

import (
	"math"
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/physics"
	"joanofarc/internal/platform"
)

// TestMissionOneLiveEncountersAI exercises live Mission 1 (S1L1) across the
// opening camp, hill archers, and bridge approach with Joan moving and
// fighting:
//   - hostile infantry and archers acquire targets, close distance, and deal
//     melee swings and projectile launches (swings > 0, shots > 0);
//   - companion Jean de Metz follows Joan and engages nearby hostiles without
//     stalling in OrderNone with zero displacement across consecutive think
//     cycles while Joan is far or in combat;
//   - no archer loops repeated OrderShoot starts without firing projectiles.
func TestMissionOneLiveEncountersAI(t *testing.T) {
	_, ps := bootPlay(t, 1, false)
	stepPlay(ps, 400, false) // clear intro cutscene
	rt := ps.ai
	ps.heroCU().hp = 50000
	ps.heroCU().maxH = 50000

	jean := actorByType(ps, "JEAN_DE_METZ")
	if jean == nil {
		t.Fatal("missing companion JEAN_DE_METZ in S1L1")
	}

	// Opening camp (12700, 13400), hill archers (11500, 8200), bridge approach (7250, 10657).
	waypoints := [][2]float32{
		{12700, 13400},
		{11500, 8200},
		{7250, 10657},
	}

	seenShots := map[*shot]bool{}
	shotsBy := map[int]int{}
	shootStarts := map[int]int{}
	prevShotMove := map[int]string{}
	swingsBy := map[int]int{}
	lastSwing := map[int]*swing{}

	jeanFarStall := 0
	jeanMaxFarStall := 0
	jeanPrevPos := jean.pos
	jeanSwings := 0

	nav := ps.mp.stage.Nav
	for _, wp := range waypoints {
		p := [3]float32{wp[0], wp[1], ps.pos[2]}
		if poly := nav.FindPolygon(p[0], p[1], p[2], 0); poly != nil {
			p[2] = nav.GroundHeight(p[0], p[1], p[2])
		} else {
			p[2] = nav.GroundHeight(p[0], p[1], 1000)
		}
		ps.pos = p
		// Place Jean 700 units behind Joan so he must actively follow and engage.
		jp := [3]float32{p[0] + 650, p[1], p[2]}
		if poly := nav.FindPolygon(jp[0], jp[1], jp[2], 0); poly != nil {
			jp[2] = nav.GroundHeight(jp[0], jp[1], jp[2])
		} else {
			jp = [3]float32{p[0] + 180, p[1], p[2]}
		}
		jean.pos = jp
		jean.mover = nil
		jean.place()
		jeanPrevPos = jean.pos
		jeanFarStall = 0

		for tick := 0; tick < 420; tick++ {
			in := keys()
			if tick%140 < 40 {
				ps.heading = float32((tick * 3) % 360)
				in = keys(platform.KeyUp)
			} else if tick%30 == 0 {
				in.KeysPressed[platform.KeyQ] = true
			}
			if sc := ps.mp.script; sc != nil && len(sc.State().Dialogs) > 0 {
				in.KeysPressed[platform.KeySpace] = true
			}
			ps.feed(in)
			dt := int(TickDeltaMS(uint64(ps.Ticks)))
			ps.mp.advanceUnits(dt)
			ps.tick(dt)

			for _, sh := range ps.cb.shots {
				if !seenShots[sh] {
					seenShots[sh] = true
					shotsBy[sh.shooter]++
				}
			}
			for _, a := range ps.mp.actors {
				r := int(a.recno)
				en := rt.ents[r]
				if en == nil || en.dead {
					continue
				}
				if u := ps.cb.get(r); u != nil && u.sw != nil && u.sw != lastSwing[r] {
					lastSwing[r] = u.sw
					swingsBy[r]++
					if a == jean {
						jeanSwings++
					}
				}
				if en.shot.move != prevShotMove[r] {
					if en.shot.move == "SHTLOAD" {
						shootStarts[r]++
					}
					prevShotMove[r] = en.shot.move
				}
			}

			// Track companion stall: when Jean is beyond FollowRadius+200 (500)
			// and not knocked/reacting, he must not remain in OrderNone with
			// zero displacement across consecutive think cycles (> 60 ticks = 2s).
			jEn := rt.ents[int(jean.recno)]
			jMoved := math.Hypot(float64(jean.pos[0]-jeanPrevPos[0]), float64(jean.pos[1]-jeanPrevPos[1]))
			jeanPrevPos = jean.pos
			if heroDist(ps, jean) > 550 && !rt.reactionOwnsClip(jean) && jEn.cur == nil && jMoved < 0.2 {
				jeanFarStall++
				if jeanFarStall > jeanMaxFarStall {
					jeanMaxFarStall = jeanFarStall
				}
			} else {
				jeanFarStall = 0
			}
		}
	}

	hostileSwings := 0
	hostileShots := 0
	for _, a := range ps.mp.actors {
		r := int(a.recno)
		en := rt.ents[r]
		if en == nil || !rt.hostile(en, rt.ents[rt.hero]) {
			continue
		}
		hostileSwings += swingsBy[r]
		hostileShots += shotsBy[r]
		if shootStarts[r] >= 3 && shotsBy[r] == 0 {
			t.Errorf("archer %d (%s) looped SHTLOAD %d times without firing any projectile", r, a.unit.Code, shootStarts[r])
		}
	}

	t.Logf("S1L1 live encounters: hostileSwings=%d hostileShots=%d jeanSwings=%d jeanMaxFarStall=%d",
		hostileSwings, hostileShots, jeanSwings, jeanMaxFarStall)
	if hostileSwings == 0 {
		t.Error("expected active hostile infantry to execute melee swings in S1L1")
	}
	if hostileShots == 0 {
		t.Error("expected active hostile archers to launch projectiles in S1L1")
	}
	if jeanSwings == 0 {
		t.Error("expected companion Jean de Metz to engage hostiles in S1L1")
	}
	if jeanMaxFarStall > 60 {
		t.Errorf("companion Jean de Metz stalled far from Joan in OrderNone for %d ticks", jeanMaxFarStall)
	}
}

// TestMissionOneExpiredApproachClearsMoverForFollowUnit verifies 0x4BD420 ->
// 0x4378A0: when APPROACH_ENEMY expires by deadline while FOLLOW_UNIT waits in
// the queue, the expired walk's mover is cleared so moveReady (0x508AB0) lets
// FOLLOW_UNIT plan and move immediately.
func TestMissionOneExpiredApproachClearsMoverForFollowUnit(t *testing.T) {
	_, ps := bootPlay(t, 1, false)
	stepPlay(ps, 400, false)
	jean := actorByType(ps, "JEAN_DE_METZ")
	if jean == nil {
		t.Fatal("missing Jean")
	}
	rt := ps.ai
	en := rt.ents[int(jean.recno)]
	rt.cancelOrders(en.rec)
	en.hasRow = false

	// Place Jean 700 units from Joan with a dummy long mover from an expiring APPROACH_ENEMY.
	jean.pos = ps.pos
	jean.pos[1] -= 700
	jean.place()
	jean.mover = &physics.Mover{Pos: jean.pos, Heading: 0, Speed: 5}
	jean.mover.Follow([][3]float32{jean.pos, {jean.pos[0] + 4000, jean.pos[1], jean.pos[2]}})

	// Queue APPROACH_ENEMY that expires on the next tick, plus a waiting FOLLOW_UNIT.
	en.cur = &ai.Order{ID: ai.OrderApproachEnemy, Prio: 1, P: [4]int{rt.hero, 60, 60, 0}, Deadline: rt.clock}
	en.queue.Add(*en.cur)
	en.queue.Add(ai.Order{ID: ai.OrderFollowUnit, Prio: 0, P: [4]int{rt.hero, 180, 300, 0}, Deadline: rt.clock + 5000})

	// Advance one tick: APPROACH_ENEMY expires, its stale mover must be cleared,
	// and FOLLOW_UNIT must immediately plan a path toward Joan.
	stepPlay(ps, 1, false)
	if en.cur == nil || en.cur.ID != ai.OrderFollowUnit {
		t.Fatalf("expected FOLLOW_UNIT to become current, got %v", en.cur)
	}
	if !en.started {
		t.Fatal("FOLLOW_UNIT was blocked by stale mover from expired APPROACH_ENEMY")
	}
	d0 := heroDist(ps, jean)
	stepPlay(ps, 90, false)
	if d := heroDist(ps, jean); d >= d0-100 {
		t.Errorf("Jean did not close on Joan after APPROACH_ENEMY expired: %.0f -> %.0f", d0, d)
	}
}

// TestMissionOneShotInterruptAfterTaskChangeClearsShotAction verifies that a
// flinch replacing SHTLOAD after GiveTask cleared the order queue also clears
// en.attacking and the shot action id (0x30), so moveReady and InAttackAction
// do not stay latched.
func TestMissionOneShotInterruptAfterTaskChangeClearsShotAction(t *testing.T) {
	_, ps := bootPlay(t, 1, false)
	stepPlay(ps, 400, false)
	archer := actorByType(ps, "ENGLISH_ARCHER")
	if archer == nil {
		t.Fatal("missing ENGLISH_ARCHER")
	}
	rt := ps.ai
	en := rt.ents[int(archer.recno)]
	u := ps.cb.get(en.rec)
	rt.cancelOrders(en.rec)
	en.hasRow = false

	// Face Joan and start OrderShoot -> SHTLOAD (0x30).
	archer.heading = physics.HeadingTo(archer.pos, ps.pos)
	archer.place()
	rt.postOrder(en.rec, ai.Order{ID: ai.OrderShoot, Prio: 2, P: [4]int{1, rt.hero}, Deadline: rt.clock + 1500})
	stepPlay(ps, 1, false)
	if en.shot.move != "SHTLOAD" || en.action != 0x30 {
		t.Fatalf("expected SHTLOAD (0x30), got move=%q action=%#x", en.shot.move, en.action)
	}

	// Script GiveTask clears orders while SHTLOAD plays, then a flinch replaces the clip.
	rt.cancelOrders(en.rec)
	ps.cb.react(u, 0x23)
	stepPlay(ps, 45, false)

	if en.attacking || shotAction(en.action) || !rt.moveReady(en) {
		t.Fatalf("shot action leaked after task change + flinch: attacking=%v action=%#x moveReady=%v",
			en.attacking, en.action, rt.moveReady(en))
	}
}
