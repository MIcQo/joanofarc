package engine

import (
	"math"

	"joanofarc/internal/resources"
)

// Water wake of the action request 0x501190 (dis 0x5031F0-0x503629)
// [C: i71 Q3d]: a living unit that is not in an idle-family action (0x508AB0:
// 1..6, 8, 0x43, 0x59, 0x5A) and stands in a water box (0x469D10, margin 0:
// the last box of the water list whose rectangle holds it, inclusive) with
// its z strictly below the box z emits the box's ParticleEffect scripts at
// (x, y, water z) through 0x41BAF0 (base zero, follow 0, yaw 0, delay 1,
// duration 50) when
//
//   - the box differs from the one stored at the last request (+0x390), or
//   - the 3-D distance from the last emission position (+0x394) is at least
//     (float)(int16)PEFF_R * WalkSpeed (RunSpeed for action 0x0B), or
//   - the action is 0x1A or 0x18.
//
// All entries are emitted except the last when there are two or more (that
// one is the 0x416680 splash). An emission stores the position; the box id is
// stored on every pass, and leaving the water clears it.
//
// The path walker 0x52DAA0 and the hero gait request the walk / run action
// every frame, so the port runs the test once per frame for every unit; the
// 0x1A / 0x18 clause, which holds for the whole action, emits on the frame the
// action starts (its request).

// waterWake is a unit's +0x390 (box id, 0 = none) and +0x394 (last emission
// position); act is the action seen on the previous frame.
type waterWake struct {
	box int
	at  [3]float32
	act int
}

// waterBoxAt is 0x469D10 with margin 0 over the water list: the index of the
// last box whose rectangle holds pos (bounds inclusive), -1 for none.
func waterBoxAt(regs []resources.WaterRegion, pos [3]float32) int {
	for i := len(regs) - 1; i >= 0; i-- {
		x0, y0, x1, y1 := regs[i].Bounds()
		if pos[0] >= x0 && pos[0] <= x1 && pos[1] >= y0 && pos[1] <= y1 {
			return i
		}
	}
	return -1
}

// stepWaterWakes runs the wake test for every unit, ascending recno.
func (cb *combatSim) stepWaterWakes() {
	if cb.ps == nil {
		return
	}
	regs := cb.ps.waterRegions()
	if len(regs) == 0 {
		return
	}
	for _, rec := range cb.order {
		if u := cb.units[rec]; u != nil {
			cb.waterWake(u, regs)
		}
	}
}

// wakeSpeeds are the unit type's WalkSpeed (T+0x9C) and RunSpeed (T+0xA0).
func (cb *combatSim) wakeSpeeds(u *cunit) (walk, run float32) {
	switch {
	case u.hero && cb.ps != nil && cb.ps.hero != nil:
		return cb.ps.hero.unit.WalkSpeed, cb.ps.hero.unit.RunSpeed
	case u.act != nil:
		return u.act.unit.WalkSpeed, u.act.unit.RunSpeed
	}
	return 0, 0
}

// waterWake is the 0x501190 wake block for one unit.
func (cb *combatSim) waterWake(u *cunit, regs []resources.WaterRegion) {
	if cb.wakes == nil {
		cb.wakes = map[int]*waterWake{}
	}
	w := cb.wakes[u.rec]
	if w == nil {
		w = &waterWake{}
		cb.wakes[u.rec] = w
	}
	act, _ := cb.unitActionID(u)
	started := act != w.act
	w.act = act
	if !cb.alive(u) || act == 0 || readyAction(act) {
		return
	}
	pos := cb.pos(u)
	i := waterBoxAt(regs, pos)
	if i < 0 || !(pos[2] < regs[i].Z) {
		w.box = 0
		return
	}
	walk, run := cb.wakeSpeeds(u)
	speed := walk
	if act == 0x0B {
		speed = run
	}
	thr := float32(cb.peffR) * speed
	dx, dy, dz := pos[0]-w.at[0], pos[1]-w.at[1], pos[2]-w.at[2]
	d := float32(math.Sqrt(float64(dx*dx + dy*dy + dz*dz)))
	id := i + 1
	if id != w.box || d >= thr || started && (act == 0x1A || act == 0x18) {
		names := regs[i].Particles
		n := len(names)
		if n > 1 {
			n--
		}
		if fx := cb.ps.fx(); fx != nil {
			for _, name := range names[:n] {
				fx.spawn(name, [3]float32{}, [3]float32{pos[0], pos[1], regs[i].Z}, 0, 1, 50, 0)
			}
		}
		cb.WakeEmits += n
		w.at = pos
	}
	w.box = id
}
