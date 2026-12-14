package engine

import (
	"math"

	"joanofarc/internal/input"
)

// Melee auto-target (docs/ghidra/i34 4, i30a top gap 3; 0x434270 per frame,
// 0x433C20 pick, 0x433F40 valid, 0x434080 snap). When the hero enters a melee
// attack (actions 0x1C, 0x1E, 0x49, 0x53) the target is picked once: the
// hostile unit (nation != 0) within 150 planar units in the front half of the
// hero whose perpendicular distance to the forward line is smallest (strictly,
// from the highest recno down, so ties keep the higher recno; no dead test in
// the scan). If it is alive, the hero alive and the 3-D distance at most 150,
// the hero's heading snaps to it; in FPS mode the camera yaw follows by the
// difference to the truncated old heading. Mounted heroes never pick
// (ctl+0xC4). The CONFIG.DAT option MeleeAutoTargetOff disables it.

const (
	autoTargetRange2  = 22500.0 // 0x433C20: |v|^2 <= 22500 (150 units)
	autoTargetValid   = 150.0   // 0x9CFBE0: 3-D distance of 0x433F40
	autoTargetNoScore = 99999.0
)

// autoTargetState is ctl+0xA2 (target) and the previous hero action +0x219.
type autoTargetState struct {
	target  int
	prev    int
	enabled func() bool // CONFIG.DAT option; nil = on
	// Snaps counts heading snaps (tests).
	Snaps int
}

// meleeAutoTargetOn reads the CONFIG.DAT option (on unless the front end
// has none).
func (e *Engine) meleeAutoTargetOn() bool {
	if e == nil || e.fe == nil {
		return true
	}
	return e.configDat().MeleeAutoTarget()
}

func autoTargetAction(a int) bool { return a == 0x1C || a == 0x1E || a == 0x49 || a == 0x53 }

// autoTarget is 0x434270, run once per tick after the hero controls.
func (ps *playSession) autoTarget() {
	st := &ps.auto
	if ps.cb == nil {
		return
	}
	act := ps.cb.actionOf(int(ps.recno))
	prev := st.prev
	st.prev = act
	if st.enabled != nil && !st.enabled() {
		st.target = 0
		return
	}
	if !autoTargetAction(act) {
		st.target = 0
		return
	}
	if autoTargetAction(prev) {
		return
	}
	st.target = ps.pickAutoTarget()
	if ps.autoTargetValid(st.target) {
		ps.snapToTarget(st.target)
	}
}

// pickAutoTarget is 0x433C20 (a still valid target is kept).
func (ps *playSession) pickAutoTarget() int {
	cb := ps.cb
	if ps.auto.target != 0 && ps.autoTargetValid(ps.auto.target) {
		return ps.auto.target
	}
	if ps.ctlMounted {
		return 0 // 0x433C20 needs ctl+0xC4 == 0 (the controller's mounted flag)
	}
	hero := cb.get(int(ps.recno))
	if hero == nil {
		return 0
	}
	rad := float64(ps.heading) * math.Pi / 180
	fx, fy := math.Cos(rad), math.Sin(rad) // model row 0 (the model only yaws)
	best, bestScore := 0, autoTargetNoScore
	for i := len(cb.order) - 1; i >= 0; i-- {
		rec := cb.order[i]
		v := cb.units[rec]
		if v == nil || v.hero || rec == int(ps.recno) || cb.nation(v) == 0 || !cb.hostile(v, hero) {
			continue
		}
		p := cb.pos(v)
		dx, dy := float64(p[0]-ps.pos[0]), float64(p[1]-ps.pos[1])
		d2 := dx*dx + dy*dy
		if d2 > autoTargetRange2 || d2 == 0 {
			continue
		}
		d := math.Sqrt(d2)
		if fx*dx/d+fy*dy/d <= 0 {
			continue
		}
		along := dx*fx + dy*fy
		score := math.Sqrt(math.Max(d2-along*along, 0))
		if score < bestScore {
			best, bestScore = rec, score
		}
	}
	return best
}

// autoTargetValid is 0x433F40.
func (ps *playSession) autoTargetValid(rec int) bool {
	cb := ps.cb
	v := cb.get(rec)
	if rec == 0 || v == nil || !cb.alive(v) || cb.dead(int(ps.recno)) {
		return false
	}
	p := cb.pos(v)
	dx, dy, dz := float64(p[0]-ps.pos[0]), float64(p[1]-ps.pos[1]), float64(p[2]-ps.pos[2])
	return math.Sqrt(dx*dx+dy*dy+dz*dz) <= autoTargetValid
}

// snapToTarget is 0x434080: the heading snaps to the target; in FPS mode the
// camera yaw moves by new - trunc(old), so the follow offset keeps the
// fraction of the old heading [C quirk]; other schemes do not touch the
// slot-0 yaw (0x434080 writes it only in FPS), so the follow offset absorbs
// the snap and the camera stays put [C, i45 sec 3].
func (ps *playSession) snapToTarget(rec int) {
	p := ps.cb.pos(ps.cb.get(rec))
	old := ps.heading
	h := float32(math.Atan2(float64(p[1]-ps.pos[1]), float64(p[0]-ps.pos[0])) * 180 / math.Pi)
	if h < 0 {
		h += 360
	}
	ps.heading = h
	if ps.scheme == input.SchemeFPS && ps.cam != nil && ps.cam.Mode == input.CameraFollow {
		ps.cam.YawOffset += old - float32(math.Trunc(float64(old)))
	} else if ps.cam != nil && ps.cam.Mode == input.CameraFollow {
		ps.cam.YawOffset = wrap180(ps.cam.YawOffset - wrap180(h-old))
	}
	ps.auto.Snaps++
	ps.placeHeroSafe()
}
