package engine

import (
	"encoding/binary"
	"strings"

	"joanofarc/internal/ai"
	"joanofarc/internal/entities"
)

// Potion handlers and the F3/F4 hero keys [C i16 Q5.4]. Red (0x15) heals HP,
// Blue (0x17) restores EP, All (0x19) does both; Green and Yellow are inert.
// The amount is the item Damage value (+0x4E), not level scaled.

// potionKind maps an item ItemType string to the potion type id (0 = not a
// handled potion) [H: the "All Potion" spelling is the one ai_heal uses].
func potionKind(itemType string) int {
	switch strings.ToLower(strings.TrimSpace(itemType)) {
	case "red potion":
		return ai.PotionRed
	case "blue potion":
		return ai.PotionBlue
	case "all potion":
		return ai.PotionAll
	}
	return 0
}

// leaderOf is 0x4216D0 from the records: the unit itself when it owns a team
// object, else the unit its +0x37 link names (0 when none).
func (cb *combatSim) leaderOf(rec int) int {
	u, ok := cb.ps.mp.ents.Units.Get(int32(rec))
	if !ok {
		return 0
	}
	if teamLeader(u) {
		return rec
	}
	l := rdI16(u.Raw[:], entities.UnitOffLeader)
	if _, ok := cb.ps.mp.ents.Units.Get(int32(l)); l == 0 || !ok {
		return 0
	}
	return l
}

// membersOf lists the drawn members of a leader's team list.
func (cb *combatSim) membersOf(leader int) []*cunit {
	u, ok := cb.ps.mp.ents.Units.Get(int32(leader))
	if !ok || u.Sub33 == nil {
		return nil
	}
	var out []*cunit
	for _, m := range teamList(u.Sub33[:]) {
		if mu := cb.units[m]; mu != nil {
			out = append(out, mu)
		}
	}
	return out
}

// potionStat selects the pool a potion refills.
type potionStat struct {
	get func(*cunit) int
	set func(*cunit, int)
	max func(*combatSim, *cunit) int
}

var (
	statHP = potionStat{func(u *cunit) int { return u.hp }, func(u *cunit, v int) { u.hp = v }, (*combatSim).effMaxH}
	statEP = potionStat{func(u *cunit) int { return u.ep }, func(u *cunit, v int) { u.ep = v }, (*combatSim).effMaxE}
)

// drink applies a potion of amount to v (0x50B4F0 Red, 0x50BA00 Blue, 0x50BCD0
// All): the pool rises to its maximum; a non-leader's overflow goes to the
// living teammate with the lowest fraction, repeatedly; a leader gives every
// living member amount/2. All also restores EP (no overflow). Returns false
// when the drinker is dead.
func (cb *combatSim) drink(v *cunit, kind, amount int) bool {
	if !cb.alive(v) {
		return false
	}
	switch kind {
	case ai.PotionRed:
		cb.drinkPool(v, statHP, amount)
	case ai.PotionBlue:
		cb.drinkPool(v, statEP, amount)
	case ai.PotionAll:
		cb.drinkPool(v, statHP, amount)
		v.ep = min(cb.effMaxE(v), v.ep+amount)
	default:
		return false
	}
	cb.syncRecord(v)
	if r := cb.record(v); r != nil && kind != ai.PotionBlue {
		r.MaxHP = int32(v.hp) // 0x50B4F0 / 0x50BCD0: HP mirror +0x139 = new HP (the CRITICAL armer's base)
	}
	return true
}

func (cb *combatSim) drinkPool(v *cunit, st potionStat, amount int) {
	mx := st.max(cb, v)
	gain := max(0, min(mx-st.get(v), amount))
	st.set(v, st.get(v)+gain)
	overflow := amount - gain
	r := cb.record(v)
	if r == nil {
		return
	}
	if r.Sub33 != nil { // leader: every living member gets amount/2
		for _, mu := range cb.membersOf(v.rec) {
			if cb.alive(mu) {
				st.set(mu, min(st.max(cb, mu), st.get(mu)+amount/2))
				cb.syncRecord(mu)
			}
		}
		return
	}
	lead := cb.leaderOf(v.rec)
	if lead == 0 {
		return
	}
	members := cb.membersOf(lead)
	for overflow > 0 {
		var best *cunit
		for i := len(members) - 1; i >= 0; i-- { // scan from the last member
			mu := members[i]
			if mu == v || !cb.alive(mu) || st.get(mu) >= st.max(cb, mu) || st.max(cb, mu) <= 0 {
				continue
			}
			if best == nil || float32(st.get(mu))/float32(st.max(cb, mu)) < float32(st.get(best))/float32(st.max(cb, best)) {
				best = mu
			}
		}
		if best == nil {
			return
		}
		g := min(st.max(cb, best)-st.get(best), overflow)
		st.set(best, st.get(best)+g)
		overflow -= g
		cb.syncRecord(best)
	}
}

// bagPotion is one potion stack of the carried inventory (Containers[1]).
type bagPotion struct {
	recno  int32
	kind   int
	amount int
	sound  string
}

// inventoryPotions lists the potions of the unit's inventory bag in index
// order.
func (cb *combatSim) inventoryPotions(cu *cunit) (*entities.Container, []bagPotion) {
	eq := cb.equipment(cu)
	if eq == nil || eq.Containers[1] == nil || cb.items == nil {
		return nil, nil
	}
	c := eq.Containers[1]
	var out []bagPotion
	c.Items.ForEachLive(func(recno int32, rec *[entities.ContainerItemRecSize]byte) {
		it, ok := decodeItem(rec[:], cb.items)
		if !ok {
			return
		}
		if k := potionKind(it.def.ItemType); k != 0 {
			out = append(out, bagPotion{recno, k, it.def.Damage, it.def.Sound})
		}
	})
	return c, out
}

// usePotion is 0x43B490 (F3, hp = true) / 0x43B990 (F4): the potion of the
// wanted kind whose amount is closest to the missing points (scan from the
// last entry, ties to the lower index), All as the HP fallback; refused when
// the pool is already full. Consumes one from the stack.
func (cb *combatSim) usePotion(cu *cunit, hp bool) bool {
	c, bag := cb.inventoryPotions(cu)
	if c == nil || !cb.alive(cu) {
		return false
	}
	var missing int
	var kinds []int
	if hp {
		missing, kinds = cb.effMaxH(cu)-cu.hp, []int{ai.PotionRed, ai.PotionAll}
	} else {
		missing, kinds = cb.effMaxE(cu)-cu.ep, []int{ai.PotionBlue}
	}
	if missing <= 0 {
		return false
	}
	ps := make([]ai.Potion, len(bag))
	for i, p := range bag {
		ps[i] = ai.Potion{Index: i, Kind: p.kind, Amount: p.amount}
	}
	for _, k := range kinds {
		best, ok := ai.BestPotion(ps, k, missing)
		if !ok {
			continue
		}
		p := bag[best.Index]
		if !cb.drink(cu, p.kind, p.amount) {
			return false
		}
		rec, _ := c.Items.Get(p.recno)
		if n := int(int16(binary.LittleEndian.Uint16(rec[itRecStack:]))); n > 1 { // i16 count at +2
			binary.LittleEndian.PutUint16(rec[itRecStack:], uint16(n-1))
		} else {
			c.Items.Delete(p.recno)
		}
		if cu.hero && p.sound != "" && !strings.EqualFold(p.sound, "none") {
			cb.ps.audio.playCodeAt(p.sound, cb.pos(cu))
		}
		return true
	}
	return false
}
