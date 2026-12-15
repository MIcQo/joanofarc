package engine

import "joanofarc/internal/animation"

// setModelVariant is 0x511060(v) on a mission actor, given the assets of
// variant v (mp.unitLevelAssets): the old actor is replaced by one built from
// the variant's model and action table, keeping position and heading; the
// weapon models are re-attached; the current action restarts on the new
// action table, or action 1 (STAND/IDLE) when the new table lacks it
// [C: i71 Q3a]. The collision shape is not part of the actor in the port
// (cunit.shape), so it stays as it was. Returns false when the variant
// cannot be built (the actor is kept).
func (a *missionActor) setModelVariant(ua *unitAssets) bool {
	if a == nil || ua == nil || ua.err != nil || ua.char == nil || ua.char.Actions == nil || ua.char == a.char {
		return false
	}
	idle, ok := ua.char.Actions.Find(animation.ActionKey{Position: "STAND", Movement: "IDLE"})
	if !ok || !idle.HasClip {
		return false
	}
	next, loop := idle, true
	if lib, clip, playing := a.anim.Clip(); playing && a.char != nil && a.char.Actions != nil {
		for _, old := range a.char.Actions.Actions {
			if old.Library != lib || old.Clip != clip {
				continue
			}
			r := old.Row
			k := animation.ActionKey{AnimCode: r.AnimCode, Position: r.Position, Movement: r.Movement, Combo: r.Combo, ItemUsing: r.ItemUsing}
			if na, ok := ua.char.Actions.Find(k); ok && na.HasClip {
				next, loop = na, a.anim.Looping()
			}
			break
		}
	}
	prev := a.anim.Action()
	a.char, a.mesh, a.shadow = ua.char, ua.mesh, ua.shadow
	a.weapons, a.trails = ua.weapons, newTrails(ua.weapons)
	a.anim = animation.NewAnimator(ua.char.Rig)
	a.idle, a.run = idle, nil
	if run, ok := ua.char.Actions.Find(animation.ActionKey{Position: "STAND", Movement: "RUN"}); ok && run.HasClip {
		a.run = run
	}
	a.palette, a.mats, a.fxBones, a.fxBonesSet = nil, nil, nil, false
	a.anim.Play(next.Library, next.Clip, animation.PlayOptions{Loop: loop, Action: prev})
	a.place()
	return true
}

// swapModelVariant is the 0x511060 call of the death routine on a combat
// unit: a no-op when the variant int +0x3C5 already equals level; otherwise
// +0x3C5 = level and the actor (when the unit has one) switches to model
// variant level, the combat unit following its new character and animator.
// Reports whether the actor was rebuilt.
func (cb *combatSim) swapModelVariant(v *cunit, level int) bool {
	if v == nil {
		return false
	}
	if vr := cb.record(v); vr != nil {
		if rdI32(vr.Raw[:], unitOffModelVariant) == level {
			return false
		}
		wrI32(vr.Raw[:], unitOffModelVariant, level)
	}
	if v.act == nil || cb.ps == nil || cb.ps.mp == nil || cb.ps.mp.unitLevelAssets == nil {
		return false
	}
	if !v.act.setModelVariant(cb.ps.mp.unitLevelAssets(v.code, level)) {
		return false
	}
	v.char, v.anim = v.act.char, v.act.anim
	return true
}

// unitOffModelVariant is the unit's model variant int +0x3C5 (0x511060).
const unitOffModelVariant = 0x3C5
