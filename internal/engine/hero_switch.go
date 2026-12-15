package engine

import (
	"slices"
	"strings"

	"joanofarc/internal/animation"
	"joanofarc/internal/physics"
)

// Live part of the hero switch 0x432300 (docs/ghidra/i63 Q7.2). The record
// part (+0x102, +0x23F, nation, orders, task save and restore) is
// rebindState (game_host.go); this file moves the controller between the two
// bodies. The port keeps one controlled body (playSession.hero, driven by the
// input) and one missionActor per AI-driven unit, so 0x42F9C0's body flag
// swap (old body +4 = 1 AI, new body +4 = 0 player, both rebuilt by 0x6AF370 /
// 0x6B0450) becomes: the old hero's model, rig and animator move into a new
// missionActor that the AI and combat drive, and the new hero's missionActor
// becomes the controlled body. Both keep their unit records, combat state and
// animators, so nothing is reloaded.

// swapControlled is the body and controller part of 0x42F9C0(new) [C i63
// Q7.2 step 3]: ctl[0] = new (ps.recno, combat and AI hero), the old hero
// gets an AI body and its idle (0x508B90(0, 1)) unless its clip still runs
// (0x42D690 != 0), the new hero gets the player body. It returns false and
// changes nothing when the new hero has no body to take over (no drawn actor
// and none can be built) or lacks STAND/IDLE and STAND/RUN.
func (ps *playSession) swapControlled(target int32) bool {
	old := ps.recno
	if ps.mp == nil || ps.hero == nil || target == old || target == 0 {
		return false
	}
	na := ps.mp.actorByRecno(target)
	built := false
	if na == nil {
		na = ps.unpark(target)
	}
	if na == nil && ps.mp.newActor != nil && ps.mp.script != nil {
		// Off the drawn set (another node or over the actor cap): build its
		// body now [PORT: the original's unit always has a body].
		if u, ok := ps.mp.ents.Units.Get(target); ok {
			na, built = ps.mp.newActor(target, unitCode(ps.mp.script, u)), true
		}
	}
	delete(ps.parked, target)
	if na == nil || na.char == nil || na.char.Actions == nil {
		return false
	}
	anims := heroAnimsOf(na)
	if anims == nil {
		return false
	}

	// The old hero: an AI body at its current pose.
	oh := ps.hero
	oa := &missionActor{
		recno: old, unit: oh.unit, nation: ps.heroNation(), char: oh.char, mesh: oh.mesh, anim: oh.anim,
		palette: oh.palette, pos: ps.pos, heading: ps.heading,
	}
	if oh.char != nil && oh.char.Actions != nil {
		if a, ok := oh.char.Actions.Find(animation.ActionKey{Position: "STAND", Movement: "IDLE"}); ok && a.HasClip {
			oa.idle = a
		}
		if a, ok := oh.char.Actions.Find(animation.ActionKey{Position: "STAND", Movement: "RUN"}); ok && a.HasClip {
			oa.run = a
		}
	}
	if oh.weapon != nil {
		oa.weapons = append(oa.weapons, unitWeapon{mesh: oh.weapon, bone: oh.weaponBone, blur: oh.weaponBlur, blurTex: oh.trailTex})
	}
	if oh.weaponB != nil {
		oa.weapons = append(oa.weapons, unitWeapon{mesh: oh.weaponB, bone: oh.weaponBBone, slotB: true})
	}
	if len(oa.weapons) > 0 {
		oa.trails = newTrails(oa.weapons)
	}
	oa.shadow = oh.shadow
	oa.place()
	// 0x508B90(0, 1) unless 0x42D690() (the clip time left) != 0 [S: an
	// attack or a hit reaction is the running clip with time left].
	busy := ps.oneShot || (ps.cb != nil && ps.cb.heroLocked())
	if !busy && oa.idle != nil {
		oa.anim.Play(oa.idle.Library, oa.idle.Clip, clipStart(oa.anim, oa.idle, true, false, ps.simRand(), ps.isMain(oa.recno)))
	}

	// The new hero: its actor leaves the AI-driven set.
	if !built {
		ps.mp.actors = slices.DeleteFunc(ps.mp.actors, func(x *missionActor) bool { return x == na })
		ps.fx().clipEffects(na, nil, false)
	}
	ps.mp.actors = append(ps.mp.actors, oa) // appended, as a script-made actor (runMissionScript)

	// Combat and AI: the old hero's entries get its AI body (+0x102 = 1, it
	// joins the AI-run units with a fresh AI entry).
	if cu := ps.combatUnit(int(old)); cu != nil {
		cu.act, cu.hero = oa, false
	}
	if rt := ps.ai; rt != nil {
		delete(rt.ents, int(old))
		rt.order = slices.DeleteFunc(rt.order, func(r int) bool { return r == int(old) })
		rt.addActor(oa)
		sortInts(rt.order)
	}
	ps.takeBody(target, na, anims)
	return true
}

// combatUnit is the combat entry of rec, nil without combat.
func (ps *playSession) combatUnit(rec int) *cunit {
	if ps.cb == nil {
		return nil
	}
	return ps.cb.units[rec]
}

// heroAnimsOf are the controlled-body clips (heroAnimKeys) of an actor; nil
// when it lacks STAND/IDLE or STAND/RUN.
func heroAnimsOf(na *missionActor) map[string]*animation.Action {
	if na == nil || na.char == nil || na.char.Actions == nil {
		return nil
	}
	anims := map[string]*animation.Action{}
	for name, k := range heroAnimKeys {
		if a, ok := na.char.Actions.Find(k); ok && a.HasClip {
			anims[name] = a
		}
	}
	if anims["IDLE"] == nil || anims["RUN"] == nil {
		return nil
	}
	return anims
}

// takeBody makes na (unit target) the controlled body: ctl[0] = target, the
// player body, combat and AI hero; its combat entry and AI entry stay (the
// orders were interrupted by rebindState), without an AI body.
func (ps *playSession) takeBody(target int32, na *missionActor, anims map[string]*animation.Action) {
	na.drawn = false
	nh := &actorPreview{unit: na.unit, char: na.char, mesh: na.mesh, anim: na.anim, model: na.model,
		groundZ: na.pos[2], palette: na.palette, loop: true}
	for i, w := range na.weapons {
		if w.mesh == nil {
			continue
		}
		if !w.slotB {
			nh.weapon, nh.weaponBone = w.mesh, w.bone
			nh.weaponBlur, nh.trailTex = w.blur, w.blurTex
			if i < len(na.trails) {
				nh.trail = na.trails[i]
			}
		} else {
			nh.weaponB, nh.weaponBBone = w.mesh, w.bone
		}
	}
	nh.shadow = na.shadow
	nh.hidden = false
	ps.hero = nh
	if ps.mp != nil {
		ps.mp.walker = nil
	}
	if ps.pv != nil {
		// The drawn main character (buildActors, heroFX, the slash trail and
		// the selection ring) is the controlled body.
		ps.pv.actor = nh
	}
	if cb := ps.cb; cb != nil {
		if cu := cb.units[int(target)]; cu != nil {
			cu.act, cu.hero, cu.char, cu.anim = nil, true, nh.char, nh.anim
		} else {
			cb.addUnit(int(target), nil, nh.unit, true, na.nation)
			sortInts(cb.order)
		}
		cb.hero = int(target)
	}
	if rt := ps.ai; rt != nil {
		rt.order = slices.DeleteFunc(rt.order, func(r int) bool { return r == int(target) })
		if en := rt.ents[int(target)]; en != nil {
			en.act = nil
		} else {
			rt.ents[int(target)] = &aiEnt{rec: int(target), nation: na.nation, typeName: nh.unit.Code,
				noAtkTrig: nh.unit.TriggerMask&1 == 0, stoneTrig: nh.unit.TriggerMask&0x40 != 0}
		}
		rt.hero = int(target)
	}

	// The controller: ctl[0] = new, its pose, clips and per-hero state.
	ps.recno = target
	ps.pos, ps.heading = na.pos, na.heading
	ps.body = physics.Body{Z: na.pos[2] / physics.UnitsPerMetre, OnGround: true}
	ps.anims, ps.actions = anims, na.char.Actions
	ps.current, ps.oneShot, ps.queued, ps.combo, ps.rootClip = nil, false, 0, "", false
	ps.ride, ps.climb, ps.airMs, ps.jumpPhase = rideState{}, climbState{}, 0, false
	if ps.audio != nil && ps.audio.Sys != nil {
		ps.audio.Sys.SetMainChar(int(target)) // footsteps and MAIN_CHAR rows follow ctl[0]
	}
	ps.placeHero()
}

// adoptLoadedHero binds the controller to the loaded main character (the load
// 0x41EA60 -> 0x42F9C0(DAT_00A47C36)). A body of another unit type (the
// session switched heroes before the load) is replaced by the loaded hero's
// own [PORT: the original rebuilds every body from the loaded records]; the
// old body's unit gets an AI actor again from the next script tick (the load
// marks every other unit as recreated). The combat and AI hero follow.
func (ps *playSession) adoptLoadedHero(rec int32) {
	if ps.hero != nil && ps.mp != nil && ps.mp.script != nil && ps.mp.newActor != nil {
		if u, ok := ps.mp.ents.Units.Get(rec); ok {
			if code := unitCode(ps.mp.script, u); code != "" && !strings.EqualFold(code, ps.hero.unit.Code) {
				na := ps.mp.newActor(rec, code)
				if anims := heroAnimsOf(na); anims != nil {
					// The previous body's unit has no body until the next
					// script tick re-creates its actor: drop its combat and
					// AI entries as removeMissionActor does.
					if prev := ps.recno; prev != rec {
						if ps.cb != nil {
							delete(ps.cb.units, int(prev))
							ps.cb.order = slices.DeleteFunc(ps.cb.order, func(r int) bool { return r == int(prev) })
						}
						if ps.ai != nil {
							delete(ps.ai.ents, int(prev))
							ps.ai.order = slices.DeleteFunc(ps.ai.order, func(r int) bool { return r == int(prev) })
						}
					}
					ps.takeBody(rec, na, anims)
					ps.setAnim(anims["IDLE"], true)
					return
				}
			}
		}
	}
	ps.recno = rec
	if cu := ps.combatUnit(int(rec)); cu != nil && ps.hero != nil {
		cu.act, cu.hero, cu.char, cu.anim = nil, true, ps.hero.char, ps.hero.anim
	}
	if ps.cb != nil {
		ps.cb.hero = int(rec)
	}
	if ps.ai != nil {
		ps.ai.hero = int(rec)
	}
}
