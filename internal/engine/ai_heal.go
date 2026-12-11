package engine

import (
	"encoding/binary"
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
		if k := potionKind(d.ItemType); k == ai.PotionRed || k == ai.PotionAll {
			kind = k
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
	missing := rt.cb.effMaxH(v) - v.hp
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
		if n := int16(binary.LittleEndian.Uint16(rec[itRecStack:])); n > 1 { // i16 count at +2
			binary.LittleEndian.PutUint16(rec[itRecStack:], uint16(n-1))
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

// drink applies a Red (0x50B4F0) or All (0x50BCD0) potion to unit v.
func (rt *aiRuntime) drink(v *cunit, kind, amount int) { rt.cb.drink(v, kind, amount) }
