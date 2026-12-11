package engine

import (
	"encoding/binary"
	"strings"

	"joanofarc/internal/entities"
	"joanofarc/internal/resources"
)

// M9 tranche T2: the kill handler 0x7C6240 (Unit::OnDeath(victim, killer)),
// team XP sharing 0x5229A0, the morale ripple and the corpse lifetime
// [C: docs/ghidra/i14-kill-handler.md G1, G2].

const (
	// corpseLifeMs is 1000 / |0.1| ms: a dead unit is deleted once the fade
	// stamp (+0x38) is older than this [C i14 G2].
	corpseLifeMs = 10000
	// hitComboResetMs: the HUD widget 0x702740 zeroes DAT_00A5BA62 after this
	// long without a new landed hit [C i14 section 0.3].
	hitComboResetMs = 2000

	// Unit record offsets used by the handler [C i14].
	unitOff10C       = 0x10C // int: skip-rule flag (game type 2)
	unitOffKillScore = 0x1AE // i16: weighted kill score
	unitOffKills     = 0x1B0 // i16: total kills
	unitOffEliteKill = 0x1B2 // i16: kills of tier >= 3
	unitOffTeamLoss  = 0x1B9 // i16: leader's team losses
	unitOffTeamKills = 0x1BB // i16: leader's team kills
	unitOffTreasure  = 0x1C5 // i16: treasure item id
	unitOffTreasureV = 0x1C7 // i16: treasure variant
	unitOffNoDelete  = 0x114 // i32: -2 = corpse is never removed

	// minKillXP is _DAT_009CFC20 (10.0): the smallest award.
	minKillXP = 10
)

// killConsts are the GAMEPLAY.RES values the handler reads.
type killConsts struct {
	CritExp, MorChT, MemExp, LdExp float32
	CBonusL, EBonusL, MBonusL      int
	EPNor, EPCap, EPGen            int
}

func killConstsOf(gp *resources.GameplayConfig) killConsts {
	return killConsts{
		CritExp: gp.CritExp, MorChT: gp.MorChT, MemExp: gp.MemExp, LdExp: gp.LdExp,
		CBonusL: gp.CBonusL, EBonusL: gp.EBonusL, MBonusL: gp.MBonusL,
		EPNor: gp.EPNor, EPCap: gp.EPCap, EPGen: gp.EPGen,
	}
}

func rdI16(b []byte, off int) int { return int(int16(binary.LittleEndian.Uint16(b[off:]))) }

func addI16(b []byte, off, d int) {
	binary.LittleEndian.PutUint16(b[off:], uint16(int16(rdI16(b, off)+d)))
}

// record is the entity record of a combat unit (nil when it has none).
func (cb *combatSim) record(cu *cunit) *entities.Unit {
	if cu == nil || cb.ps == nil || cb.ps.mp == nil || cb.ps.mp.ents == nil {
		return nil
	}
	u, _ := cb.ps.mp.ents.Units.Get(int32(cu.rec))
	return u
}

// teamLeader is 0x44A660: the +0x33 list pointer is set.
func teamLeader(u *entities.Unit) bool {
	return u.Sub33 != nil || binary.LittleEndian.Uint32(u.Raw[entities.UnitOffSub33Ptr:]) != 0
}

// deadRec is 0x42D0E0 for a record that may not be drawn: HP < 1 and no extra
// life; an invalid record counts as dead.
func (cb *combatSim) deadRec(rec int) bool {
	if cu := cb.units[rec]; cu != nil {
		return cb.dead(rec)
	}
	u, ok := cb.ps.mp.ents.Units.Get(int32(rec))
	return !ok || u.HP < 1
}

// rankWeight is 0x527DD0 (Ranking: 0,1,2 -> 1; 3 -> 2; 4,5 -> 3).
func rankWeight(r int) int {
	switch {
	case r <= 2 && r >= 0:
		return 1
	case r == 3:
		return 2
	case r == 4 || r == 5:
		return 3
	}
	return 0
}

// rankWeight2 is 0x527E60 (0,1,2 -> 1; 3 -> 2; 4 -> 4 for JOAN_OF_ARC else 3;
// 5 -> 0).
func rankWeight2(r int, code string) int {
	switch {
	case r >= 0 && r <= 2:
		return 1
	case r == 3:
		return 2
	case r == 4:
		if strings.EqualFold(code, "JOAN_OF_ARC") {
			return 4
		}
		return 3
	}
	return 0
}

// noteHeroHit counts one landed melee hit of the controlled hero (the
// DAT_00A5BA62 hit-combo counter, events 0x400 and 1 of 0x75D540).
func (cb *combatSim) noteHeroHit(a *cunit) {
	if a.hero {
		cb.hitCombo++
		cb.hitComboAt = cb.clock
	}
}

// killXP is the XP formula of 0x7C6E39..0x7C6F70.
func (cb *combatSim) killXP(v, k *cunit, vLevel, kLevel int, crit bool) int {
	m := float32(1)
	if crit {
		m = cb.kc.CritExp
	}
	if vLevel < kLevel {
		m *= 1 / float32(int64(1)<<(uint(kLevel-vLevel)&31))
	}
	if k.hero && !(cb.ps.rts != nil && cb.ps.rts.Active) && cb.kc.CBonusL > 0 {
		n := min(cb.hitCombo/cb.kc.CBonusL, cb.kc.MBonusL)
		m *= float32(cb.kc.EBonusL)*0.01*float32(n) + 1
	}
	x := float32(v.exp*vLevel) * m
	if x <= minKillXP {
		return minKillXP
	}
	return int(x)
}

// awardXP is 0x5229A0 (propagating part): a plain member passes LD_EXP of the
// award to its leader, a leader splits MEM_EXP of it between the members
// (integer division by the list count, dead or invalid members skipped); the
// recipient itself always gets the full amount. Siege killers get nothing.
func (cb *combatSim) awardXP(rec, xp int, propagate bool) {
	if cb.gameType == 2 {
		return
	}
	if cu := cb.units[rec]; cu != nil && cu.class == 8 {
		return
	}
	ur, ok := cb.ps.mp.ents.Units.Get(int32(rec))
	if !ok {
		return
	}
	if propagate {
		if !teamLeader(ur) {
			l := rdI16(ur.Raw[:], entities.UnitOffLeader)
			if l != 0 && l != rec && !cb.deadRec(l) {
				cb.awardXP(l, int(float32(xp)*cb.kc.LdExp), false)
			}
		} else if sub := ur.Sub33; sub != nil { // [H] list layout: count at +2, i16 recnos from +3
			count := int(sub[2])
			share := int(float32(xp) * cb.kc.MemExp)
			for i := 0; i < count && 3+2*i+2 <= len(sub); i++ {
				m := rdI16(sub[:], 3+2*i)
				if m != 0 && !cb.deadRec(m) {
					cb.awardXP(m, share/count, false)
				}
			}
		}
	}
	if cb.grantXP != nil {
		cb.grantXP(rec, xp)
		return
	}
	ur.XP += int32(xp) // no script host: XP only, no level-up or command points
	ur.SyncToRaw()
}

// onDeath is Unit::OnDeath(this = victim, killer) 0x7C6240: rewards, counters,
// morale ripple, treasure and the corpse stamp. It does not play DIE (see die)
// and does not delete the unit. Runs once per victim. The summoner / crew
// cascade, JOAN swap, death sound and nation strength are not ported yet.
func (cb *combatSim) onDeath(v, k *cunit) {
	if v == nil || v.died {
		return
	}
	vr, kr := cb.record(v), cb.record(k)
	if cb.gameType == 2 && vr != nil && kr != nil &&
		int32(binary.LittleEndian.Uint32(vr.Raw[unitOff10C:])) == 1 &&
		binary.LittleEndian.Uint32(kr.Raw[unitOff10C:]) != 0 {
		return
	}
	v.died, v.diedAt = true, cb.clock
	if k != nil && kr != nil && vr != nil {
		cb.rewardKiller(v, k, vr, kr)
		cb.moraleRipple(v, k, vr, kr)
	}
	if vr != nil && cb.gameType != 2 {
		if id := rdI16(vr.Raw[:], unitOffTreasure); id != 0 && cb.dropTreasure != nil {
			cb.dropTreasure(v, id, rdI16(vr.Raw[:], unitOffTreasureV), cb.pos(v))
		}
	}
}

func (cb *combatSim) rewardKiller(v, k *cunit, vr, kr *entities.Unit) {
	vl, kl := max(entities.UnitLevel(vr), 1), max(entities.UnitLevel(kr), 1) // [H] unset level reads as 1
	cb.awardXP(k.rec, cb.killXP(v, k, vl, kl, kr.Raw[entities.UnitOffCritFlag] != 0), true)
	// Level-ups may have changed the record: keep the combat copy in step.
	if k.hero {
		cb.refreshStats(k)
	}
	tier := v.tier
	ep := cb.kc.EPNor
	switch {
	case tier == 3:
		ep = cb.kc.EPCap
	case tier >= 4:
		ep = cb.kc.EPGen
	}
	k.ep = max(0, min(k.ep+ep, k.maxE)) // 0x4FE5D0
	score := 1
	if tier >= 3 {
		score = 10
	}
	addI16(kr.Raw[:], unitOffKillScore, score)
	addI16(kr.Raw[:], unitOffKills, 1)
	if tier >= 3 {
		addI16(kr.Raw[:], unitOffEliteKill, 1)
	}
	if !teamLeader(kr) {
		if l, ok := cb.ps.mp.ents.Units.Get(int32(rdI16(kr.Raw[:], entities.UnitOffLeader))); ok {
			addI16(l.Raw[:], unitOffTeamKills, 1)
		}
	}
	if !teamLeader(vr) {
		if l, ok := cb.ps.mp.ents.Units.Get(int32(rdI16(vr.Raw[:], entities.UnitOffLeader))); ok {
			addI16(l.Raw[:], unitOffTeamLoss, 1)
		}
	}
	cb.syncRecord(k)
}

// moraleRipple is 0x7C6FD2..0x7C7147: every unit of the killer's team and
// group gains d morale, else every unit of the victim's team and group loses
// d, d = max(1, (w(V)+w2(K)) * MOR_CH_T), truncated per unit. No radius. Only
// drawn units are visited [H]; leader MORALE_DROP/BASE equipment is not
// consulted (no equipment in the combat sim) [H].
func (cb *combatSim) moraleRipple(v, k *cunit, vr, kr *entities.Unit) {
	s := rankWeight(v.ranking) + rankWeight2(k.ranking, k.code)
	d := max(1, float32(s)*cb.kc.MorChT)
	kTeam, vTeam := kr.NationID, vr.NationID
	kGrp := rdI16(kr.Raw[:], entities.UnitOffTeam)
	vGrp := rdI16(vr.Raw[:], entities.UnitOffTeam)
	for _, rec := range cb.order {
		u := cb.units[rec]
		ur := cb.record(u)
		if ur == nil {
			continue
		}
		grp := rdI16(ur.Raw[:], entities.UnitOffTeam)
		next := 0
		switch {
		case kTeam != 0 && ur.NationID == kTeam:
			if kGrp == 0 || grp != kGrp {
				continue
			}
			next = int(float32(u.morale) + d)
		case vTeam != 0 && ur.NationID == vTeam:
			if vGrp == 0 || grp != vGrp {
				continue
			}
			next = int(float32(u.morale) - d)
		default:
			continue
		}
		u.morale = entities.SetMorale(u.morale, next, false, 0, 0)
		cb.syncRecord(u)
	}
}

// corpseProtected: heroes (the controlled slot has +0x102 == 0) and units with
// +0x114 == -2 are never removed.
func (cb *combatSim) corpseProtected(cu *cunit) bool {
	if cu.hero || cu.act == nil {
		return true
	}
	if r := cb.record(cu); r != nil && int32(binary.LittleEndian.Uint32(r.Raw[unitOffNoDelete:])) == -2 {
		return true
	}
	return false
}

// corpseFadeAlpha is the per-frame fade of 0x5AB6E0 for a dead unit (rate
// -0.1, start alpha 255): a = 255 + ftol(t/1000 * 255 * -0.1), below 1 -> 0,
// clamped to a byte [C i23 section 8]. 255 at death, 128 at 5 s, 0 at 10 s.
func corpseFadeAlpha(tMs uint32) int {
	d := int(float32(tMs) / 1000 * 255 * float32(-0.1)) // ftol truncates toward zero
	a := 255 + d
	if a < 1 {
		return 0
	}
	return min(a, 255)
}

// corpseAlpha is the draw alpha (0..255) of a unit: 255 for the living and
// for protected corpses (the main character gets no fade).
func (cb *combatSim) corpseAlpha(cu *cunit) int {
	if cu == nil || !cu.died || cb.corpseProtected(cu) {
		return 255
	}
	return corpseFadeAlpha(cb.clock - cu.diedAt)
}

// reapCorpses is the removal test of 0x51E280: dead (HP <= 0, no extra life)
// and older than corpseLifeMs. The check is against the death stamp, so the
// removal moment does not depend on the frame length beyond one frame.
func (cb *combatSim) reapCorpses() {
	var gone []*cunit
	for _, rec := range cb.order {
		cu := cb.units[rec]
		if cu.died && !cb.alive(cu) && !cb.corpseProtected(cu) && cb.clock-cu.diedAt > corpseLifeMs {
			gone = append(gone, cu)
		}
	}
	for _, cu := range gone {
		cb.ps.mp.ents.Units.Delete(int32(cu.rec)) // 0x51E1F0 -> 0x471530 free
		cb.ps.removeMissionActor(cu.act)
		cb.Reaped++
	}
}
