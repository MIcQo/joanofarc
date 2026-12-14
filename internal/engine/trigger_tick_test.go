package engine

import (
	"strings"
	"testing"

	"joanofarc/internal/animation"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/resources"
)

// Mission 1 ships two TRIGGER_PLAY_ANIMATION records on tents: a unit that
// is not standing inside the radius starts the tent clip, which is not
// restarted while it runs (0x4EF090 -> 0x433670).
func TestPlayAnimationTriggerStartsTentClip(t *testing.T) {
	t.Parallel()
	for _, dt := range []int{2, 33} {
		ps := bootPlayTest(t, BootOptions{})
		settle(ps)
		cb := ps.cb
		if len(cb.animTrigs) != 2 {
			t.Fatalf("mission 1 has %d PLAY_ANIMATION records, want 2", len(cb.animTrigs))
		}
		tr := cb.animTrigs[0]
		it := tr.item
		if !strings.EqualFold(it.anim, "open_close") || it.clipMs == 0 || !strings.HasSuffix(strings.ToLower(it.sound), "_open_close") || tr.radius != 60 {
			t.Fatalf("record: item %q anim %q clip %d ms sound %q radius %v", it.name, it.anim, it.clipMs, it.sound, tr.radius)
		}
		if it.starts != 0 {
			t.Fatalf("clip started with nobody near (%d)", it.starts)
		}
		// The hero stands on the trigger point: a standing action starts nothing.
		ps.pos = cb.structLocal(tr.pos)
		ps.placeHero()
		h := ps.heroCU()
		cb.tickTriggers()
		if a, ok := cb.unitActionID(h); !ok || !standingAction(a) {
			t.Fatalf("standing hero action %#x ok %v", a, ok)
		}
		if it.starts != 0 {
			t.Fatal("a standing unit started the clip")
		}
		// Running (RUN 0x0B) starts it once; it is not restarted before its end.
		h.action = 0x0B
		start := cb.clock
		for cb.clock-start+uint32(dt) < it.clipMs {
			cb.clock += uint32(dt)
			cb.tickTriggers()
		}
		if it.starts != 1 || it.stamp != start+uint32(dt) {
			t.Fatalf("dt %d: starts %d stamp %d (start %d)", dt, it.starts, it.stamp, start)
		}
		cb.clock = it.stamp + it.clipMs
		cb.tickTriggers()
		if it.starts != 2 {
			t.Fatalf("dt %d: the finished clip did not restart (%d)", dt, it.starts)
		}
		// Outside the radius nothing starts.
		far := cb.structLocal(tr.pos)
		far[0] += 61
		ps.pos = far
		ps.placeHero()
		cb.clock += it.clipMs
		cb.tickTriggers()
		if it.starts != 2 {
			t.Fatalf("dt %d: started from outside the radius", dt)
		}
		h.action = 0
	}
}

// A clip of length 0 has always run out (0x41D280 returns 0 when the
// duration is not above the elapsed time): the handler starts it again on
// every frame a moving unit is in range, at any frame length. An item whose
// library has no such clip is not started.
func TestPlayAnimationTriggerZeroLengthClip(t *testing.T) {
	t.Parallel()
	for _, dt := range []int{2, 33} {
		ps := bootPlayTest(t, BootOptions{})
		settle(ps)
		cb := ps.cb
		tr := cb.animTrigs[0]
		it := tr.item
		if !it.hasClip {
			t.Fatal("the mission 1 tent has its clip")
		}
		ps.pos = cb.structLocal(tr.pos)
		ps.placeHero()
		ps.heroCU().action = 0x0B
		it.clipMs = 0
		for i := 1; i <= 3; i++ {
			cb.clock += uint32(dt)
			cb.tickTriggers()
			if it.starts != i || it.stamp != cb.clock {
				t.Fatalf("dt %d frame %d: starts %d stamp %d clock %d", dt, i, it.starts, it.stamp, cb.clock)
			}
		}
		it.hasClip = false
		cb.clock += uint32(dt)
		cb.tickTriggers()
		if it.starts != 3 {
			t.Fatalf("dt %d: an item without the clip started (%d)", dt, it.starts)
		}
	}
}

// The trigger tick runs inside the combat tick.
func TestPlayAnimationTriggerRunsInTick(t *testing.T) {
	t.Parallel()
	ps := bootPlayTest(t, BootOptions{})
	settle(ps)
	tr := ps.cb.animTrigs[1]
	ps.pos = ps.cb.structLocal(tr.pos)
	ps.placeHero()
	ps.heroCU().action = 0x0B
	ps.cb.tick(33)
	if tr.item.starts != 1 {
		t.Fatalf("starts %d", tr.item.starts)
	}
}

// 0x494DC0 and the TriggerType key of a stage object (0x4F3DF0).
func TestStageTriggerTypeKey(t *testing.T) {
	for name, bit := range map[string]uint32{"TRIGGER_ATTACK": 1, "trigger_throw": 0x10, "TRIGGER_PLAY_ANIMATION": 0x100,
		"TRIGGER_INTERACT": 0x200, "TRIGGER_EXPLOSIVE_KEG_ATTACK": 0x4000, "0": 0, "": 0} {
		if got := resources.StageTriggerBit(name); got != bit {
			t.Fatalf("%q = %#x, want %#x", name, got, bit)
		}
	}
	objs, err := resources.ParseStageObjects([]byte("CreateObject\r\n{\r\n\tObjectName:a;\r\n\tObjectFile:gate;\r\n\tTriggerType:0;\r\n}\r\n" +
		"CreateObject\r\n{\r\n\tObjectName:b;\r\n\tObjectFile:gate;\r\n}\r\n" +
		"CreateObject\r\n{\r\n\tObjectName:c;\r\n\tObjectFile:gate;\r\n\tTriggerType:TRIGGER_INTERACT;\r\n}\r\n"))
	if err != nil || len(objs) != 3 {
		t.Fatalf("parse: %v, %d objects", err, len(objs))
	}
	if !objs[0].HasTriggerType || objs[0].TriggerType != "0" || objs[1].HasTriggerType || objs[2].TriggerType != "TRIGGER_INTERACT" {
		t.Fatalf("keys: %+v", objs)
	}
}

// A gate keeps the constructor's 0x200 unless the stage key replaced it; a
// gate with +0x7E == 0 ignores the interact event (0x48CAF0 l.30).
func TestGateTriggerGate(t *testing.T) {
	p := &structure.Proto{Class: structure.ClassGate, HP: 100}
	open := func(trig uint32) structure.GateState {
		set := structure.NewSet()
		s := structure.New(1, p, [3]float32{}, 0, 0)
		if s.Trigger != structure.EvInteract {
			t.Fatalf("gate constructor +0x7E = %#x", s.Trigger)
		}
		s.Trigger = trig
		set.Add(s)
		set.Post(s, structure.Event{Kind: structure.EvInteract, Sub: 1, Op: &structure.Operator{ID: 1, Shown: true}})
		return s.State
	}
	if st := open(0); st != structure.GateClosed {
		t.Fatalf("a gate with TriggerType 0 reacted: state %d", st)
	}
	if st := open(structure.EvInteract); st == structure.GateClosed {
		t.Fatal("a gate with 0x200 did not react")
	}
	box := structure.New(2, &structure.Proto{Class: structure.ClassBox, OpenWithInteract: true}, [3]float32{}, 0, 0)
	plain := structure.New(3, &structure.Proto{Class: structure.ClassBox}, [3]float32{}, 0, 0)
	if box.Trigger != structure.EvInteract || plain.Trigger != 0 {
		t.Fatalf("box +0x7E: %#x / %#x", box.Trigger, plain.Trigger)
	}
}

// The accept mask of the trigger tick: a unit whose type mask lacks
// TRIGGER_ATTACK takes no melee hit; the DOWN attack needs 0x400.
func TestMeleeNeedsTriggerMaskBit(t *testing.T) {
	swing := func(mask uint32) (int, int) {
		cb, a, v := synthetic(t)
		hs := &animation.HitScript{}
		hs.StartTime, hs.EndTime, hs.Range = 0, 1000, 100
		hs.StartHorizontalAngle, hs.EndHorizontalAngle = -90, 90
		hs.StartVerticalAngle, hs.EndVerticalAngle = -90, 90
		v.act.unit.TriggerMask = mask
		a.sw, a.action = &swing{action: 0x1C, hit: hs, dmg: 2, done: map[int]bool{}}, 0x1C
		cb.tick(33)
		return v.hp, cb.Hits
	}
	if hp, hits := swing(resources.TriggerDownAttack | resources.TriggerArrowAttack); hp != 50 || hits != 0 {
		t.Fatalf("no TRIGGER_ATTACK: hp %d hits %d", hp, hits)
	}
	if hp, hits := swing(resources.TriggerAttack); hp >= 50 || hits != 1 {
		t.Fatalf("TRIGGER_ATTACK: hp %d hits %d", hp, hits)
	}
}

// An AI unit on a path has the walker's gait action +0x215 (0x52DAA0 via
// 0x501190): 0x0A walk when the path is at most WK_DIST long, 0x0B run
// beyond it. Neither is a standing action, so the unit fires PLAY_ANIMATION
// triggers whatever clip it plays; once the path ends the mirror is unused.
func TestTriggerUnitActionWalkerGait(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	cb := ps.cb
	if ps.mp.walkGait == nil {
		t.Fatal("no gait chooser installed")
	}
	var u *cunit
	for _, rec := range cb.order {
		c := cb.units[rec]
		if c != nil && !c.hero && c.act != nil && c.action == 0 && ps.mountOf(rec) == 0 {
			if en := ps.ai.ents[rec]; en != nil && en.action == 0 && !en.airborne {
				u = c
				break
			}
		}
	}
	if u == nil {
		t.Fatal("no idle AI unit on foot")
	}
	a := u.act
	for _, tc := range []struct {
		dx   float32
		want int
	}{{30, 0x0A}, {400, 0x0B}} {
		pts := [][3]float32{a.pos, {a.pos[0] + tc.dx, a.pos[1], a.pos[2]}}
		if !ps.mp.orderPath(a, pts) {
			t.Fatalf("path of %v not started", tc.dx)
		}
		if a.walkAct != tc.want {
			t.Fatalf("path %v: walkAct %#x, want %#x", tc.dx, a.walkAct, tc.want)
		}
		got, ok := cb.unitActionID(u)
		if !ok || got != tc.want || standingAction(got) {
			t.Fatalf("path %v: unit action %#x ok %v, want %#x", tc.dx, got, ok, tc.want)
		}
	}
	// Off the path the mirror is not read: a stale walk mirror under the
	// RUN clip reports the clip's row.
	a.mover, a.walkAct = nil, 0x0A
	if got, ok := cb.unitActionID(u); ok && got == 0x0A {
		t.Fatalf("stopped unit still reports the gait mirror %#x", got)
	}
}
