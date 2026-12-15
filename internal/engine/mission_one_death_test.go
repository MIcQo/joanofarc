package engine

import (
	"joanofarc/internal/rules"
	"testing"
)

func TestMissionOneDeath(t *testing.T) {
	for _, climbing := range []bool{false, true} {
		ps, _, lead := teamAheadOfHero(t, 300)
		u := ps.heroCU()
		if climbing {
			o := ps.mp.stage.Origin
			base := [3]float32{o[0] + ps.pos[0] - 40, o[1] + ps.pos[1], ps.pos[2]}
			ps.heading = 180
			ps.cb.ladders = append(ps.cb.ladders, ladderItem{Recno: 30000, Pos: base, Height: 198})
			if !ps.interact() || !ps.climbing() {
				t.Fatal("failed to attach Joan to ladder")
			}
		}
		die := ps.cb.clip(u, "DIE")
		if die == nil {
			t.Fatal("no Joan death clip")
		}
		u.hp = 0
		ps.cb.afterDamage(u, ps.cb.get(int(lead.recno)))
		for i := 0; i < 90; i++ {
			stepPlay(ps, 1, true)
			_, c, ok := ps.hero.anim.Clip()
			if !ok || c.Name != die.Clip.Name || u.action != rules.ActionDie || ps.hero.hidden {
				t.Fatalf("climbing=%t tick %d action=%#x clip=%s", climbing, i, u.action, c.Name)
			}
		}
		if !ps.hero.anim.Finished() || ps.hero.anim.LocalMs() != die.Clip.DurationMs() {
			t.Fatalf("climbing=%t elapsed=%d local=%f duration=%f", climbing, ps.hero.anim.ElapsedMs(), ps.hero.anim.LocalMs(), die.Clip.DurationMs())
		}
	}
}
