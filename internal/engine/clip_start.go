package engine

import "joanofarc/internal/animation"

// clipStart is the play options of the clip starter 0x4FF9F0 for action row
// act on animator anim [C i65 8]:
//   - the blend flag is BlendForAction(id, prev), prev being the unit's
//     previous action (+0x219: the action of the clip anim played last), and
//     a blending start fades over the row's BLEND_TIME (row +0x20);
//   - the looping idles 1 / 4 / 7 start at clock + rand(5) * 200 ms. The
//     draw is made on the gameplay generator (0x590540) even for the main
//     character, whose offset is then 0 (IdleStartOffsetMs). rnd nil makes
//     no draw (preview screens outside the simulation).
//
// loop and pin are the caller's flags. An explicit caller blend (param_4 !=
// -1) is not modelled: every Go start uses the default.
func clipStart(anim *animation.Animator, act *animation.Action, loop, pin bool, rnd func(int) int, isMain bool) animation.PlayOptions {
	opts := animation.PlayOptions{Loop: loop, PinRoot: pin, Action: -1}
	id, ok := animation.ActionID(act.Row.Movement)
	prev := -1
	if anim != nil {
		prev = anim.Action()
	}
	if !ok {
		opts.BlendMs = act.BlendMs() // no action id: the default arm blends
		return opts
	}
	opts.Action = id
	if animation.BlendForAction(id, prev) {
		opts.BlendMs = act.BlendMs()
	}
	if id == 1 || id == 4 || id == 7 {
		r := -1
		if rnd != nil {
			r = rnd(5) // drawn before the main-character test
		}
		opts.StartOffsetMs = animation.IdleStartOffsetMs(r, isMain)
	}
	return opts
}

// simRand is the gameplay generator (e.RNG.Sim) of the session as rand(n),
// nil without a combat or AI runtime.
func (ps *playSession) simRand() func(int) int {
	switch {
	case ps == nil:
		return nil
	case ps.cb != nil && ps.cb.rng != nil:
		g := ps.cb.rng
		return func(n int) int {
			if n <= 0 {
				return 0
			}
			return int(g.Intn(int32(n)))
		}
	case ps.ai != nil && ps.ai.rng != nil:
		return ps.ai.Rand
	}
	return nil
}

// isMain is rec == the main character (DAT_A5B9E8).
func (ps *playSession) isMain(rec int32) bool { return ps != nil && rec == ps.recno }

// main is the main-character test of the mission step (false without a session).
func (mp *missionPreview) main(rec int32) bool { return mp.isMain != nil && mp.isMain(rec) }
