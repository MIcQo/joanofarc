package engine

import (
	"joanofarc/internal/animation"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// Particle triggers of the combat code (i47 section 3). The animscr.res
// record of an action carries six emitter slots (record +0x77 + slot*0x21
// name, +0x13D start ms, +0x155 end ms, +0x185 offset, +0x1CD lock type,
// +0x1D3 weapon type); 0x41B640 spawns one slot through 0x41A2A0 at the
// unit position plus the offset turned by the unit heading, starting
// StartTime ms and ending EndTime ms from now. Slot use:
//   - 0 and 1: the action start (0x501190 after 0x50DB80 posted the action
//     sounds); slot 1 is attached to the unit actor (0x41BD60 / 0x41B0D0);
//   - 2 and 3: weapon emitters (0x4991E0, weapon type +0x1D5/+0x1D6) [not
//     ported: they follow the weapon model];
//   - 4: on the victim when a melee hit is not blocked (0x5048B0);
//   - 5 of the DEFEND script: on the blocking victim (0x5048B0, 0x5051E0).
// The record's EmitterFlag (+0x75) gates every slot; a "none" name or a
// script that does not exist spawns nothing (0x4C2060 returns 0).

const (
	fxSlotStart    = 0
	fxSlotAttached = 1
	fxSlotHit      = 4
	fxSlotBlock    = 5
)

// fx returns the emitter manager of the session (nil before the world
// objects exist).
func (ps *playSession) fx() *particleFX {
	if ps == nil || ps.pv == nil || ps.pv.objs == nil {
		return nil
	}
	return ps.pv.objs.fx
}

// spawnSlot is 0x41B640(script, actor, slot, unit) for a non-terrain record.
func (cb *combatSim) spawnSlot(h *resources.AnimScript, slot int, cu *cunit, attach bool) {
	fx := cb.ps.fx()
	if fx == nil || h == nil || cu == nil || h.EmitterFlag == 0 || slot >= len(h.Emitters) {
		return
	}
	em := h.Emitters[slot]
	if !em.Used() {
		return
	}
	off := [3]float32{em.X, em.Y, em.Z}
	f := fx.spawn(em.FileName, cb.pos(cu), off, cb.heading(cu), em.StartTime, em.EndTime, 0)
	if f == nil || !attach {
		return
	}
	f.attach = func() ([3]float32, bool) {
		if !cb.alive(cu) {
			return [3]float32{}, false
		}
		return rotOffset(cb.pos(cu), off, cb.heading(cu)), true
	}
}

// actionStartFX spawns slots 0 and 1 of the started attack action.
func (cb *combatSim) actionStartFX(cu *cunit, act *animation.Action) {
	if act == nil || act.Hit == nil {
		return
	}
	cb.spawnSlot(&act.Hit.AnimScript, fxSlotStart, cu, false)
	cb.spawnSlot(&act.Hit.AnimScript, fxSlotAttached, cu, true)
}

// hitFX spawns slot 4 of the attacker's script on the victim.
func (cb *combatSim) hitFX(a, v *cunit) {
	if a.sw != nil && a.sw.hit != nil {
		cb.spawnSlot(&a.sw.hit.AnimScript, fxSlotHit, v, false)
	}
}

// blockFX spawns slot 5 of the DEFEND script (0x41A0E0("DEFEND")) on the
// blocking victim.
func (cb *combatSim) blockFX(v *cunit) {
	if fx := cb.ps.fx(); fx != nil && fx.defend != nil {
		cb.spawnSlot(fx.defend, fxSlotBlock, v, false)
	}
}

// levelUpFX is the level-up flash of 0x522C40: flash.txt at the unit, lock
// mode 1, no delay, 5000 ms, attached to the unit actor (0x41BD60 /
// 0x41B0D0) [H: the quiet flag param_1 of 0x522C40 is not modelled].
func (ps *playSession) levelUpFX(rec int) {
	fx := ps.fx()
	if fx == nil || ps.cb == nil {
		return
	}
	cu := ps.cb.get(rec)
	if cu == nil {
		return
	}
	cb := ps.cb
	if f := fx.spawn("flash.txt", cb.pos(cu), [3]float32{}, 0, 0, 5000, 0); f != nil {
		f.attach = func() ([3]float32, bool) {
			if !cb.alive(cu) {
				return [3]float32{}, false
			}
			return cb.pos(cu), true
		}
	}
}

// weatherFX keeps the rain.txt / snow.txt emitters of the weather object
// (0x68B380 / 0x68B600, created once by 0x689CA0, stepped by 0x68A170): while
// it rains the rain emitter sits 250 above the controlled hero (above the
// mount when riding, [H] the mount height is not added), while it snows the
// snow emitter at 250 - 250 = the hero height; the other one stops and its
// particles run out. [H] the kind 4 shelter gate (0x60D5F0) and the water
// ripple emitter (ripple.txt, 0x68B900) are not ported.
func (ps *playSession) weatherFX() {
	fx := ps.fx()
	if fx == nil || ps.mp == nil || ps.mp.env == nil {
		return
	}
	kind := ps.mp.env.Weather.Kind
	for _, w := range [...]struct {
		tag, script string
		on          bool
		dz          float32
	}{{"weather:rain", "rain.txt", kind == world.Rain, 250}, {"weather:snow", "snow.txt", kind == world.Snow, 0}} {
		f := fx.byTag(w.tag)
		switch {
		case w.on && f == nil:
			dz := w.dz
			if f = fx.spawn(w.script, ps.pos, [3]float32{0, 0, dz}, 0, 0, 0, 0); f != nil {
				f.tag = w.tag
				f.attach = func() ([3]float32, bool) {
					return [3]float32{ps.pos[0], ps.pos[1], ps.pos[2] + dz}, true
				}
			}
		case !w.on && f != nil:
			f.sys.Stop()
			f.tag, f.attach = "", nil
		}
	}
}

// stageFX starts the CreateParticle emitters of the shown stage (0x551930
// via 0x41BAF0: zero offset, follow byte 1, no delay, no end time), e.g. the
// S1L1 waterfall spray. Positions are stage-local, as the .stg stores them.
func (wo *worldObjects) stageFX() {
	ss := wo.pv.stage
	if wo.fx == nil || ss == nil || ss.Prefix == "" || wo.e == nil || wo.e.FS == nil {
		return
	}
	for _, p := range resources.LoadStageParticles(wo.e.FS, ss.Prefix) {
		wo.fx.spawn(p.Name, [3]float32{p.X, p.Y, p.Z}, [3]float32{}, p.Yaw, 0, 0, 1)
	}
}
