package engine

import (
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/animation"
	"joanofarc/internal/engine/rng"
	"joanofarc/internal/entities"
	"joanofarc/internal/input"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// Draw counts of the idle request 0x508B90(0, 1), 0x429EC0 and the stop skid
// 0x4533E0 on the gameplay generator, through the order end bodies 0x4C1670 /
// 0x4C17A0 and the game over loop 0x6B8AF0.

// draws counts the generator steps from the state before to g's state now.
func draws(t *testing.T, before uint32, g *rng.LCG) int {
	t.Helper()
	p := rng.New(before)
	for n := 0; n < 64; n++ {
		if p.Seed() == g.Seed() {
			return n
		}
		p.Step()
	}
	t.Fatal("generator moved more than 64 steps")
	return -1
}

// idleWorld is newT3 with IDLE clips on the two AI units.
func idleWorld(t *testing.T) *t3World {
	w := newT3(t)
	for _, rec := range []int{2, 3} {
		a := w.cb.units[rec].act
		a.anim = animation.NewAnimator(animation.NewRig(nil, 1))
		a.idle = &animation.Action{Row: resources.ActionRow{Movement: "IDLE"}, Clip: animation.Clip{Name: "idle"}, HasClip: true}
	}
	if w.rt.ps.mp.stage == nil {
		w.rt.ps.mp.stage = &world.Stage{Size: [2]float32{5000, 5000}}
	}
	return w
}

func walking(en *aiEnt) {
	en.action = aiActionIdle
	en.act.mover = &physics.Mover{Pos: en.act.pos}
	en.act.mover.Follow([][3]float32{en.act.pos, {en.act.pos[0] + 2000, 0, 0}})
}

// TestMoveToTargetArrivalDrawsNothing: order 7 / 8 arrival runs 0x4C1670
// only while 0x508AB0 holds, so its 0x508B90 returns at once: 0 draws.
func TestMoveToTargetArrivalDrawsNothing(t *testing.T) {
	w := idleWorld(t)
	en := w.rt.ents[2]
	o := ai.Order{ID: ai.OrderMoveToRelative, Prio: 1, Deadline: 1 << 30}
	en.queue.Add(o)
	en.cur = &o
	before := w.rt.rng.Seed()
	w.rt.moveToTarget(en, en.cur)
	if n := draws(t, before, w.rt.rng); n != 0 || en.cur != nil {
		t.Fatalf("arrival: %d draws, order kept %v", n, en.cur != nil)
	}
}

// TestEndBodyWalkingFootDrawsOnce: the deadline end and the cancel of a
// walking foot unit take IDLE 1 through 0x501190 -> 0x4FF9F0: rand(5) only.
func TestEndBodyWalkingFootDrawsOnce(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		w := idleWorld(t)
		en := w.rt.ents[2]
		o := ai.Order{ID: ai.OrderMoveToTarget, Prio: 1, Deadline: 1 << 30}
		en.queue.Add(o)
		en.cur = &o
		walking(en)
		before := w.rt.rng.Seed()
		if cancel {
			w.rt.cancelRunning(en)
		} else {
			w.rt.orderEndBody(en, o)
		}
		if n := draws(t, before, w.rt.rng); n != 1 {
			t.Fatalf("cancel %v: %d draws, want 1", cancel, n)
		}
		if en.action != 1 || en.act.mover != nil {
			t.Fatalf("cancel %v: action %d mover %v", cancel, en.action, en.act.mover != nil)
		}
		// A second request in the same frame (0x6B8AF0 after 0x4BB660) is
		// refused by 0x508AB0.
		before = w.rt.rng.Seed()
		w.rt.setIdle(en)
		if n := draws(t, before, w.rt.rng); n != 0 {
			t.Fatalf("cancel %v: second request drew %d", cancel, n)
		}
	}
}

// TestSetIdleReadyDrawsNothing: a unit in a 0x508AB0 action is left alone.
func TestSetIdleReadyDrawsNothing(t *testing.T) {
	for _, act := range []int{1, 2, 3, 4, 5, 6, 8, 0x43, 0x59, 0x5A} {
		w := idleWorld(t)
		en := w.rt.ents[2]
		walking(en)
		en.action = act
		before := w.rt.rng.Seed()
		w.rt.setIdle(en)
		if n := draws(t, before, w.rt.rng); n != 0 || en.action != act {
			t.Fatalf("action %#x: %d draws, now %#x", act, n, en.action)
		}
	}
}

// TestSetIdleFootBranches: 5 / 0x1A -> 6 (no idle draw), 8-class actions
// unchanged, +0x167 in {1, 2} -> IDLE_BAT 4, prisoner -> IDLE_T 7.
func TestSetIdleFootBranches(t *testing.T) {
	w := idleWorld(t)
	en := w.rt.ents[2]
	raw := w.rt.recRaw(2)
	for _, c := range []struct{ act, mode, pris, want int }{
		{0x1A, 0, 0, 6}, {0x1D, 0, 0, 0x1D}, {0, 1, 0, 4}, {0, 2, 0, 4}, {0, 0, 1, 7}, {0, 0, 0, 1},
	} {
		walking(en)
		en.action = c.act
		wrI32(raw, unitOffBatMode, c.mode)
		raw[unitOffPrisoner], raw[unitOffPrisoner2] = byte(c.pris), byte(c.pris)
		w.rt.setIdle(en)
		if en.action != c.want {
			t.Fatalf("%+v: action %#x", c, en.action)
		}
	}
}

// mountWorld seats unit 2 on unit 3 (+0x1E2 / +0x1E6).
func mountWorld(t *testing.T) (*t3World, *aiEnt, *aiEnt) {
	w := idleWorld(t)
	binary16(w.rt.recRaw(2), unitOffMount, 3)
	wrI32(w.rt.recRaw(3), unitOffRidden, 2)
	return w, w.rt.ents[2], w.rt.ents[3]
}

// TestSetIdleMountedDraws: the rider takes H_IDLE 0x43 (no draw) and the
// mount runs 0x429EC0: one rand01, plus rand(5) when IDLE 1 is picked; a
// ridden horse alone draws the same.
func TestSetIdleMountedDraws(t *testing.T) {
	for seed := uint32(1); seed < 40; seed++ {
		for _, horse := range []bool{false, true} {
			w, rider, mount := mountWorld(t)
			w.rt.rng = rng.New(seed)
			w.rt.idle2Ch, w.rt.idle3Ch = 0.2, 0.4
			walking(rider)
			walking(mount)
			en := rider
			if horse {
				en = mount
			}
			w.rt.setIdle(en)
			want := 1
			if mount.action == 1 {
				want = 2
			}
			if n := draws(t, seed, w.rt.rng); n != want {
				t.Fatalf("seed %d horse %v: %d draws, mount action %d", seed, horse, n, mount.action)
			}
			if !horse && rider.action != 0x43 {
				t.Fatalf("rider action %#x", rider.action)
			}
			p := rng.New(seed)
			r := float32(float64(p.Next15()) / 32767)
			wantAct := 1
			if r <= 0.2 {
				wantAct = 2
			} else if r <= 0.4 {
				wantAct = 3
			}
			if mount.action != wantAct {
				t.Fatalf("seed %d: r %v mount action %d want %d", seed, r, mount.action, wantAct)
			}
		}
	}
}

// TestEndBodyRiderSkid: a rider in 0x44 / 0x45 / 0x46 ends through 0x4533E0:
// one rand01 always; a mount in RUN / TIPTOE takes STOP_B 0x3F (rider 0x47)
// when STOP_CC < r else STOP 0x3E (rider 0x48), both +0x356 = 1; a mount in
// WALK takes IDLE 1 (one more draw, rand(5)) and the rider 0x43.
func TestEndBodyRiderSkid(t *testing.T) {
	for _, mact := range []int{0x0B, 9, 0x0A, 0x10, 0x3E} {
		for seed := uint32(1); seed < 12; seed++ {
			w, rider, mount := mountWorld(t)
			w.rt.rng = rng.New(seed)
			rider.action, mount.action = 0x45, mact
			w.rt.orderEndBody(rider, ai.Order{ID: ai.OrderMoveToTarget})
			r := float32(float64(rng.New(seed).Next15()) / 32767)
			want, rWant, mWant, flag := 1, 0x45, mact, byte(0)
			switch mact {
			case 0x0B, 9:
				rWant, mWant, flag = 0x48, 0x3E, 1
				if stopCC < r {
					rWant, mWant = 0x47, 0x3F
				}
			case 0x0A, 0x10:
				want, rWant, mWant, flag = 2, 0x43, 1, 1
			}
			if n := draws(t, seed, w.rt.rng); n != want {
				t.Fatalf("mount %#x seed %d: %d draws want %d", mact, seed, n, want)
			}
			if rider.action != rWant || mount.action != mWant {
				t.Fatalf("mount %#x seed %d: rider %#x mount %#x", mact, seed, rider.action, mount.action)
			}
			if w.rt.recRaw(2)[unitOffSkidFlag] != flag || w.rt.recRaw(3)[unitOffSkidFlag] != flag {
				t.Fatalf("mount %#x: +0x356 not %d", mact, flag)
			}
		}
	}
}

// TestGameOverSequence: 0x6B8AF0 walks the records from the highest down,
// main character skipped: 0x4BB660 on the running order, the task IDLE 7
// prio 0x7F (0x527FB0), then 0x508B90; a walking foot unit draws once in
// total (the body's request; the loop's own is refused by 0x508AB0) and an
// idle-ready one not at all.
func TestGameOverSequence(t *testing.T) {
	w := idleWorld(t)
	ps := w.rt.ps
	ps.ai, ps.cb, ps.rts = w.rt, w.cb, &input.RTS{Active: true} // RTS control: 0x42B6E0 returns at once
	h := &unitsHost{ents: ps.mp.ents}
	h.TaskSet = w.rt.onTaskSet // as wired live (ai_play.go)
	ps.mp.script = &missionScript{unitsHost: h, changes: map[int32]bool{}}
	a, b := w.rt.ents[2], w.rt.ents[3]
	o := ai.Order{ID: ai.OrderMoveToTarget, Prio: 1, Deadline: 1 << 30}
	a.queue.Add(o)
	a.cur = &o
	walking(a)
	walking(b)
	b.action = 1
	before := w.rt.rng.Seed()
	ps.gameOver()
	if n := draws(t, before, w.rt.rng); n != 1 {
		t.Fatalf("game over: %d draws, want 1", n)
	}
	if a.cur != nil || a.queue.Len() != 0 || a.action != 1 || b.action != 1 {
		t.Fatalf("a cur %v len %d action %d, b action %d", a.cur != nil, a.queue.Len(), a.action, b.action)
	}
	if w.trackID() != 0 {
		t.Fatal("0x4C1670 did not run")
	}
	// 0x527FB0 with the block 0x4E4520(7, 0x7F, 1, 0, 0, 0): every valid
	// record but the main character.
	for _, rec := range []int{1, 2, 3} {
		u, _ := ps.mp.ents.Units.Get(int32(rec))
		task, prio, p1 := rdI32(u.Raw[:], entities.UnitOffTask), int8(u.Raw[unitOffTaskPrio]), rdI32(u.Raw[:], entities.UnitOffTaskP1)
		want := rec != int(ps.recno)
		if got := task == ai.TaskIdle && prio == 0x7F && p1 == 1; got != want {
			t.Fatalf("rec %d: task %d prio %d p1 %d", rec, task, prio, p1)
		}
	}
}

// TestHitReactionHoldsMoveOrders: in a hit reaction (0x23 .. 0x28, 0x2A) the
// order runner reaches the executors (no 0x4BAF80 gate), but the move orders
// wait for 0x508AB0: the unit neither moves nor changes clip.
func TestHitReactionHoldsMoveOrders(t *testing.T) {
	hit := &animation.Action{Row: resources.ActionRow{Movement: "HIT"}, Clip: animation.Clip{Name: "hit"}, HasClip: true}
	for _, dt := range []int{2, 33} {
		for _, act := range []int{0x23, 0x24, 0x25, 0x26, 0x27, 0x28, 0x2A} {
			for _, id := range []int{ai.OrderMoveToTarget, ai.OrderMoveToRelative, ai.OrderComboAttack} {
				w := idleWorld(t)
				cu := w.cb.units[2]
				cu.action = act
				cu.act.anim.Play(nil, hit.Clip, animation.PlayOptions{Loop: true})
				p := [4]int{1500, 0, 0, 0}
				if id == ai.OrderApproachEnemy || id == ai.OrderComboAttack {
					p = [4]int{3, 100, 50, 0}
				}
				queueOrder(w, 2, ai.Order{ID: id, Prio: 1, P: p, Deadline: 60000})
				pos := cu.act.pos
				w.step(66, dt)
				if cu.act.pos != pos || cu.act.mover != nil {
					t.Fatalf("dt %d action %#x order %d: moved to %v", dt, act, id, cu.act.pos)
				}
				if _, c, ok := cu.act.anim.Clip(); !ok || c.Name != "hit" || cu.action != act {
					t.Fatalf("dt %d action %#x order %d: reaction clip replaced (%q, action %#x)", dt, act, id, c.Name, cu.action)
				}
				// 0x4BBF20 holds COMBO_ATTACK in 0x23-0x28 and ends it in 0x2A.
				if held := w.rt.ents[2].queue.Has(id); held != (act != 0x2A || id != ai.OrderComboAttack) {
					t.Fatalf("dt %d action %#x order %d: queued %v", dt, act, id, held)
				}
			}
		}
	}
}

// TestWalkAfterIdleCancelDrawsOnce: a walk started after an idle request puts
// the unit in its walk (0x52DAA0 WALK / RUN), so a cancel's 0x508B90 is not
// refused by 0x508AB0 and draws rand(5) once.
func TestWalkAfterIdleCancelDrawsOnce(t *testing.T) {
	w := idleWorld(t)
	en := w.rt.ents[2]
	en.action = 1
	o := ai.Order{ID: ai.OrderMoveToRelative, Prio: 1, P: [4]int{1500, 0, 0, 0}, Deadline: 1 << 30}
	en.queue.Add(o)
	en.cur = &o
	w.rt.moveToTarget(en, en.cur)
	if en.act.mover == nil || en.action != aiActionIdle {
		t.Fatalf("walk not started: mover %v action %d", en.act.mover != nil, en.action)
	}
	before := w.rt.rng.Seed()
	w.rt.cancelRunning(en)
	if n := draws(t, before, w.rt.rng); n != 1 || en.action != 1 {
		t.Fatalf("cancel: %d draws, action %d", n, en.action)
	}
}
