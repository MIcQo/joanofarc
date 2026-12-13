package engine

import (
	"math"

	"joanofarc/internal/physics"
	"joanofarc/internal/world"
)

// rootMotionAction is the action set of the first branch of the unit tick
// 0x52DAA0 whose clip root travel becomes body motion: 0x1B-0x25 (attacks,
// energy, down attack), 0x3A-0x3C, RUSH 0x53 and the dodges 0x15-0x17 [C: i25
// section 2; i58 Q7: the branch has no +0x102 test, AI units get it too].
func rootMotionAction(id int) bool {
	return (id >= 0x1B && id <= 0x25) || (id >= 0x3A && id <= 0x3C) || id == 0x53 || (id >= 0x15 && id <= 0x17)
}

// aiRootMotion is that branch for an AI unit: while an attack clip started
// pinned (playRootClip) plays in a root-motion action, the root travel since
// the last application (en.rootMs), rotated by the heading, moves the unit
// through the wall / slide / push-out rules of walking (physics.Displace with
// the unit cylinder), as playSession.attackMotion does for the hero. The sum
// telescopes, so the lunge is the same at any frame length. The dodges are
// not started pinned (the SHIFT executor moves the unit itself). Gates (i58
// Q7): skipped while the AI unit is still turning (0x52C490, FACTS 156),
// while seated in an engine (+0x384 >= 1), on action 0x2A or dead unless
// action 0x3B, and while the detour wait counts down (+0x3FA > +0x3F6 and the
// countdown has not ended; the port's beforeStep owns that decrement).
func (rt *aiRuntime) aiRootMotion(en *aiEnt) {
	a := en.act
	if a == nil || a.anim == nil || !a.anim.Pinned() || rt.cb == nil || !rootMotionAction(rt.cb.actionOf(en.rec)) {
		return
	}
	if rt.rootMotionGated(en) {
		return
	}
	now := a.anim.ElapsedMs()
	dx, dy := a.anim.RootDelta(en.rootMs, now)
	en.rootMs = now
	if dx == 0 && dy == 0 {
		return
	}
	rad := float64(a.heading) * math.Pi / 180
	c, s := float32(math.Cos(rad)), float32(math.Sin(rad))
	step := [2]float32{dx*c - dy*s, dx*s + dy*c}
	hop := float32(0)
	if cu := rt.cb.get(en.rec); cu != nil {
		hop = cu.hopZ
	}
	g := a.pos
	g[2] -= hop
	var w *world.World
	if rt.ps != nil && rt.ps.mp != nil && rt.ps.mp.stage != nil {
		w = &world.World{Stages: []*world.Stage{localStage(rt.ps.mp.stage)}}
	}
	self := world.Cylinder{Radius: radiusOf(a.unit), Height: 78, WallRadius: rt.ps.bodyWallRadius(a)} // [C i65 6]
	r := physics.Displace(w, g, step, self, rt.cylindersNear(en))
	r.Pos[2] += hop
	a.pos = r.Pos
	a.place()
}

// cylindersNear are the unit cylinders within reach of en's actor: the other
// actors and the controlled hero.
func (rt *aiRuntime) cylindersNear(en *aiEnt) []world.Cylinder {
	if rt.ps == nil || rt.ps.mp == nil {
		return nil
	}
	p := en.act.pos
	var out []world.Cylinder
	near := func(q [3]float32) bool {
		dx, dy := q[0]-p[0], q[1]-p[1]
		return dx*dx+dy*dy < 200*200
	}
	for _, o := range rt.ps.mp.actors {
		if o == en.act || !near(o.pos) {
			continue
		}
		out = append(out, world.Cylinder{X: o.pos[0], Y: o.pos[1], Z: o.pos[2], Radius: radiusOf(o.unit), Height: 78})
	}
	if rt.ps.hero != nil && near(rt.ps.pos) {
		out = append(out, world.Cylinder{X: rt.ps.pos[0], Y: rt.ps.pos[1], Z: rt.ps.pos[2], Radius: radiusOf(rt.ps.hero.unit), Height: 78})
	}
	return out
}

// rootMotionGated is the enclosing gate of the root-motion branch (0x52DAA0
// l.136-141) plus the 0x52C490 turning gate.
func (rt *aiRuntime) rootMotionGated(en *aiEnt) bool {
	a := en.act
	if a.mover != nil && a.mover.Turning {
		return true
	}
	if cu := rt.cb.get(en.rec); cu != nil {
		// seated in an engine (+0x384 >= 1): the port's crew link is +0x384
		// [PORT, combat_kill.go releaseCrewSlot].
		if r := rt.cb.record(cu); r != nil && rdI32(r.Raw[:], unitOffAttEngine) != 0 {
			return true
		}
		act := rt.cb.actionOf(en.rec)
		if (act == 0x2A || rt.cb.dead(en.rec)) && act != 0x3B {
			return true
		}
	}
	if a.mover != nil {
		// [H] only a unit with a mover counts down (beforeStep); an attack
		// that pinned the unit has dropped the mover, so the wait is idle.
		if st := rt.pathOf(a); st.d.Waiting() {
			return true
		}
	}
	return false
}
