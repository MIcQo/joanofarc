package engine

import (
	"joanofarc/internal/ai"
	"joanofarc/internal/entities"
)

// AI auto-heal 0x4FD980 [C i16 Q5.6]: called from the hit handler when a unit
// survives damage. Tier >= 3 units drink from their own inventory (+0x16, bag
// 1), everyone else (and tier >= 3 with nothing) from the leader's second bag
// (+0x1A, bag 2). The potion amount is the item Damage value.

// bagPotions lists the potions of one equipment container.
func (rt *aiRuntime) bagPotions(owner int, bag int) (*entities.Container, []ai.Potion, []int32) {
	r := rt.rec(owner)
	if r == nil || r.Equipment == nil || r.Equipment.Containers[bag] == nil || rt.items == nil {
		return nil, nil, nil
	}
	c := r.Equipment.Containers[bag]
	var out []ai.Potion
	var recs []int32
	c.Items.ForEachLive(func(recno int32, rec *[entities.ContainerItemRecSize]byte) {
		id := int(rec[itRecType]) | int(rec[itRecType+1])<<8
		if id < 1 || id > len(rt.items.Items) {
			return
		}
		d := rt.items.Items[id-1]
		kind := 0
		switch d.ItemType {
		case "Red Potion":
			kind = ai.PotionRed
		case "All Potion":
			kind = ai.PotionAll
		}
		if kind != 0 {
			out = append(out, ai.Potion{Index: len(recs), Kind: kind, Amount: d.Damage})
			recs = append(recs, recno)
		}
	})
	return c, out, recs
}

// autoHeal runs the health check of unit v; reports whether a potion was used.
func (rt *aiRuntime) autoHeal(v *cunit) bool {
	if v == nil || v.hero || rt.cb.dead(v.rec) || rt.cb.inDanger <= 0 {
		return false
	}
	r := rt.rec(v.rec)
	base := v.maxH
	if r != nil && r.BaseMaxHP > 0 {
		base = int(r.BaseMaxHP)
	}
	if !ai.InDanger(v.hp, base, rt.cb.inDanger) {
		return false
	}
	missing := v.maxH - v.hp
	try := func(owner, bag int) bool {
		c, ps, recs := rt.bagPotions(owner, bag)
		if c == nil {
			return false
		}
		p, ok := ai.HealChoice(ps, missing)
		if !ok {
			return false
		}
		rec, _ := c.Items.Get(recs[p.Index])
		rt.drink(v, p.Kind, p.Amount)
		if rec[itRecStack] > 1 {
			rec[itRecStack]--
		} else {
			c.Items.Delete(recs[p.Index])
		}
		return true
	}
	if v.tier >= 3 && try(v.rec, 1) {
		return true
	}
	leader := v.rec
	if v.tier < 3 {
		leader = rt.Leader(v.rec)
	}
	return leader != 0 && try(leader, 2)
}

// drink applies a Red (0x50B4F0) or All (0x50BCD0) potion of amount to unit v:
// HP up to the maximum; a non-leader's overflow goes to the living teammate
// with the lowest HP fraction, repeatedly; a leader gives every living member
// amount/2. All potions also restore EP (no overflow).
func (rt *aiRuntime) drink(v *cunit, kind, amount int) {
	gain := min(v.maxH-v.hp, amount)
	v.hp += gain
	overflow := amount - gain
	if kind == ai.PotionAll {
		v.ep = min(v.maxE, v.ep+amount)
	}
	rt.cb.syncRecord(v)
	l := rt.rec(v.rec)
	if l == nil {
		return
	}
	if l.Sub33 != nil {
		for _, m := range rt.TeamMembers(v.rec) {
			if mu := rt.cb.get(m); mu != nil && !rt.cb.dead(m) {
				mu.hp = min(mu.maxH, mu.hp+amount/2)
				rt.cb.syncRecord(mu)
			}
		}
		return
	}
	lead := rt.Leader(v.rec)
	if lead == 0 {
		return
	}
	members := rt.TeamMembers(lead)
	for overflow > 0 {
		var best *cunit
		for i := len(members) - 1; i >= 0; i-- { // scan from the last member
			mu := rt.cb.get(members[i])
			if mu == nil || mu == v || rt.cb.dead(mu.rec) || mu.hp >= mu.maxH || mu.maxH <= 0 {
				continue
			}
			if best == nil || float32(mu.hp)/float32(mu.maxH) < float32(best.hp)/float32(best.maxH) {
				best = mu
			}
		}
		if best == nil {
			return
		}
		g := min(best.maxH-best.hp, overflow)
		best.hp += g
		overflow -= g
		rt.cb.syncRecord(best)
	}
}
